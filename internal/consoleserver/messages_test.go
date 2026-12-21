package consoleserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	authorizationv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/remotecommand"
	"k8s.io/utils/ptr"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/sessionruntime"
)

const messagePath = "/api/sessions/team-a/chat/messages"

func messageTestServer(t *testing.T, session *kelos.Session) *Server {
	t.Helper()
	base := terminalTestServer(t, session)
	senders, err := ParseMessageSenders([]byte(`[{"name":"builder","token":"sender-token","namespace":"team-a","session":"chat"}]`))
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{
		Token: "secret-token", MessageSenders: senders, Client: base.client, Clientset: base.clientset,
		RESTConfig: base.restConfig, HTTPClient: base.httpClient, DefaultNamespace: "team-a",
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSendSessionMessage(t *testing.T) {
	for _, test := range []struct{ sender, token string }{
		{"agent:builder", "sender-token"},
		{"console", "secret-token"},
		{"oidc:alice", ""},
	} {
		t.Run(test.sender, func(t *testing.T) {
			s := messageTestServer(t, terminalTestSession())
			body := `{"text":"!echo hi\n/now check","immediate":true}`
			r := httptest.NewRequest(http.MethodPost, messagePath, strings.NewReader(body))
			r.Header.Set("Authorization", "Bearer "+test.token)
			if test.token == "" {
				proxy := oidcTestServer(t, reviewFunc(func(_ context.Context, review *authorizationv1.SubjectAccessReview, _ metav1.CreateOptions) (*authorizationv1.SubjectAccessReview, error) {
					review.Status.Allowed = *review.Spec.ResourceAttributes == access("create", "sessions/messages", "team-a", "chat")
					return review, nil
				}))
				proxy.client, proxy.clientset = s.client, s.clientset
				s, r = proxy, oidcRequest(http.MethodPost, messagePath, body)
			}
			var sent sessionruntime.ClientRequest
			s.podExecutor = func(_ *rest.Config, method string, target *url.URL) (remotecommand.Executor, error) {
				q := target.Query()
				if method != http.MethodPost || target.Path != "/api/v1/namespaces/team-a/pods/chat-pod/exec" ||
					q.Get("container") != kelos.AgentContainerName || !reflect.DeepEqual(q["command"], []string{sessionRuntimeClient, "send"}) {
					t.Fatalf("unexpected exec target %s %s", method, target)
				}
				return terminalTestExecutor{stream: func(_ context.Context, opts remotecommand.StreamOptions) error {
					if opts.Tty || opts.Stdout == nil {
						t.Fatal("unexpected interactive stream")
					}
					if err := json.NewDecoder(opts.Stdin).Decode(&sent); err != nil {
						return err
					}
					_, err := fmt.Fprintln(opts.Stdout, sent.RequestID)
					return err
				}}, nil
			}
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != http.StatusAccepted || sent.RequestID == "" || sent.Text != "[Message from "+test.sender+"]\n!echo hi\n/now check" || !sent.Immediate {
				t.Fatalf("response %d %s, sent %#v", w.Code, w.Body, sent)
			}
			var receipt map[string]string
			if err := json.Unmarshal(w.Body.Bytes(), &receipt); err != nil || !reflect.DeepEqual(receipt, map[string]string{"status": "accepted", "requestId": sent.RequestID}) {
				t.Fatalf("receipt = %s", w.Body)
			}
		})
	}
}

func TestMessageSenderScope(t *testing.T) {
	s := messageTestServer(t, terminalTestSession())
	s.podExecutor = func(*rest.Config, string, *url.URL) (remotecommand.Executor, error) {
		t.Fatal("rejected send reached the Pod")
		return nil, nil
	}
	for _, tt := range []struct {
		method, path, token, body string
		want                      int
	}{
		{"GET", "/api/sessions/team-a/chat", "sender-token", "", 401},
		{"GET", "/api/sessions/team-a/chat/connect", "sender-token", "", 401},
		{"GET", "/api/sessions/team-a/chat/exec", "sender-token", "", 401},
		{"POST", "/api/sessions/team-a/chat/reset", "sender-token", "", 401},
		{"POST", "/api/sessions/team-a/other/messages", "sender-token", `{"text":"hi"}`, 403},
		{"POST", "/api/sessions/team-b/chat/messages", "sender-token", `{"text":"hi"}`, 403},
		{"POST", messagePath, "unknown", `{"text":"hi"}`, 401},
		{"POST", messagePath, "sender-token", `{"text":" "}`, 400},
		{"POST", messagePath, "sender-token", `{"text":"hi","sender":"admin"}`, 400},
		{"POST", messagePath, "sender-token", `{"text":"hi","type":"shell"}`, 400},
		{"POST", messagePath, "sender-token", `{"text":"hi"}{}`, 400},
	} {
		r := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
		r.Header.Set("Authorization", "Bearer "+tt.token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != tt.want {
			t.Errorf("%s %s %s: got %d, want %d", tt.method, tt.path, tt.body, w.Code, tt.want)
		}
	}
}

func TestSessionMessageRequiresAcknowledgment(t *testing.T) {
	for _, tt := range []struct {
		name string
		want int
	}{{"suspended", 409}, {"stopping", 409}, {"exec error", 502}, {"wrong receipt", 502}} {
		t.Run(tt.name, func(t *testing.T) {
			session := terminalTestSession()
			switch tt.name {
			case "suspended":
				session.Status.Phase = kelos.SessionPhaseSuspended
			case "stopping":
				session.Spec.Suspend = ptr.To(true)
			}
			s := messageTestServer(t, session)
			s.podExecutor = func(*rest.Config, string, *url.URL) (remotecommand.Executor, error) {
				return terminalTestExecutor{stream: func(_ context.Context, opts remotecommand.StreamOptions) error {
					if tt.name == "wrong receipt" {
						_, err := fmt.Fprintln(opts.Stdout, "wrong-id")
						return err
					}
					return errors.New("private runtime details")
				}}, nil
			}
			r := httptest.NewRequest("POST", messagePath, strings.NewReader(`{"text":"hi"}`))
			r.Header.Set("Authorization", "Bearer sender-token")
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != tt.want || strings.Contains(w.Body.String(), "private runtime details") {
				t.Errorf("response %d %s", w.Code, w.Body)
			}
		})
	}
}

func TestMessageSenderConfiguration(t *testing.T) {
	for _, body := range []string{"null", "[]", `[{"invalid":1}]`, `[{}]{}`} {
		if _, err := ParseMessageSenders([]byte(body)); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
	sender := MessageSender{Name: "builder", Token: "send", Namespace: "team-a", Session: "chat"}
	for _, cfg := range []Config{
		{Token: "send", MessageSenders: []MessageSender{sender}},
		{MessageSenders: []MessageSender{sender, sender}},
		{MessageSenders: []MessageSender{sender}, WatchNamespaces: []string{"team-b"}},
		{MessageSenders: []MessageSender{sender}, ProxyAuth: &ProxyAuthConfig{}},
		{MessageSenders: []MessageSender{{Name: "builder", Token: "bad token", Namespace: "team-a", Session: "chat"}}},
		{MessageSenders: []MessageSender{{Name: "builder", Token: "send", Namespace: "team-a", Session: "*"}}},
	} {
		if err := validateMessageSenders(cfg); err == nil {
			t.Error("invalid message sender accepted")
		}
	}
}

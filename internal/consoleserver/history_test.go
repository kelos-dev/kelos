package consoleserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	authorizationv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/remotecommand"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/sessionruntime"
	"github.com/kelos-dev/kelos/internal/sessionsuspend"
)

const historyPath = "/api/sessions/team-a/chat/history"

func TestSessionHistoryReadsOnePageWithoutAcknowledging(t *testing.T) {
	session := terminalTestSession()
	session.Annotations = map[string]string{sessionsuspend.ResumeRequestAnnotation: "resume-request"}
	session.Status.LastNotification = &kelos.SessionNotification{ID: "result", Type: kelos.SessionNotificationTypeTurnCompleted}
	s := terminalTestServer(t, session)
	done := make(chan struct{})
	s.podExecutor = func(_ *rest.Config, method string, target *url.URL) (remotecommand.Executor, error) {
		q := target.Query()
		if method != http.MethodPost || target.Path != "/api/v1/namespaces/team-a/pods/chat-pod/exec" ||
			q.Get("container") != kelos.AgentContainerName || !slices.Equal(q["command"], []string{sessionRuntimeClient, "client"}) {
			t.Fatalf("unexpected exec target %s %s", method, target)
		}
		return terminalTestExecutor{stream: func(ctx context.Context, opts remotecommand.StreamOptions) error {
			defer close(done)
			if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 10*time.Second || opts.Tty {
				t.Error("expected a time-limited, non-TTY stream")
			}
			decoder := json.NewDecoder(opts.Stdin)
			decoder.DisallowUnknownFields()
			var request sessionruntime.ClientRequest
			if err := decoder.Decode(&request); err != nil {
				return err
			}
			want := sessionruntime.ClientRequest{
				Type: "subscribe", HistoryBounds: true,
				HistoryItems: sessionruntime.DefaultHistoryItemLimit, HistoryBytes: sessionruntime.DefaultHistoryByteLimit,
			}
			if !reflect.DeepEqual(request, want) {
				t.Errorf("runtime request = %#v, want %#v", request, want)
			}
			_, err := io.WriteString(opts.Stdout, `{"type":"history.start","historyLimited":true,"historyCursor":"older"}
{"type":"user.message","text":"Question"}
{"type":"assistant.message","text":"Answer"}
{"type":"runtime.status","runtime":{"workingDir":"/private"}}
{"type":"history.end","historyState":{"activeTurnStarted":"2026-01-01T00:00:00Z","pendingTurn":{"text":"Queued"}}}
{"type":"assistant.delta","text":"Live"}
`)
			if err != nil {
				return err
			}
			if err := decoder.Decode(&request); err != io.EOF {
				t.Errorf("expected EOF after subscribe, got %#v, %v", request, err)
			}
			<-ctx.Done()
			return ctx.Err()
		}}, nil
	}
	r := httptest.NewRequest(http.MethodGet, historyPath, nil)
	r.Header.Set("Authorization", "Bearer secret-token")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("history response = %d %v %s", w.Code, w.Header(), w.Body)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("runtime stream remained open after history.end")
	}
	var history sessionHistory
	if err := json.Unmarshal(w.Body.Bytes(), &history); err != nil {
		t.Fatal(err)
	}
	state := history.HistoryState
	if !history.Limited || len(history.Events) != 2 ||
		history.Events[0].Type != sessionruntime.EventUserMessage || history.Events[0].Text != "Question" ||
		history.Events[1].Type != sessionruntime.EventAssistantMessage || history.Events[1].Text != "Answer" ||
		state == nil || state.ActiveTurnStarted == nil || state.PendingTurn == nil || state.PendingTurn.Text != "Queued" {
		t.Fatalf("unexpected history: %s", w.Body)
	}
	var stored kelos.Session
	if err := s.client.Get(t.Context(), client.ObjectKeyFromObject(session), &stored); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(stored.Annotations, session.Annotations) {
		t.Fatalf("history read changed annotations: %v", stored.Annotations)
	}
}

func historyTestExecutor(output string) remotecommand.Executor {
	return terminalTestExecutor{stream: func(_ context.Context, opts remotecommand.StreamOptions) error {
		if err := json.NewDecoder(opts.Stdin).Decode(&sessionruntime.ClientRequest{}); err != nil {
			return err
		}
		_, err := io.WriteString(opts.Stdout, output)
		return err
	}}
}

func TestSessionHistoryRequiresConversationAccess(t *testing.T) {
	get := access("get", "sessions", "team-a", "chat")
	connect := access("create", "sessions/connect", "team-a", "chat")
	for _, tt := range []struct {
		name    string
		allowed []authorizationv1.ResourceAttributes
		want    int
	}{
		{"get only", []authorizationv1.ResourceAttributes{get}, 403},
		{"connect only", []authorizationv1.ResourceAttributes{connect}, 403},
		{"both", []authorizationv1.ResourceAttributes{get, connect}, 200},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := oidcTestServer(t, reviewFunc(func(_ context.Context, review *authorizationv1.SubjectAccessReview, _ metav1.CreateOptions) (*authorizationv1.SubjectAccessReview, error) {
				review.Status.Allowed = slices.Contains(tt.allowed, *review.Spec.ResourceAttributes)
				return review, nil
			}))
			base := terminalTestServer(t, terminalTestSession())
			s.client, s.clientset = base.client, base.clientset
			s.podExecutor = func(*rest.Config, string, *url.URL) (remotecommand.Executor, error) {
				if tt.want != http.StatusOK {
					t.Fatal("denied read reached the Pod")
				}
				return historyTestExecutor(`{"type":"history.start"}{"type":"history.end","historyState":{}}`), nil
			}
			w := httptest.NewRecorder()
			s.ServeHTTP(w, oidcRequest(http.MethodGet, historyPath, ""))
			if w.Code != tt.want || (tt.want == 200 && strings.TrimSpace(w.Body.String()) != `{"events":[],"limited":false,"historyState":{}}`) {
				t.Fatalf("response = %d %s", w.Code, w.Body)
			}
		})
	}
}

func TestSessionHistoryRejectsControlAndUnavailableSessions(t *testing.T) {
	for _, tt := range []struct {
		name, method, query, body string
		want                      int
	}{
		{"unauthenticated", "GET", "", "", 401},
		{"sender", "GET", "", "", 401},
		{"outside watch scope", "GET", "", "", 403},
		{"post", "POST", "", `{"type":"message.send","text":"Hello"}`, 404},
		{"control", "GET", "", `{"type":"interrupt"}`, 400},
		{"subsession", "GET", "?subsessionId=child", "", 400},
		{"limit", "GET", "?historyItems=100000", "", 400},
		{"upgrade", "GET", "", "", 400},
		{"suspended", "GET", "", "", 409},
		{"stopping", "GET", "", "", 409},
		{"no pod", "GET", "", "", 409},
	} {
		t.Run(tt.name, func(t *testing.T) {
			session := terminalTestSession()
			switch tt.name {
			case "suspended":
				session.Status.Phase = kelos.SessionPhaseSuspended
			case "stopping":
				session.Spec.Suspend = ptr.To(true)
			case "no pod":
				session.Status.PodName = ""
			}
			s := messageTestServer(t, session)
			s.podExecutor = func(*rest.Config, string, *url.URL) (remotecommand.Executor, error) {
				t.Fatal("rejected request reached the Pod")
				return nil, nil
			}
			r := httptest.NewRequest(tt.method, historyPath+tt.query, strings.NewReader(tt.body))
			r.Header.Set("Authorization", "Bearer secret-token")
			switch tt.name {
			case "unauthenticated":
				r.Header.Del("Authorization")
			case "sender":
				r.Header.Set("Authorization", "Bearer sender-token")
			case "outside watch scope":
				s.watchNamespaces = []string{"team-b"}
			case "upgrade":
				r.Header.Set("Upgrade", "websocket")
			}
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != tt.want {
				t.Fatalf("response = %d %s, want %d", w.Code, w.Body, tt.want)
			}
		})
	}
}

func TestSessionHistoryCancellationUnblocksStalledExec(t *testing.T) {
	for _, phase := range []string{"upgrade", "history"} {
		t.Run(phase, func(t *testing.T) {
			s := terminalTestServer(t, terminalTestSession())
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			release := make(chan struct{})
			defer close(release)
			s.podExecutor = func(*rest.Config, string, *url.URL) (remotecommand.Executor, error) {
				return terminalTestExecutor{stream: func(_ context.Context, opts remotecommand.StreamOptions) error {
					if phase == "history" {
						if err := json.NewDecoder(opts.Stdin).Decode(&sessionruntime.ClientRequest{}); err != nil {
							return err
						}
					}
					cancel()
					<-release
					return nil
				}}, nil
			}
			r := httptest.NewRequestWithContext(ctx, http.MethodGet, historyPath, nil)
			r.Header.Set("Authorization", "Bearer secret-token")
			done := make(chan int, 1)
			go func() {
				w := httptest.NewRecorder()
				s.ServeHTTP(w, r)
				done <- w.Code
			}()
			select {
			case status := <-done:
				if status != http.StatusBadGateway || ctx.Err() != context.Canceled {
					t.Fatalf("status = %d, context error = %v, want 502 after cancellation", status, ctx.Err())
				}
			case <-time.After(5 * time.Second):
				t.Fatal("canceled history read waited for exec to finish")
			}
		})
	}
}

func TestSessionHistoryRejectsIncompleteOrExcessiveOutput(t *testing.T) {
	const start = `{"type":"history.start"}`
	const end = `{"type":"history.end","historyState":{}}`
	for name, output := range map[string]string{
		"no start":         end,
		"no end":           start + `{"type":"user.message","text":"private"}`,
		"no projection":    start + `{"type":"history.end"}`,
		"duplicate start":  start + start + end,
		"malformed":        start + "{",
		"too many events":  start + strings.Repeat(`{"type":"user.message"}`, maxHistoryEvents+1) + end,
		"too many bytes":   start + strings.Repeat(" ", maxHistoryBytes) + end,
		"exec unavailable": "",
	} {
		t.Run(name, func(t *testing.T) {
			s := terminalTestServer(t, terminalTestSession())
			s.podExecutor = func(*rest.Config, string, *url.URL) (remotecommand.Executor, error) {
				if output == "" {
					return nil, errors.New("private exec failure")
				}
				return historyTestExecutor(output), nil
			}
			r := httptest.NewRequest(http.MethodGet, historyPath, nil)
			r.Header.Set("Authorization", "Bearer secret-token")
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != http.StatusBadGateway || strings.Contains(w.Body.String(), "private") {
				t.Fatalf("response = %d %s", w.Code, w.Body)
			}
		})
	}
}

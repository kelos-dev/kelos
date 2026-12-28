package consoleserver

import (
	"bytes"
	"context"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	authorizationv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

const (
	countsPath = "/api/session-message-counts/team"
	teamCounts = `{"uids":["uid-a","uid-b"],"pairs":[{"sender":"uid-a","recipient":"uid-b","count":3}]}`
)

type countSessions struct {
	client.Client
	t *testing.T
	metav1.PartialObjectMetadataList
}

func (c *countSessions) List(ctx context.Context, obj client.ObjectList, opts ...client.ListOption) error {
	list, ok := obj.(*metav1.PartialObjectMetadataList)
	options := (&client.ListOptions{}).ApplyOptions(opts)
	if !ok || list.GroupVersionKind() != kelos.GroupVersion.WithKind("SessionList") || options.Namespace != "team" || options.Limit != 201 {
		c.t.Fatalf("unexpected list %T, options %+v", obj, options)
	}
	if _, ok := ctx.Deadline(); !ok {
		c.t.Fatal("unbounded Session list")
	}
	*list = c.PartialObjectMetadataList
	return nil
}

func countsTestConfig(t *testing.T, agora *httptest.Server, reviewer AccessReviewer) Config {
	t.Helper()
	s := oidcTestServer(t, reviewer)
	sessions := &countSessions{t: t}
	for _, name := range []string{"a", "b", "c", "no-get", "no-chat", "deleting"} {
		sessions.Items = append(sessions.Items, metav1.PartialObjectMetadata{ObjectMeta: metav1.ObjectMeta{
			Namespace: "team", Name: name, UID: types.UID("uid-" + name),
			Annotations: map[string]string{"kelos.dev/agora-endpoint": "https://untrusted.invalid", "handle": "agent-fake"},
		}})
	}
	now := metav1.Now()
	sessions.Items[len(sessions.Items)-1].DeletionTimestamp = &now
	config := Config{
		AuthMode: AuthModeOIDC, ProxyAuth: s.proxyAuth, Client: sessions, Clientset: s.clientset, RESTConfig: s.restConfig,
		HTTPClient: s.httpClient, DefaultNamespace: "team", WatchNamespaces: []string{"team"},
		MessageCounts: &MessageCountsConfig{URL: agora.URL, Namespace: "team", Token: "counts-only", Logger: slog.New(slog.DiscardHandler)},
	}
	if agora.TLS != nil {
		config.MessageCounts.CA = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: agora.Certificate().Raw})
	}
	return config
}

func useStaticCountsAuth(config *Config) {
	config.AuthMode, config.ProxyAuth, config.Token = AuthModeStaticToken, nil, "console-login"
	config.MessageSenders = []MessageSender{{Name: "agent", Token: "send-only", Namespace: "team", Session: "a"}}
}

func TestSessionMessageCounts(t *testing.T) {
	for _, mode := range []string{AuthModeStaticToken, AuthModeOIDC, AuthModeGitHub} {
		t.Run(mode, func(t *testing.T) { testSessionMessageCounts(t, mode) })
	}
}

func testSessionMessageCounts(t *testing.T, mode string) {
	wantBody := `{"namespace":"team","uids":["uid-a","uid-b","uid-c"]}`
	if mode == AuthModeStaticToken {
		wantBody = `{"namespace":"team","uids":["uid-a","uid-b","uid-c","uid-no-get","uid-no-chat"]}`
	}
	var calls atomic.Int32
	agora := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "POST" || r.RequestURI != "/v1/kelos/message-counts" || r.Header.Get("Authorization") != "Bearer counts-only" ||
			r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Cookie") != "" || r.Header.Get("X-Kelos-User") != "" {
			t.Error("unexpected Agora request or forwarded credentials")
		}
		if body, err := io.ReadAll(r.Body); err != nil || string(body) != wantBody {
			t.Errorf("unexpected request body %s, error %v", body, err)
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, teamCounts)
	}))
	defer agora.Close()
	reviewer := reviewFunc(func(_ context.Context, review *authorizationv1.SubjectAccessReview, _ metav1.CreateOptions) (*authorizationv1.SubjectAccessReview, error) {
		a := *review.Spec.ResourceAttributes
		if review.Spec.User != mode+":alice" || a.Namespace != "team" {
			t.Fatalf("unexpected review %+v", review.Spec)
		}
		switch a {
		case access("list", "sessions", "team", ""):
			review.Status.Allowed = true
		case access("get", "sessions", "team", a.Name):
			review.Status.Allowed = a.Name != "no-get"
		case access("create", "sessions/connect", "team", a.Name):
			review.Status.Allowed = a.Name != "no-chat"
		default:
			t.Fatalf("unexpected access %+v", a)
		}
		return review, nil
	})
	config := countsTestConfig(t, agora, reviewer)
	if mode == AuthModeStaticToken {
		useStaticCountsAuth(&config)
	} else {
		config.AuthMode = mode
		config.ProxyAuth.UsernamePrefix = mode + ":"
	}
	s, err := New(config)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", countsPath, nil)
	if mode == AuthModeStaticToken {
		login := httptest.NewRecorder()
		s.ServeHTTP(login, httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"token":"console-login"}`)))
		cookies := login.Result().Cookies()
		if login.Code != http.StatusOK || len(cookies) != 1 {
			t.Fatal("expected Console login cookie")
		}
		r.AddCookie(cookies[0])
	} else {
		r = oidcRequest("GET", countsPath, "")
		r.Header.Set("Authorization", "Bearer browser")
		r.Header.Set("Cookie", "browser=secret")
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "private, no-store" || strings.TrimSpace(w.Body.String()) != teamCounts {
		t.Fatalf("response %d %v %s", w.Code, w.Header(), w.Body.String())
	}
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r.Clone(t.Context()))
	if w.Code != http.StatusTooManyRequests || calls.Load() != 1 {
		t.Fatalf("repeat request status %d, Agora requests %d", w.Code, calls.Load())
	}
}

func TestSessionMessageCountsStaticAccess(t *testing.T) {
	agora := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("unexpected Agora request")
	}))
	defer agora.Close()
	config := countsTestConfig(t, agora, reviewFunc(allowReview))
	useStaticCountsAuth(&config)
	for _, test := range []struct {
		name, path, auth string
		want             int
	}{
		{"anonymous", countsPath, "", 401},
		{"wrong token", countsPath, "Bearer wrong", 401},
		{"counts token", countsPath, "Bearer counts-only", 401},
		{"send only", countsPath, "Bearer send-only", 401},
		{"other namespace", "/api/session-message-counts/other", "Bearer console-login", 404},
		{"disabled", countsPath, "Bearer console-login", 404},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := config
			if test.name == "disabled" {
				cfg.MessageCounts = nil
			}
			s, err := New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			r := oidcRequest("GET", test.path, "")
			r.Header.Set("Authorization", test.auth)
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != test.want {
				t.Fatalf("status %d, want %d", w.Code, test.want)
			}
		})
	}
}

func TestSessionMessageCountsAccess(t *testing.T) {
	agora := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("unexpected Agora request")
	}))
	defer agora.Close()
	for _, test := range []struct {
		name string
		want int
	}{
		{"disabled", 404}, {"anonymous", 401}, {"other namespace", 404}, {"query", 400}, {"body", 400},
		{"no list", 403}, {"list only", 200}, {"review error", 503}, {"too many", 503}, {"partial", 503}, {"busy", 429},
	} {
		t.Run(test.name, func(t *testing.T) {
			reviewer := reviewFunc(func(_ context.Context, review *authorizationv1.SubjectAccessReview, _ metav1.CreateOptions) (*authorizationv1.SubjectAccessReview, error) {
				a := *review.Spec.ResourceAttributes
				if test.name == "review error" && a.Name == "b" {
					return nil, errors.New("private error")
				}
				review.Status.Allowed = test.name != "no list" && (test.name != "list only" || a.Verb == "list")
				return review, nil
			})
			config := countsTestConfig(t, agora, reviewer)
			var logs bytes.Buffer
			config.MessageCounts.Logger = slog.New(slog.NewJSONHandler(&logs, nil))
			r := oidcRequest("GET", countsPath, "")
			switch test.name {
			case "disabled":
				config.MessageCounts = nil
			case "anonymous":
				r.Header.Del("X-Kelos-User")
			case "other namespace":
				r.URL.Path = "/api/session-message-counts/other"
			case "query":
				r.URL.RawQuery = "recipient=uid-a"
			case "body":
				r = oidcRequest("GET", countsPath, `{"uids":["uid-a"]}`)
			case "too many":
				useStaticCountsAuth(&config)
				r.Header.Set("Authorization", "Bearer console-login")
				config.Client.(*countSessions).Items = make([]metav1.PartialObjectMetadata, 201)
			case "partial":
				config.Client.(*countSessions).Continue = "next"
			}
			s, err := New(config)
			if err != nil {
				t.Fatal(err)
			}
			if test.name == "busy" {
				s.messageCounts.mu.Lock()
				defer s.messageCounts.mu.Unlock()
			}
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != test.want || strings.Contains(w.Body.String(), "private error") {
				t.Fatalf("response %d %s", w.Code, w.Body.String())
			}
			if test.name == "list only" && strings.TrimSpace(w.Body.String()) != `{"uids":[],"pairs":[]}` {
				t.Fatalf("unexpected coverage %s", w.Body.String())
			}
			if test.name == "review error" && (!strings.Contains(logs.String(), `"error":"Session get authorization failed"`) || strings.Contains(logs.String(), "private error")) {
				t.Fatalf("unexpected review diagnostics %s", logs.String())
			}
		})
	}
}

func TestSessionMessageCountsUpstream(t *testing.T) {
	for _, test := range []struct {
		name string
		code int
		body string
	}{
		{"redirect", 307, "private error"},
		{"invalid credential", 401, "private error"},
		{"trailing data", 200, teamCounts + "{}"},
		{"oversized", 200, teamCounts + strings.Repeat(" ", maxCountsBytes)},
		{"unknown member", 200, `{"uids":[],"pairs":[],"body":"private error"}`},
		{"duplicate member", 200, `{"uids":[],"pairs":[],"pairs":[]}`},
		{"missing coverage", 200, `{"pairs":[]}`},
		{"null pairs", 200, `{"uids":[],"pairs":null}`},
		{"duplicate UID", 200, `{"uids":["uid-a","uid-a"],"pairs":[]}`},
		{"unexpected UID", 200, `{"uids":["uid-other"],"pairs":[]}`},
		{"uncovered recipient", 200, strings.Replace(teamCounts, `"uid-a","uid-b"`, `"uid-a"`, 1)},
		{"self", 200, strings.Replace(teamCounts, `"recipient":"uid-b"`, `"recipient":"uid-a"`, 1)},
		{"nonpositive", 200, strings.Replace(teamCounts, "3", "0", 1)},
		{"duplicate pair", 200, strings.Replace(teamCounts, "[{", `[{"sender":"uid-a","recipient":"uid-b","count":1},{`, 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			agora := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/kelos/message-counts" {
					t.Error("followed redirect")
				}
				w.Header().Set("Location", "/private")
				w.WriteHeader(test.code)
				io.WriteString(w, test.body)
			}))
			defer agora.Close()
			var logs bytes.Buffer
			config := countsTestConfig(t, agora, reviewFunc(allowReview))
			config.MessageCounts.Logger = slog.New(slog.NewJSONHandler(&logs, nil))
			r := oidcRequest("GET", countsPath, "")
			if test.name == "invalid credential" || test.name == "unexpected UID" {
				useStaticCountsAuth(&config)
				r = httptest.NewRequest("GET", countsPath, nil)
				r.Header.Set("Authorization", "Bearer console-login")
			}
			s, err := New(config)
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != 502 || strings.TrimSpace(w.Body.String()) != `{"error":"Agora message counts unavailable"}` {
				t.Fatalf("response %d %s", w.Code, w.Body.String())
			}
			if test.code == 401 && !strings.Contains(logs.String(), `"statusCode":401`) {
				t.Fatal("missing upstream status in log")
			}
			for _, private := range []string{"private error", "counts-only", "uid-a"} {
				if strings.Contains(logs.String(), private) {
					t.Fatalf("private data in diagnostics %s", logs.String())
				}
			}
		})
	}
}

func TestSessionMessageCountsConfig(t *testing.T) {
	agora := httptest.NewServer(http.NotFoundHandler())
	defer agora.Close()
	for name, change := range map[string]func(*Config){
		"login token":  func(c *Config) { useStaticCountsAuth(c); c.MessageCounts.Token = c.Token },
		"sender token": func(c *Config) { useStaticCountsAuth(c); c.MessageCounts.Token = c.MessageSenders[0].Token },
		"no logger":    func(c *Config) { c.MessageCounts.Logger = nil },
		"unwatched":    func(c *Config) { c.MessageCounts.Namespace = "other" },
		"missing URL":  func(c *Config) { c.MessageCounts.URL = "" },
		"nonlocal":     func(c *Config) { c.MessageCounts.URL = "http://agora.example" },
		"userinfo":     func(c *Config) { c.MessageCounts.URL = "https://secret@agora.example" },
		"query":        func(c *Config) { c.MessageCounts.URL = "https://agora.example?user=secret" },
		"no token":     func(c *Config) { c.MessageCounts.Token = "" },
		"bad token":    func(c *Config) { c.MessageCounts.Token = "two words" },
		"invalid CA":   func(c *Config) { c.MessageCounts.URL, c.MessageCounts.CA = "https://agora.example", []byte("invalid") },
	} {
		t.Run(name, func(t *testing.T) {
			config := countsTestConfig(t, agora, reviewFunc(allowReview))
			change(&config)
			if _, err := New(config); err == nil {
				t.Fatal("accepted invalid message counts configuration")
			}
		})
	}
}

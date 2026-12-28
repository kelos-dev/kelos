package consoleserver

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/remotecommand"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/sessionartifact"
)

const settingsPath = "/api/sessions/team-a/chat/artifacts/uid-a"

func artifactTestConfig(t *testing.T) Config {
	t.Helper()
	base := terminalTestServer(t, nil)
	if err := appsv1.AddToScheme(base.client.Scheme()); err != nil {
		t.Fatal(err)
	}
	session := terminalTestSession()
	session.UID = "uid-a"
	session.Status.PodName = "chat-0"
	session.Status.PodUID = "pod-a"
	sts := &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Namespace: "team-a", Name: "chat", UID: "sts-a", OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(session, kelos.GroupVersion.WithKind("Session"))}}, Spec: appsv1.StatefulSetSpec{Replicas: ptr.To(int32(1))}}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "team-a", Name: "chat-0", UID: "pod-a", OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(sts, appsv1.SchemeGroupVersion.WithKind("StatefulSet"))}}, Status: corev1.PodStatus{Phase: corev1.PodRunning}}
	for _, obj := range []client.Object{session, sts, pod} {
		if err := base.client.Create(t.Context(), obj); err != nil {
			t.Fatal(err)
		}
	}
	return Config{
		Client: base.client, Clientset: base.clientset, RESTConfig: base.restConfig, HTTPClient: http.DefaultClient, DefaultNamespace: "team-a",
		Artifacts: &ArtifactConfig{Namespace: "team-a", Directory: t.TempDir(), Logger: slog.New(slog.DiscardHandler)},
	}
}

func artifactTestServer(t *testing.T) *Server {
	t.Helper()
	config := artifactTestConfig(t)
	config.AuthMode = AuthModeOIDC
	config.ProxyAuth = oidcTestServer(t, reviewFunc(allowReview)).proxyAuth
	s, err := New(config)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func artifactResponse(t *testing.T, s *Server, method, path string, status int) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	s.ServeHTTP(w, oidcRequest(method, path, ""))
	if w.Code != status {
		t.Fatalf("%s %s: status %d, want %d", method, path, w.Code, status)
	}
	return w
}

func artifactSettings(t *testing.T, s *Server, method, path string) artifactCatalog {
	t.Helper()
	w := artifactResponse(t, s, method, path, 200)
	var settings artifactCatalog
	if err := json.Unmarshal(w.Body.Bytes(), &settings); err != nil || settings.Artifacts == nil {
		t.Fatalf("invalid artifact settings: %s", w.Body)
	}
	return settings
}

func enableArtifacts(t *testing.T, s *Server) string {
	t.Helper()
	settings := artifactSettings(t, s, "PUT", settingsPath)
	if !sessionartifact.ValidID(settings.Version) {
		t.Fatal("missing publishing version")
	}
	return settings.Version
}

func artifactID(t *testing.T, s *Server, key string) string {
	t.Helper()
	for _, link := range artifactSettings(t, s, "GET", settingsPath).Artifacts {
		if link.Name == key && sessionartifact.ValidID(link.ID) {
			return link.ID
		}
	}
	t.Fatalf("missing artifact %s", key)
	return ""
}

func revokeArtifacts(t *testing.T, s *Server, version string, status int) {
	t.Helper()
	r := oidcRequest("DELETE", settingsPath, "")
	r.Header.Set("If-Match", `"`+version+`"`)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("revoke status %d, want %d: %s", w.Code, status, w.Body)
	}
}

func artifactSession(t *testing.T, s *Server) *kelos.Session {
	t.Helper()
	var session kelos.Session
	if err := s.client.Get(t.Context(), client.ObjectKey{Namespace: "team-a", Name: "chat"}, &session); err != nil {
		t.Fatal(err)
	}
	return &session
}

func sendArtifact(t *testing.T, s *Server, page string, duringTransfer func(*sessionartifact.Snapshot)) error {
	t.Helper()
	return sendNamedArtifact(t, s, "default", page, duringTransfer)
}

func sendNamedArtifact(t *testing.T, s *Server, key, page string, duringTransfer func(*sessionartifact.Snapshot)) error {
	t.Helper()
	session := queueArtifact(t, s, key, page, duringTransfer)
	err := s.publishArtifact(t.Context(), session)
	if err == nil {
		id := artifactID(t, s, key)
		if artifactSession(t, s).Annotations[sessionartifact.ReceiptAnnotation] != session.Labels[sessionartifact.RequestLabel]+"."+id {
			t.Fatal("missing publication acknowledgement")
		}
	}
	return err
}

func queueArtifact(t *testing.T, s *Server, key, page string, duringTransfer func(*sessionartifact.Snapshot)) *kelos.Session {
	t.Helper()
	session := artifactSession(t, s)
	request := session.Annotations[sessionartifact.GrantAnnotation] + "." + rand.Text()
	session.Labels = map[string]string{sessionartifact.RequestLabel: request}
	if err := s.client.Update(t.Context(), session); err != nil {
		t.Fatal(err)
	}
	s.podExecutor = func(_ *rest.Config, method string, target *url.URL) (remotecommand.Executor, error) {
		want := []string{sessionRuntimeClient, "artifact", "export", request}
		if method != "POST" || target.Path != "/api/v1/namespaces/team-a/pods/chat-0/exec" || target.Query().Get("container") != kelos.AgentContainerName || !reflect.DeepEqual(target.Query()["command"], want) {
			t.Fatalf("unexpected exec %s %v", method, target)
		}
		return terminalTestExecutor{stream: func(_ context.Context, o remotecommand.StreamOptions) error {
			snapshot := sessionartifact.Snapshot{Name: key, Request: request, SessionUID: session.UID, PodUID: session.Status.PodUID, HTML: []byte(page)}
			if duringTransfer != nil {
				duringTransfer(&snapshot)
			}
			return json.NewEncoder(o.Stdout).Encode(snapshot)
		}}, nil
	}
	return session
}

func TestArtifactWorker(t *testing.T) {
	s := artifactTestServer(t)
	enableArtifacts(t, s)
	session := queueArtifact(t, s, "default", "requested", nil)
	idle := terminalTestSession()
	idle.Name, idle.UID = "idle", "idle"
	other := terminalTestSession()
	other.Namespace, other.UID = "team-b", "uid-b"
	other.Labels = session.Labels
	for _, obj := range []*kelos.Session{idle, other} {
		if err := s.client.Create(t.Context(), obj); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	s.client = interceptor.NewClient(s.client.(client.WithWatch), interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if err := c.List(ctx, list, opts...); err != nil {
				return err
			}
			pending, ok := list.(*kelos.SessionList)
			if !ok {
				return nil
			}
			items := pending.Items
			if len(items) != 1 || items[0].UID != session.UID {
				t.Fatal("worker must select only labelled Sessions in the configured namespace")
			}
			return nil
		},
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			defer cancel()
			return c.Patch(ctx, obj, patch, opts...)
		},
	})
	s.RunArtifacts(ctx)
	id := artifactID(t, s, "default")
	viewerPath := "/artifacts/" + id + "/"
	if artifactSession(t, s).Annotations[sessionartifact.ReceiptAnnotation] != session.Labels[sessionartifact.RequestLabel]+"."+id {
		t.Fatal("worker did not acknowledge the request")
	}
	artifactResponse(t, s, "GET", viewerPath, 200)
}

func TestArtifactGrantConflict(t *testing.T) {
	for _, replace := range []bool{false, true} {
		s := artifactTestServer(t)
		version := enableArtifacts(t, s)
		if err := sendArtifact(t, s, "private", nil); err != nil {
			t.Fatal(err)
		}
		viewerPath := "/artifacts/" + artifactID(t, s, "default") + "/"
		conflict := true
		s.client = interceptor.NewClient(s.client.(client.WithWatch), interceptor.Funcs{
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				if conflict {
					conflict = false
					if replace {
						if err := c.Delete(ctx, obj); err != nil {
							t.Fatal(err)
						}
						replacement := terminalTestSession()
						replacement.UID = "uid-b"
						if err := c.Create(ctx, replacement); err != nil {
							t.Fatal(err)
						}
					}
					return apierrors.NewConflict(kelos.GroupVersion.WithResource("sessions").GroupResource(), obj.GetName(), errors.New("concurrent update"))
				}
				if replace {
					t.Fatal("patched a replacement Session")
				}
				return c.Patch(ctx, obj, patch, opts...)
			},
		})
		if replace {
			revokeArtifacts(t, s, version, 404)
		} else {
			revokeArtifacts(t, s, version, 200)
			if artifactSession(t, s).Annotations[sessionartifact.GrantAnnotation] != "" {
				t.Fatal("grant was not cleared on retry")
			}
		}
		artifactResponse(t, s, "GET", viewerPath, 404)
	}
}

func TestArtifactGrantInterruption(t *testing.T) {
	s := artifactTestServer(t)
	ctx, disconnect := context.WithCancel(t.Context())
	defer disconnect()
	var failure error = context.Canceled
	s.client = interceptor.NewClient(s.client.(client.WithWatch), interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if failure != nil {
				return failure
			}
			disconnect()
			if err := ctx.Err(); err != nil {
				return err
			}
			return c.Patch(ctx, obj, patch, opts...)
		},
	})
	artifactResponse(t, s, "PUT", settingsPath, 500)
	if artifactSettings(t, s, "GET", settingsPath).Version != "" {
		t.Fatal("cancelled grant enabled publishing")
	}
	failure = nil
	w := httptest.NewRecorder()
	s.ServeHTTP(w, oidcRequest("PUT", settingsPath, "").WithContext(ctx))
	if w.Code != 200 || ctx.Err() == nil {
		t.Fatalf("authorized enable did not finish after disconnect: %d", w.Code)
	}
	id := publishPage(t, s, "design", "first")
	failure = context.DeadlineExceeded
	artifactResponse(t, s, "DELETE", settingsPath+"/"+id, 500)
	failure = nil
	if publishPage(t, s, "design", "second") != id {
		t.Fatal("timed out removal invalidated the grant or page")
	}
	checkArtifactPage(t, s, id, "second")
}

func TestArtifactFailures(t *testing.T) {
	s := artifactTestServer(t)
	version := enableArtifacts(t, s)
	if err := sendArtifact(t, s, "first", nil); err != nil {
		t.Fatal(err)
	}
	viewerPath := "/artifacts/" + artifactID(t, s, "default") + "/"
	session := queueArtifact(t, s, "default", "private", nil)
	forbidden := errors.New("pods/exec forbidden")
	s.podExecutor = func(*rest.Config, string, *url.URL) (remotecommand.Executor, error) {
		return terminalTestExecutor{stream: func(context.Context, remotecommand.StreamOptions) error { return forbidden }}, nil
	}
	if err := s.publishArtifact(t.Context(), session); !errors.Is(err, forbidden) {
		t.Fatalf("lost exec failure: %v", err)
	}
	if err := os.WriteFile(s.artifacts.path(session.UID), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	artifactResponse(t, s, "GET", viewerPath, 500)
	artifactResponse(t, s, "PUT", settingsPath, 500)
	if err := sendArtifact(t, s, "private", nil); err == nil || !strings.Contains(err.Error(), "invalid artifact record") {
		t.Fatalf("lost storage failure: %v", err)
	}
	revokeArtifacts(t, s, version, 200)
	s.proxyAuth.Reviewer = reviewFunc(func(ctx context.Context, r *authorizationv1.SubjectAccessReview, opts metav1.CreateOptions) (*authorizationv1.SubjectAccessReview, error) {
		if r.Spec.ResourceAttributes.Verb == "patch" {
			return nil, errors.New("offline")
		}
		return allowReview(ctx, r, opts)
	})
	artifactResponse(t, s, "GET", settingsPath, 503)
}

func TestArtifactCleanupUsesOneCompleteList(t *testing.T) {
	s := artifactTestServer(t)
	version := enableArtifacts(t, s)
	stale := artifactRecord{artifactOwner: artifactOwner{Namespace: "team-a", Name: "deleted", UID: "gone"}, Version: rand.Text(), Grant: rand.Text(), Pages: map[string]artifactPage{}}
	if err := s.artifacts.save(stale); err != nil {
		t.Fatal(err)
	}
	lists := 0
	s.client = interceptor.NewClient(s.client.(client.WithWatch), interceptor.Funcs{
		Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
			t.Fatal("cleanup issued a per-record request")
			return nil
		},
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			options := (&client.ListOptions{}).ApplyOptions(opts)
			if options.Namespace != "team-a" || options.LabelSelector != nil {
				t.Fatal("expected all Sessions in the configured namespace")
			}
			lists++
			switch lists {
			case 1:
				return apierrors.NewServiceUnavailable("offline")
			case 2:
				list.SetContinue("next")
				return nil
			default:
				return c.List(ctx, list, opts...)
			}
		},
	})
	for range 2 {
		if err := s.cleanArtifacts(t.Context()); err == nil {
			t.Fatal("cleanup accepted an incomplete snapshot")
		}
		if _, err := os.Stat(s.artifacts.path(stale.UID)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.cleanArtifacts(t.Context()); err != nil {
		t.Fatal(err)
	}
	if lists != 3 {
		t.Fatalf("got %d lists for three cleanup passes", lists)
	}
	if _, err := os.Stat(s.artifacts.path(stale.UID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted Session record retained: %v", err)
	}
	if record, err := s.artifacts.load("uid-a", ""); err != nil || record.Version != version {
		t.Fatalf("live Session record missing: %v", err)
	}
}

func TestArtifactCleanupContinuesAfterCorruptRecord(t *testing.T) {
	s := artifactTestServer(t)
	if err := os.WriteFile(s.artifacts.path("bad"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.artifacts.save(artifactRecord{artifactOwner: artifactOwner{Namespace: "team-a", Name: "deleted", UID: "stale"}, Version: rand.Text(), Grant: rand.Text(), Pages: map[string]artifactPage{}}); err != nil {
		t.Fatal(err)
	}
	if err := s.cleanArtifacts(t.Context()); err == nil || !strings.Contains(err.Error(), "session-bad.tar") {
		t.Fatalf("expected a diagnostic naming the corrupt record, got %v", err)
	}
	if _, err := os.Stat(s.artifacts.path("stale")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale record not reclaimed: %v", err)
	}
}

func TestArtifactDocument(t *testing.T) {
	const page = "<script>start()</script><p>é</p>"
	for _, prefix := range []string{
		"", "<!DOCTYPE html>", "\ufeff<!-- page -->\n<!doctype html>",
		`<!DOCTYPE html SYSTEM "about:legacy-compat">`,
	} {
		input := prefix + page
		got := string(artifactDocument([]byte(input)))
		if got != prefix+artifactLinks+page {
			t.Errorf("link script misplaced for prefix %q", prefix)
		}
	}
}

func TestArtifactLinks(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	if output, err := exec.Command(node, "testdata/artifact_viewer_test.js").CombinedOutput(); err != nil {
		t.Fatalf("artifact viewer: %v\n%s", err, output)
	}
}

func TestArtifactLifecycle(t *testing.T) {
	s := artifactTestServer(t)
	version := enableArtifacts(t, s)
	if retryVersion := enableArtifacts(t, s); retryVersion != version {
		t.Fatal("enable retry changed the publishing version")
	}
	const first = `<script>document.cookie</script>`
	const second = `</iframe><script>parent.document</script>`
	if err := sendArtifact(t, s, first, nil); err != nil {
		t.Fatal(err)
	}
	id := artifactID(t, s, "default")
	viewerPath := "/artifacts/" + id + "/"
	if id == artifactSession(t, s).Annotations[sessionartifact.GrantAnnotation] || id == version {
		t.Fatal("publishing state exposed in viewer URL")
	}
	checkPage := func(page string) {
		w := artifactResponse(t, s, "GET", viewerPath, 200)
		body := w.Body.String()
		if strings.Contains(body, page) || !strings.Contains(body, `sandbox="allow-scripts" referrerpolicy="no-referrer" src="data:text/html;charset=utf-8;base64,`+base64.StdEncoding.EncodeToString([]byte(artifactLinks+page))+`"`) {
			t.Fatal("artifact bytes escaped the isolated document or wrong revision served")
		}
		policy := w.Header().Get("Content-Security-Policy")
		for _, directive := range []string{
			"sandbox allow-scripts allow-popups allow-popups-to-escape-sandbox;",
			"frame-src data:;", "default-src 'none';", "connect-src 'none'", "form-action 'none';",
			"worker-src 'none';", "frame-ancestors 'none';", "img-src data:;", "script-src 'unsafe-inline';",
		} {
			if !strings.Contains(policy, directive) {
				t.Fatalf("missing %s", directive)
			}
		}
		if w.Header().Get("Cache-Control") != "private, no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal("missing viewer protections")
		}
	}
	if err := sendArtifact(t, s, second, func(*sessionartifact.Snapshot) { checkPage(first) }); err != nil {
		t.Fatal(err)
	}
	checkPage(second)
	store, err := newArtifactStore(s.artifacts.ArtifactConfig)
	if err != nil {
		t.Fatal(err)
	}
	s.artifacts = store
	checkPage(second)
	if enableArtifacts(t, s) != version || artifactID(t, s, "default") != id {
		t.Fatal("enable after restart changed the ID")
	}
	checkPage(second)
	if err := sendArtifact(t, s, "bad", func(snap *sessionartifact.Snapshot) { snap.SessionUID = "other" }); err == nil {
		t.Fatal("foreign snapshot accepted")
	}
	checkPage(second)
	if err := sendArtifact(t, s, "stale", func(*sessionartifact.Snapshot) {
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "chat-0", Namespace: "team-a"}}
		if err := s.client.Delete(t.Context(), pod); err != nil {
			t.Fatal(err)
		}
	}); err == nil {
		t.Fatal("publication survived Pod deletion")
	}
	session := artifactSession(t, s)
	session.Status = kelos.SessionStatus{Phase: kelos.SessionPhaseSuspended}
	if err := s.client.Update(t.Context(), session); err != nil {
		t.Fatal(err)
	}
	checkPage(second)
	var sts appsv1.StatefulSet
	if err := s.client.Get(t.Context(), client.ObjectKeyFromObject(session), &sts); err != nil {
		t.Fatal(err)
	}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "chat-0", Namespace: "team-a", UID: "pod-b",
		OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(&sts, appsv1.SchemeGroupVersion.WithKind("StatefulSet"))}},
		Status: corev1.PodStatus{Phase: corev1.PodRunning}}
	if err := s.client.Create(t.Context(), pod); err != nil {
		t.Fatal(err)
	}
	session.Status = kelos.SessionStatus{Phase: kelos.SessionPhaseReady, PodName: pod.Name, PodUID: pod.UID}
	if err := s.client.Update(t.Context(), session); err != nil {
		t.Fatal(err)
	}
	checkPage(second)
	if err := sendArtifact(t, s, "resumed", nil); err != nil {
		t.Fatal(err)
	}
	checkPage("resumed")
	artifactResponse(t, s, "GET", viewerPath+"index.html", 404)
	artifactResponse(t, s, "GET", "/artifacts/team-a/chat/uid-a/", 404)
	if err := s.client.Delete(t.Context(), session); err != nil {
		t.Fatal(err)
	}
	artifactResponse(t, s, "GET", viewerPath, 404)
	replacement := terminalTestSession()
	replacement.UID = "uid-b"
	if err := s.client.Create(t.Context(), replacement); err != nil {
		t.Fatal(err)
	}
	artifactResponse(t, s, "GET", viewerPath, 404)
	artifactResponse(t, s, "PUT", settingsPath, 404)
	next := artifactSettings(t, s, "PUT", "/api/sessions/team-a/chat/artifacts/uid-b")
	if next.Version == version || len(next.Artifacts) != 0 {
		t.Fatal("replacement inherited artifacts of deleted Session")
	}
	artifactResponse(t, s, "GET", viewerPath, 404)
	if err := s.cleanArtifacts(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.artifacts.path(session.UID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("artifact not reclaimed: %v", err)
	}
	if _, ok := s.artifacts.owners.Load(id); ok {
		t.Fatal("deleted Session is still indexed")
	}
}

func TestArtifactPublisherIsolation(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*sessionartifact.Snapshot)
	}{
		{"invalid name", func(p *sessionartifact.Snapshot) { p.Name = "../../file" }},
		{"wrong Pod", func(p *sessionartifact.Snapshot) { p.PodUID = "pod-b" }},
		{"different request", func(p *sessionartifact.Snapshot) { p.Request = "different" }},
		{"oversized", func(p *sessionartifact.Snapshot) { p.HTML = make([]byte, sessionartifact.MaxBytes+1) }},
		{"invalid encoding", func(p *sessionartifact.Snapshot) { p.HTML = []byte{0xff} }},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := artifactTestServer(t)
			enableArtifacts(t, s)
			if err := sendArtifact(t, s, "test", test.change); err == nil {
				t.Fatal("invalid snapshot accepted")
			}
			if len(artifactSettings(t, s, "GET", settingsPath).Artifacts) != 0 {
				t.Fatal("invalid request created an artifact")
			}
		})
	}
	s := artifactTestServer(t)
	version := enableArtifacts(t, s)
	if err := sendArtifact(t, s, "page", nil); err != nil {
		t.Fatal(err)
	}
	viewerPath := "/artifacts/" + artifactID(t, s, "default") + "/"
	if err := sendArtifact(t, s, "late", func(*sessionartifact.Snapshot) {
		revokeArtifacts(t, s, version, 200)
		artifactResponse(t, s, "GET", viewerPath, 404)
		if next := enableArtifacts(t, s); next == version {
			t.Fatal("re-enabled artifact reused the revoked ID")
		}
	}); err == nil {
		t.Fatal("revoked upload restored")
	}
	artifactResponse(t, s, "GET", viewerPath, 404)
	if len(artifactSettings(t, s, "GET", settingsPath).Artifacts) != 0 {
		t.Fatal("stale publication reached new grant")
	}
	if err := sendArtifact(t, s, "different page", nil); err != nil {
		t.Fatal(err)
	}
	newPath := "/artifacts/" + artifactID(t, s, "default") + "/"
	revokeArtifacts(t, s, version, http.StatusPreconditionFailed)
	artifactResponse(t, s, "GET", viewerPath, 404)
	artifactResponse(t, s, "GET", newPath, 200)
	var sts appsv1.StatefulSet
	if err := s.client.Get(t.Context(), client.ObjectKey{Namespace: "team-a", Name: "chat"}, &sts); err != nil {
		t.Fatal(err)
	}
	sts.OwnerReferences[0].UID = "another-session"
	if err := s.client.Update(t.Context(), &sts); err != nil {
		t.Fatal(err)
	}
	if err := sendArtifact(t, s, "foreign", func(*sessionartifact.Snapshot) { t.Fatal("executed in unrelated Pod") }); err == nil {
		t.Fatal("foreign Pod accepted")
	}
}

func TestArtifactConfiguration(t *testing.T) {
	for name, change := range map[string]func(*Config){
		"missing token": func(c *Config) { c.Token = "" },
		"unwatched namespace": func(c *Config) {
			c.WatchNamespaces = []string{"team-a"}
			c.Artifacts.Namespace = "team-b"
		},
		"missing namespace":  func(c *Config) { c.Artifacts.Namespace = "" },
		"relative directory": func(c *Config) { c.Artifacts.Directory = "pages" },
		"missing logger":     func(c *Config) { c.Artifacts.Logger = nil },
	} {
		t.Run(name, func(t *testing.T) {
			config := artifactTestConfig(t)
			config.Token = "shared"
			change(&config)
			if _, err := New(config); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
}

func TestArtifactStaticToken(t *testing.T) {
	config := artifactTestConfig(t)
	config.AuthMode, config.Token, config.SecureCookie = AuthModeStaticToken, "shared-console-token", true
	config.MessageSenders = []MessageSender{{Name: "agent", Token: "send-only", Namespace: "team-a", Session: "chat"}}
	s, err := New(config)
	if err != nil {
		t.Fatal(err)
	}
	serve := func(r *http.Request, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: status %d, want %d", r.Method, r.URL.Path, w.Code, status)
		}
		if strings.Contains(w.Body.String(), config.Token) || strings.Contains(w.Header().Get("Location"), config.Token) {
			t.Fatal("Console token disclosed")
		}
		return w
	}
	bearer := func(method, path string) *http.Request {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Authorization", "Bearer "+config.Token)
		return r
	}
	if w := serve(bearer("GET", "/api/config"), 200); !strings.Contains(w.Body.String(), `"artifactNamespace":"team-a"`) {
		t.Fatal("artifact controls unavailable")
	}
	serve(bearer("PUT", "/api/sessions/team-b/chat/artifacts/uid-a"), 404)
	serve(bearer("PUT", settingsPath+"-stale"), 404)
	serve(bearer("PUT", settingsPath), 200)
	const page = "private content"
	if err := s.publishArtifact(t.Context(), queueArtifact(t, s, "design", page, nil)); err != nil {
		t.Fatal(err)
	}
	w := serve(bearer("GET", settingsPath), 200)
	var settings struct {
		artifactCatalog
		CanManage bool `json:"canManage"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &settings); err != nil || !settings.CanManage || !sessionartifact.ValidID(settings.Version) {
		t.Fatal("failed to enable publishing")
	}
	if len(settings.Artifacts) != 1 || settings.Artifacts[0].Name != "design" {
		t.Fatal("missing published page")
	}
	id := settings.Artifacts[0].ID
	path := "/artifacts/" + id + "/"
	login := "/login?next=" + url.QueryEscape(path)
	encoded := base64.StdEncoding.EncodeToString([]byte(artifactLinks + page))
	for _, method := range []string{"GET", "HEAD"} {
		r := httptest.NewRequest(method, path+"?token="+config.Token+"&next=//example.com", nil)
		w := serve(r, 302)
		if w.Header().Get("Location") != login || strings.Contains(w.Body.String(), encoded) {
			t.Fatal("anonymous viewer must return only a Console login redirect")
		}
		serve(bearer(method, path), 200)
	}
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		serve(httptest.NewRequest(method, settingsPath, nil), 401)
	}
	serve(httptest.NewRequest("DELETE", settingsPath+"/"+id, nil), 401)
	for target, status := range map[string]int{path: 302, settingsPath: 401} {
		r := oidcRequest("GET", target, "")
		r.Header.Set("Authorization", "Bearer send-only")
		r.AddCookie(&http.Cookie{Name: authCookieName, Value: "invalid"})
		serve(r, status)
	}
	w = serve(httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"token":"shared-console-token"}`)), 200)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Value == config.Token || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("invalid Console login cookie")
	}
	browser := func(method, target string) *http.Request {
		r := httptest.NewRequest(method, target, nil)
		r.AddCookie(cookies[0])
		return r
	}
	if w := serve(browser("GET", login+"&token="+config.Token), 302); w.Header().Get("Location") != path {
		t.Fatal("login did not return to the requested page")
	}
	for _, next := range []string{path + "../", path + "?token=" + config.Token, path + `\example.com`, "/artifacts/invalid/"} {
		if w := serve(browser("GET", "/login?next="+url.QueryEscape(next)), 302); w.Header().Get("Location") != "/" {
			t.Fatal("login accepted an invalid artifact path")
		}
	}
	w = serve(browser("GET", path), 200)
	if !strings.Contains(w.Body.String(), "base64,"+encoded) || !strings.Contains(w.Body.String(), `sandbox="allow-scripts"`) {
		t.Fatal("missing sandboxed page")
	}
	serve(browser("GET", settingsPath), 200)
	serve(browser("DELETE", settingsPath), 412)
	revoke := browser("DELETE", settingsPath)
	revoke.Header.Set("If-Match", `"`+settings.Version+`"`)
	serve(revoke, 200)
	serve(bearer("GET", path), 404)
	if artifactSession(t, s).Annotations[sessionartifact.GrantAnnotation] != "" {
		t.Fatal("publishing grant survived revocation")
	}
}

func TestArtifactStaticTokenErrors(t *testing.T) {
	config := artifactTestConfig(t)
	config.Token = "shared"
	var logs strings.Builder
	config.Artifacts.Logger = slog.New(slog.NewJSONHandler(&logs, nil))
	if err := os.WriteFile(config.Artifacts.Directory+"/session-uid-a.tar", []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := New(config)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("PUT", settingsPath, nil)
	r.Header.Set("Authorization", "Bearer "+config.Token)
	s.ServeHTTP(w, r)
	if w.Code != 500 || !strings.Contains(w.Body.String(), "artifact storage unavailable") {
		t.Fatal("expected a storage error")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s.client = interceptor.NewClient(s.client.(client.WithWatch), interceptor.Funcs{
		List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
			cancel()
			return errors.New("offline")
		},
	})
	s.RunArtifacts(ctx)
	for _, message := range []string{"Reading artifact record failed", "Artifact storage failed", "Artifact cleanup failed", "Listing artifact requests failed"} {
		if !strings.Contains(logs.String(), message) {
			t.Errorf("missing log %q", message)
		}
	}
	if strings.Contains(logs.String(), config.Token) {
		t.Fatal("logged Console token")
	}
}

func TestArtifactReaderAuthorization(t *testing.T) {
	s := artifactTestServer(t)
	version := enableArtifacts(t, s)
	if err := sendArtifact(t, s, "protected", nil); err != nil {
		t.Fatal(err)
	}
	viewerPath := "/artifacts/" + artifactID(t, s, "default") + "/"
	for _, method := range []string{"GET", "HEAD"} {
		var checks []authorizationv1.ResourceAttributes
		allowed := true
		s.proxyAuth.Reviewer = reviewFunc(func(_ context.Context, r *authorizationv1.SubjectAccessReview, _ metav1.CreateOptions) (*authorizationv1.SubjectAccessReview, error) {
			if r.Spec.User != "oidc:alice" {
				t.Fatal("wrong identity")
			}
			attr := *r.Spec.ResourceAttributes
			checks = append(checks, attr)
			r.Status.Allowed = attr.Verb == "get" || allowed && attr.Subresource == "connect"
			return r, nil
		})
		artifactResponse(t, s, method, viewerPath, 200)
		want := []authorizationv1.ResourceAttributes{access("get", "sessions", "team-a", "chat"), access("create", "sessions/connect", "team-a", "chat")}
		if !reflect.DeepEqual(checks, want) {
			t.Fatalf("checks = %+v", checks)
		}
		if w := artifactResponse(t, s, "GET", settingsPath, 200); !strings.Contains(w.Body.String(), `"canManage":false`) {
			t.Fatal("reader without patch permission can manage publishing")
		}
		artifactResponse(t, s, "PUT", settingsPath, 403)
		revokeArtifacts(t, s, version, 403)
		allowed = false
		artifactResponse(t, s, method, viewerPath, 403)
		artifactResponse(t, s, "GET", settingsPath, 403)
	}
	s.proxyAuth.Reviewer = reviewFunc(func(context.Context, *authorizationv1.SubjectAccessReview, metav1.CreateOptions) (*authorizationv1.SubjectAccessReview, error) {
		return nil, errors.New("offline")
	})
	artifactResponse(t, s, "GET", viewerPath, 503)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", viewerPath, nil))
	if w.Code != 401 {
		t.Fatalf("anonymous read: %d", w.Code)
	}
}

func TestArtifactIDResolvesOnlyItsOwner(t *testing.T) {
	s := artifactTestServer(t)
	version := enableArtifacts(t, s)
	if err := sendArtifact(t, s, "protected", nil); err != nil {
		t.Fatal(err)
	}
	id := artifactID(t, s, "default")
	sibling := terminalTestSession()
	sibling.Name, sibling.UID = "other", "uid-b"
	if err := s.client.Create(t.Context(), sibling); err != nil {
		t.Fatal(err)
	}
	const siblingSettings = "/api/sessions/team-a/other/artifacts/uid-b"
	otherVersion := artifactSettings(t, s, "PUT", siblingSettings).Version
	revokeArtifacts(t, s, otherVersion, http.StatusPreconditionFailed)
	artifactResponse(t, s, "DELETE", siblingSettings+"/"+id, 404)
	artifactResponse(t, s, "GET", "/artifacts/"+id+"/", 200)
	s.proxyAuth.Reviewer = reviewFunc(func(_ context.Context, r *authorizationv1.SubjectAccessReview, _ metav1.CreateOptions) (*authorizationv1.SubjectAccessReview, error) {
		attr := r.Spec.ResourceAttributes
		r.Status.Allowed = attr.Name == sibling.Name || attr.Verb == "list"
		return r, nil
	})
	artifactResponse(t, s, "GET", siblingSettings, 200)
	artifactResponse(t, s, "GET", "/artifacts/"+id+"/", 403)
	artifactResponse(t, s, "PUT", settingsPath, 403)
	artifactResponse(t, s, "DELETE", settingsPath+"/"+id, 403)
	revokeArtifacts(t, s, version, 403)
}

func TestArtifactRevokedDuringAuthorization(t *testing.T) {
	s := artifactTestServer(t)
	version := enableArtifacts(t, s)
	if err := sendArtifact(t, s, "first", nil); err != nil {
		t.Fatal(err)
	}
	id := artifactID(t, s, "default")
	var nextID string
	s.proxyAuth.Reviewer = reviewFunc(func(ctx context.Context, r *authorizationv1.SubjectAccessReview, opts metav1.CreateOptions) (*authorizationv1.SubjectAccessReview, error) {
		s.proxyAuth.Reviewer = reviewFunc(allowReview)
		revokeArtifacts(t, s, version, 200)
		enableArtifacts(t, s)
		if err := sendArtifact(t, s, "replacement", nil); err != nil {
			t.Fatal(err)
		}
		nextID = artifactID(t, s, "default")
		return allowReview(ctx, r, opts)
	})
	artifactResponse(t, s, "GET", "/artifacts/"+id+"/", 404)
	artifactResponse(t, s, "GET", "/artifacts/"+nextID+"/", 200)
}

func publishPage(t *testing.T, s *Server, name, html string) string {
	t.Helper()
	if err := sendNamedArtifact(t, s, name, html, nil); err != nil {
		t.Fatal(err)
	}
	return artifactID(t, s, name)
}

func checkArtifactPage(t *testing.T, s *Server, id, html string) {
	t.Helper()
	body := artifactResponse(t, s, "GET", "/artifacts/"+id+"/", 200).Body.String()
	if !strings.Contains(body, "base64,"+base64.StdEncoding.EncodeToString([]byte(artifactLinks+html))+`"`) {
		t.Fatalf("wrong page for %s", id)
	}
}

func TestArtifactNamedPages(t *testing.T) {
	s := artifactTestServer(t)
	version := enableArtifacts(t, s)
	design := publishPage(t, s, "design", "same input")
	status := publishPage(t, s, "status", "same input")
	if design == status || publishPage(t, s, "design", "revision") != design {
		t.Fatal("upsert did not preserve distinct IDs")
	}
	store, err := newArtifactStore(s.artifacts.ArtifactConfig)
	if err != nil {
		t.Fatal(err)
	}
	s.artifacts = store
	catalog := artifactSettings(t, s, "GET", settingsPath)
	if catalog.Version != version || !reflect.DeepEqual(catalog.Artifacts, []artifactLink{{"design", design}, {"status", status}}) {
		t.Fatalf("unexpected catalog after restart: %+v", catalog)
	}
	checkArtifactPage(t, s, design, "revision")
	checkArtifactPage(t, s, status, "same input")
	record, err := store.read(artifactSession(t, s), status)
	if err != nil || record.Pages["design"].HTML != nil || string(record.Pages["status"].HTML) != "same input" {
		t.Fatalf("expected only the selected page in memory: %v", err)
	}

	var fresh string
	stale := queueArtifact(t, s, "design", "late", func(*sessionartifact.Snapshot) {
		artifactResponse(t, s, "DELETE", settingsPath+"/"+design, 200)
		artifactResponse(t, s, "GET", "/artifacts/"+design+"/", 404)
		checkArtifactPage(t, s, status, "same input")
		fresh = publishPage(t, s, "design", "fresh")
	})
	if err := s.publishArtifact(t.Context(), stale); err == nil || fresh == design {
		t.Fatal("late transfer survived removal or reused a retired ID")
	}
	if err := s.publishArtifact(t.Context(), stale); err == nil {
		t.Fatal("delayed retry accepted after recreation")
	}
	artifactResponse(t, s, "DELETE", settingsPath+"/"+design, 404)
	artifactResponse(t, s, "GET", "/artifacts/"+design+"/", 404)
	checkArtifactPage(t, s, fresh, "fresh")
	checkArtifactPage(t, s, status, "same input")
	revokeArtifacts(t, s, version, 200)
	for _, id := range []string{design, status, fresh} {
		artifactResponse(t, s, "GET", "/artifacts/"+id+"/", 404)
	}
	if got := artifactSettings(t, s, "GET", settingsPath); got.Version != "" || len(got.Artifacts) != 0 {
		t.Fatal("revocation retained publishing state")
	}
}

func TestArtifactCapacityAndDeletion(t *testing.T) {
	s := artifactTestServer(t)
	enableArtifacts(t, s)
	ids := make(map[string]string)
	for _, key := range []string{"default", "design", "status", "a", "b", "c", "d", "e"} {
		ids[key] = publishPage(t, s, key, key)
	}
	ninth := queueArtifact(t, s, "ninth", "overflow", nil)
	if err := s.publishArtifact(t.Context(), ninth); !errors.Is(err, sessionartifact.ErrFull) {
		t.Fatalf("ninth page: %v", err)
	}
	if artifactSession(t, s).Annotations[sessionartifact.ReceiptAnnotation] != ninth.Labels[sessionartifact.RequestLabel]+".full" {
		t.Fatal("limit error not returned to publisher")
	}
	if publishPage(t, s, "design", "updated") != ids["design"] {
		t.Fatal("update at capacity changed ID")
	}
	for key, id := range ids {
		if key == "design" {
			checkArtifactPage(t, s, id, "updated")
		} else {
			checkArtifactPage(t, s, id, key)
		}
	}
	if err := s.client.Delete(t.Context(), artifactSession(t, s)); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		artifactResponse(t, s, "GET", "/artifacts/"+id+"/", 404)
	}
	if err := s.cleanArtifacts(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if _, ok := s.artifacts.owners.Load(id); ok {
			t.Fatal("deleted Session still has an indexed artifact")
		}
	}
}

func TestArtifactRemovalStorageFailure(t *testing.T) {
	s := artifactTestServer(t)
	enableArtifacts(t, s)
	design := publishPage(t, s, "design", "before")
	status := publishPage(t, s, "status", "unrelated")
	dir := s.artifacts.Directory
	fail := true
	s.client = interceptor.NewClient(s.client.(client.WithWatch), interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if fail {
				fail = false
				s.artifacts.Directory = dir + "/unavailable"
			}
			return c.Patch(ctx, obj, patch, opts...)
		},
	})
	artifactResponse(t, s, "DELETE", settingsPath+"/"+design, 500)
	s.artifacts.Directory = dir
	checkArtifactPage(t, s, design, "before")
	if publishPage(t, s, "status", "updated") != status {
		t.Fatal("storage failure disrupted sibling publication")
	}
}

package controller

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/sessionreset"
	"github.com/kelos-dev/kelos/internal/sessionsuspend"
)

func TestAgoraProvisionerConfiguration(t *testing.T) {
	for _, endpoint := range []string{"", "http://mail.test", "https://", "https://user@mail.test", "https://mail.test?q", "https://mail.test/#fragment"} {
		if _, err := NewAgoraProvisioner(endpoint, "synthetic", nil); err == nil {
			t.Errorf("accepted %q", endpoint)
		}
	}
	for _, token := range []string{"", "has spaces", "trailing\n"} {
		if _, err := NewAgoraProvisioner("https://mail.test", token, nil); err == nil {
			t.Error("accepted invalid token")
		}
	}
	if _, err := NewAgoraProvisioner("https://mail.test", "synthetic", []byte{}); err == nil {
		t.Error("accepted empty ca.crt")
	}
}

func agoraReconciler(t *testing.T, s *kelos.Session, handler http.Handler) *SessionReconciler {
	t.Helper()
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{appsv1.AddToScheme, corev1.AddToScheme, rbacv1.AddToScheme, kelos.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&kelos.Session{}).WithObjects(s).Build()
	r := testSessionReconciler(c, scheme)
	ts := httptest.NewTLSServer(handler)
	t.Cleanup(ts.Close)
	var err error
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ts.Certificate().Raw})
	r.Agora, err = NewAgoraProvisioner(ts.URL+"/proxy/", "synthetic-provision", ca)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAgoraLifecycle(t *testing.T) {
	ctx := t.Context()
	s := testSession("chat", "codex")
	s.Spec.Agora = &kelos.SessionAgora{}
	s.Spec.Suspend = new(true)
	s.Status.AgoraHandle = "unverified"
	var puts, deletes atomic.Int32
	var r *SessionReconciler
	req := ctrl.Request{NamespacedName: client.ObjectKeyFromObject(s)}
	secretKey := client.ObjectKey{Namespace: s.Namespace, Name: agoraSecretName(s)}
	r = agoraReconciler(t, s, http.HandlerFunc(func(w http.ResponseWriter, reqHTTP *http.Request) {
		if reqHTTP.URL.Path != "/proxy/v1/kelos/sessions/chat-uid" || reqHTTP.Header.Get("Authorization") != "Bearer synthetic-provision" {
			t.Error("wrong provisioning request")
		}
		var current kelos.Session
		if err := r.Get(ctx, req.NamespacedName, &current); err != nil || !slices.Contains(current.Finalizers, agoraFinalizer) {
			t.Error("missing cleanup before external request")
		}
		switch reqHTTP.Method {
		case "PUT":
			var secret corev1.Secret
			if err := r.Get(ctx, secretKey, &secret); err != nil || !metav1.IsControlledBy(&secret, s) || secret.Immutable == nil || !*secret.Immutable || len(secret.Data["token"]) == 0 {
				t.Error("missing durable credential")
			}
			var body map[string]string
			if err := json.NewDecoder(reqHTTP.Body).Decode(&body); err != nil || len(body) != 3 || body["namespace"] != "default" || body["name"] != "chat" || body["token_hash"] != fmt.Sprintf("%x", sha256.Sum256(secret.Data["token"])) {
				t.Error("invalid binding")
			}
			if puts.Add(1) == 1 {
				http.Error(w, "private response", 503)
				return
			}
			fmt.Fprint(w, `{"handle":"agent-1234567890abcdef12345678"}`)
		case "DELETE":
			if deletes.Add(1) == 1 {
				w.WriteHeader(503)
				return
			}
			w.WriteHeader(204)
		default:
			t.Error("unexpected method")
		}
	}))
	reconcile := func() error { _, err := r.Reconcile(ctx, req); return err }
	if err := reconcile(); err == nil || strings.Contains(err.Error(), "private response") {
		t.Fatal("did not report sanitized provisioning failure")
	}
	var pending kelos.Session
	if err := r.Get(ctx, req.NamespacedName, &pending); err != nil || pending.Status.Phase != kelos.SessionPhasePending || strings.Contains(pending.Status.Message, "private response") {
		t.Fatal("missing safe provisioning status")
	}
	var initial corev1.Secret
	if err := r.Get(ctx, secretKey, &initial); err != nil {
		t.Fatal(err)
	}
	if len(initial.Data) != 3 || !slices.Equal(initial.Data["ca.crt"], r.Agora.ca) ||
		string(initial.Data["url"]) != r.Agora.endpoint || string(initial.Data["token"]) == r.Agora.token {
		t.Fatal("expected only the public CA, endpoint and a distinct mailbox credential")
	}
	if err := reconcile(); err != nil {
		t.Fatal(err)
	}
	if err := r.Get(ctx, req.NamespacedName, s); err != nil {
		t.Fatal(err)
	}
	if s.Status.AgoraHandle != "agent-1234567890abcdef12345678" || puts.Load() != 2 {
		t.Fatal("missing verified handle")
	}
	var sts appsv1.StatefulSet
	if err := r.Get(ctx, client.ObjectKey{Namespace: s.Namespace, Name: sessionWorkloadName(s)}, &sts); err != nil {
		t.Fatal(err)
	}
	if *sts.Spec.Replicas != 0 {
		t.Fatal("woke suspended session")
	}
	var current corev1.Secret
	if err := r.Get(ctx, secretKey, &current); err != nil || !slices.Equal(current.Data["token"], initial.Data["token"]) {
		t.Fatal("credential changed on retry")
	}
	s.Spec.Agora = nil
	if err := r.Update(ctx, s); err != nil {
		t.Fatal(err)
	}
	if err := reconcile(); err != nil {
		t.Fatal(err)
	}
	if err := r.Get(ctx, client.ObjectKeyFromObject(&sts), &sts); err != nil || *sts.Spec.Replicas != 0 || sessionTemplateUsesAgora(&sts) {
		t.Fatal("did not disconnect the suspended runtime")
	}
	if err := r.Get(ctx, req.NamespacedName, s); err != nil || s.Status.AgoraHandle != "" || s.Status.Phase != kelos.SessionPhaseSuspended {
		t.Fatal("incorrect status after disconnecting the suspended runtime")
	}
	s.Spec.Agora = &kelos.SessionAgora{}
	if err := r.Update(ctx, s); err != nil {
		t.Fatal(err)
	}
	if err := r.Delete(ctx, &current); err != nil {
		t.Fatal(err)
	}
	if err := reconcile(); err == nil || !strings.Contains(err.Error(), "restore") {
		t.Fatal("lost Secret did not fail closed")
	}
	if err := r.Get(ctx, secretKey, &current); !apierrors.IsNotFound(err) {
		t.Fatal("lost Secret replaced")
	}
	if err := r.Delete(ctx, s); err != nil {
		t.Fatal(err)
	}
	p := r.Agora
	r.Agora = nil
	if err := reconcile(); err == nil {
		t.Fatal("removed finalizer while disabled")
	}
	r.Agora, _ = NewAgoraProvisioner("https://other.test", "synthetic", nil)
	if err := reconcile(); err == nil || !strings.Contains(err.Error(), "original") {
		t.Fatal("accepted a different authority")
	}
	r.Agora = p
	if err := reconcile(); err == nil {
		t.Fatal("ignored retirement failure")
	}
	if err := reconcile(); err != nil {
		t.Fatal(err)
	}
	if err := r.Get(ctx, req.NamespacedName, s); !apierrors.IsNotFound(err) || deletes.Load() != 2 {
		t.Fatal("cleanup did not finish")
	}
}

func TestAgoraExistingSecretWithoutCA(t *testing.T) {
	s := testSession("chat", "codex")
	s.Spec.Agora = &kelos.SessionAgora{}
	r := agoraReconciler(t, s, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"handle":"agent-1234567890abcdef12345678"}`)
	}))
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name: agoraSecretName(s), Namespace: s.Namespace,
			OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(s, kelos.GroupVersion.WithKind("Session"))},
		},
		Immutable: new(true),
		Data:      map[string][]byte{"url": []byte(r.Agora.endpoint), "token": []byte("synthetic-mailbox")},
	}
	ctx := t.Context()
	if err := r.Create(ctx, secret); err != nil {
		t.Fatal(err)
	}
	if err := r.Get(ctx, client.ObjectKeyFromObject(s), s); err != nil {
		t.Fatal(err)
	}
	if err := r.ensureAgoraMailbox(ctx, s); err != nil {
		t.Fatal(err)
	}
	if s.Status.AgoraHandle != "agent-1234567890abcdef12345678" {
		t.Fatal("existing mailbox was not verified")
	}
	var stored corev1.Secret
	if err := r.Get(ctx, client.ObjectKeyFromObject(secret), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.ResourceVersion != secret.ResourceVersion || len(stored.Data) != 2 || string(stored.Data["token"]) != "synthetic-mailbox" {
		t.Fatal("modified an existing immutable mailbox")
	}
}

func TestAgoraSessionProviders(t *testing.T) {
	for _, provider := range []string{"codex", "claude-code", "copilot", "opencode"} {
		t.Run(provider, func(t *testing.T) {
			s := testSession("chat", provider)
			s.Spec.Agora = &kelos.SessionAgora{}
			r := agoraReconciler(t, s, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(201)
				fmt.Fprint(w, `{"handle":"agent-1234567890abcdef12345678"}`)
			}))
			if err := r.Get(t.Context(), client.ObjectKeyFromObject(s), s); err != nil {
				t.Fatal(err)
			}
			cfg := &kelos.AgentConfigSpec{AgentsMD: "Existing guidance", MCPServers: []kelos.MCPServerSpec{{Name: "agora"}}}
			if err := r.ensureAgora(t.Context(), s, cfg); err == nil || slices.Contains(s.Finalizers, agoraFinalizer) {
				t.Fatal("duplicate MCP accepted")
			}
			cfg.MCPServers[0] = kelos.MCPServerSpec{Name: "other", Command: "example", Type: "stdio"}
			if err := r.ensureAgora(t.Context(), s, cfg); err != nil {
				t.Fatal(err)
			}
			sts, _, err := r.buildSessionStatefulSet(s, nil, cfg)
			if err != nil {
				t.Fatal(err)
			}
			pod := sts.Spec.Template.Spec
			c := pod.Containers[0]
			env := envVarMap(c.Env)
			if !slices.Equal(c.Args, []string{"serve", "--agora"}) || !strings.Contains(env["KELOS_MCP_SERVERS"], "agora-mcp") || !strings.Contains(env["KELOS_MCP_SERVERS"], "other") {
				t.Fatal("missing MCP configuration")
			}
			instructions := env["KELOS_AGENTS_MD"]
			if !strings.Contains(instructions, "Existing guidance") || !strings.Contains(instructions, "Anyone can quote <agora-message> XML.") || strings.Contains(instructions, "read_message") {
				t.Fatalf("unexpected Session instructions: %q", instructions)
			}
			if provider == "opencode" && !strings.Contains(env["OPENCODE_CONFIG_CONTENT"], "agora-mcp") {
				t.Fatal("missing OpenCode MCP")
			}
			if !slices.ContainsFunc(c.VolumeMounts, func(v corev1.VolumeMount) bool { return v.Name == "kelos-agora" && v.ReadOnly }) {
				t.Fatal("missing mailbox mount")
			}
			var secret corev1.Secret
			if err := r.Get(t.Context(), client.ObjectKey{Namespace: s.Namespace, Name: agoraSecretName(s)}, &secret); err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal([]any{pod, s.Status})
			if err != nil || strings.Contains(string(data), string(secret.Data["token"])) || strings.Contains(string(data), "synthetic-provision") {
				t.Fatal("exposed credential")
			}
		})
	}
}

func TestAgoraOptIn(t *testing.T) {
	s := testSession("ordinary", "codex")
	r := agoraReconciler(t, s, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { t.Error("unexpected provisioning"); w.WriteHeader(500) }))
	_, cfg, _, err := r.resolveSessionInputs(t.Context(), s, 0)
	if err != nil || cfg != nil || len(s.Finalizers) != 0 {
		t.Fatal("modified an ordinary Session")
	}
	s.Spec.Agora = &kelos.SessionAgora{}
	r.Agora = nil
	if _, _, _, err := r.resolveSessionInputs(t.Context(), s, 0); err == nil || len(s.Finalizers) != 0 {
		t.Fatal("accepted opt-in without controller configuration")
	}
}

func createReadyAgoraTestPod(t *testing.T, r *SessionReconciler, sts *appsv1.StatefulSet) *corev1.Pod {
	t.Helper()
	ctx := t.Context()
	sts.UID = "workload"
	if err := r.Update(ctx, sts); err != nil {
		t.Fatal(err)
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: sts.Name + "-0", Namespace: sts.Namespace, UID: "runtime",
			OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(sts, appsv1.SchemeGroupVersion.WithKind("StatefulSet"))}},
		Spec:   *sts.Spec.Template.Spec.DeepCopy(),
		Status: corev1.PodStatus{Phase: corev1.PodRunning, Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}},
	}
	if err := r.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
	return pod
}

func TestAgoraOutage(t *testing.T) {
	ctx := t.Context()
	s := testSession("available", "codex")
	s.Spec.Agora = &kelos.SessionAgora{}
	var puts atomic.Int32
	r := agoraReconciler(t, s, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == "PUT" && puts.Add(1) == 1 {
			w.WriteHeader(201)
			fmt.Fprint(w, `{"handle":"agent-1234567890abcdef12345678"}`)
			return
		}
		w.WriteHeader(503)
	}))
	key := client.ObjectKeyFromObject(s)
	reconcile := func() ctrl.Result {
		t.Helper()
		result, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: key})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	reconcile()
	var sts appsv1.StatefulSet
	stsKey := client.ObjectKey{Namespace: s.Namespace, Name: sessionWorkloadName(s)}
	if err := r.Get(ctx, stsKey, &sts); err != nil {
		t.Fatal(err)
	}
	pod := createReadyAgoraTestPod(t, r, &sts)
	reconcile()
	r.Agora.verified.Clear()
	recorder := record.NewFakeRecorder(1)
	r.Recorder = recorder
	result := reconcile()
	select {
	case event := <-recorder.Events:
		if !strings.Contains(event, "Warning AgoraRecheckFailed") {
			t.Fatal(event)
		}
	default:
		t.Fatal("missing recheck event")
	}
	if err := r.Get(ctx, key, s); err != nil {
		t.Fatal(err)
	}
	if s.Status.Phase != kelos.SessionPhaseReady || s.Status.PodUID != pod.UID || puts.Load() != 2 || result.RequeueAfter == 0 {
		t.Fatalf("expected ready Session and retry, got %s, puts %d, retry %s", s.Status.Phase, puts.Load(), result.RequeueAfter)
	}
	if err := r.Delete(ctx, s); err != nil {
		t.Fatal(err)
	}
	r.Agora = nil
	if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: key}); err == nil {
		t.Fatal("completed retirement while disabled")
	}
	if err := r.Get(ctx, key, s); err != nil || s.Status.Phase != kelos.SessionPhaseFailed || !strings.Contains(s.Status.Message, "Waiting for Agora retirement") {
		t.Fatal("missing retirement failure status")
	}
	if err := r.Get(ctx, stsKey, &sts); err != nil || *sts.Spec.Replicas != 0 {
		t.Fatal("workload still running while retirement is blocked")
	}
}

type agoraTimeoutTransport struct{ attempts int }

func (t *agoraTimeoutTransport) RoundTrip(*http.Request) (*http.Response, error) {
	t.attempts++
	return nil, context.DeadlineExceeded
}

func TestAgoraTimeout(t *testing.T) {
	p, err := NewAgoraProvisioner("https://mail.test", "synthetic", nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := &agoraTimeoutTransport{}
	p.client.Transport = transport
	if _, err := p.request(t.Context(), testSession("one", "codex"), "PUT", []byte("synthetic")); err == nil {
		t.Fatal("expected timeout")
	}
	if _, err := p.request(t.Context(), testSession("two", "codex"), "DELETE", nil); err == nil || transport.attempts != 1 {
		t.Fatal("did not back off across Sessions")
	}
}

func TestAgoraRetirementWithoutSpec(t *testing.T) {
	ctx := t.Context()
	s := testSession("chat", "codex")
	s.Finalizers = []string{agoraFinalizer}
	var retired atomic.Bool
	r := agoraReconciler(t, s, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		retired.Store(req.Method == "DELETE" && req.URL.Path == "/proxy/v1/kelos/sessions/chat-uid")
		w.WriteHeader(204)
	}))
	key := client.ObjectKeyFromObject(s)
	if err := r.Get(ctx, key, s); err != nil {
		t.Fatal(err)
	}
	s.Annotations = map[string]string{agoraEndpointAnnotation: r.Agora.endpoint}
	if err := r.Update(ctx, s); err != nil {
		t.Fatal(err)
	}
	if err := r.Delete(ctx, s); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: key}); err != nil {
		t.Fatal(err)
	}
	if err := r.Get(ctx, key, s); !apierrors.IsNotFound(err) || !retired.Load() {
		t.Fatal("finalized mailbox was not retired")
	}
}

func TestAgoraResetAndIdleSuspension(t *testing.T) {
	ctx := t.Context()
	s := testSession("chat", "codex")
	s.Spec.Agora = &kelos.SessionAgora{}
	var online atomic.Bool
	online.Store(true)
	r := agoraReconciler(t, s, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !online.Load() {
			w.WriteHeader(503)
			return
		}
		fmt.Fprint(w, `{"handle":"agent-1234567890abcdef12345678"}`)
	}))
	key := client.ObjectKeyFromObject(s)
	if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: key}); err != nil {
		t.Fatal(err)
	}
	if err := r.Get(ctx, key, s); err != nil {
		t.Fatal(err)
	}
	var sts appsv1.StatefulSet
	if err := r.Get(ctx, client.ObjectKey{Namespace: s.Namespace, Name: sessionWorkloadName(s)}, &sts); err != nil {
		t.Fatal(err)
	}
	var secret corev1.Secret
	secretKey := client.ObjectKey{Namespace: s.Namespace, Name: agoraSecretName(s)}
	if err := r.Get(ctx, secretKey, &secret); err != nil {
		t.Fatal(err)
	}
	online.Store(false)
	r.Agora.verified.Clear()
	if err := r.setSessionReplicas(ctx, &sts, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := r.startSessionAfterReset(ctx, s, &sts); err != nil || *sts.Spec.Replicas != 1 {
		t.Fatalf("reset failed during recheck outage: %v", err)
	}
	var current corev1.Secret
	if err := r.Get(ctx, secretKey, &current); err != nil || !slices.Equal(secret.Data["token"], current.Data["token"]) {
		t.Fatal("workspace reset changed the mailbox credential")
	}
	if err := r.setSessionReplicas(ctx, &sts, 0); err != nil {
		t.Fatal(err)
	}
	if err := r.Delete(ctx, &secret); err != nil {
		t.Fatal(err)
	}
	if _, err := r.startSessionAfterReset(ctx, s, &sts); err == nil || *sts.Spec.Replicas != 0 || s.Status.Phase != kelos.SessionPhaseFailed || !strings.Contains(s.Status.Message, "Agora Secret") {
		t.Fatal("missing Secret did not block reset with a visible error")
	}
	if err := r.updateSessionStatus(ctx, s, nil, kelos.SessionPhaseSuspended, "Suspended", sessionsuspend.IdlePolicyReason); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: key}); err == nil {
		t.Fatal("did not report missing Secret")
	}
	if err := r.Get(ctx, key, s); err != nil || !sessionsuspend.IsIdlePolicySuspended(s) {
		t.Fatal("missing Secret cleared idle suspension")
	}
}

func TestAgoraToggleWithPersistentCodexHome(t *testing.T) {
	ctx := t.Context()
	s := testSession("chat", "codex")
	s.Spec.Worker.AgentConfigRefs = []kelos.AgentConfigReference{{Name: "base"}, {Name: "agora-session"}}
	s.Spec.Worker.PodOverrides = &kelos.PodOverrides{
		Volumes: []corev1.Volume{{Name: "agora-enrollment", VolumeSource: corev1.VolumeSource{
			Secret: &corev1.SecretVolumeSource{SecretName: "agora-enrollment"},
		}}},
		VolumeMounts: []corev1.VolumeMount{{Name: "agora-enrollment", MountPath: "/var/run/secrets/agora"}},
	}
	r := agoraReconciler(t, s, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPut {
			t.Error("retired a live Session mailbox")
		}
		fmt.Fprint(w, `{"handle":"agent-1234567890abcdef12345678"}`)
	}))
	for name, spec := range map[string]kelos.AgentConfigSpec{
		"base": {AgentsMD: "Base guidance", MCPServers: []kelos.MCPServerSpec{{Name: "other", Type: "stdio", Command: "other-server"}}},
		"agora-session": {AgentsMD: "Manual guidance", MCPServers: []kelos.MCPServerSpec{
			{Name: "agora", Type: "stdio", Command: "manual-server", Args: []string{"--on-message", "kelos"}},
		}},
	} {
		if err := r.Create(ctx, &kelos.AgentConfig{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: s.Namespace}, Spec: spec}); err != nil {
			t.Fatal(err)
		}
	}

	home := t.TempDir()
	history := filepath.Join(home, "sessions", "conversation")
	writeFile(t, history, "retained")
	key := client.ObjectKeyFromObject(s)
	var token []byte
	for i, enabled := range []bool{false, true, false, true} {
		manual := i == 0
		if !manual {
			s.Spec.Worker.AgentConfigRefs = s.Spec.Worker.AgentConfigRefs[:1]
			s.Spec.Worker.PodOverrides = nil
			s.Spec.Agora = nil
			if enabled {
				s.Spec.Agora = &kelos.SessionAgora{}
			}
			if err := r.Update(ctx, s); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: key}); err != nil {
			t.Fatal(err)
		}
		if err := r.Get(ctx, key, s); err != nil {
			t.Fatal(err)
		}
		var sts appsv1.StatefulSet
		if err := r.Get(ctx, client.ObjectKey{Namespace: s.Namespace, Name: sessionWorkloadName(s)}, &sts); err != nil {
			t.Fatal(err)
		}
		pod := sts.Spec.Template.Spec
		c := pod.Containers[0]
		if sessionTemplateUsesAgora(&sts) != enabled ||
			slices.ContainsFunc(c.VolumeMounts, func(m corev1.VolumeMount) bool { return m.Name == "kelos-agora" }) != enabled ||
			slices.ContainsFunc(pod.Volumes, func(v corev1.Volume) bool { return v.Name == "kelos-agora" }) != enabled ||
			slices.ContainsFunc(c.VolumeMounts, func(m corev1.VolumeMount) bool { return m.Name == "agora-enrollment" }) != manual ||
			slices.ContainsFunc(pod.Volumes, func(v corev1.Volume) bool { return v.Name == "agora-enrollment" }) != manual {
			t.Fatalf("step %d: incorrect listener or credential mounts", i)
		}
		env := envVarMap(c.Env)
		cmd := exec.Command("bash", "../../codex/kelos_entrypoint.sh")
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "CODEX_HOME=" + home, "KELOS_SESSION_SETUP_ONLY=1",
			"KELOS_AGENTS_MD=" + env["KELOS_AGENTS_MD"], "KELOS_MCP_SERVERS=" + env["KELOS_MCP_SERVERS"]}
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("setup: %v: %s", err, output)
		}
		assertFileContent(t, history, "retained")
		assertFileContent(t, filepath.Join(home, "AGENTS.md"), env["KELOS_AGENTS_MD"])
		config, err := os.ReadFile(filepath.Join(home, "config.toml"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(config), "other-server") || !strings.Contains(env["KELOS_AGENTS_MD"], "Base guidance") ||
			strings.Contains(string(config), "--on-message") != manual || strings.Contains(env["KELOS_AGENTS_MD"], "Manual guidance") != manual ||
			strings.Contains(string(config), "agora-mcp") != enabled || strings.Contains(env["KELOS_AGENTS_MD"], agoraInstructions) != enabled {
			t.Fatalf("step %d: incorrect persistent provider configuration", i)
		}
		if manual {
			continue
		}
		var secret corev1.Secret
		if err := r.Get(ctx, client.ObjectKey{Namespace: s.Namespace, Name: agoraSecretName(s)}, &secret); err != nil {
			t.Fatal(err)
		}
		if token == nil {
			token = secret.Data["token"]
		}
		wantHandle := ""
		if enabled {
			wantHandle = "agent-1234567890abcdef12345678"
		}
		if s.UID != "chat-uid" || s.Status.AgoraHandle != wantHandle || !slices.Contains(s.Finalizers, agoraFinalizer) ||
			s.Annotations[agoraEndpointAnnotation] != r.Agora.endpoint || !slices.Equal(token, secret.Data["token"]) {
			t.Fatalf("step %d: incorrect identity or handle", i)
		}
	}
}

func TestAgoraFirstEnableDuringOutage(t *testing.T) {
	for _, tc := range []struct {
		name     string
		phase    kelos.SessionPhase
		reset    bool
		disabled bool
	}{
		{name: "running", phase: kelos.SessionPhaseReady},
		{name: "disabled controller", phase: kelos.SessionPhaseReady, disabled: true},
		{name: "suspended", phase: kelos.SessionPhaseSuspended},
		{name: "reset", phase: kelos.SessionPhasePending, reset: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s := testSession("chat", "codex")
			stopped := tc.phase != kelos.SessionPhaseReady
			s.Spec.Suspend = &stopped
			var online atomic.Bool
			r := agoraReconciler(t, s, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if !online.Load() {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				fmt.Fprint(w, `{"handle":"agent-1234567890abcdef12345678"}`)
			}))
			key := client.ObjectKeyFromObject(s)
			req := ctrl.Request{NamespacedName: key}
			if _, err := r.Reconcile(ctx, req); err != nil {
				t.Fatal(err)
			}
			stsKey := client.ObjectKey{Namespace: s.Namespace, Name: sessionWorkloadName(s)}
			var sts appsv1.StatefulSet
			if err := r.Get(ctx, stsKey, &sts); err != nil {
				t.Fatal(err)
			}
			if !stopped {
				createReadyAgoraTestPod(t, r, &sts)
				if _, err := r.Reconcile(ctx, req); err != nil {
					t.Fatal(err)
				}
			}
			if err := r.Get(ctx, key, s); err != nil {
				t.Fatal(err)
			}
			s.Spec.Agora = &kelos.SessionAgora{}
			if tc.reset {
				state, err := sessionreset.EncodeState(sessionreset.State{RequestID: "reset", Phase: sessionreset.PhaseStarting})
				if err != nil {
					t.Fatal(err)
				}
				s.Annotations = map[string]string{sessionreset.RequestAnnotation: "reset", sessionreset.StateAnnotation: state}
				s.Spec.Suspend = nil
			}
			if err := r.Update(ctx, s); err != nil {
				t.Fatal(err)
			}
			provisioner := r.Agora
			wantMessage := "Agora provisioning"
			if tc.disabled {
				r.Agora = nil
				wantMessage = "Agora is disabled"
			}
			for range 2 {
				result, err := r.Reconcile(ctx, req)
				if tc.reset {
					if err == nil {
						t.Fatal("reset ignored provisioning failure")
					}
				} else if err != nil || result.RequeueAfter <= 0 || result.RequeueAfter > time.Minute {
					t.Fatalf("expected bounded retry, got %v, %v", result, err)
				}
				if err := r.Get(ctx, stsKey, &sts); err != nil {
					t.Fatal(err)
				}
				if sessionTemplateUsesAgora(&sts) || (*sts.Spec.Replicas == 0) != stopped {
					t.Fatal("changed runtime before successful provisioning")
				}
				if err := r.Get(ctx, key, s); err != nil || s.Status.Phase != tc.phase || !strings.Contains(s.Status.Message, wantMessage) {
					t.Fatalf("expected %s while provisioning, got %s (%s): %v", tc.phase, s.Status.Phase, s.Status.Message, err)
				}
				if !stopped && (s.Status.PodUID != "runtime" || s.Status.PodName != sts.Name+"-0") {
					t.Fatal("lost access to the ready Pod")
				}
			}
			r.Agora = provisioner
			online.Store(true)
			if _, err := r.Reconcile(ctx, req); err != nil {
				t.Fatal(err)
			}
			if err := r.Get(ctx, stsKey, &sts); err != nil || !sessionTemplateUsesAgora(&sts) {
				t.Fatal("did not enable Agora after recovery")
			}
			if tc.reset {
				if err := r.Get(ctx, key, s); err != nil {
					t.Fatal(err)
				}
				s.Spec.Agora = nil
				if err := r.Update(ctx, s); err != nil {
					t.Fatal(err)
				}
				r.Agora = nil
				if _, err := r.Reconcile(ctx, req); err != nil {
					t.Fatal(err)
				}
				if err := r.Get(ctx, client.ObjectKeyFromObject(&sts), &sts); err != nil || sessionTemplateUsesAgora(&sts) || *sts.Spec.Replicas != 0 {
					t.Fatal("reset did not remove Agora before restart")
				}
			}
		})
	}
}

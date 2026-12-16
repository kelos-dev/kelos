package restricted

import (
	"bytes"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	yamlutil "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/consoleserver"
	"github.com/kelos-dev/kelos/internal/helmchart"
	"github.com/kelos-dev/kelos/internal/manifests"
)

func TestRestrictedInstall(t *testing.T) {
	g := NewWithT(t)
	ctx := t.Context()
	env := &envtest.Environment{
		CRDDirectoryPaths:     []string{filepath.Join("..", "..", "..", "internal", "manifests", "minimal")},
		ErrorIfCRDPathMissing: true,
	}
	env.ControlPlane.GetAPIServer().Configure().Set("authorization-mode", "RBAC")
	cfg, err := env.Start()
	g.Expect(err).NotTo(HaveOccurred())
	t.Cleanup(func() { g.Expect(env.Stop()).To(Succeed()) })
	g.Expect(kelos.AddToScheme(scheme.Scheme)).To(Succeed())
	admin, err := client.New(cfg, client.Options{Scheme: scheme.Scheme})
	g.Expect(err).NotTo(HaveOccurred())
	watched := []string{"team-a", "team-b"}
	for _, name := range []string{"kelos-system", "team-a", "team-b", "excluded"} {
		g.Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}})).To(Succeed())
	}
	args := installRBAC(t, admin)

	serviceConfig := func(name string) *rest.Config {
		config := rest.CopyConfig(cfg)
		config.Impersonate = rest.ImpersonationConfig{UserName: "system:serviceaccount:kelos-system:" + name}
		return config
	}
	controllerConfig := serviceConfig("kelos-controller")
	consoleConfig := serviceConfig("kelos-console-server")
	for _, config := range []*rest.Config{controllerConfig, consoleConfig} {
		cl, err := client.New(config, client.Options{Scheme: scheme.Scheme})
		g.Expect(err).NotTo(HaveOccurred())
		for _, list := range []client.ObjectList{&kelos.TaskList{}, &corev1.SecretList{}} {
			g.Expect(apierrors.IsForbidden(cl.List(ctx, list, client.InNamespace("excluded")))).To(BeTrue())
			g.Expect(apierrors.IsForbidden(cl.List(ctx, list))).To(BeTrue())
		}
		g.Expect(apierrors.IsForbidden(cl.Get(ctx, client.ObjectKey{Namespace: "excluded", Name: "secret"}, &corev1.Secret{}))).To(BeTrue())
		g.Expect(apierrors.IsForbidden(cl.List(ctx, &corev1.NamespaceList{}))).To(BeTrue())
	}
	startController(t, controllerConfig, args)

	consoleClient, err := client.New(consoleConfig, client.Options{Scheme: scheme.Scheme})
	g.Expect(err).NotTo(HaveOccurred())
	cs, err := kubernetes.NewForConfig(consoleConfig)
	g.Expect(err).NotTo(HaveOccurred())
	server, err := consoleserver.New(consoleserver.Config{
		Client: consoleClient, Clientset: cs, RESTConfig: consoleConfig, HTTPClient: http.DefaultClient,
		DefaultNamespace: watched[0], WatchNamespaces: watched, AuthMode: consoleserver.AuthModeOIDC,
		ProxyAuth: &consoleserver.ProxyAuthConfig{
			ExternalURL: "https://console.example", UsernamePrefix: "oidc:", GroupsPrefix: "oidc:",
			Reviewer: consoleserver.LocalAccessReviewer{Client: cs.AuthorizationV1()},
			Logger:   slog.New(slog.NewJSONHandler(io.Discard, nil)),
		},
	})
	g.Expect(err).NotTo(HaveOccurred())
	request := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:4180"
		r.Header.Set("X-Kelos-User", "alice")
		r.Header.Set("Origin", "https://console.example")
		w := httptest.NewRecorder()
		server.ServeHTTP(w, r)
		return w
	}

	worker := kelos.WorkerSpec{
		Type:         "codex",
		Credentials:  &kelos.Credentials{Type: kelos.CredentialTypeNone},
		WorkspaceRef: &kelos.WorkspaceReference{Name: "repo"},
	}
	for _, ns := range []string{"excluded", "team-a", "team-b"} {
		metadata := func(name string) metav1.ObjectMeta { return metav1.ObjectMeta{Name: name, Namespace: ns} }
		g.Expect(admin.Create(ctx, &kelos.Workspace{
			ObjectMeta: metadata("repo"),
			Spec:       kelos.WorkspaceSpec{Repo: "https://github.com/example/repo.git", Ref: "main"},
		})).To(Succeed())
		g.Expect(admin.Create(ctx, &kelos.Task{ObjectMeta: metadata("task"), Spec: kelos.TaskSpec{Prompt: "hello", Worker: &worker}})).To(Succeed())
		if ns == "excluded" {
			continue
		}
		g.Expect(admin.Create(ctx, &kelos.TaskSpawner{ObjectMeta: metadata("schedule"), Spec: kelos.TaskSpawnerSpec{
			When: kelos.When{Cron: &kelos.Cron{Schedule: "0 9 * * *"}}, TaskTemplate: kelos.TaskTemplate{Worker: &worker, PromptTemplate: "hello"},
		}})).To(Succeed())
		g.Expect(admin.Create(ctx, &kelos.WorkerPool{ObjectMeta: metadata("pool"), Spec: kelos.WorkerPoolSpec{
			Worker: worker,
			VolumeClaimTemplate: corev1.PersistentVolumeClaimSpec{
				AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
				Resources:   corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")}},
			},
		}})).To(Succeed())
		g.Expect(admin.Create(ctx, &rbacv1.RoleBinding{
			ObjectMeta: metadata("admins"),
			RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: "kelos-console-admin"},
			Subjects:   []rbacv1.Subject{{Kind: "User", APIGroup: rbacv1.GroupName, Name: "oidc:alice"}},
		})).To(Succeed())

		g.Eventually(func(g Gomega) {
			get := func(name string, obj client.Object) {
				g.Expect(admin.Get(ctx, client.ObjectKey{Name: name, Namespace: ns}, obj)).To(Succeed())
			}
			get("task", &batchv1.Job{})
			get("schedule", &batchv1.CronJob{})
			var workers appsv1.StatefulSet
			get("wp-pool", &workers)
			g.Expect(workers.Spec.Replicas).To(HaveValue(Equal(int32(1))))
			for _, name := range []string{"kelos-spawner", "kelos-worker-runner"} {
				var binding rbacv1.RoleBinding
				get(name, &binding)
				g.Expect(binding.RoleRef.Kind).To(Equal("Role"))
				g.Expect(binding.RoleRef.Name).To(Equal(name + "-role"))
			}
		}, 30*time.Second, 100*time.Millisecond).Should(Succeed())

		res := request("GET", "/api/resources?namespace="+ns, "")
		g.Expect(res.Code).To(Equal(http.StatusOK), res.Body.String())
		g.Expect(res.Body.String()).To(ContainSubstring(`"name":"task"`))
		res = request("POST", "/api/admin/members?namespace="+ns, `{"subject":"bob","role":"user"}`)
		g.Expect(res.Code).To(Equal(http.StatusCreated), res.Body.String())
		res = request("POST", "/api/resources/taskspawners/"+ns+"/schedule/suspend", "")
		g.Expect(res.Code).To(Equal(http.StatusOK), res.Body.String())
	}

	g.Expect(request("GET", "/api/namespaces", "").Body.String()).To(MatchJSON(`{"namespaces":["team-a","team-b"]}`))
	g.Expect(request("GET", "/api/resources?namespace=excluded", "").Code).To(Equal(http.StatusForbidden))
	g.Expect(request("POST", "/api/resources/taskspawners/excluded/schedule/suspend", "").Code).To(Equal(http.StatusForbidden))
	key := client.ObjectKey{Namespace: "excluded", Name: "task"}
	var excluded kelos.Task
	g.Expect(admin.Get(ctx, key, &excluded)).To(Succeed())
	g.Expect(excluded.Finalizers).To(BeEmpty())
	g.Expect(apierrors.IsNotFound(admin.Get(ctx, key, &batchv1.Job{}))).To(BeTrue())
}

func installRBAC(t *testing.T, admin client.Client) []string {
	t.Helper()
	g := NewWithT(t)
	ctx := t.Context()
	chart, err := helmchart.Render(manifests.ChartFS, map[string]interface{}{
		"watchNamespaces":   []interface{}{"team-a", "team-b"},
		"admissionWebhooks": map[string]interface{}{"enabled": false},
		"consoleServer": map[string]interface{}{"enabled": true, "auth": map[string]interface{}{"mode": "oidc", "oidc": map[string]interface{}{
			"issuerURL": "https://identity.example", "clientID": "console", "redirectURL": "https://console.example/oauth2/callback",
			"secretName": "console-oidc", "usernamePrefix": "oidc:", "groupsPrefix": "oidc:",
		}}},
	})
	g.Expect(err).NotTo(HaveOccurred())
	var deployment appsv1.Deployment
	decoder := yamlutil.NewYAMLOrJSONDecoder(bytes.NewReader(chart), 4096)
	for {
		var obj unstructured.Unstructured
		err := decoder.Decode(&obj)
		if err == io.EOF {
			break
		}
		g.Expect(err).NotTo(HaveOccurred())
		g.Expect(obj.GetNamespace()).NotTo(BeEmpty(), obj.GetKind()+"/"+obj.GetName())
		switch obj.GetKind() {
		case "Deployment":
			if obj.GetName() == "kelos-controller-manager" {
				g.Expect(runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &deployment)).To(Succeed())
			}
		case "ServiceAccount", "Role", "RoleBinding":
			g.Expect(admin.Create(ctx, &obj)).To(Succeed())
		}
	}
	g.Expect(deployment.Spec.Template.Spec.Containers).NotTo(BeEmpty())
	return deployment.Spec.Template.Spec.Containers[0].Args
}

func startController(t *testing.T, cfg *rest.Config, args []string) {
	t.Helper()
	g := NewWithT(t)
	root := filepath.Join("..", "..", "..")
	build := exec.Command("make", "build", "WHAT=cmd/kelos-controller")
	build.Dir = root
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	g.Expect(build.Run()).To(Succeed())

	kubeconfig := clientcmdapi.NewConfig()
	kubeconfig.Clusters["envtest"] = &clientcmdapi.Cluster{Server: cfg.Host, CertificateAuthorityData: cfg.CAData}
	kubeconfig.AuthInfos["controller"] = &clientcmdapi.AuthInfo{ClientCertificateData: cfg.CertData, ClientKeyData: cfg.KeyData, Impersonate: cfg.Impersonate.UserName}
	kubeconfig.Contexts["envtest"] = &clientcmdapi.Context{Cluster: "envtest", AuthInfo: "controller"}
	kubeconfig.CurrentContext = "envtest"
	path := filepath.Join(t.TempDir(), "kubeconfig")
	g.Expect(clientcmd.WriteToFile(*kubeconfig, path)).To(Succeed())

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	g.Expect(err).NotTo(HaveOccurred())
	address := listener.Addr().String()
	g.Expect(listener.Close()).To(Succeed())
	// The local process has no service account namespace file for leader election.
	args = append(args, "--leader-elect=false", "--metrics-bind-address=0", "--health-probe-bind-address="+address)
	command := exec.Command(filepath.Join(root, "bin", "kelos-controller"), args...)
	command.Env = []string{"KUBECONFIG=" + path}
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	g.Expect(command.Start()).To(Succeed())
	t.Cleanup(func() { _ = command.Process.Kill(); _ = command.Wait() })
	g.Eventually(func() int {
		response, err := http.Get("http://" + address + "/readyz")
		if err != nil {
			return 0
		}
		defer response.Body.Close()
		return response.StatusCode
	}, 20*time.Second, 100*time.Millisecond).Should(Equal(http.StatusOK))
}

package integration

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	yamlutil "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/controller"
	"github.com/kelos-dev/kelos/internal/helmchart"
	"github.com/kelos-dev/kelos/internal/manifests"
)

var _ = Describe("Polling spawner failover", func() {
	It("resumes discovery on the standby after the leader process dies", func() {
		build := exec.Command("make", "build", "WHAT=cmd/kelos-spawner")
		build.Dir = "../.."
		build.Stdout, build.Stderr = GinkgoWriter, GinkgoWriter
		Expect(build.Run()).To(Succeed())

		ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "poller-ha-"}}
		Expect(k8sClient.Create(ctx, ns)).To(Succeed())
		chart, err := helmchart.Render(manifests.ChartFS, nil)
		Expect(err).NotTo(HaveOccurred())
		decoder := yamlutil.NewYAMLOrJSONDecoder(bytes.NewReader(chart), 4096)
		for {
			var obj unstructured.Unstructured
			Expect(decoder.Decode(&obj)).To(Succeed())
			if obj.GetKind() == "ClusterRole" && obj.GetName() == controller.SpawnerClusterRole {
				Expect(k8sClient.Create(ctx, &obj)).To(Succeed())
				DeferCleanup(func() { Expect(k8sClient.Delete(ctx, &obj)).To(Succeed()) })
				break
			}
		}

		ws := &kelos.Workspace{
			ObjectMeta: metav1.ObjectMeta{Name: "source", Namespace: ns.Name},
			Spec:       kelos.WorkspaceSpec{Repo: "https://github.com/test/test"},
		}
		Expect(k8sClient.Create(ctx, ws)).To(Succeed())
		ts := &kelos.TaskSpawner{
			ObjectMeta: metav1.ObjectMeta{Name: "issues", Namespace: ns.Name},
			Spec: kelos.TaskSpawnerSpec{
				When:         kelos.When{GitHubIssues: &kelos.GitHubIssues{PollInterval: "1s"}},
				TaskTemplate: kelos.TaskTemplate{Worker: &kelos.WorkerSpec{Type: "claude-code", Credentials: &kelos.Credentials{Type: kelos.CredentialTypeNone}, WorkspaceRef: &kelos.WorkspaceReference{Name: ws.Name}}, PromptTemplate: "{{.Title}}"},
			},
		}
		Expect(k8sClient.Create(ctx, ts)).To(Succeed())
		var deployment appsv1.Deployment
		Eventually(func() error {
			return k8sClient.Get(ctx, client.ObjectKeyFromObject(ts), &deployment)
		}, time.Minute, time.Second).Should(Succeed())
		Expect(*deployment.Spec.Replicas).To(Equal(int32(2)))

		path := writeEnvtestKubeconfig()
		config, err := clientcmd.LoadFromFile(path)
		Expect(err).NotTo(HaveOccurred())
		config.AuthInfos["envtest"].Impersonate = "system:serviceaccount:" + ns.Name + ":" + deployment.Spec.Template.Spec.ServiceAccountName
		Expect(clientcmd.WriteToFile(*config, path)).To(Succeed())
		startPoller := func(requests *atomic.Int32, issues string) *exec.Cmd {
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.URL.Path == "/repos/test/test/issues" {
					requests.Add(1)
					io.WriteString(w, issues)
					return
				}
				io.WriteString(w, "[]")
			}))
			DeferCleanup(api.Close)
			args := append([]string{}, deployment.Spec.Template.Spec.Containers[0].Args...)
			args = append(args, "--kubeconfig="+path, "--metrics-bind-address=0", "--github-api-base-url="+api.URL)
			cmd := exec.Command(filepath.Join("..", "..", "bin", "kelos-spawner"), args...)
			cmd.Env = []string{"KUBECONFIG=" + path}
			cmd.Stdout, cmd.Stderr = GinkgoWriter, GinkgoWriter
			Expect(cmd.Start()).To(Succeed())
			DeferCleanup(func() {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
			})
			return cmd
		}

		var activeRequests, standbyRequests atomic.Int32
		lookup := func(name string) error {
			return k8sClient.Get(ctx, client.ObjectKey{Namespace: ns.Name, Name: name}, &kelos.Task{})
		}
		leader := startPoller(&activeRequests, `[{"number":1,"title":"first issue"}]`)
		Eventually(func() error { return lookup("issues-1") }, time.Minute, time.Second).Should(Succeed())
		startPoller(&standbyRequests, `[{"number":1,"title":"first issue"},{"number":2,"title":"second issue"}]`)
		Consistently(standbyRequests.Load, 4*time.Second, 200*time.Millisecond).Should(BeZero())

		Expect(leader.Process.Kill()).To(Succeed())
		Eventually(func() error { return lookup("issues-2") }, time.Minute, time.Second).Should(Succeed())
	})
})

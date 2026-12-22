package e2e

import (
	"os"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/test/e2e/framework"
)

// Substitute a deterministic CLI for the model while exercising the actual
// image entrypoint, storage credentials, capture binary and results CLI.
const resultsSetup = `set -eu
mkdir -p "$HOME/.local/bin"
cat > "$HOME/.local/bin/codex" <<'SCRIPT'
#!/bin/bash
set -euo pipefail
read -r action first second <<<"$4"
if [ "$action" = inline ]; then
  test -z "${KELOS_RESULTS_DIR:-}"
  test ! -e /var/run/kelos-results/credentials.json
  exit 0
fi
test -z "$(ls -A "$KELOS_RESULTS_DIR")"
case "$action" in
  write) echo "$first" > "$KELOS_RESULTS_DIR/value" ;;
  merge)
    test "$(kelos-results read "$first" value)" = alpha
    test "$(kelos-results read "$second" value)" = beta
    kelos-results download "$first" "$KELOS_RESULTS_DIR/alpha"
    kelos-results download "$second" "$KELOS_RESULTS_DIR/beta" ;;
  check)
    test "$(kelos-results list "$first")" = value
    test "$(kelos-results read "$first" value)" = alpha ;;
  wait) sleep 300 ;;
  invalid) ln -s /not-a-result "$KELOS_RESULTS_DIR/link" ;;
  deny)
    # Verify GCS itself enforces scope, independently of client-side checks.
    node - "$first" <<'NODE'
const {Bucket,Tokens} = JSON.parse(require('fs').readFileSync('/var/run/kelos-results/credentials.json'))
const obj = encodeURIComponent(process.argv[2] + '/manifest.json')
fetch('https://storage.googleapis.com/storage/v1/b/'+Bucket+'/o/'+obj, {
  headers: {Authorization:'Bearer '+Tokens[0].AccessToken}
}).then(response => { if (response.status !== 403) process.exit(1) })
NODE
    ;;
  *) exit 2 ;;
esac
echo '{"type":"item.completed","item":{"type":"agent_message","text":"logs only"}}'
SCRIPT
chmod +x "$HOME/.local/bin/codex"`

var _ = Describe("External results", func() {
	f := framework.NewFramework("results")
	ref := &kelos.ResultsStorageReference{Name: os.Getenv("KELOS_E2E_RESULTS_BACKEND")}
	worker := &kelos.WorkerSpec{Type: "codex", Credentials: &kelos.Credentials{Type: kelos.CredentialTypeNone}, WorkspaceRef: &kelos.WorkspaceReference{Name: "files"}}
	BeforeEach(func() {
		if ref.Name == "" {
			Skip("KELOS_E2E_RESULTS_BACKEND is not configured")
		}
		f.CreateWorkspace(&kelos.Workspace{ObjectMeta: metav1.ObjectMeta{Name: "files"}, Spec: kelos.WorkspaceSpec{Repo: "https://github.com/kelos-dev/kelos.git", Ref: "main", SetupCommand: []string{"sh", "-c", resultsSetup}}})
	})
	verify := func(name string) string {
		f.WaitForTaskPhase(name, "Succeeded")
		m := f.GetTaskResults(name)
		Expect(m).NotTo(HaveKey("response"))
		Expect(m["results-key"]).NotTo(BeEmpty())
		Expect(f.GetTaskOutputs(name)).NotTo(ContainSubstring("response:"))
		return m["results-key"]
	}
	It("publishes files for standalone dependencies and denies unrelated reads", func() {
		run := func(name, prompt string, deps ...string) string {
			f.CreateTask(&kelos.Task{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: kelos.TaskSpec{ResultsStorageRef: ref, Worker: worker, DependsOn: deps, Prompt: prompt}})
			return verify(name)
		}
		key := run("producer", "write alpha")
		run("consumer", `check {{index .Deps "producer" "Results" "results-key"}}`, "producer")
		run("unrelated", "deny "+key)
	})
	It("retries failed publication without exposing a results key", func(ctx SpecContext) {
		f.CreateTask(&kelos.Task{
			ObjectMeta: metav1.ObjectMeta{Name: "invalid"},
			Spec:       kelos.TaskSpec{ResultsStorageRef: ref, Worker: worker, Prompt: "invalid"},
		})
		f.WaitForTaskPhase("invalid", "Failed")
		job, err := f.Clientset.BatchV1().Jobs(f.Namespace).Get(ctx, "invalid", metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		Expect(job.Status.Failed).To(BeNumerically(">=", 2))
		Expect(f.GetTaskResults("invalid")).NotTo(HaveKey("results-key"))
	})
	It("consolidates matrix files on a reused worker and clears credentials on release", func() {
		f.CreateWorkerPool(&kelos.WorkerPool{ObjectMeta: metav1.ObjectMeta{Name: "results-pool"}, Spec: kelos.WorkerPoolSpec{
			Worker: *worker, Replicas: ptr.To[int32](1), EnableExternalResults: true,
			VolumeClaimTemplate: corev1.PersistentVolumeClaimSpec{AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}, Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")}}},
		}})
		f.WaitForWorkerPoolReady("results-pool")
		pool := &kelos.WorkerPoolReference{Name: "results-pool"}
		f.CreateTaskPipeline(&kelos.TaskPipeline{ObjectMeta: metav1.ObjectMeta{Name: "files"}, Spec: kelos.TaskPipelineSpec{ResultsStorageRef: ref, Stages: []kelos.PipelineStage{
			{Name: "produce", Matrix: &kelos.PipelineMatrix{Items: []map[string]string{{"value": "alpha"}, {"value": "beta"}}}, TaskTemplate: kelos.PipelineTaskTemplate{Worker: worker, Prompt: `write {{.Matrix.value}}`}},
			{Name: "merge", TaskTemplate: kelos.PipelineTaskTemplate{WorkerPoolRef: pool, Prompt: `merge {{range index .Stages "produce"}}{{index .Results "results-key"}} {{end}}`}},
		}}})
		f.WaitForTaskPipelinePhase("files", "Succeeded")
		verify("files-merge")
		f.CreateTask(&kelos.Task{ObjectMeta: metav1.ObjectMeta{Name: "cancel"}, Spec: kelos.TaskSpec{WorkerPoolRef: pool, ResultsStorageRef: ref, Prompt: "wait"}})
		f.WaitForTaskPhase("cancel", "Running")
		f.DeleteTask("cancel")
		f.CreateTask(&kelos.Task{ObjectMeta: metav1.ObjectMeta{Name: "inline"}, Spec: kelos.TaskSpec{WorkerPoolRef: pool, Prompt: "inline"}})
		f.WaitForTaskPhase("inline", "Succeeded")
	})
})

package workerrunner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	kubefake "k8s.io/client-go/kubernetes/fake"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/results"
)

func TestResultsProjection(t *testing.T) {
	task := &kelos.Task{}
	task.Name = "consumer"
	task.UID = "next"
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()

	missing := func() (results.Credentials, error) { return results.Credentials{}, os.ErrNotExist }
	credentials := results.Credentials{Bucket: "example", Key: "pipeline/previous"}
	read := func() (results.Credentials, error) { return credentials, nil }
	require.ErrorIs(t, waitForProjection(cancelled, task, read), context.Canceled)
	require.NoError(t, waitForProjection(t.Context(), task, missing))

	task.Spec.ResultsStorageRef = &kelos.ResultsStorageReference{Name: "primary"}
	require.ErrorIs(t, waitForProjection(cancelled, task, missing), context.Canceled)
	require.ErrorIs(t, waitForProjection(cancelled, task, read), context.Canceled)

	credentials.Key = "pipeline/next"
	live := time.Now().Add(time.Hour)
	expired := results.Token{Prefixes: []string{"pipeline"}, AccessToken: "expired", Expiry: time.Now().Add(-time.Hour)}
	for _, token := range []results.Token{
		{Prefixes: []string{"pipeline"}, Expiry: live},
		expired,
		{Prefixes: []string{"other"}, AccessToken: "unrelated", Expiry: live},
	} {
		credentials.Tokens = []results.Token{token}
		require.ErrorContains(t, waitForProjection(cancelled, task, read), `no valid results token for Task "consumer"`)
	}

	credentials.Tokens = []results.Token{expired, {Prefixes: []string{"pipeline"}, AccessToken: "current", Expiry: live}}
	require.NoError(t, waitForProjection(t.Context(), task, read))
}

func TestResultsProjectionReadErrors(t *testing.T) {
	task := &kelos.Task{ObjectMeta: metav1.ObjectMeta{Name: "consumer", UID: "next"}}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	for _, ref := range []*kelos.ResultsStorageReference{nil, {Name: "primary"}} {
		task.Spec.ResultsStorageRef = ref
		for _, cause := range []error{os.ErrPermission, errors.New("invalid results credentials")} {
			err := waitForProjection(cancelled, task, func() (results.Credentials, error) {
				return results.Credentials{}, cause
			})
			require.ErrorIs(t, err, cause)
			require.ErrorContains(t, err, `Task "consumer"`)
		}
	}
}

func TestResultsRestartDoesNotReplayFinishedWorker(t *testing.T) {
	p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "worker", Namespace: "default", Annotations: map[string]string{
		kelos.AnnotationWorkerAssignedTask: "done", kelos.AnnotationWorkerTaskStatus: "succeeded", results.AssignmentAnnotation: "uid",
	}}}
	r := &Runner{cfg: Config{PodName: p.Name, PodNamespace: p.Namespace}, kubeClient: kubefake.NewSimpleClientset(p)}
	name, err := r.getAssignedTask(t.Context())
	require.NoError(t, err)
	require.Empty(t, name)
}

func TestResultsWorkerReceipt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "receipt")
	r := &Runner{}
	require.ErrorContains(t, r.collectReceipt(dir, "task", nil), "missing or invalid")

	const metadata = `{"uid":"task","outputs":["input-tokens: 7"]}`
	require.NoError(t, os.WriteFile(path, []byte(metadata), 0600))
	require.ErrorContains(t, r.collectReceipt(dir, "task", nil), "missing or invalid")
	require.ErrorIs(t, r.collectReceipt(dir, "task", context.Canceled), context.Canceled)
	require.Equal(t, metadata, r.receipt)

	const committed = `{"uid":"task","key":"pipeline/task"}`
	require.NoError(t, os.WriteFile(path, []byte(committed), 0600))
	require.NoError(t, r.collectReceipt(dir, "task", nil))
	require.Equal(t, committed, r.receipt)
}

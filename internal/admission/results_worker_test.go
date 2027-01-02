package admission

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	admissionv1 "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	cradmission "sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/results"
)

func TestResultsWorkerWebhook(t *testing.T) {
	req := cradmission.Request{}
	req.Operation = admissionv1.Create
	req.Resource.Resource = "pods"
	req.UID = "test-request"
	p := corev1.Pod{}
	p.Spec.Containers = []corev1.Container{{Name: kelos.AgentContainerName}, {Name: "other"}}
	p.OwnerReferences = []metav1.OwnerReference{{Kind: "StatefulSet", Controller: ptr.To(true)}}
	p.Labels = map[string]string{"kelos.dev/component": "worker", "kelos.dev/managed-by": "kelos-controller", "kelos.dev/workerpool": "pool", "kelos.dev/execution-mode": "persistent"}
	handler := &ResultsWorker{}
	admit := func() string {
		data, err := json.Marshal(p)
		require.NoError(t, err)
		req.Object.Raw = data
		resp := handler.Handle(t.Context(), req)
		require.True(t, resp.Allowed)
		patch, err := json.Marshal(resp.Patches)
		require.NoError(t, err)
		return string(patch)
	}
	require.NotContains(t, admit(), results.SecretVolume)
	p.Labels[results.WorkerLabel] = "true"
	patch := admit()
	require.Contains(t, patch, "kelos-worker-results-test-request")
	require.Contains(t, patch, results.MountPath)
	require.Contains(t, patch, "/containers/0/volumeMounts")
	require.NotContains(t, patch, "/containers/1")
	p.Spec.Volumes = []corev1.Volume{{Name: results.SecretVolume}}
	require.NotContains(t, admit(), results.SecretVolume)
}

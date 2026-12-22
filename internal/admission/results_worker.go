package admission

import (
	"context"
	"encoding/json"
	"net/http"

	admissionv1 "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	cradmission "sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/results"
)

// ResultsWorker reserves a distinct optional Secret mount for each Pod.
// Admission has no side effects. Only the reconciler can populate the Secret.
type ResultsWorker struct{}

func (*ResultsWorker) Handle(_ context.Context, req cradmission.Request) cradmission.Response {
	if req.Operation != admissionv1.Create || req.Resource.Group != "" || req.Resource.Resource != "pods" || req.SubResource != "" {
		return cradmission.Allowed("")
	}

	var p corev1.Pod
	if err := json.Unmarshal(req.Object.Raw, &p); err != nil {
		return cradmission.Errored(http.StatusBadRequest, err)
	}
	owner := metav1.GetControllerOf(&p)
	if owner == nil || owner.Kind != "StatefulSet" ||
		p.Labels[results.WorkerLabel] != "true" || p.Labels["kelos.dev/workerpool"] == "" ||
		p.Labels["kelos.dev/component"] != "worker" || p.Labels["kelos.dev/managed-by"] != "kelos-controller" ||
		p.Labels["kelos.dev/execution-mode"] != "persistent" {
		return cradmission.Allowed("")
	}
	for _, v := range p.Spec.Volumes {
		if v.Name == results.SecretVolume {
			return cradmission.Allowed("")
		}
	}

	for i := range p.Spec.Containers {
		c := &p.Spec.Containers[i]
		if c.Name != kelos.AgentContainerName {
			continue
		}

		p.Spec.Volumes = append(p.Spec.Volumes, corev1.Volume{
			Name: results.SecretVolume,
			VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{
				SecretName: results.WorkerSecretPrefix + string(req.UID),
				Optional:   ptr.To(true),
			}},
		})
		c.VolumeMounts = append(c.VolumeMounts, corev1.VolumeMount{Name: results.SecretVolume, MountPath: results.MountPath, ReadOnly: true})

		data, err := json.Marshal(&p)
		if err != nil {
			return cradmission.Errored(http.StatusInternalServerError, err)
		}
		return cradmission.PatchResponseFromRaw(req.Object.Raw, data)
	}
	return cradmission.Denied("results worker has no agent container")
}

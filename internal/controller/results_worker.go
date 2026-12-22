package controller

import (
	"context"
	"fmt"
	"maps"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/results"
)

// Only the runner container needs the Kubernetes API. Project a bound token
// explicitly instead of auto-mounting credentials into every container.
func configureResultsWorker(t *corev1.PodTemplateSpec) {
	t.Labels = maps.Clone(t.Labels)
	t.Labels[results.WorkerLabel] = "true"
	t.Spec.AutomountServiceAccountToken = ptr.To(false)

	const name = "kelos-runner-api"
	sources := []corev1.VolumeProjection{
		{ServiceAccountToken: &corev1.ServiceAccountTokenProjection{Path: "token", ExpirationSeconds: ptr.To[int64](3600)}},
		{ConfigMap: &corev1.ConfigMapProjection{
			LocalObjectReference: corev1.LocalObjectReference{Name: "kube-root-ca.crt"},
			Items:                []corev1.KeyToPath{{Key: "ca.crt", Path: "ca.crt"}},
		}},
	}
	t.Spec.Volumes = append(t.Spec.Volumes, corev1.Volume{
		Name:         name,
		VolumeSource: corev1.VolumeSource{Projected: &corev1.ProjectedVolumeSource{Sources: sources}},
	})

	agent := &t.Spec.Containers[0]
	agent.VolumeMounts = append(agent.VolumeMounts, corev1.VolumeMount{Name: name, MountPath: "/var/run/secrets/kubernetes.io/serviceaccount", ReadOnly: true})
	agent.Env = append(agent.Env, corev1.EnvVar{Name: results.WorkerEnv, Value: "true"})
}

func workerResultsSecret(p *corev1.Pod) string {
	for _, v := range p.Spec.Volumes {
		if v.Name == results.SecretVolume && v.Secret != nil && strings.HasPrefix(v.Secret.SecretName, results.WorkerSecretPrefix) {
			return v.Secret.SecretName
		}
	}
	return ""
}

func matchesResultsAssignment(pod *corev1.Pod, task *kelos.Task) bool {
	return pod.Annotations[kelos.AnnotationWorkerAssignedTask] == task.Name &&
		pod.Annotations[results.AssignmentAnnotation] == string(task.UID)
}

func (r *WorkerPoolReconciler) verifyWorker(ctx context.Context, t *kelos.Task, p *corev1.Pod) error {
	pool := &kelos.WorkerPool{}
	name := t.Spec.WorkerPoolRef.Name
	if err := r.Get(ctx, client.ObjectKey{Namespace: t.Namespace, Name: name}, pool); err != nil {
		return err
	}

	sts := &appsv1.StatefulSet{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: t.Namespace, Name: workerPoolStatefulSetName(name)}, sts); err != nil {
		return err
	}
	if !metav1.IsControlledBy(sts, pool) || !metav1.IsControlledBy(p, sts) ||
		p.DeletionTimestamp != nil || p.Spec.ServiceAccountName != WorkerRunnerServiceAccount ||
		p.Labels[results.WorkerLabel] != "true" || workerResultsSecret(p) == "" {
		return fmt.Errorf("worker Pod %q does not have a verified results mount", p.Name)
	}
	return nil
}

func clearWorkerCredentials(ctx context.Context, c client.Client, pod *corev1.Pod) error {
	name := workerResultsSecret(pod)
	if name == "" {
		return nil
	}

	s := &corev1.Secret{}
	if err := c.Get(ctx, client.ObjectKey{Name: name, Namespace: pod.Namespace}, s); err != nil {
		return client.IgnoreNotFound(err)
	}
	if !metav1.IsControlledBy(s, pod) {
		return fmt.Errorf("results Secret %q has unexpected owner", name)
	}
	if len(s.Data) == 0 {
		return nil
	}

	s.Data = nil
	return c.Update(ctx, s)
}

package controller

import (
	"fmt"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/results"
)

func jobReceipt(job *batchv1.Job, pods []corev1.Pod) (string, string) {
	var latest *corev1.Pod
	for i := range pods {
		p := &pods[i]
		if !metav1.IsControlledBy(p, job) || (job.Status.Succeeded > 0 && p.Status.Phase != corev1.PodSucceeded) {
			continue
		}
		if latest == nil || latest.CreationTimestamp.Before(&p.CreationTimestamp) {
			latest = p
		}
	}

	if latest != nil {
		for _, s := range latest.Status.ContainerStatuses {
			if s.Name == kelos.AgentContainerName && s.State.Terminated != nil {
				return latest.Name, s.State.Terminated.Message
			}
		}
	}
	return "", ""
}

func completionResults(t *kelos.Task, data string, success bool) ([]string, map[string]string, error) {
	receipt, err := results.ParseReceipt(data, string(t.UID))
	if err != nil {
		return nil, nil, err
	}

	metadata := ResultsFromOutputs(receipt.Outputs)
	if !success {
		return receipt.Outputs, metadata, nil
	}
	if receipt.Key != resultKey(t) {
		return receipt.Outputs, metadata, fmt.Errorf("missing or incorrect results key for Task %q", t.Name)
	}

	if metadata == nil {
		metadata = make(map[string]string)
	}
	metadata[results.KeyName] = receipt.Key

	return receipt.Outputs, metadata, nil
}

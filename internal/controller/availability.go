package controller

import (
	"context"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

// DefaultServiceReplicas is the pod count for a polling spawner or workspace proxy.
const DefaultServiceReplicas = 1

func nodeSpread(labels map[string]string) []corev1.TopologySpreadConstraint {
	return []corev1.TopologySpreadConstraint{{
		MaxSkew:           1,
		TopologyKey:       corev1.LabelHostname,
		WhenUnsatisfiable: corev1.ScheduleAnyway,
		LabelSelector:     &metav1.LabelSelector{MatchLabels: labels},
	}}
}

func ensureDisruptionBudget(ctx context.Context, cl client.Client, scheme *runtime.Scheme, deployment *appsv1.Deployment) error {
	budget := &policyv1.PodDisruptionBudget{ObjectMeta: metav1.ObjectMeta{Name: deployment.Name, Namespace: deployment.Namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, cl, budget, func() error {
		if budget.ResourceVersion != "" && !metav1.IsControlledBy(budget, deployment) {
			return fmt.Errorf("PodDisruptionBudget %s already exists with a different owner", budget.Name)
		}
		maxUnavailable := intstr.FromInt32(1)
		budget.Spec.MaxUnavailable = &maxUnavailable
		budget.Spec.MinAvailable = nil
		budget.Spec.Selector = deployment.Spec.Selector
		return controllerutil.SetControllerReference(deployment, budget, scheme, controllerutil.WithBlockOwnerDeletion(false))
	})
	return err
}

func tcpReadinessProbe(port string) *corev1.Probe {
	return &corev1.Probe{
		ProbeHandler:  corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Port: intstr.FromString(port)}},
		PeriodSeconds: 5, TimeoutSeconds: 1, SuccessThreshold: 1, FailureThreshold: 3,
	}
}

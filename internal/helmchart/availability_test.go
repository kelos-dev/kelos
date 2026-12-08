package helmchart

import (
	"testing"

	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/yaml"

	"github.com/kelos-dev/kelos/internal/manifests"
)

func TestServiceDeploymentAvailability(t *testing.T) {
	enabled := map[string]any{"enabled": true, "secretName": "test-secret"}
	values := map[string]any{
		"consoleServer": enabled, "slackServer": enabled,
		"webhookServer": map[string]any{
			"gatewayServer": map[string]any{"enabled": true},
			"sources":       map[string]any{"github": enabled, "generic": enabled, "linear": enabled},
		},
	}
	data, err := Render(manifests.ChartFS, values)
	require.NoError(t, err)
	for _, name := range []string{"kelos-controller-manager", "kelos-console-server", "kelos-slack-server", "kelos-webhook-github", "kelos-webhook-linear", "kelos-webhook-generic", "kelos-webhook-gateway-server"} {
		t.Run(name, func(t *testing.T) {
			var deployment appsv1.Deployment
			require.NoError(t, yaml.Unmarshal([]byte(extractResource(t, string(data), "Deployment", name)), &deployment))
			require.EqualValues(t, 1, *deployment.Spec.Replicas)
			spread := deployment.Spec.Template.Spec.TopologySpreadConstraints
			require.Len(t, spread, 1)
			require.Equal(t, deployment.Spec.Selector, spread[0].LabelSelector)
			require.Equal(t, corev1.LabelHostname, spread[0].TopologyKey)
			require.Equal(t, corev1.ScheduleAnyway, spread[0].WhenUnsatisfiable)
			require.EqualValues(t, 1, spread[0].MaxSkew)
			var budget policyv1.PodDisruptionBudget
			require.NoError(t, yaml.Unmarshal([]byte(extractResource(t, string(data), "PodDisruptionBudget", name)), &budget))
			require.Equal(t, deployment.Namespace, budget.Namespace)
			require.Equal(t, deployment.Spec.Selector, budget.Spec.Selector)
			require.Equal(t, intstr.FromInt32(1), *budget.Spec.MaxUnavailable)
			switch name {
			case "kelos-controller-manager":
				require.Contains(t, deployment.Spec.Template.Spec.Containers[0].Args, "--spawner-replicas=1")
				require.Contains(t, deployment.Spec.Template.Spec.Containers[0].Args, "--ghproxy-replicas=1")
				fallthrough
			case "kelos-slack-server", "kelos-webhook-github", "kelos-webhook-gateway-server":
				require.Contains(t, deployment.Spec.Template.Spec.Containers[0].Args, "--leader-elect")
			}
		})
	}
}

func TestServiceReplicaOverrides(t *testing.T) {
	values := map[string]any{
		"controller": map[string]any{"replicas": 2},
		"spawner":    map[string]any{"replicas": 3},
		"ghproxy":    map[string]any{"replicas": 4},
	}
	data, err := Render(manifests.ChartFS, values)
	require.NoError(t, err)
	var deployment appsv1.Deployment
	require.NoError(t, yaml.Unmarshal([]byte(extractResource(t, string(data), "Deployment", "kelos-controller-manager")), &deployment))
	require.EqualValues(t, 2, *deployment.Spec.Replicas)
	require.Contains(t, deployment.Spec.Template.Spec.Containers[0].Args, "--spawner-replicas=3")
	require.Contains(t, deployment.Spec.Template.Spec.Containers[0].Args, "--ghproxy-replicas=4")
	for name := range values {
		_, err := Render(manifests.ChartFS, map[string]any{name: map[string]any{"replicas": 0}})
		require.ErrorContains(t, err, "/"+name+"/replicas")
	}
}

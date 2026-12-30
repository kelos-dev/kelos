package helmchart

import (
	"testing"

	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/yaml"

	"github.com/kelos-dev/kelos/internal/manifests"
)

func TestBundledAgoraRequiresOptIn(t *testing.T) {
	external := map[string]any{"enabled": true, "url": "https://mail.test", "provisioningSecretName": "provisioner"}
	for _, values := range []map[string]any{nil, {"agora": external}} {
		data, err := Render(manifests.ChartFS, values)
		require.NoError(t, err)
		require.NotContains(t, string(data), "name: kelos-agora\n")
		require.NotContains(t, string(data), "AGORA_KELOS_PROVISIONING_TOKEN")
	}
}

func TestBundledAgora(t *testing.T) {
	bundled := map[string]any{"enabled": true, "claimName": "mail-data", "tlsSecretName": "mail-tls"}
	agora := map[string]any{"enabled": true, "provisioningSecretName": "provisioner", "bundled": bundled}
	values := map[string]any{
		"agora": agora, "watchNamespaces": []any{"team"},
		"podMonitor": map[string]any{"enabled": true},
	}
	data, err := render(manifests.ChartFS, "control", values, nil)
	require.NoError(t, err)
	output := string(data)
	require.NotContains(t, output, "AGORA_MESSAGE_COUNTS")
	require.NotContains(t, output, "AGORA_ENROLLMENT")
	require.NotContains(t, output, "kind: PersistentVolumeClaim")
	require.NotContains(t, output, "kind: Secret\n")
	require.Contains(t, extractResource(t, output, "Deployment", "kelos-controller-manager"), "--agora-url=https://kelos-agora.control.svc")
	monitor := decodePodMonitor(t, output, "kelos-controlplane")
	require.True(t, selectorExcludesComponent(mapAt(t, specOf(t, monitor), "selector"), "agora"))

	var service corev1.Service
	require.NoError(t, yaml.Unmarshal([]byte(extractResource(t, output, "Service", "kelos-agora")), &service))
	require.Equal(t, "control", service.Namespace)
	require.Equal(t, corev1.ServiceTypeClusterIP, service.Spec.Type)
	require.Equal(t, []corev1.ServicePort{{Name: "https", Port: 443, TargetPort: intstr.FromString("https")}}, service.Spec.Ports)

	var deployment appsv1.Deployment
	require.NoError(t, yaml.Unmarshal([]byte(extractResource(t, output, "Deployment", "kelos-agora")), &deployment))
	require.Equal(t, "control", deployment.Namespace)
	require.Equal(t, service.Spec.Selector, deployment.Spec.Template.Labels)
	require.EqualValues(t, 1, *deployment.Spec.Replicas)
	require.Equal(t, appsv1.RecreateDeploymentStrategyType, deployment.Spec.Strategy.Type)
	pod := deployment.Spec.Template.Spec
	require.Equal(t, new(false), pod.AutomountServiceAccountToken)
	require.Equal(t, new(true), pod.SecurityContext.RunAsNonRoot)
	require.Len(t, pod.Volumes, 2)
	require.Equal(t, "mail-data", pod.Volumes[0].PersistentVolumeClaim.ClaimName)
	require.Equal(t, "mail-tls", pod.Volumes[1].Secret.SecretName)
	require.Equal(t, []corev1.KeyToPath{{Key: "tls.crt", Path: "tls.crt"}, {Key: "tls.key", Path: "tls.key"}}, pod.Volumes[1].Secret.Items)
	require.Len(t, pod.Containers, 2)
	for _, container := range pod.Containers {
		require.Contains(t, container.Image, "@sha256:")
		require.Equal(t, new(false), container.SecurityContext.AllowPrivilegeEscalation)
		require.Equal(t, new(true), container.SecurityContext.ReadOnlyRootFilesystem)
		require.Contains(t, container.SecurityContext.Capabilities.Drop, corev1.Capability("ALL"))
	}
	server, proxy := pod.Containers[0], pod.Containers[1]
	require.Equal(t, []corev1.VolumeMount{{Name: "data", MountPath: "/data"}}, server.VolumeMounts)
	require.Contains(t, server.Env, corev1.EnvVar{Name: "AGORA_ADDR", Value: "127.0.0.1:8080"})
	require.Contains(t, server.Env, corev1.EnvVar{Name: "AGORA_DATA", Value: "/data/agora.db"})
	require.Contains(t, server.Env, corev1.EnvVar{Name: "SQLITE_TMPDIR", Value: "/data"})
	require.Contains(t, server.Env, corev1.EnvVar{Name: "AGORA_REGISTRATION", Value: "disabled"})
	require.Contains(t, server.Env, agoraTokenRef("AGORA_KELOS_PROVISIONING_TOKEN", "provisioner"))
	require.Empty(t, proxy.Env)
	require.Equal(t, []corev1.VolumeMount{{Name: "tls", MountPath: "/tls", ReadOnly: true}}, proxy.VolumeMounts)
	require.Contains(t, proxy.Args, "--target=127.0.0.1:8080")
	require.Contains(t, proxy.Args, "--listen=:8443")
	require.Contains(t, proxy.Ports, corev1.ContainerPort{Name: "https", ContainerPort: 8443})
	require.Equal(t, &corev1.HTTPGetAction{Scheme: "HTTPS", Path: "/healthz", Port: intstr.FromString("https")}, proxy.ReadinessProbe.HTTPGet)
}

func agoraTokenRef(name, secret string) corev1.EnvVar {
	return corev1.EnvVar{Name: name, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
		LocalObjectReference: corev1.LocalObjectReference{Name: secret}, Key: "token",
	}}}
}

func TestBundledAgoraCounts(t *testing.T) {
	bundled := map[string]any{"enabled": true, "claimName": "mail-data", "tlsSecretName": "mail-tls"}
	agora := map[string]any{"enabled": true, "provisioningSecretName": "provisioner", "bundled": bundled}
	counts := map[string]any{"enabled": true, "namespace": "team", "secretName": "counts", "caSecretName": "counts"}
	console := map[string]any{"enabled": true, "secretName": "login", "agoraMessageCounts": counts}
	values := map[string]any{"agora": agora, "watchNamespaces": []any{"team"}, "consoleServer": console}
	data, err := render(manifests.ChartFS, "control", values, nil)
	require.NoError(t, err)
	var deployment appsv1.Deployment
	require.NoError(t, yaml.Unmarshal([]byte(extractResource(t, string(data), "Deployment", "kelos-agora")), &deployment))
	env := deployment.Spec.Template.Spec.Containers[0].Env
	require.Contains(t, env, corev1.EnvVar{Name: "AGORA_MESSAGE_COUNTS_NAMESPACE", Value: "team"})
	require.Contains(t, env, agoraTokenRef("AGORA_MESSAGE_COUNTS_TOKEN", "counts"))
	server := extractResource(t, string(data), "Deployment", "kelos-console-server")
	require.Contains(t, server, "--agora-counts-url=https://kelos-agora.control.svc")
	require.Contains(t, server, "--agora-counts-namespace=team")
	require.Contains(t, server, "--agora-counts-ca-file=/var/run/secrets/kelos-agora-counts-ca/ca.crt")
	require.NotContains(t, server, "provisioner")
	require.NotContains(t, server, "mail-tls")

	for _, tc := range []struct {
		values map[string]any
		key    string
		value  any
		want   string
	}{
		{agora, "enabled", false, "requires agora.enabled"},
		{agora, "url", "https://external.test", "agora.url"},
		{agora, "provisioningSecretName", "", "agora.provisioningSecretName"},
		{agora, "provisioningSecretName", "login", "dedicated Secret"},
		{bundled, "claimName", "", "agora.bundled.claimName"},
		{bundled, "tlsSecretName", "", "agora.bundled.tlsSecretName"},
		{bundled, "tlsSecretName", "provisioner", "dedicated Secret"},
		{bundled, "tlsSecretName", "counts", "dedicated Secret"},
		{bundled, "token", "unsupported", "token"},
		{console, "enabled", false, "consoleServer.enabled"},
		{console, "artifacts", map[string]any{"namespace": "team", "claimName": "mail-data"}, "agora.bundled.claimName"},
		{counts, "namespace", "control", "agoraMessageCounts.namespace"},
		{counts, "namespace", "other", "agoraMessageCounts.namespace"},
		{counts, "secretName", "provisioner", "dedicated Secret"},
		{counts, "url", "https://external.test", "agoraMessageCounts.url"},
	} {
		original, ok := tc.values[tc.key]
		tc.values[tc.key] = tc.value
		_, err := render(manifests.ChartFS, "control", values, nil)
		require.ErrorContains(t, err, tc.want, "accepted %s=%v", tc.key, tc.value)
		if ok {
			tc.values[tc.key] = original
		} else {
			delete(tc.values, tc.key)
		}
	}
}

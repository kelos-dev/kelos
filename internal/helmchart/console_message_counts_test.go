package helmchart

import (
	"testing"

	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"

	"github.com/kelos-dev/kelos/internal/manifests"
)

func TestRenderConsoleMessageCounts(t *testing.T) {
	for _, test := range []struct {
		console    map[string]any
		caSecret   string
		containers int
	}{
		{map[string]any{"enabled": true, "secretName": "auth"}, "counts-token", 1},
		{consoleOIDCValues(), "counts-ca", 2},
		{consoleGitHubValues(), "counts-ca", 2},
	} {
		console := test.console
		counts := map[string]any{
			"enabled": true, "namespace": "team", "url": "https://mail.test",
			"secretName": "counts-token", "caSecretName": test.caSecret,
		}
		console["agoraMessageCounts"] = counts
		values := map[string]any{"consoleServer": console, "watchNamespaces": []any{"team"}}
		data, err := Render(manifests.ChartFS, values)
		require.NoError(t, err)
		var deployment appsv1.Deployment
		require.NoError(t, yaml.Unmarshal([]byte(extractResource(t, string(data), "Deployment", "kelos-console-server")), &deployment))
		pod := deployment.Spec.Template.Spec
		require.Len(t, pod.Containers, test.containers)
		server := pod.Containers[0]
		if test.containers == 1 {
			require.Contains(t, server.Args, "--token-file=/var/run/secrets/kelos-console/token")
		}
		require.Contains(t, server.Args, "--agora-counts-url=https://mail.test")
		require.Contains(t, server.Args, "--agora-counts-namespace=team")
		require.Contains(t, server.Args, "--agora-counts-token-file=/var/run/secrets/kelos-agora-counts/token")
		require.Contains(t, server.Args, "--agora-counts-ca-file=/var/run/secrets/kelos-agora-counts-ca/ca.crt")
		for _, volume := range []struct{ name, secret, key string }{
			{"agora-counts", "counts-token", "token"}, {"agora-counts-ca", test.caSecret, "ca.crt"},
		} {
			mount := corev1.VolumeMount{Name: volume.name, MountPath: "/var/run/secrets/kelos-" + volume.name, ReadOnly: true}
			require.Contains(t, server.VolumeMounts, mount)
			for _, proxy := range pod.Containers[1:] {
				for _, other := range proxy.VolumeMounts {
					require.NotEqual(t, volume.name, other.Name)
				}
			}
			require.Contains(t, pod.Volumes, corev1.Volume{
				Name: volume.name,
				VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{
					SecretName: volume.secret, Items: []corev1.KeyToPath{{Key: volume.key, Path: volume.key}},
				}},
			})
		}
		counts["enabled"] = false
		disabled, err := Render(manifests.ChartFS, values)
		require.NoError(t, err)
		delete(console, "agoraMessageCounts")
		defaults, err := Render(manifests.ChartFS, values)
		require.NoError(t, err)
		require.Equal(t, string(defaults), string(disabled))
		require.NotContains(t, string(defaults), "agora-counts")
	}
}

func TestRenderConsoleMessageCountsInvalid(t *testing.T) {
	counts := map[string]any{"enabled": true, "namespace": "team", "url": "https://mail.test", "secretName": "counts-token"}
	console := consoleOIDCValues()
	console["agoraMessageCounts"] = counts
	values := map[string]any{
		"consoleServer": console, "watchNamespaces": []any{"team"},
		"agora": map[string]any{"provisioningSecretName": "provisioner"},
	}
	for _, field := range []struct{ key, value string }{
		{"url", ""}, {"url", "http://mail.test"}, {"namespace", ""}, {"namespace", "other"},
		{"secretName", ""}, {"secretName", "provisioner"}, {"secretName", "console-oidc"},
	} {
		original := counts[field.key]
		counts[field.key] = field.value
		_, err := Render(manifests.ChartFS, values)
		require.ErrorContains(t, err, "agoraMessageCounts")
		counts[field.key] = original
	}
	values["consoleServer"] = map[string]any{
		"enabled": true, "secretName": "auth", "messageSendersSecret": "senders", "agoraMessageCounts": counts,
	}
	for _, secret := range []string{"auth", "senders", "provisioner"} {
		counts["secretName"] = secret
		_, err := Render(manifests.ChartFS, values)
		require.ErrorContains(t, err, "agoraMessageCounts.secretName must be a dedicated Secret")
	}
}

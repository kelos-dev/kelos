package helmchart

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"

	"github.com/kelos-dev/kelos/internal/manifests"
)

func TestAgoraInstallation(t *testing.T) {
	data, err := Render(manifests.ChartFS, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "--agora-url") || strings.Contains(string(data), "KELOS_AGORA_") {
		t.Fatal("Agora enabled by default")
	}
	opts := map[string]any{"enabled": true, "url": "https://mail.test", "provisioningSecretName": "mail-provisioner"}
	values := map[string]any{"agora": opts, "watchNamespaces": []any{"workloads"}}
	data, err = Render(manifests.ChartFS, values)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--agora-url=https://mail.test", "KELOS_AGORA_PROVISIONING_TOKEN", "KELOS_AGORA_CA_CRT"} {
		if strings.Count(string(data), want) != 1 {
			t.Errorf("expected one controller setting %q", want)
		}
	}
	var deployment appsv1.Deployment
	require.NoError(t, yaml.Unmarshal([]byte(extractResource(t, string(data), "Deployment", "kelos-controller-manager")), &deployment))
	for name, key := range map[string]string{"KELOS_AGORA_PROVISIONING_TOKEN": "token", "KELOS_AGORA_CA_CRT": "ca.crt"} {
		ref := &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "mail-provisioner"}, Key: key}
		if key == "ca.crt" {
			ref.Optional = new(true)
		}
		require.Contains(t, deployment.Spec.Template.Spec.Containers[0].Env, corev1.EnvVar{Name: name, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: ref}})
	}
	opts["url"] = "http://mail.test"
	if _, err := Render(manifests.ChartFS, values); err == nil {
		t.Fatal("accepted HTTP endpoint")
	}
	opts["url"] = "https://mail.test"
	delete(opts, "provisioningSecretName")
	if _, err := Render(manifests.ChartFS, values); err == nil {
		t.Fatal("accepted missing Secret")
	}
}

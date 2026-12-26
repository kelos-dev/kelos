package helmchart

import (
	"strings"
	"testing"

	"github.com/kelos-dev/kelos/internal/manifests"
)

func TestAgoraInstallation(t *testing.T) {
	data, err := Render(manifests.ChartFS, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "--agora-url") || strings.Contains(string(data), "KELOS_AGORA_PROVISIONING_TOKEN") {
		t.Fatal("Agora enabled by default")
	}
	opts := map[string]any{"enabled": true, "url": "https://mail.test", "provisioningSecretName": "mail-provisioner"}
	values := map[string]any{"agora": opts, "watchNamespaces": []any{"workloads"}}
	data, err = Render(manifests.ChartFS, values)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--agora-url=https://mail.test", "KELOS_AGORA_PROVISIONING_TOKEN", `name: "mail-provisioner"`} {
		if strings.Count(string(data), want) != 1 {
			t.Errorf("expected one controller setting %q", want)
		}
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

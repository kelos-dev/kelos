package helmchart

import (
	"strings"
	"testing"

	"github.com/kelos-dev/kelos/internal/manifests"
)

func TestArtifactChart(t *testing.T) {
	console := consoleOIDCValues()
	values := map[string]any{"consoleServer": console}
	data, err := Render(manifests.ChartFS, values)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "kelos-console-artifacts") || strings.Contains(string(data), "--artifact-") {
		t.Fatal("artifacts enabled by default")
	}
	artifacts := map[string]any{"namespace": "team-a", "claimName": "console-pages"}
	console["artifacts"] = artifacts
	data, err = Render(manifests.ChartFS, values)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`namespace: "team-a"`, "name: kelos-console-artifacts", "resources: [statefulsets]", "verbs: [get]", "type: Recreate", "--artifact-namespace=team-a", "--artifact-directory=/var/lib/kelos-artifacts", "mountPath: /var/lib/kelos-artifacts", `claimName: "console-pages"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, invalid := range []map[string]any{
		{"enabled": true, "secretName": "shared", "artifacts": artifacts},
		{"enabled": true, "auth": console["auth"], "replicas": 2, "artifacts": artifacts},
		{"enabled": true, "auth": console["auth"], "artifacts": map[string]any{"namespace": "team-a"}},
	} {
		if _, err := Render(manifests.ChartFS, map[string]any{"consoleServer": invalid}); err == nil {
			t.Fatal("invalid artifact configuration accepted")
		}
	}
	artifacts["namespace"] = "kelos-system"
	if _, err := Render(manifests.ChartFS, values); err == nil {
		t.Fatal("Session workloads can mount Console storage")
	}
	artifacts["namespace"] = "team-a"
	values["watchNamespaces"] = []any{"team-b"}
	if _, err := Render(manifests.ChartFS, values); err == nil {
		t.Fatal("unwatched namespace accepted")
	}
}

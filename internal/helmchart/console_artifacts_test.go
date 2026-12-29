package helmchart

import (
	"strings"
	"testing"

	"github.com/kelos-dev/kelos/internal/manifests"
)

func TestArtifactChart(t *testing.T) {
	for mode, console := range map[string]map[string]any{
		"staticToken": {"enabled": true, "secretName": "shared"},
		"oidc":        consoleOIDCValues(),
		"github":      consoleGitHubValues(),
	} {
		t.Run(mode, func(t *testing.T) {
			testArtifactChart(t, console)
		})
	}
}

func testArtifactChart(t *testing.T, console map[string]any) {
	t.Helper()
	values := map[string]any{"consoleServer": console}
	data, err := Render(manifests.ChartFS, values)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "kelos-console-artifacts") || strings.Contains(string(data), "--artifact-") || strings.Contains(string(data), "/shared-artifacts/") {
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
	if console["auth"] != nil {
		for _, method := range []string{"GET", "HEAD"} {
			if !strings.Contains(string(data), "--skip-auth-route="+method+"=^/shared-artifacts/[A-Z2-7]{26}/$") {
				t.Errorf("missing exact %s shared viewer exception", method)
			}
		}
		if strings.Count(string(data), "--skip-auth-route=") != 3 {
			t.Fatal("expected only probes and the two shared viewer rules")
		}
	} else if strings.Contains(string(data), "--skip-auth-route=") {
		t.Fatal("unexpected proxy exception in static token mode")
	}
	console["replicas"] = 2
	if _, err := Render(manifests.ChartFS, values); err == nil {
		t.Fatal("multiple writers accepted")
	}
	console["replicas"] = 1
	artifacts["claimName"] = ""
	if _, err := Render(manifests.ChartFS, values); err == nil {
		t.Fatal("missing claim accepted")
	}
	artifacts["claimName"] = "console-pages"
	artifacts["namespace"] = ""
	if _, err := Render(manifests.ChartFS, values); err == nil {
		t.Fatal("missing namespace accepted")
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

func TestArtifactChartRequiresConsoleAuth(t *testing.T) {
	console := map[string]any{"enabled": true, "artifacts": map[string]any{"namespace": "team-a", "claimName": "console-pages"}}
	if _, err := Render(manifests.ChartFS, map[string]any{"consoleServer": console}); err == nil || !strings.Contains(err.Error(), "consoleServer.secretName is required") {
		t.Fatalf("expected missing token Secret error, got %v", err)
	}
}

package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	fakediscovery "k8s.io/client-go/discovery/fake"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	clienttesting "k8s.io/client-go/testing"

	"github.com/kelos-dev/kelos/internal/helmchart"
	"github.com/kelos-dev/kelos/internal/manifests"
)

// imageLatestRefRE matches actual image references ending in ":latest" while
// ignoring narrative occurrences in CRD descriptions like "Defaults to Always
// if :latest tag is specified" — the leading non-whitespace requirement
// distinguishes "registry/name:latest" from " :latest" prose.
var imageLatestRefRE = regexp.MustCompile(`\S:latest`)

func TestParseManifests_SingleDocument(t *testing.T) {
	data := []byte(`apiVersion: v1
kind: Namespace
metadata:
  name: test-ns
`)
	objs, err := parseManifests(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(objs) != 1 {
		t.Fatalf("expected 1 object, got %d", len(objs))
	}
	if objs[0].GetKind() != "Namespace" {
		t.Errorf("expected kind Namespace, got %s", objs[0].GetKind())
	}
	if objs[0].GetName() != "test-ns" {
		t.Errorf("expected name test-ns, got %s", objs[0].GetName())
	}
}

func TestParseManifests_MultiDocument(t *testing.T) {
	data := []byte(`---
apiVersion: v1
kind: Namespace
metadata:
  name: ns1
---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: sa1
  namespace: ns1
`)
	objs, err := parseManifests(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(objs) != 2 {
		t.Fatalf("expected 2 objects, got %d", len(objs))
	}
	if objs[0].GetKind() != "Namespace" {
		t.Errorf("expected first object to be Namespace, got %s", objs[0].GetKind())
	}
	if objs[1].GetKind() != "ServiceAccount" {
		t.Errorf("expected second object to be ServiceAccount, got %s", objs[1].GetKind())
	}
	if objs[1].GetNamespace() != "ns1" {
		t.Errorf("expected namespace ns1, got %s", objs[1].GetNamespace())
	}
}

func TestParseManifests_SkipsEmptyDocuments(t *testing.T) {
	data := []byte(`---
---
apiVersion: v1
kind: Namespace
metadata:
  name: test
---
---
`)
	objs, err := parseManifests(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(objs) != 1 {
		t.Fatalf("expected 1 object, got %d", len(objs))
	}
}

func TestParseManifests_EmptyInput(t *testing.T) {
	objs, err := parseManifests([]byte(""))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(objs) != 0 {
		t.Fatalf("expected 0 objects, got %d", len(objs))
	}
}

func TestParseManifests_PreservesOrder(t *testing.T) {
	data := []byte(`---
apiVersion: v1
kind: Namespace
metadata:
  name: first
---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: second
  namespace: default
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: third
  namespace: default
`)
	objs, err := parseManifests(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(objs) != 3 {
		t.Fatalf("expected 3 objects, got %d", len(objs))
	}
	names := []string{objs[0].GetName(), objs[1].GetName(), objs[2].GetName()}
	expected := []string{"first", "second", "third"}
	for i, name := range names {
		if name != expected[i] {
			t.Errorf("object %d: expected name %s, got %s", i, expected[i], name)
		}
	}
}

func TestParseManifests_EmbeddedCRDs(t *testing.T) {
	objs, err := parseManifests(manifests.InstallCRD)
	if err != nil {
		t.Fatalf("parsing embedded CRD manifest: %v", err)
	}
	if len(objs) == 0 {
		t.Fatal("expected at least one CRD object")
	}
	for _, obj := range objs {
		if obj.GetKind() != "CustomResourceDefinition" {
			t.Errorf("expected kind CustomResourceDefinition, got %s", obj.GetKind())
		}
	}
}

func renderDefaultChart(t *testing.T) []byte {
	t.Helper()
	vals := buildHelmValues("v0.0.0-test", "", false, "", "", "", "", "")
	data, err := helmchart.Render(manifests.ChartFS, vals)
	if err != nil {
		t.Fatalf("rendering chart: %v", err)
	}
	return data
}

func TestRenderChart_DefaultValues(t *testing.T) {
	data := renderDefaultChart(t)
	objs, err := parseManifests(data)
	if err != nil {
		t.Fatalf("parsing rendered chart: %v", err)
	}
	if len(objs) == 0 {
		t.Fatal("expected at least one object from chart rendering")
	}
	kinds := make(map[string]bool)
	for _, obj := range objs {
		kinds[obj.GetKind()] = true
	}
	for _, expected := range []string{"Namespace", "ServiceAccount", "ClusterRole", "Deployment", "CronJob"} {
		if !kinds[expected] {
			t.Errorf("expected to find %s in rendered chart", expected)
		}
	}
}

func TestDisableChartCRDs(t *testing.T) {
	vals := disableChartCRDs(buildHelmValues("latest", "", false, "", "", "", "", ""))
	crds, ok := vals["crds"].(map[string]interface{})
	if !ok {
		t.Fatal("expected crds values to be present")
	}
	install, ok := crds["install"].(bool)
	if !ok {
		t.Fatal("expected crds.install to be a bool")
	}
	if install {
		t.Fatal("expected chart CRDs to be disabled")
	}
	image := vals["image"].(map[string]interface{})
	if image["tag"] != "latest" {
		t.Fatalf("expected image tag to be preserved, got %v", image["tag"])
	}
}

func TestRenderChart_ControllerOnlyExcludesCRDs(t *testing.T) {
	vals := disableChartCRDs(buildHelmValues("v0.0.0-test", "", false, "", "", "", "", ""))
	data, err := helmchart.Render(manifests.ChartFS, vals)
	if err != nil {
		t.Fatalf("rendering chart: %v", err)
	}
	objs, err := parseManifests(data)
	if err != nil {
		t.Fatalf("parsing rendered chart: %v", err)
	}
	kinds := make(map[string]bool)
	for _, obj := range objs {
		if obj.GetKind() == "CustomResourceDefinition" {
			t.Fatalf("expected controller-only chart render to exclude CRDs, found %s", obj.GetName())
		}
		kinds[obj.GetKind()] = true
	}
	for _, expected := range []string{"Namespace", "ServiceAccount", "ClusterRole", "Deployment", "CronJob"} {
		if !kinds[expected] {
			t.Errorf("expected to find %s in controller-only rendered chart", expected)
		}
	}
}

func TestRenderChart_VersionSubstitution(t *testing.T) {
	vals := buildHelmValues("v0.5.0", "", false, "", "", "", "", "")
	data, err := helmchart.Render(manifests.ChartFS, vals)
	if err != nil {
		t.Fatalf("rendering chart: %v", err)
	}
	if imageLatestRefRE.Match(data) {
		t.Error("expected all :latest image refs to be replaced")
	}
	if !bytes.Contains(data, []byte(":v0.5.0")) {
		t.Error("expected :v0.5.0 tags in rendered output")
	}
}

func TestRenderChart_ImageArgs(t *testing.T) {
	vals := buildHelmValues("v0.3.0", "", false, "", "", "", "", "")
	data, err := helmchart.Render(manifests.ChartFS, vals)
	if err != nil {
		t.Fatalf("rendering chart: %v", err)
	}
	controllerArgs := []string{
		"--version=v0.3.0",
		"--claude-code-image=ghcr.io/kelos-dev/claude-code",
		"--codex-image=ghcr.io/kelos-dev/codex",
		"--gemini-image=ghcr.io/kelos-dev/gemini",
		"--opencode-image=ghcr.io/kelos-dev/opencode",
		"--cursor-image=ghcr.io/kelos-dev/cursor",
		"--copilot-image=ghcr.io/kelos-dev/copilot",
		"--spawner-image=ghcr.io/kelos-dev/kelos-spawner",
		"--worker-runner-image=ghcr.io/kelos-dev/kelos-worker-runner",
		"--session-runtime-image=ghcr.io/kelos-dev/kelos-session-runtime",
		"--ghproxy-image=ghcr.io/kelos-dev/ghproxy",
	}
	for _, arg := range controllerArgs {
		if !bytes.Contains(data, []byte(arg)) {
			t.Errorf("expected rendered chart to contain %q", arg)
		}
	}
}

func TestRenderChart_ImagePullPolicy(t *testing.T) {
	vals := buildHelmValues("v0.1.0", "Always", false, "", "", "", "", "")
	data, err := helmchart.Render(manifests.ChartFS, vals)
	if err != nil {
		t.Fatalf("rendering chart: %v", err)
	}
	if !bytes.Contains(data, []byte("imagePullPolicy: Always")) {
		t.Error("expected imagePullPolicy: Always in rendered output")
	}
	for _, arg := range []string{
		"--claude-code-image-pull-policy=Always",
		"--codex-image-pull-policy=Always",
		"--gemini-image-pull-policy=Always",
		"--opencode-image-pull-policy=Always",
		"--spawner-image-pull-policy=Always",
		"--worker-runner-image-pull-policy=Always",
	} {
		if !bytes.Contains(data, []byte(arg)) {
			t.Errorf("expected %q in rendered output", arg)
		}
	}
}

func TestRenderChart_NoPullPolicyByDefault(t *testing.T) {
	vals := buildHelmValues("latest", "", false, "", "", "", "", "")
	data, err := helmchart.Render(manifests.ChartFS, vals)
	if err != nil {
		t.Fatalf("rendering chart: %v", err)
	}
	objs, err := parseManifests(data)
	if err != nil {
		t.Fatalf("parsing rendered chart: %v", err)
	}
	for _, obj := range objs {
		if obj.GetKind() == "CustomResourceDefinition" {
			continue
		}
		raw, _ := obj.MarshalJSON()
		if bytes.Contains(raw, []byte("imagePullPolicy")) {
			t.Errorf("expected no imagePullPolicy in %s/%s when not set", obj.GetKind(), obj.GetName())
		}
		if bytes.Contains(raw, []byte("-pull-policy=")) {
			t.Errorf("expected no -pull-policy args in %s/%s when not set", obj.GetKind(), obj.GetName())
		}
	}
}

func TestRenderChart_DisableHeartbeat(t *testing.T) {
	vals := buildHelmValues("latest", "", true, "", "", "", "", "")
	data, err := helmchart.Render(manifests.ChartFS, vals)
	if err != nil {
		t.Fatalf("rendering chart: %v", err)
	}
	objs, err := parseManifests(data)
	if err != nil {
		t.Fatalf("parsing rendered chart: %v", err)
	}
	for _, obj := range objs {
		if obj.GetKind() == "CronJob" && obj.GetName() == "kelos-telemetry" {
			t.Error("expected kelos-telemetry CronJob to be excluded")
		}
	}
	// Other resources should still be present.
	kinds := make(map[string]bool)
	for _, obj := range objs {
		kinds[obj.GetKind()] = true
	}
	for _, expected := range []string{"Namespace", "ServiceAccount", "Deployment"} {
		if !kinds[expected] {
			t.Errorf("expected %s to still be present after disabling heartbeat", expected)
		}
	}
}

func TestRenderChart_EnableHeartbeat(t *testing.T) {
	vals := buildHelmValues("latest", "", false, "", "", "", "", "")
	data, err := helmchart.Render(manifests.ChartFS, vals)
	if err != nil {
		t.Fatalf("rendering chart: %v", err)
	}
	if !bytes.Contains(data, []byte("kelos-telemetry")) {
		t.Error("expected kelos-telemetry CronJob to be present by default")
	}
}

func TestSpawnerRole_CanDeleteTasks(t *testing.T) {
	data := renderDefaultChart(t)
	objs, err := parseManifests(data)
	if err != nil {
		t.Fatalf("parsing rendered chart: %v", err)
	}

	var found bool
	for _, obj := range objs {
		if obj.GetKind() != "ClusterRole" || obj.GetName() != "kelos-spawner-role" {
			continue
		}
		found = true

		rules, ok, err := unstructured.NestedSlice(obj.Object, "rules")
		if err != nil || !ok {
			t.Fatal("expected rules in kelos-spawner-role")
		}

		var hasDeleteTasks bool
		for _, r := range rules {
			rule, ok := r.(map[string]interface{})
			if !ok {
				continue
			}
			resources, _, _ := unstructured.NestedStringSlice(rule, "resources")
			verbs, _, _ := unstructured.NestedStringSlice(rule, "verbs")

			var hasTasks, hasDelete bool
			for _, res := range resources {
				if res == "tasks" {
					hasTasks = true
				}
			}
			for _, v := range verbs {
				if v == "delete" {
					hasDelete = true
				}
			}
			if hasTasks && hasDelete {
				hasDeleteTasks = true
			}
		}
		if !hasDeleteTasks {
			t.Error("kelos-spawner-role must have delete permission on tasks resource")
		}
	}
	if !found {
		t.Fatal("kelos-spawner-role ClusterRole not found in rendered chart")
	}
}

func TestInstallCommand_SkipsConfigLoading(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"install",
		"--config", "/nonexistent/path/config.yaml",
		"--kubeconfig", "/nonexistent/path/kubeconfig",
	})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected install to fail with invalid kubeconfig")
	}
	if err.Error() == "loading config: open /nonexistent/path/config.yaml: no such file or directory" {
		t.Fatal("install should not fail on missing config file")
	}
	if !strings.Contains(err.Error(), "loading kubeconfig:") {
		t.Fatalf("expected kubeconfig loading error, got %v", err)
	}
}

func TestUninstallCommand_SkipsConfigLoading(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"uninstall",
		"--config", "/nonexistent/path/config.yaml",
		"--kubeconfig", "/nonexistent/path/kubeconfig",
	})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected uninstall to fail with invalid kubeconfig")
	}
	if err.Error() == "loading config: open /nonexistent/path/config.yaml: no such file or directory" {
		t.Fatal("uninstall should not fail on missing config file")
	}
	if !strings.Contains(err.Error(), "loading kubeconfig:") {
		t.Fatalf("expected kubeconfig loading error, got %v", err)
	}
}

func TestInstallCommand_RejectsExtraArgs(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"install", "extra-arg"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error when extra arguments are provided")
	}
}

func TestUninstallCommand_RejectsExtraArgs(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"uninstall", "extra-arg"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error when extra arguments are provided")
	}
}

func TestInstallCommand_ImagePullPolicyFlag(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"install", "--dry-run", "--image-pull-policy", "Always"})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(output, "imagePullPolicy: Always") {
		t.Errorf("expected imagePullPolicy: Always in output, got:\n%s", output[:min(len(output), 500)])
	}
}

func TestInstallCommand_StaticTokenArtifacts(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"install", "--dry-run",
		"--set", "consoleServer.enabled=true,consoleServer.secretName=console-auth,consoleServer.secureCookie=true",
		"--set", "consoleServer.artifacts.namespace=team-a,consoleServer.artifacts.claimName=private-pages",
	})
	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
	})
	for _, want := range []string{"--token-file=/var/run/secrets/kelos-console/token", "secretName: console-auth", "--secure-cookie", "--artifact-namespace=team-a", `claimName: "private-pages"`} {
		if !strings.Contains(output, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(output, "oauth2-proxy") {
		t.Fatal("static Console installed an auth proxy")
	}
}

func TestInstallCommand_DryRunOmitsCRDs(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"install", "--dry-run"})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	objs, err := parseManifests([]byte(output))
	if err != nil {
		t.Fatalf("parsing dry-run output: %v", err)
	}

	for _, obj := range objs {
		if obj.GetKind() == "CustomResourceDefinition" {
			t.Fatalf("expected dry-run output to omit CRDs, got %s", obj.GetName())
		}
	}
}

func TestInstallCommand_BundledAgora(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"install", "--dry-run", "-f", "-", "--version", "v1.2.3"})
	cmd.SetIn(strings.NewReader(`agora:
  enabled: true
  provisioningSecretName: mail-provisioner
  bundled:
    enabled: true
    claimName: mail-data
    tlsSecretName: mail-tls
`))
	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
	})
	for _, want := range []string{
		"--agora-url=https://kelos-agora.kelos-system.svc", "image: ghcr.io/kelos-dev/agora@sha256:",
		`claimName: "mail-data"`, `secretName: "mail-tls"`, `name: "mail-provisioner"`,
	} {
		if !strings.Contains(output, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestInstallCommand_VersionFlag(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"install", "--dry-run", "--version", "v0.5.0"})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if imageLatestRefRE.MatchString(output) {
		t.Errorf("expected all :latest image refs to be replaced, got:\n%s", output[:min(len(output), 500)])
	}
	if !strings.Contains(output, ":v0.5.0") {
		t.Errorf("expected :v0.5.0 tags in output, got:\n%s", output[:min(len(output), 500)])
	}
}

func TestInstallCommand_ValuesFileFlag(t *testing.T) {
	dir := t.TempDir()
	valuesPath := filepath.Join(dir, "values.yaml")
	values := `webhookServer:
  sources:
    github:
      enabled: true
      secretName: github-webhook-secret
`
	if err := os.WriteFile(valuesPath, []byte(values), 0o644); err != nil {
		t.Fatalf("writing values file: %v", err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{"install", "--dry-run", "--values", valuesPath})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(output, "name: kelos-webhook-github") {
		t.Fatalf("expected webhook deployment in output, got:\n%s", output[:min(len(output), 500)])
	}
	if !strings.Contains(output, "name: github-webhook-secret") {
		t.Fatalf("expected webhook secret name from values file in output, got:\n%s", output[:min(len(output), 500)])
	}
}

func TestInstallCommand_ValuesFromStdin(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetIn(strings.NewReader(`webhookServer:
  sources:
    github:
      enabled: true
      secretName: stdin-webhook-secret
`))
	cmd.SetArgs([]string{"install", "--dry-run", "--values", "-"})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(output, "name: kelos-webhook-github") {
		t.Fatalf("expected webhook deployment in output, got:\n%s", output[:min(len(output), 500)])
	}
	if !strings.Contains(output, "name: stdin-webhook-secret") {
		t.Fatalf("expected webhook secret name from stdin values in output, got:\n%s", output[:min(len(output), 500)])
	}
}

func TestInstallCommand_SetFileFlag(t *testing.T) {
	dir := t.TempDir()
	secretPath := filepath.Join(dir, "secret-name.txt")
	if err := os.WriteFile(secretPath, []byte("file-webhook-secret"), 0o644); err != nil {
		t.Fatalf("writing set-file input: %v", err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"install",
		"--dry-run",
		"--set", "webhookServer.sources.github.enabled=true",
		"--set-file", "webhookServer.sources.github.secretName=" + secretPath,
	})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(output, "name: kelos-webhook-github") {
		t.Fatalf("expected webhook deployment in output, got:\n%s", output[:min(len(output), 500)])
	}
	if !strings.Contains(output, "name: file-webhook-secret") {
		t.Fatalf("expected webhook secret name from --set-file in output, got:\n%s", output[:min(len(output), 500)])
	}
}

func TestInstallCommand_SetOverridesCompatibilityFlag(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"install",
		"--dry-run",
		"--image-pull-policy", "Always",
		"--set", "image.pullPolicy=Never",
	})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(output, "imagePullPolicy: Never") {
		t.Fatalf("expected --set to override compatibility flag, got:\n%s", output[:min(len(output), 500)])
	}
	if strings.Contains(output, "imagePullPolicy: Always") {
		t.Fatalf("did not expect compatibility flag value to win, got:\n%s", output[:min(len(output), 500)])
	}
}

func TestInstallCommand_DisableHeartbeatFlag(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"install", "--dry-run", "--disable-heartbeat"})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if strings.Contains(output, "kelos-telemetry") {
		t.Error("expected kelos-telemetry CronJob to be excluded from output")
	}
}

func TestInstallCommand_SpawnerResourceRequestsFlag(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"install", "--dry-run", "--spawner-resource-requests", "cpu=250m,memory=512Mi"})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(output, "--spawner-resource-requests=cpu=250m,memory=512Mi") {
		t.Errorf("expected --spawner-resource-requests arg in output")
	}
}

func TestInstallCommand_SpawnerResourceLimitsFlag(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"install", "--dry-run", "--spawner-resource-limits", "cpu=1,memory=1Gi"})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(output, "--spawner-resource-limits=cpu=1,memory=1Gi") {
		t.Errorf("expected --spawner-resource-limits arg in output")
	}
}

func TestInstallCommand_NoSpawnerResourcesByDefault(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"install", "--dry-run"})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if strings.Contains(output, "--spawner-resource-requests") {
		t.Error("expected no --spawner-resource-requests when not set")
	}
	if strings.Contains(output, "--spawner-resource-limits") {
		t.Error("expected no --spawner-resource-limits when not set")
	}
}

func TestInstallCommand_GHProxyCacheTTLFlag(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"install", "--dry-run", "--ghproxy-cache-ttl", "30s"})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(output, "--ghproxy-cache-ttl=30s") {
		t.Errorf("expected --ghproxy-cache-ttl=30s arg in output")
	}
}

func TestInstallCommand_NoGHProxyCacheTTLByDefault(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"install", "--dry-run"})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if strings.Contains(output, "--ghproxy-cache-ttl") {
		t.Error("expected no --ghproxy-cache-ttl when not set")
	}
}

func TestInstallCommand_ControllerResourceRequestsFlag(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"install", "--dry-run", "--controller-resource-requests", "cpu=10m,memory=64Mi"})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(output, "cpu: 10m") {
		t.Errorf("expected cpu: 10m in output")
	}
	if !strings.Contains(output, "memory: 64Mi") {
		t.Errorf("expected memory: 64Mi in output")
	}
}

func TestInstallCommand_ControllerResourceLimitsFlag(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"install", "--dry-run", "--controller-resource-limits", "cpu=500m,memory=128Mi"})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(output, "cpu: 500m") {
		t.Errorf("expected cpu: 500m in output")
	}
	if !strings.Contains(output, "memory: 128Mi") {
		t.Errorf("expected memory: 128Mi in output")
	}
}

func TestInstallCommand_NoControllerResourcesByDefault(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"install", "--dry-run"})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	// Extract only the Deployment document so we don't match resources from
	// the telemetry CronJob (which legitimately contains cpu: 10m / memory: 64Mi).
	deployment := extractYAMLDocument(t, []byte(output), "kind: Deployment")

	// Verify neither old limit defaults nor old request defaults are rendered.
	for _, needle := range []string{"cpu: 500m", "memory: 128Mi", "cpu: 10m", "memory: 64Mi"} {
		if strings.Contains(deployment, needle) {
			t.Errorf("expected no hardcoded %s in controller Deployment when resources not set", needle)
		}
	}
}

func TestRenderChart_ControllerResources(t *testing.T) {
	vals := buildHelmValues("latest", "", false, "", "", "cpu=100m,memory=256Mi", "cpu=1,memory=512Mi", "")
	data, err := helmchart.Render(manifests.ChartFS, vals)
	if err != nil {
		t.Fatalf("rendering chart: %v", err)
	}
	if !bytes.Contains(data, []byte("cpu: 100m")) {
		t.Error("expected cpu: 100m in rendered output for controller requests")
	}
	if !bytes.Contains(data, []byte("memory: 256Mi")) {
		t.Error("expected memory: 256Mi in rendered output for controller requests")
	}
	if !bytes.Contains(data, []byte("cpu: 1\n")) {
		t.Error("expected cpu: 1 in rendered output for controller limits")
	}
	if !bytes.Contains(data, []byte("memory: 512Mi")) {
		t.Error("expected memory: 512Mi in rendered output for controller limits")
	}
}

func TestRenderChart_NoControllerResourcesByDefault(t *testing.T) {
	vals := buildHelmValues("latest", "", false, "", "", "", "", "")
	data, err := helmchart.Render(manifests.ChartFS, vals)
	if err != nil {
		t.Fatalf("rendering chart: %v", err)
	}
	// Extract only the Deployment document so we don't match resources from
	// the telemetry CronJob (which legitimately contains cpu: 10m / memory: 64Mi).
	deployment := extractYAMLDocument(t, data, "kind: Deployment")

	// Verify neither old limit defaults nor old request defaults are rendered.
	for _, needle := range []string{"cpu: 500m", "memory: 128Mi", "cpu: 10m", "memory: 64Mi"} {
		if strings.Contains(deployment, needle) {
			t.Errorf("expected no hardcoded %s in controller Deployment when resources not set", needle)
		}
	}
}

func TestRenderChart_SpawnerResources(t *testing.T) {
	vals := buildHelmValues("latest", "", false, "cpu=250m,memory=512Mi", "cpu=1,memory=1Gi", "", "", "")
	data, err := helmchart.Render(manifests.ChartFS, vals)
	if err != nil {
		t.Fatalf("rendering chart: %v", err)
	}
	if !bytes.Contains(data, []byte("--spawner-resource-requests=cpu=250m,memory=512Mi")) {
		t.Error("expected --spawner-resource-requests in rendered output")
	}
	if !bytes.Contains(data, []byte("--spawner-resource-limits=cpu=1,memory=1Gi")) {
		t.Error("expected --spawner-resource-limits in rendered output")
	}
}

func TestRenderChart_NoSpawnerResourcesByDefault(t *testing.T) {
	vals := buildHelmValues("latest", "", false, "", "", "", "", "")
	data, err := helmchart.Render(manifests.ChartFS, vals)
	if err != nil {
		t.Fatalf("rendering chart: %v", err)
	}
	if bytes.Contains(data, []byte("spawner-resource-requests")) {
		t.Error("expected no spawner-resource-requests when not set")
	}
	if bytes.Contains(data, []byte("spawner-resource-limits")) {
		t.Error("expected no spawner-resource-limits when not set")
	}
}

func TestVersionCommand(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"version"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("version command failed: %v", err)
	}
}

// kelosListKinds maps kelos GVRs to their list kinds for the fake dynamic client.
var kelosListKinds = map[schema.GroupVersionResource]string{
	{Group: "kelos.dev", Version: "v1alpha2", Resource: "tasks"}:           "TaskList",
	{Group: "kelos.dev", Version: "v1alpha2", Resource: "taskpipelines"}:   "TaskPipelineList",
	{Group: "kelos.dev", Version: "v1alpha2", Resource: "taskspawners"}:    "TaskSpawnerList",
	{Group: "kelos.dev", Version: "v1alpha2", Resource: "sessionspawners"}: "SessionSpawnerList",
	{Group: "kelos.dev", Version: "v1alpha2", Resource: "sessions"}:        "SessionList",
	{Group: "kelos.dev", Version: "v1alpha2", Resource: "workspaces"}:      "WorkspaceList",
	{Group: "kelos.dev", Version: "v1alpha2", Resource: "agentconfigs"}:    "AgentConfigList",
}

func TestRequireCertManager(t *testing.T) {
	tests := []struct {
		name      string
		resources []*metav1.APIResourceList
		wantErr   bool
	}{
		{
			name: "present",
			resources: []*metav1.APIResourceList{{
				GroupVersion: "cert-manager.io/v1",
				APIResources: []metav1.APIResource{
					{Name: "issuers", Kind: "Issuer"},
					{Name: "certificates", Kind: "Certificate"},
				},
			}},
			wantErr: false,
		},
		{
			name:      "absent",
			resources: nil,
			wantErr:   true,
		},
		{
			name: "partial without Certificate",
			resources: []*metav1.APIResourceList{{
				GroupVersion: "cert-manager.io/v1",
				APIResources: []metav1.APIResource{{Name: "issuers", Kind: "Issuer"}},
			}},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dc := &fakediscovery.FakeDiscovery{Fake: &clienttesting.Fake{Resources: tc.resources}}
			err := requireCertManager(dc)
			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestInstallReadinessPredicates(t *testing.T) {
	currentCA := testCertificatePEM(t, 1)
	encodedCurrentCA := base64.StdEncoding.EncodeToString(currentCA)
	secret := &unstructured.Unstructured{Object: map[string]interface{}{
		"data": map[string]interface{}{"tls.crt": "crt", "tls.key": "key", "ca.crt": encodedCurrentCA},
	}}
	if !secretHasTLSData(secret) {
		t.Fatal("expected TLS secret data to be ready")
	}
	caBundle, ok := webhookCertificateCABundle(secret)
	if !ok || caBundle != encodedCurrentCA {
		t.Fatalf("expected current certificate CA bundle, got %q, %t", caBundle, ok)
	}

	deploy := &unstructured.Unstructured{Object: map[string]interface{}{}}
	_ = unstructured.SetNestedSlice(deploy.Object, []interface{}{
		map[string]interface{}{"type": "Available", "status": "True"},
	}, "status", "conditions")
	if !deploymentAvailable(deploy) {
		t.Fatal("expected deployment to be available")
	}

	endpointSlice := &unstructured.Unstructured{Object: map[string]interface{}{}}
	_ = unstructured.SetNestedSlice(endpointSlice.Object, []interface{}{
		map[string]interface{}{"port": int64(9443)},
	}, "ports")
	_ = unstructured.SetNestedSlice(endpointSlice.Object, []interface{}{
		map[string]interface{}{
			"addresses":  []interface{}{"127.0.0.1"},
			"conditions": map[string]interface{}{"ready": true},
		},
	}, "endpoints")
	if !endpointSlicesReady(&unstructured.UnstructuredList{Items: []unstructured.Unstructured{*endpointSlice}}) {
		t.Fatal("expected endpoint slices to be ready")
	}
	unreadyEndpointSlice := endpointSlice.DeepCopy()
	_ = unstructured.SetNestedSlice(unreadyEndpointSlice.Object, []interface{}{
		map[string]interface{}{
			"addresses":  []interface{}{"127.0.0.1"},
			"conditions": map[string]interface{}{"ready": false},
		},
	}, "endpoints")
	if endpointSlicesReady(&unstructured.UnstructuredList{Items: []unstructured.Unstructured{*unreadyEndpointSlice}}) {
		t.Fatal("expected endpoint slices without ready endpoints to be rejected")
	}

	crd := &unstructured.Unstructured{Object: map[string]interface{}{}}
	_ = unstructured.SetNestedField(crd.Object, "Webhook", "spec", "conversion", "strategy")
	_ = unstructured.SetNestedField(crd.Object, encodedCurrentCA, "spec", "conversion", "webhook", "clientConfig", "caBundle")
	if !crdConversionCABundleMatches(crd, caBundle) {
		t.Fatal("expected CRD conversion CA bundle to match current certificate CA")
	}
	staleCA := testCertificatePEM(t, 2)
	_ = unstructured.SetNestedField(crd.Object, base64.StdEncoding.EncodeToString(staleCA), "spec", "conversion", "webhook", "clientConfig", "caBundle")
	if crdConversionCABundleMatches(crd, caBundle) {
		t.Fatal("expected stale CRD conversion CA bundle to be rejected")
	}
}

func TestCRDConversionCABundleMatchesRotationBundle(t *testing.T) {
	currentCA := testCertificatePEM(t, 1)
	staleCA := testCertificatePEM(t, 2)
	rotationBundle := append(append([]byte{}, staleCA...), currentCA...)
	expectedCABundle := base64.StdEncoding.EncodeToString(currentCA)

	crd := &unstructured.Unstructured{Object: map[string]interface{}{}}
	_ = unstructured.SetNestedField(crd.Object, "Webhook", "spec", "conversion", "strategy")
	_ = unstructured.SetNestedField(crd.Object, base64.StdEncoding.EncodeToString(rotationBundle), "spec", "conversion", "webhook", "clientConfig", "caBundle")

	if !crdConversionCABundleMatches(crd, expectedCABundle) {
		t.Fatal("expected rotation bundle containing the current CA to match")
	}

	requiredChainCA := testCertificatePEM(t, 3)
	requiredChain := append(append([]byte{}, currentCA...), requiredChainCA...)
	if crdConversionCABundleMatches(crd, base64.StdEncoding.EncodeToString(requiredChain)) {
		t.Fatal("expected bundle missing a required chain certificate to be rejected")
	}
	completeRotationBundle := append(append([]byte{}, rotationBundle...), requiredChainCA...)
	_ = unstructured.SetNestedField(crd.Object, base64.StdEncoding.EncodeToString(completeRotationBundle), "spec", "conversion", "webhook", "clientConfig", "caBundle")
	if !crdConversionCABundleMatches(crd, base64.StdEncoding.EncodeToString(requiredChain)) {
		t.Fatal("expected bundle containing every required chain certificate to match")
	}

	nonCertificateBlock := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("not a key")})
	malformedBundle := append(append([]byte{}, rotationBundle...), nonCertificateBlock...)
	_ = unstructured.SetNestedField(crd.Object, base64.StdEncoding.EncodeToString(malformedBundle), "spec", "conversion", "webhook", "clientConfig", "caBundle")
	if crdConversionCABundleMatches(crd, expectedCABundle) {
		t.Fatal("expected bundle containing a non-certificate PEM block to be rejected")
	}

	rawBundleCRD := &unstructured.Unstructured{Object: map[string]interface{}{
		"spec": map[string]interface{}{
			"conversion": map[string]interface{}{
				"strategy": "Webhook",
				"webhook": map[string]interface{}{
					"clientConfig": map[string]interface{}{"caBundle": rotationBundle},
				},
			},
		},
	}}
	if !crdConversionCABundleMatches(rawBundleCRD, expectedCABundle) {
		t.Fatal("expected raw PEM rotation bundle containing the current CA to match")
	}

	if crdConversionCABundleMatches(rawBundleCRD, base64.StdEncoding.EncodeToString([]byte("not a certificate"))) {
		t.Fatal("expected malformed current CA bundle to be rejected")
	}
}

func testCertificatePEM(t *testing.T, serialNumber int64) []byte {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generating test certificate key: %v", err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(serialNumber)}
	certificate, err := x509.CreateCertificate(rand.Reader, template, template, publicKey, privateKey)
	if err != nil {
		t.Fatalf("creating test certificate: %v", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate})
}

func TestKelosCRDsExist(t *testing.T) {
	scheme := runtime.NewScheme()
	emptyClient := dynamicfake.NewSimpleDynamicClient(scheme)
	exists, err := kelosCRDsExist(context.Background(), emptyClient)
	if err != nil {
		t.Fatalf("kelosCRDsExist() error = %v", err)
	}
	if exists {
		t.Fatal("expected no Kelos CRDs in empty client")
	}
	missing, err := missingKelosCRDNames(context.Background(), emptyClient)
	if err != nil {
		t.Fatalf("missingKelosCRDNames() empty error = %v", err)
	}
	if len(missing) != len(kelosCRDNames) {
		t.Fatalf("expected all Kelos CRDs to be missing, got %v", missing)
	}

	partialClient := dynamicfake.NewSimpleDynamicClient(scheme, kelosCRD("tasks.kelos.dev"))
	exists, err = kelosCRDsExist(context.Background(), partialClient)
	if err != nil {
		t.Fatalf("kelosCRDsExist() partial error = %v", err)
	}
	if !exists {
		t.Fatal("expected partial Kelos CRD set to be treated as an upgrade")
	}
	missing, err = missingKelosCRDNames(context.Background(), partialClient)
	if err != nil {
		t.Fatalf("missingKelosCRDNames() partial error = %v", err)
	}
	if len(missing) != len(kelosCRDNames)-1 {
		t.Fatalf("expected all but one Kelos CRD to be missing, got %v", missing)
	}
	for _, name := range missing {
		if name == "tasks.kelos.dev" {
			t.Fatalf("existing CRD %q should not be reported missing", name)
		}
	}

	var crds []runtime.Object
	for _, name := range kelosCRDNames {
		crds = append(crds, kelosCRD(name))
	}
	client := dynamicfake.NewSimpleDynamicClient(scheme, crds...)
	exists, err = kelosCRDsExist(context.Background(), client)
	if err != nil {
		t.Fatalf("kelosCRDsExist() error = %v", err)
	}
	if !exists {
		t.Fatal("expected complete Kelos CRD set to be detected")
	}
	missing, err = missingKelosCRDNames(context.Background(), client)
	if err != nil {
		t.Fatalf("missingKelosCRDNames() complete error = %v", err)
	}
	if len(missing) != 0 {
		t.Fatalf("expected no missing Kelos CRDs, got %v", missing)
	}
}

func TestKelosCRDNameSets(t *testing.T) {
	definitions, err := parseKelosCRDDefinitions(manifests.InstallCRD)
	if err != nil {
		t.Fatalf("parseKelosCRDDefinitions() error = %v", err)
	}
	if names := conversionCRDNames(definitions); len(names) != 0 {
		t.Fatalf("expected no active conversion CRDs, got %v", names)
	}
	for _, definition := range definitions {
		name := definition.name
		if !slices.Contains(kelosCRDNames, name) {
			t.Fatalf("expected %s to be staged during install upgrades", name)
		}
	}
}

func kelosCRD(name string) *unstructured.Unstructured {
	crd := &unstructured.Unstructured{}
	crd.SetGroupVersionKind(schema.GroupVersionKind{Group: "apiextensions.k8s.io", Version: "v1", Kind: "CustomResourceDefinition"})
	crd.SetName(name)
	return crd
}

func TestDeleteAllCustomResources_NoResources(t *testing.T) {
	scheme := runtime.NewScheme()
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, kelosListKinds)
	if err := deleteAllCustomResources(context.Background(), client); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDeleteAllCustomResources_DeletesExistingResources(t *testing.T) {
	scheme := runtime.NewScheme()

	task := &unstructured.Unstructured{}
	task.SetGroupVersionKind(schema.GroupVersionKind{
		Group: "kelos.dev", Version: "v1alpha2", Kind: "Task",
	})
	task.SetName("my-task")
	task.SetNamespace("default")

	workspace := &unstructured.Unstructured{}
	workspace.SetGroupVersionKind(schema.GroupVersionKind{
		Group: "kelos.dev", Version: "v1alpha2", Kind: "Workspace",
	})
	workspace.SetName("my-workspace")
	workspace.SetNamespace("default")

	session := &unstructured.Unstructured{}
	session.SetGroupVersionKind(schema.GroupVersionKind{
		Group: "kelos.dev", Version: "v1alpha2", Kind: "Session",
	})
	session.SetName("my-session")
	session.SetNamespace("default")

	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, kelosListKinds, task, workspace, session)
	if err := deleteAllCustomResources(context.Background(), client); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify resources were deleted
	taskGVR := schema.GroupVersionResource{Group: "kelos.dev", Version: "v1alpha2", Resource: "tasks"}
	list, err := client.Resource(taskGVR).Namespace("default").List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatalf("unexpected error listing tasks: %v", err)
	}
	if len(list.Items) != 0 {
		t.Errorf("expected 0 tasks, got %d", len(list.Items))
	}

	wsGVR := schema.GroupVersionResource{Group: "kelos.dev", Version: "v1alpha2", Resource: "workspaces"}
	list, err = client.Resource(wsGVR).Namespace("default").List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatalf("unexpected error listing workspaces: %v", err)
	}
	if len(list.Items) != 0 {
		t.Errorf("expected 0 workspaces, got %d", len(list.Items))
	}

	sessionGVR := schema.GroupVersionResource{Group: "kelos.dev", Version: "v1alpha2", Resource: "sessions"}
	list, err = client.Resource(sessionGVR).Namespace("default").List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatalf("unexpected error listing sessions: %v", err)
	}
	if len(list.Items) != 0 {
		t.Errorf("expected 0 sessions, got %d", len(list.Items))
	}
}

func TestDeleteConsoleServerRBACAcrossNamespaces(t *testing.T) {
	scheme := runtime.NewScheme()
	membership := func(name, namespace, label, role string) *unstructured.Unstructured {
		binding := rbacObject("RoleBinding", name, namespace)
		if label != "" {
			binding.SetLabels(map[string]string{"kelos.dev/console-membership": label})
		}
		binding.Object["roleRef"] = map[string]interface{}{"apiGroup": "rbac.authorization.k8s.io", "kind": "ClusterRole", "name": role}
		binding.Object["subjects"] = []interface{}{map[string]interface{}{"apiGroup": "rbac.authorization.k8s.io", "kind": "User", "name": "oidc:bob"}}
		return binding
	}
	artifactRole := rbacObject("Role", "kelos-console-artifacts", "team-a")
	artifactBinding := rbacObject("RoleBinding", "kelos-console-artifacts", "team-a")
	for _, obj := range []*unstructured.Unstructured{artifactRole, artifactBinding} {
		obj.SetLabels(map[string]string{"kelos.dev/console-artifacts": "true"})
	}
	objects := []runtime.Object{
		artifactRole,
		artifactBinding,
		membership("kelos-console-member-admin", "team-a", "true", "kelos-console-admin"),
		membership("kelos-console-member-user", "team-b", "true", "kelos-console-user"),
		membership("kelos-console-member-external", "team-a", "", "kelos-console-admin"),
		membership("kelos-console-member-detached", "team-b", "false", "kelos-console-user"),
		membership("bootstrap-admin", "team-a", "", "kelos-console-admin"),
		rbacObject("ClusterRole", "kelos-console-server-role", ""),
		rbacObject("ClusterRole", "kelos-console-user", ""),
		rbacObject("ClusterRole", "kelos-console-admin", ""),
		rbacObject("ClusterRoleBinding", "kelos-console-server-rolebinding", ""),
		rbacObject("Role", "kelos-console-web-push", "console-notifications"),
		rbacObject("RoleBinding", "kelos-console-web-push", "console-notifications"),
		rbacObject("Role", "kelos-console-server-role", "team-a"),
		rbacObject("RoleBinding", "kelos-console-server-rolebinding", "team-a"),
		rbacObject("ClusterRole", "kelos-session-server-role", ""),
		rbacObject("ClusterRoleBinding", "kelos-session-server-rolebinding", ""),
		rbacObject("Role", "kelos-session-server-role", "team-b"),
		rbacObject("RoleBinding", "kelos-session-server-rolebinding", "team-b"),
		rbacObject("ClusterRole", "unrelated-cluster-role", ""),
		rbacObject("ClusterRoleBinding", "unrelated-cluster-rolebinding", ""),
		rbacObject("Role", "unrelated-role", "team-a"),
		rbacObject("RoleBinding", "unrelated-rolebinding", "team-a"),
	}
	listKinds := map[schema.GroupVersionResource]string{
		clusterRoleGVR:        "ClusterRoleList",
		clusterRoleBindingGVR: "ClusterRoleBindingList",
		roleGVR:               "RoleList",
		roleBindingGVR:        "RoleBindingList",
	}
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, listKinds, objects...)
	if err := deleteConsoleServerRBAC(context.Background(), client); err != nil {
		t.Fatalf("deleteConsoleServerRBAC() error = %v", err)
	}

	for _, resource := range []struct {
		gvr       schema.GroupVersionResource
		name      string
		namespace string
	}{
		{gvr: roleBindingGVR, name: "kelos-console-member-admin", namespace: "team-a"},
		{gvr: roleBindingGVR, name: "kelos-console-member-user", namespace: "team-b"},
		{gvr: clusterRoleGVR, name: "kelos-console-server-role"},
		{gvr: clusterRoleGVR, name: "kelos-console-user"},
		{gvr: clusterRoleGVR, name: "kelos-console-admin"},
		{gvr: clusterRoleBindingGVR, name: "kelos-console-server-rolebinding"},
		{gvr: roleGVR, name: "kelos-console-artifacts", namespace: "team-a"},
		{gvr: roleBindingGVR, name: "kelos-console-artifacts", namespace: "team-a"},
		{gvr: roleGVR, name: "kelos-console-web-push", namespace: "console-notifications"},
		{gvr: roleBindingGVR, name: "kelos-console-web-push", namespace: "console-notifications"},
		{gvr: roleGVR, name: "kelos-console-server-role", namespace: "team-a"},
		{gvr: roleBindingGVR, name: "kelos-console-server-rolebinding", namespace: "team-a"},
		{gvr: clusterRoleGVR, name: "kelos-session-server-role"},
		{gvr: clusterRoleBindingGVR, name: "kelos-session-server-rolebinding"},
		{gvr: roleGVR, name: "kelos-session-server-role", namespace: "team-b"},
		{gvr: roleBindingGVR, name: "kelos-session-server-rolebinding", namespace: "team-b"},
	} {
		var err error
		if resource.namespace == "" {
			_, err = client.Resource(resource.gvr).Get(context.Background(), resource.name, metav1.GetOptions{})
		} else {
			_, err = client.Resource(resource.gvr).Namespace(resource.namespace).Get(context.Background(), resource.name, metav1.GetOptions{})
		}
		if !apierrors.IsNotFound(err) {
			t.Fatalf("%s still exists: %v", resource.name, err)
		}
	}
	if err := deleteConsoleServerRBAC(t.Context(), client); err != nil {
		t.Fatalf("repeated RBAC cleanup: %v", err)
	}
	if _, err := client.Resource(clusterRoleGVR).Get(context.Background(), "unrelated-cluster-role", metav1.GetOptions{}); err != nil {
		t.Fatalf("unrelated ClusterRole was removed: %v", err)
	}
	if _, err := client.Resource(clusterRoleBindingGVR).Get(context.Background(), "unrelated-cluster-rolebinding", metav1.GetOptions{}); err != nil {
		t.Fatalf("unrelated ClusterRoleBinding was removed: %v", err)
	}
	if _, err := client.Resource(roleGVR).Namespace("team-a").Get(context.Background(), "unrelated-role", metav1.GetOptions{}); err != nil {
		t.Fatalf("unrelated Role was removed: %v", err)
	}
	if _, err := client.Resource(roleBindingGVR).Namespace("team-a").Get(context.Background(), "unrelated-rolebinding", metav1.GetOptions{}); err != nil {
		t.Fatalf("unrelated RoleBinding was removed: %v", err)
	}
	for _, external := range []struct{ name, namespace string }{
		{"kelos-console-member-external", "team-a"},
		{"kelos-console-member-detached", "team-b"},
		{"bootstrap-admin", "team-a"},
	} {
		if _, err := client.Resource(roleBindingGVR).Namespace(external.namespace).Get(t.Context(), external.name, metav1.GetOptions{}); err != nil {
			t.Fatalf("external RoleBinding %s/%s was removed: %v", external.namespace, external.name, err)
		}
	}
}

func rbacObject(kind, name, namespace string) *unstructured.Unstructured {
	object := &unstructured.Unstructured{}
	object.SetGroupVersionKind(schema.GroupVersionKind{Group: "rbac.authorization.k8s.io", Version: "v1", Kind: kind})
	object.SetName(name)
	object.SetNamespace(namespace)
	return object
}

func TestDeleteAllCustomResources_SkipsAlreadyDeletingResources(t *testing.T) {
	scheme := runtime.NewScheme()

	now := metav1.Now()
	task := &unstructured.Unstructured{}
	task.SetGroupVersionKind(schema.GroupVersionKind{
		Group: "kelos.dev", Version: "v1alpha2", Kind: "Task",
	})
	task.SetName("deleting-task")
	task.SetNamespace("default")
	task.SetDeletionTimestamp(&now)
	task.SetFinalizers([]string{"kelos.dev/finalizer"})

	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, kelosListKinds, task)

	if err := deleteAllCustomResources(context.Background(), client); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Resource should still exist because it was already deleting (has deletionTimestamp)
	// and we skip those
	taskGVR := schema.GroupVersionResource{Group: "kelos.dev", Version: "v1alpha2", Resource: "tasks"}
	list, err := client.Resource(taskGVR).Namespace("default").List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatalf("unexpected error listing tasks: %v", err)
	}
	if len(list.Items) != 1 {
		t.Errorf("expected 1 task (still deleting), got %d", len(list.Items))
	}
}

func TestWaitForCustomResourceDeletion_AlreadyEmpty(t *testing.T) {
	scheme := runtime.NewScheme()
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, kelosListKinds)

	if err := waitForCustomResourceDeletion(context.Background(), client); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWaitForCustomResourceDeletion_RespectsContextCancellation(t *testing.T) {
	scheme := runtime.NewScheme()

	task := &unstructured.Unstructured{}
	task.SetGroupVersionKind(schema.GroupVersionKind{
		Group: "kelos.dev", Version: "v1alpha2", Kind: "Task",
	})
	task.SetName("stuck-task")
	task.SetNamespace("default")

	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, kelosListKinds, task)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	err := waitForCustomResourceDeletion(ctx, client)
	if err == nil {
		t.Fatal("expected error from cancelled context")
	}
}

func TestBuildHelmValues(t *testing.T) {
	tests := []struct {
		name                       string
		version                    string
		pullPolicy                 string
		disableHeartbeat           bool
		spawnerResourceRequests    string
		spawnerResourceLimits      string
		controllerResourceRequests string
		controllerResourceLimits   string
		checkFn                    func(t *testing.T, vals map[string]interface{})
	}{
		{
			name:    "default values",
			version: "latest",
			checkFn: func(t *testing.T, vals map[string]interface{}) {
				img := vals["image"].(map[string]interface{})
				if img["tag"] != "latest" {
					t.Errorf("expected tag latest, got %v", img["tag"])
				}
				if _, ok := img["pullPolicy"]; ok {
					t.Error("expected no pullPolicy when empty")
				}
				if _, ok := vals["telemetry"]; ok {
					t.Error("expected no telemetry key when not disabled")
				}
				if _, ok := vals["spawner"]; ok {
					t.Error("expected no spawner key when empty")
				}
				if _, ok := vals["controller"]; ok {
					t.Error("expected no controller key when empty")
				}
			},
		},
		{
			name:       "with pull policy",
			version:    "v1.0.0",
			pullPolicy: "Never",
			checkFn: func(t *testing.T, vals map[string]interface{}) {
				img := vals["image"].(map[string]interface{})
				if img["pullPolicy"] != "Never" {
					t.Errorf("expected pullPolicy Never, got %v", img["pullPolicy"])
				}
			},
		},
		{
			name:             "disable heartbeat",
			version:          "latest",
			disableHeartbeat: true,
			checkFn: func(t *testing.T, vals map[string]interface{}) {
				tel := vals["telemetry"].(map[string]interface{})
				if tel["enabled"] != false {
					t.Errorf("expected telemetry.enabled=false, got %v", tel["enabled"])
				}
			},
		},
		{
			name:                    "with spawner resource requests",
			version:                 "latest",
			spawnerResourceRequests: "cpu=250m,memory=512Mi",
			checkFn: func(t *testing.T, vals map[string]interface{}) {
				spawner := vals["spawner"].(map[string]interface{})
				res := spawner["resources"].(map[string]interface{})
				if res["requests"] != "cpu=250m,memory=512Mi" {
					t.Errorf("expected spawner.resources.requests=cpu=250m,memory=512Mi, got %v", res["requests"])
				}
			},
		},
		{
			name:                  "with spawner resource limits",
			version:               "latest",
			spawnerResourceLimits: "cpu=1,memory=1Gi",
			checkFn: func(t *testing.T, vals map[string]interface{}) {
				spawner := vals["spawner"].(map[string]interface{})
				res := spawner["resources"].(map[string]interface{})
				if res["limits"] != "cpu=1,memory=1Gi" {
					t.Errorf("expected spawner.resources.limits=cpu=1,memory=1Gi, got %v", res["limits"])
				}
			},
		},
		{
			name:                       "with controller resource requests",
			version:                    "latest",
			controllerResourceRequests: "cpu=10m,memory=64Mi",
			checkFn: func(t *testing.T, vals map[string]interface{}) {
				ctrl := vals["controller"].(map[string]interface{})
				res := ctrl["resources"].(map[string]interface{})
				req := res["requests"].(map[string]interface{})
				if req["cpu"] != "10m" || req["memory"] != "64Mi" {
					t.Errorf("expected controller.resources.requests={cpu:10m,memory:64Mi}, got %v", req)
				}
			},
		},
		{
			name:                     "with controller resource limits",
			version:                  "latest",
			controllerResourceLimits: "cpu=500m,memory=128Mi",
			checkFn: func(t *testing.T, vals map[string]interface{}) {
				ctrl := vals["controller"].(map[string]interface{})
				res := ctrl["resources"].(map[string]interface{})
				lim := res["limits"].(map[string]interface{})
				if lim["cpu"] != "500m" || lim["memory"] != "128Mi" {
					t.Errorf("expected controller.resources.limits={cpu:500m,memory:128Mi}, got %v", lim)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vals := buildHelmValues(
				tt.version,
				tt.pullPolicy,
				tt.disableHeartbeat,
				tt.spawnerResourceRequests,
				tt.spawnerResourceLimits,
				tt.controllerResourceRequests,
				tt.controllerResourceLimits,
				"",
			)
			tt.checkFn(t, vals)
		})
	}
}

func TestBuildInstallValues_MergesWithPrecedence(t *testing.T) {
	dir := t.TempDir()
	valuesOnePath := filepath.Join(dir, "values-one.yaml")
	valuesTwoPath := filepath.Join(dir, "values-two.yaml")
	secretPath := filepath.Join(dir, "secret-name.txt")

	valuesOne := `image:
  tag: values-tag-1
  pullPolicy: Never
ghproxy:
  cacheTTL: 10s
webhookServer:
  sources:
    github:
      enabled: true
`
	valuesTwo := `image:
  tag: values-tag-2
ghproxy:
  cacheTTL: 20s
`
	if err := os.WriteFile(valuesOnePath, []byte(valuesOne), 0o644); err != nil {
		t.Fatalf("writing first values file: %v", err)
	}
	if err := os.WriteFile(valuesTwoPath, []byte(valuesTwo), 0o644); err != nil {
		t.Fatalf("writing second values file: %v", err)
	}
	if err := os.WriteFile(secretPath, []byte("github-secret-from-file"), 0o644); err != nil {
		t.Fatalf("writing set-file content: %v", err)
	}

	vals, err := buildInstallValues(strings.NewReader(""), installValuesOptions{
		defaultImageTag: "default-tag",
		valuesFiles:     []string{valuesOnePath, valuesTwoPath},
		setValues:       []string{"image.pullPolicy=IfNotPresent", "ghproxy.cacheTTL=30s"},
		setStringValues: []string{"image.tag=set-string-tag", "ghproxy.allowedUpstreams=https://github.example.com/api/v3"},
		setFileValues:   []string{"webhookServer.sources.github.secretName=" + secretPath},
		flagValues: helmValuesOptions{
			imageTag:        nonEmptyStringPtr("flag-tag"),
			pullPolicy:      "Always",
			ghproxyCacheTTL: "45s",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	image := vals["image"].(map[string]interface{})
	if image["tag"] != "set-string-tag" {
		t.Fatalf("expected image.tag from explicit override, got %v", image["tag"])
	}
	if image["pullPolicy"] != "IfNotPresent" {
		t.Fatalf("expected image.pullPolicy from explicit override, got %v", image["pullPolicy"])
	}

	ghproxy := vals["ghproxy"].(map[string]interface{})
	if ghproxy["cacheTTL"] != "30s" {
		t.Fatalf("expected ghproxy.cacheTTL from explicit override, got %v", ghproxy["cacheTTL"])
	}
	if ghproxy["allowedUpstreams"] != "https://github.example.com/api/v3" {
		t.Fatalf("expected ghproxy.allowedUpstreams from --set-string, got %v", ghproxy["allowedUpstreams"])
	}

	webhookServer := vals["webhookServer"].(map[string]interface{})
	sources := webhookServer["sources"].(map[string]interface{})
	github := sources["github"].(map[string]interface{})
	if github["enabled"] != true {
		t.Fatalf("expected webhook GitHub source enabled from values file, got %v", github["enabled"])
	}
	if github["secretName"] != "github-secret-from-file" {
		t.Fatalf("expected webhook secret name from --set-file, got %v", github["secretName"])
	}

	crds := vals["crds"].(map[string]interface{})
	if crds["install"] != false {
		t.Fatalf("expected crds.install to be forced false, got %v", crds["install"])
	}
}

func TestBuildInstallValues_UsesDefaultImageTagOnlyWhenUnset(t *testing.T) {
	vals, err := buildInstallValues(strings.NewReader(""), installValuesOptions{
		defaultImageTag: "v1.2.3",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	image := vals["image"].(map[string]interface{})
	if image["tag"] != "v1.2.3" {
		t.Fatalf("expected default image tag, got %v", image["tag"])
	}

	overrideVals, err := buildInstallValues(strings.NewReader(""), installValuesOptions{
		defaultImageTag: "v1.2.3",
		setValues:       []string{"image.tag=custom-tag"},
	})
	if err != nil {
		t.Fatalf("unexpected error building override values: %v", err)
	}
	overrideImage := overrideVals["image"].(map[string]interface{})
	if overrideImage["tag"] != "custom-tag" {
		t.Fatalf("expected explicit image tag to win, got %v", overrideImage["tag"])
	}
}

func TestBuildInstallValues_ReadsValuesFromStdin(t *testing.T) {
	vals, err := buildInstallValues(strings.NewReader(`webhookServer:
  sources:
    github:
      enabled: true
      secretName: stdin-webhook-secret
`), installValuesOptions{
		defaultImageTag: "v1.2.3",
		valuesFiles:     []string{"-"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	webhookServer := vals["webhookServer"].(map[string]interface{})
	sources := webhookServer["sources"].(map[string]interface{})
	github := sources["github"].(map[string]interface{})
	if github["secretName"] != "stdin-webhook-secret" {
		t.Fatalf("expected secret name from stdin values, got %v", github["secretName"])
	}
}

func TestBuildInstallValues_SetStringPreservesStrings(t *testing.T) {
	vals, err := buildInstallValues(strings.NewReader(""), installValuesOptions{
		defaultImageTag: "v1.2.3",
		setStringValues: []string{"webhookServer.sources.github.replicas=2"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	webhookServer := vals["webhookServer"].(map[string]interface{})
	sources := webhookServer["sources"].(map[string]interface{})
	github := sources["github"].(map[string]interface{})
	replicas, ok := github["replicas"].(string)
	if !ok {
		t.Fatalf("expected replicas to remain a string, got %T", github["replicas"])
	}
	if replicas != "2" {
		t.Fatalf("expected replicas string value 2, got %q", replicas)
	}
}

func TestBuildInstallValues_RejectsCRDsInstallTrue(t *testing.T) {
	_, err := buildInstallValues(strings.NewReader(""), installValuesOptions{
		defaultImageTag: "v1.2.3",
		setValues:       []string{"crds.install=true"},
	})
	if err == nil {
		t.Fatal("expected crds.install=true to be rejected")
	}
	if !strings.Contains(err.Error(), "crds.install") {
		t.Fatalf("expected crds.install error, got %v", err)
	}
}

func TestBuildInstallValues_RejectsNonMapCRDs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad-crds.yaml")
	if err := os.WriteFile(path, []byte("crds: notamap\n"), 0o644); err != nil {
		t.Fatalf("writing values file: %v", err)
	}

	_, err := buildInstallValues(strings.NewReader(""), installValuesOptions{
		defaultImageTag: "v1.2.3",
		valuesFiles:     []string{path},
	})
	if err == nil {
		t.Fatal("expected non-map crds to be rejected")
	}
	if !strings.Contains(err.Error(), "crds must be a map") {
		t.Fatalf("expected 'crds must be a map' error, got %v", err)
	}
}

func TestBuildInstallValues_MultipleFilesLaterWins(t *testing.T) {
	dir := t.TempDir()
	firstPath := filepath.Join(dir, "first.yaml")
	secondPath := filepath.Join(dir, "second.yaml")
	if err := os.WriteFile(firstPath, []byte("image:\n  pullPolicy: Always\n"), 0o644); err != nil {
		t.Fatalf("writing first values file: %v", err)
	}
	if err := os.WriteFile(secondPath, []byte("image:\n  pullPolicy: Never\n"), 0o644); err != nil {
		t.Fatalf("writing second values file: %v", err)
	}

	vals, err := buildInstallValues(strings.NewReader(""), installValuesOptions{
		defaultImageTag: "v1.2.3",
		valuesFiles:     []string{firstPath, secondPath},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	image := vals["image"].(map[string]interface{})
	if image["pullPolicy"] != "Never" {
		t.Fatalf("expected later values file to win, got %v", image["pullPolicy"])
	}
}

func TestBuildInstallValues_MissingValuesFile(t *testing.T) {
	_, err := buildInstallValues(strings.NewReader(""), installValuesOptions{
		defaultImageTag: "v1.2.3",
		valuesFiles:     []string{filepath.Join(t.TempDir(), "does-not-exist.yaml")},
	})
	if err == nil {
		t.Fatal("expected missing values file to error")
	}
	if !strings.Contains(err.Error(), "reading values file") {
		t.Fatalf("expected 'reading values file' error, got %v", err)
	}
}

func TestBuildInstallValues_InvalidYAMLValuesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "invalid.yaml")
	if err := os.WriteFile(path, []byte("image:\n  tag: v1\n  - not yaml\n"), 0o644); err != nil {
		t.Fatalf("writing values file: %v", err)
	}

	_, err := buildInstallValues(strings.NewReader(""), installValuesOptions{
		defaultImageTag: "v1.2.3",
		valuesFiles:     []string{path},
	})
	if err == nil {
		t.Fatal("expected invalid YAML values file to error")
	}
	if !strings.Contains(err.Error(), "reading values file") {
		t.Fatalf("expected 'reading values file' error, got %v", err)
	}
}

func TestBuildInstallValues_DoubleStdinRejected(t *testing.T) {
	_, err := buildInstallValues(strings.NewReader("image:\n  tag: v1\n"), installValuesOptions{
		defaultImageTag: "v1.2.3",
		valuesFiles:     []string{"-", "-"},
	})
	if err == nil {
		t.Fatal("expected double stdin to error")
	}
	if !strings.Contains(err.Error(), "'-' can only be used once") {
		t.Fatalf("expected double-stdin error, got %v", err)
	}
}

func TestBuildInstallValues_SetStringOverridesSet(t *testing.T) {
	vals, err := buildInstallValues(strings.NewReader(""), installValuesOptions{
		defaultImageTag: "v1.2.3",
		setValues:       []string{"image.tag=from-set"},
		setStringValues: []string{"image.tag=from-set-string"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	image := vals["image"].(map[string]interface{})
	if image["tag"] != "from-set-string" {
		t.Fatalf("expected --set-string to win over --set for same key, got %v", image["tag"])
	}
}

// extractYAMLDocument returns the first YAML document from data whose content
// contains the given marker string. Documents are separated by "---".
func extractYAMLDocument(t *testing.T, data []byte, marker string) string {
	t.Helper()
	docs := strings.Split(string(data), "---")
	for _, doc := range docs {
		if strings.Contains(doc, marker) {
			return doc
		}
	}
	t.Fatalf("no YAML document containing %q found in rendered output", marker)
	return ""
}

func TestBuildInstallValuesRequiresHelmForRestrictedInstall(t *testing.T) {
	for _, arg := range []string{"watchNamespaces={team-a}", "admissionWebhooks.enabled=false"} {
		_, err := buildInstallValues(strings.NewReader(""), installValuesOptions{setValues: []string{arg}})
		if err == nil || !strings.Contains(err.Error(), "use Helm") {
			t.Fatalf("setting %q returned %v", arg, err)
		}
	}
}

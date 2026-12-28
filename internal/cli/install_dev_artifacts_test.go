package cli

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"text/template"

	"sigs.k8s.io/yaml"
)

func TestDevInstallConsoleArtifacts(t *testing.T) {
	data, err := os.ReadFile("../../.github/workflows/deploy-dev.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Jobs map[string]struct {
			Steps []struct{ Name, Run string }
		}
	}
	if err := yaml.Unmarshal(data, &workflow); err != nil {
		t.Fatal(err)
	}
	var install string
	for _, step := range workflow.Jobs["deploy"].Steps {
		if step.Name == "Install kelos" {
			install = step.Run
		}
	}
	start := strings.Index(install, "artifact_args=()")
	end := strings.Index(install, "cat > /tmp/kelos-dev-values.yaml")
	if start < 0 || end < start {
		t.Fatal("missing dev artifact setup")
	}
	setup := install[start:end]
	_, format, _ := strings.Cut(setup, "go-template='")
	format, _, _ = strings.Cut(format, "'")
	claimName := template.Must(template.New("pvc").Parse(format))
	_, values, _ := strings.Cut(install[end:], "<<'EOF'\n")
	values, _, _ = strings.Cut(values, "\nEOF\n")
	_, args, _ := strings.Cut(install, "bin/kelos install ")
	args, _, _ = strings.Cut(args, "\nkubectl patch")
	args = strings.Replace(args, "/tmp/kelos-dev-values.yaml", "-", 1)
	const stub = `kubectl() {
  [ "$*" = "get pvc kelos-console-artifacts --namespace kelos-system --ignore-not-found -o go-template=$FORMAT" ] || return 2
  [ "$CLAIM" != denied ] || return 1
  printf '%s' "$RESULT"
}
`
	for _, tc := range []struct {
		namespace, claim string
		enabled, fails   bool
	}{
		{"default", "present", true, false},
		{"default", "absent", false, false},
		{"default", "deleting", false, false},
		{"default", "denied", false, true},
		{"other", "present", false, false},
	} {
		t.Run(tc.namespace+"/"+tc.claim, func(t *testing.T) {
			var result strings.Builder
			if tc.claim == "present" || tc.claim == "deleting" {
				metadata := map[string]string{"name": "kelos-console-artifacts"}
				if tc.claim == "deleting" {
					metadata["deletionTimestamp"] = "2026-01-01T00:00:00Z"
				}
				if err := claimName.Execute(&result, map[string]any{"metadata": metadata}); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("bash", "-ec", stub+setup+"printf '%s\\n' "+args)
			cmd.Env = []string{"KELOS_NAMESPACE=" + tc.namespace, "CLAIM=" + tc.claim, "FORMAT=" + format, "RESULT=" + result.String()}
			output, err := cmd.CombinedOutput()
			if tc.fails {
				if err == nil || len(output) != 0 {
					t.Fatalf("denied lookup reached install: %s, %v", output, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("preparing install: %s, %v", output, err)
			}
			root := NewRootCommand()
			root.SetIn(strings.NewReader(values))
			installArgs := strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
			root.SetArgs(append([]string{"install", "--dry-run"}, installArgs...))
			manifest := captureStdout(t, func() {
				if err := root.Execute(); err != nil {
					t.Fatal(err)
				}
			})
			for _, want := range []string{
				"--default-namespace=" + tc.namespace, "--secure-cookie", "secretName: kelos-console-server-auth",
				"--token-file=/var/run/secrets/kelos-console/token", "--web-push-namespace=kelos-console-notifications",
			} {
				if !strings.Contains(manifest, want) {
					t.Errorf("missing dev Console setting %s", want)
				}
			}
			for _, setting := range []string{"--artifact-namespace=default", `claimName: "kelos-console-artifacts"`} {
				if strings.Contains(manifest, setting) != tc.enabled {
					t.Errorf("expected %s enabled=%t", setting, tc.enabled)
				}
			}
		})
	}
}

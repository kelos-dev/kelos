package cli

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"text/template"

	"sigs.k8s.io/yaml"
)

func TestDevInstallConsoleArtifactsAndAgoraCounts(t *testing.T) {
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
		t.Fatal("missing dev Console setup")
	}
	setup := install[start:end]
	lookupFormat := func(command string) string {
		_, lookup, _ := strings.Cut(setup, command)
		_, format, _ := strings.Cut(lookup, "go-template='")
		format, _, _ = strings.Cut(format, "'")
		return format
	}
	claimFormat := lookupFormat("kubectl get pvc kelos-console-artifacts")
	secretFormat := lookupFormat("kubectl get secret agora-counts")
	claimName := template.Must(template.New("pvc").Parse(claimFormat))
	secretStatus := template.Must(template.New("secret").Parse(secretFormat))
	_, values, _ := strings.Cut(install[end:], "<<'EOF'\n")
	values, _, _ = strings.Cut(values, "\nEOF\n")
	_, args, _ := strings.Cut(install, "bin/kelos install ")
	args, _, _ = strings.Cut(args, "\nkubectl patch")
	args = strings.Replace(args, "/tmp/kelos-dev-values.yaml", "-", 1)
	const stub = `kubectl() {
  case "$*" in
    "get pvc kelos-console-artifacts --namespace kelos-system --ignore-not-found -o go-template=$CLAIM_FORMAT")
      [ "$CLAIM" != denied ] || return 1
      printf '%s' "$CLAIM_RESULT" ;;
    "get secret agora-counts --namespace kelos-system --ignore-not-found -o go-template=$SECRET_FORMAT")
      [ "$SECRET" != denied ] || return 1
      printf '%s' "$SECRET_RESULT" ;;
    *) return 2 ;;
  esac
}
`
	for _, tc := range []struct {
		namespace, claim, secret string
		artifacts, counts, fails bool
	}{
		{"default", "present", "absent", true, false, false},
		{"default", "absent", "absent", false, false, false},
		{"default", "deleting", "absent", false, false, false},
		{"default", "denied", "absent", false, false, true},
		{"default", "absent", "present", false, true, false},
		{"default", "present", "present", true, true, false},
		{"default", "present", "deleting", true, false, false},
		{"default", "absent", "missing-token", false, false, true},
		{"default", "absent", "missing-ca", false, false, true},
		{"default", "absent", "empty-ca", false, false, true},
		{"default", "absent", "denied", false, false, true},
		{"other", "present", "present", false, false, false},
		{"other", "denied", "denied", false, false, false},
	} {
		t.Run(tc.namespace+"/"+tc.claim+"/"+tc.secret, func(t *testing.T) {
			var claim, secret strings.Builder
			if tc.claim == "present" || tc.claim == "deleting" {
				metadata := map[string]string{"name": "kelos-console-artifacts"}
				if tc.claim == "deleting" {
					metadata["deletionTimestamp"] = "2026-01-01T00:00:00Z"
				}
				if err := claimName.Execute(&claim, map[string]any{"metadata": metadata}); err != nil {
					t.Fatal(err)
				}
			}
			if tc.secret != "absent" && tc.secret != "denied" {
				metadata := map[string]any{}
				keys := map[string]any{"token": "synthetic-token", "ca.crt": "synthetic-ca"}
				switch tc.secret {
				case "deleting":
					metadata["deletionTimestamp"] = "2026-01-01T00:00:00Z"
				case "missing-token":
					delete(keys, "token")
				case "missing-ca":
					delete(keys, "ca.crt")
				case "empty-ca":
					keys["ca.crt"] = ""
				}
				if err := secretStatus.Execute(&secret, map[string]any{"metadata": metadata, "data": keys}); err != nil {
					t.Fatal(err)
				}
				if strings.Contains(secret.String(), "synthetic-") {
					t.Fatal("Secret lookup exposed data")
				}
			}
			cmd := exec.Command("bash", "-ec", stub+setup+"printf '%s\\n' "+args)
			cmd.Env = []string{
				"KELOS_NAMESPACE=" + tc.namespace,
				"CLAIM=" + tc.claim, "CLAIM_FORMAT=" + claimFormat, "CLAIM_RESULT=" + claim.String(),
				"SECRET=" + tc.secret, "SECRET_FORMAT=" + secretFormat, "SECRET_RESULT=" + secret.String(),
			}
			output, err := cmd.Output()
			if tc.fails {
				if err == nil || len(output) != 0 {
					t.Fatalf("expected failure before install, got %s, %v", output, err)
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
				if strings.Contains(manifest, setting) != tc.artifacts {
					t.Errorf("expected %s enabled=%t", setting, tc.artifacts)
				}
			}
			for _, setting := range []string{
				"--agora-counts-namespace=default", "--agora-counts-url=https://aloop-agora.aloop.svc",
				"--agora-counts-token-file=/var/run/secrets/kelos-agora-counts/token",
				"--agora-counts-ca-file=/var/run/secrets/kelos-agora-counts-ca/ca.crt",
			} {
				if strings.Contains(manifest, setting) != tc.counts {
					t.Errorf("expected %s enabled=%t", setting, tc.counts)
				}
			}
			wantVolumes := 0
			if tc.counts {
				wantVolumes = 2
			}
			if got := strings.Count(manifest, `secretName: "agora-counts"`); got != wantVolumes {
				t.Errorf("got %d agora-counts Secret volumes, want %d", got, wantVolumes)
			}
		})
	}
}

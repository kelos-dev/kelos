package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// captureStdout redirects os.Stdout to a pipe, executes fn, and returns
// everything written to stdout. Reading happens in a goroutine to avoid
// pipe buffer deadlocks when the output is large.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("creating pipe: %v", err)
	}
	os.Stdout = w

	var out bytes.Buffer
	done := make(chan struct{})
	go func() {
		out.ReadFrom(r)
		close(done)
	}()

	fn()

	w.Close()
	os.Stdout = old
	<-done
	return out.String()
}

func TestRunCommand_DryRun(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("secret: my-secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	cmd := NewRootCommand()
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt", "hello world",
		"--name", "test-task",
		"--namespace", "test-ns",
		"--effort", "xhigh",
	})

	// Capture stdout.
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	if err := cmd.Execute(); err != nil {
		w.Close()
		os.Stdout = old
		t.Fatalf("unexpected error: %v", err)
	}

	w.Close()
	os.Stdout = old
	var out bytes.Buffer
	out.ReadFrom(r)
	output := out.String()

	if !strings.Contains(output, "kind: Task") {
		t.Errorf("expected YAML output to contain 'kind: Task', got:\n%s", output)
	}
	if !strings.Contains(output, "name: test-task") {
		t.Errorf("expected YAML output to contain 'name: test-task', got:\n%s", output)
	}
	if !strings.Contains(output, "namespace: test-ns") {
		t.Errorf("expected YAML output to contain 'namespace: test-ns', got:\n%s", output)
	}
	if !strings.Contains(output, "prompt: hello world") {
		t.Errorf("expected YAML output to contain 'prompt: hello world', got:\n%s", output)
	}
	if !strings.Contains(output, "effort: xhigh") {
		t.Errorf("expected YAML output to contain 'effort: xhigh', got:\n%s", output)
	}
	if !strings.Contains(output, "my-secret") {
		t.Errorf("expected YAML output to contain secret name 'my-secret', got:\n%s", output)
	}
	// Ensure no "created" message is printed.
	if strings.Contains(output, "created") {
		t.Errorf("dry-run should not print 'created' message, got:\n%s", output)
	}
}

func TestRunCommand_DryRun_ConfigEffort(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("secret: my-secret\neffort: high\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	cmd := NewRootCommand()
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt", "hello world",
		"--name", "test-task",
		"--namespace", "test-ns",
	})

	var execErr error
	output := captureStdout(t, func() {
		execErr = cmd.Execute()
	})
	if execErr != nil {
		t.Fatalf("unexpected error: %v", execErr)
	}

	if !strings.Contains(output, "effort: high") {
		t.Errorf("expected YAML output to contain config effort, got:\n%s", output)
	}
}

func TestResolveCredentialValue(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"none", ""},
		{"", ""},
		{"my-api-key", "my-api-key"},
	}
	for _, tt := range tests {
		got := resolveCredentialValue(tt.input)
		if got != tt.want {
			t.Errorf("resolveCredentialValue(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestRunCommand_DryRun_OpenCodeNoneAPIKey(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	cfg := "apiKey: none\ntype: opencode\n"
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt", "hello",
		"--name", "none-task",
		"--namespace", "test-ns",
	})

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	if err := cmd.Execute(); err != nil {
		w.Close()
		os.Stdout = old
		t.Fatalf("unexpected error: %v", err)
	}

	w.Close()
	os.Stdout = old
	var out bytes.Buffer
	out.ReadFrom(r)
	output := out.String()

	if !strings.Contains(output, "type: opencode") {
		t.Errorf("expected 'type: opencode' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "kelos-credentials") {
		t.Errorf("expected 'kelos-credentials' secret reference in output, got:\n%s", output)
	}
}

func TestRunCommand_DryRun_AgentType(t *testing.T) {
	for _, agentType := range []string{"claude-code", "codex", "gemini", "opencode", "copilot"} {
		t.Run(agentType, func(t *testing.T) {
			dir := t.TempDir()
			cfgPath := filepath.Join(dir, "config.yaml")
			if err := os.WriteFile(cfgPath, []byte("secret: my-secret\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			cmd := NewRootCommand()
			cmd.SetArgs([]string{
				"run",
				"--config", cfgPath,
				"--dry-run",
				"--prompt", "hello",
				"--name", "type-task",
				"--namespace", "test-ns",
				"--type", agentType,
			})

			old := os.Stdout
			r, w, _ := os.Pipe()
			os.Stdout = w

			if err := cmd.Execute(); err != nil {
				w.Close()
				os.Stdout = old
				t.Fatalf("unexpected error: %v", err)
			}

			w.Close()
			os.Stdout = old
			var out bytes.Buffer
			out.ReadFrom(r)
			output := out.String()

			if !strings.Contains(output, "type: "+agentType) {
				t.Errorf("expected YAML output to contain 'type: %s', got:\n%s", agentType, output)
			}
		})
	}
}

func TestRunCommand_DryRun_WithWorkspaceConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	cfg := `secret: my-secret
workspace:
  repo: https://github.com/org/repo.git
  ref: main
`
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt", "hello",
		"--name", "ws-task",
		"--namespace", "test-ns",
	})

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	if err := cmd.Execute(); err != nil {
		w.Close()
		os.Stdout = old
		t.Fatalf("unexpected error: %v", err)
	}

	w.Close()
	os.Stdout = old
	var out bytes.Buffer
	out.ReadFrom(r)
	output := out.String()

	if !strings.Contains(output, "kelos-workspace") {
		t.Errorf("expected workspace reference 'kelos-workspace' in dry-run output, got:\n%s", output)
	}
}

func TestCreateWorkspaceCommand_DryRun(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"create", "workspace", "my-ws",
		"--config", cfgPath,
		"--dry-run",
		"--repo", "https://github.com/org/repo.git",
		"--ref", "main",
		"--secret", "gh-token",
		"--namespace", "test-ns",
	})

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	if err := cmd.Execute(); err != nil {
		w.Close()
		os.Stdout = old
		t.Fatalf("unexpected error: %v", err)
	}

	w.Close()
	os.Stdout = old
	var out bytes.Buffer
	out.ReadFrom(r)
	output := out.String()

	if !strings.Contains(output, "kind: Workspace") {
		t.Errorf("expected 'kind: Workspace' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "name: my-ws") {
		t.Errorf("expected 'name: my-ws' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "namespace: test-ns") {
		t.Errorf("expected 'namespace: test-ns' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "https://github.com/org/repo.git") {
		t.Errorf("expected repo URL in output, got:\n%s", output)
	}
	if !strings.Contains(output, "gh-token") {
		t.Errorf("expected secret name in output, got:\n%s", output)
	}
	if strings.Contains(output, "created") {
		t.Errorf("dry-run should not print 'created' message, got:\n%s", output)
	}
}

func TestCreateWorkspaceCommand_DryRun_WithToken(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"create", "workspace", "my-ws",
		"--config", cfgPath,
		"--dry-run",
		"--repo", "https://github.com/org/repo.git",
		"--token", "ghp_test123",
		"--namespace", "test-ns",
	})

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	if err := cmd.Execute(); err != nil {
		w.Close()
		os.Stdout = old
		t.Fatalf("unexpected error: %v", err)
	}

	w.Close()
	os.Stdout = old
	var out bytes.Buffer
	out.ReadFrom(r)
	output := out.String()

	// Token should produce a secret reference in the output.
	if !strings.Contains(output, "my-ws-credentials") {
		t.Errorf("expected auto-generated secret name 'my-ws-credentials' in output, got:\n%s", output)
	}
}

func TestCreateCommand_NoTaskSpawnerSubcommand(t *testing.T) {
	root := NewRootCommand()
	root.SetArgs([]string{"create", "taskspawner", "--name", "test"})

	// Silence usage output from cobra.
	root.SilenceUsage = true

	err := root.Execute()
	if err == nil {
		t.Fatal("expected error when running 'create taskspawner', but got none")
	}
}

func TestCreateWorkspaceCommand_MissingName(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"create", "workspace",
		"--config", cfgPath,
		"--repo", "https://github.com/org/repo.git",
	})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when name is missing")
	}
	if !strings.Contains(err.Error(), "workspace name is required") {
		t.Errorf("expected 'workspace name is required' error, got: %v", err)
	}
}

func TestCreateAgentConfigCommand_DryRun(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"create", "agentconfig", "my-ac",
		"--config", cfgPath,
		"--dry-run",
		"--agents-md", "Follow TDD",
		"--namespace", "test-ns",
	})

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	if err := cmd.Execute(); err != nil {
		w.Close()
		os.Stdout = old
		t.Fatalf("unexpected error: %v", err)
	}

	w.Close()
	os.Stdout = old
	var out bytes.Buffer
	out.ReadFrom(r)
	output := out.String()

	if !strings.Contains(output, "kind: AgentConfig") {
		t.Errorf("expected 'kind: AgentConfig' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "name: my-ac") {
		t.Errorf("expected 'name: my-ac' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "namespace: test-ns") {
		t.Errorf("expected 'namespace: test-ns' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "Follow TDD") {
		t.Errorf("expected agentsMD content in output, got:\n%s", output)
	}
	if strings.Contains(output, "created") {
		t.Errorf("dry-run should not print 'created' message, got:\n%s", output)
	}
}

func TestCreateAgentConfigCommand_DryRun_WithSkillAndAgent(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"create", "agentconfig", "plugin-ac",
		"--config", cfgPath,
		"--dry-run",
		"--agents-md", "instructions",
		"--skill", "deploy=deploy content",
		"--agent", "reviewer=reviewer content",
		"--namespace", "test-ns",
	})

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	if err := cmd.Execute(); err != nil {
		w.Close()
		os.Stdout = old
		t.Fatalf("unexpected error: %v", err)
	}

	w.Close()
	os.Stdout = old
	var out bytes.Buffer
	out.ReadFrom(r)
	output := out.String()

	if !strings.Contains(output, "kind: AgentConfig") {
		t.Errorf("expected 'kind: AgentConfig' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "deploy content") {
		t.Errorf("expected skill content in output, got:\n%s", output)
	}
	if !strings.Contains(output, "reviewer content") {
		t.Errorf("expected agent content in output, got:\n%s", output)
	}
	if !strings.Contains(output, "name: deploy") {
		t.Errorf("expected skill name 'deploy' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "name: reviewer") {
		t.Errorf("expected agent name 'reviewer' in output, got:\n%s", output)
	}
}

func TestCreateAgentConfigCommand_DryRun_FileReference(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	mdFile := filepath.Join(dir, "agents.md")
	if err := os.WriteFile(mdFile, []byte("# Project Rules\nFollow TDD."), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"create", "agentconfig", "file-ac",
		"--config", cfgPath,
		"--dry-run",
		"--agents-md", "@" + mdFile,
		"--namespace", "test-ns",
	})

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	if err := cmd.Execute(); err != nil {
		w.Close()
		os.Stdout = old
		t.Fatalf("unexpected error: %v", err)
	}

	w.Close()
	os.Stdout = old
	var out bytes.Buffer
	out.ReadFrom(r)
	output := out.String()

	if !strings.Contains(output, "Follow TDD") {
		t.Errorf("expected file content in output, got:\n%s", output)
	}
}

func TestCreateAgentConfigCommand_DryRun_SkillsSh(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"create", "agentconfig", "skills-ac",
		"--config", cfgPath,
		"--dry-run",
		"--skills-sh", "vercel-labs/agent-skills:deploy",
		"--skills-sh", "anthropics/skills",
		"--namespace", "test-ns",
	})

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	if err := cmd.Execute(); err != nil {
		w.Close()
		os.Stdout = old
		t.Fatalf("unexpected error: %v", err)
	}

	w.Close()
	os.Stdout = old
	var out bytes.Buffer
	out.ReadFrom(r)
	output := out.String()

	if !strings.Contains(output, "kind: AgentConfig") {
		t.Errorf("expected 'kind: AgentConfig' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "vercel-labs/agent-skills") {
		t.Errorf("expected skills.sh source in output, got:\n%s", output)
	}
	if !strings.Contains(output, "skill: deploy") {
		t.Errorf("expected skill name in output, got:\n%s", output)
	}
	if !strings.Contains(output, "anthropics/skills") {
		t.Errorf("expected second skills.sh source in output, got:\n%s", output)
	}
}

func TestCreateAgentConfigCommand_DryRun_SkillsShDuplicate(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{
		"create", "agentconfig", "dup-ac",
		"--config", cfgPath,
		"--dry-run",
		"--skills-sh", "vercel-labs/agent-skills:deploy",
		"--skills-sh", "vercel-labs/agent-skills:deploy",
		"--namespace", "test-ns",
	})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error for duplicate --skills-sh entries, got nil")
	}
	if !strings.Contains(err.Error(), "duplicate --skills-sh") {
		t.Errorf("expected duplicate error, got: %v", err)
	}
}

func TestCreateAgentConfigCommand_DryRun_SkillsShEmptySource(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{
		"create", "agentconfig", "empty-ac",
		"--config", cfgPath,
		"--dry-run",
		"--skills-sh", ":myskill",
		"--namespace", "test-ns",
	})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error for empty source in --skills-sh, got nil")
	}
	if !strings.Contains(err.Error(), "source must not be empty") {
		t.Errorf("expected empty source error, got: %v", err)
	}
}

func TestCreateAgentConfigCommand_MissingName(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"create", "agentconfig",
		"--config", cfgPath,
		"--agents-md", "test",
	})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when name is missing")
	}
	if !strings.Contains(err.Error(), "agentconfig name is required") {
		t.Errorf("expected 'agentconfig name is required' error, got: %v", err)
	}
}

func TestRunCommand_DryRun_AgentConfigFromConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	cfg := "secret: my-secret\nagentConfig: default-ac\n"
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt", "hello",
		"--name", "ac-task",
		"--namespace", "test-ns",
	})

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	if err := cmd.Execute(); err != nil {
		w.Close()
		os.Stdout = old
		t.Fatalf("unexpected error: %v", err)
	}

	w.Close()
	os.Stdout = old
	var out bytes.Buffer
	out.ReadFrom(r)
	output := out.String()

	if !strings.Contains(output, "default-ac") {
		t.Errorf("expected agentConfigRef 'default-ac' in output, got:\n%s", output)
	}
}

func TestInstallCommand_DryRun(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"install", "--dry-run"})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if strings.Contains(output, "CustomResourceDefinition") {
		t.Errorf("expected CRDs to be omitted from dry-run output, got:\n%s", output[:min(len(output), 500)])
	}
	if !strings.Contains(output, "Deployment") {
		t.Errorf("expected Deployment manifest in dry-run output, got:\n%s", output[:min(len(output), 500)])
	}
	if !strings.Contains(output, "name: kelos-controller-role") {
		t.Errorf("expected controller ClusterRole in dry-run output, got:\n%s", output[:min(len(output), 500)])
	}
	if !strings.Contains(output, "- rolebindings") {
		t.Errorf("expected rolebindings RBAC rule in dry-run output, got:\n%s", output[:min(len(output), 500)])
	}
	// Should not contain installation messages.
	if strings.Contains(output, "Installing kelos") {
		t.Errorf("dry-run should not print installation messages, got:\n%s", output[:min(len(output), 500)])
	}
}

func TestInstallCommand_DryRun_Version(t *testing.T) {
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
		t.Errorf("expected :v0.5.0 tags in dry-run output, got:\n%s", output[:min(len(output), 500)])
	}
}

func TestInstallCommand_DryRun_ImagePullPolicy(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"install", "--dry-run", "--image-pull-policy", "Always"})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(output, "imagePullPolicy: Always") {
		t.Errorf("expected imagePullPolicy: Always in dry-run output, got:\n%s", output[:min(len(output), 500)])
	}
	if !strings.Contains(output, "--spawner-image-pull-policy=Always") {
		t.Errorf("expected --spawner-image-pull-policy=Always in dry-run output, got:\n%s", output[:min(len(output), 500)])
	}
	if !strings.Contains(output, "--worker-runner-image-pull-policy=Always") {
		t.Errorf("expected --worker-runner-image-pull-policy=Always in dry-run output, got:\n%s", output[:min(len(output), 500)])
	}
}

func TestRunCommand_DryRun_CodexOAuthToken(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	cfg := "oauthToken: '{\"token\":\"test\"}'\ntype: codex\n"
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt", "hello",
		"--name", "codex-oauth-task",
		"--namespace", "test-ns",
	})

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	if err := cmd.Execute(); err != nil {
		w.Close()
		os.Stdout = old
		t.Fatalf("unexpected error: %v", err)
	}

	w.Close()
	os.Stdout = old
	var out bytes.Buffer
	out.ReadFrom(r)
	output := out.String()

	if !strings.Contains(output, "type: codex") {
		t.Errorf("expected 'type: codex' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "type: oauth") {
		t.Errorf("expected credential 'type: oauth' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "kelos-credentials") {
		t.Errorf("expected 'kelos-credentials' secret reference in output, got:\n%s", output)
	}
}

func TestRunCommand_DryRun_CodexOAuthToken_FileRef(t *testing.T) {
	dir := t.TempDir()

	authFile := filepath.Join(dir, "auth.json")
	if err := os.WriteFile(authFile, []byte(`{"token":"from-file"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	cfgPath := filepath.Join(dir, "config.yaml")
	cfg := fmt.Sprintf("oauthToken: \"@%s\"\ntype: codex\n", authFile)
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt", "hello",
		"--name", "codex-file-task",
		"--namespace", "test-ns",
	})

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	if err := cmd.Execute(); err != nil {
		w.Close()
		os.Stdout = old
		t.Fatalf("unexpected error: %v", err)
	}

	w.Close()
	os.Stdout = old
	var out bytes.Buffer
	out.ReadFrom(r)
	output := out.String()

	if !strings.Contains(output, "type: oauth") {
		t.Errorf("expected credential 'type: oauth' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "kelos-credentials") {
		t.Errorf("expected 'kelos-credentials' secret reference in output, got:\n%s", output)
	}
}

func TestRunCommand_DryRun_NoneCredentialType(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt", "hello",
		"--name", "none-cred-task",
		"--namespace", "test-ns",
		"--credential-type", "none",
	})

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	if err := cmd.Execute(); err != nil {
		w.Close()
		os.Stdout = old
		t.Fatalf("unexpected error: %v", err)
	}

	w.Close()
	os.Stdout = old
	var out bytes.Buffer
	out.ReadFrom(r)
	output := out.String()

	if !strings.Contains(output, "kind: Task") {
		t.Errorf("expected 'kind: Task' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "type: none") {
		t.Errorf("expected credential 'type: none' in output, got:\n%s", output)
	}
	// none credential type should not produce a secretRef.
	if strings.Contains(output, "secretRef") {
		t.Errorf("none credential type should not include secretRef, got:\n%s", output)
	}
}

func TestRunCommand_DryRun_NoneCredentialType_WithEnv(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt", "hello",
		"--name", "none-env-task",
		"--namespace", "test-ns",
		"--credential-type", "none",
		"--env", "CLAUDE_CODE_USE_BEDROCK=1",
		"--env", "AWS_REGION=us-east-1",
	})

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	if err := cmd.Execute(); err != nil {
		w.Close()
		os.Stdout = old
		t.Fatalf("unexpected error: %v", err)
	}

	w.Close()
	os.Stdout = old
	var out bytes.Buffer
	out.ReadFrom(r)
	output := out.String()

	if !strings.Contains(output, "type: none") {
		t.Errorf("expected credential 'type: none' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "CLAUDE_CODE_USE_BEDROCK") {
		t.Errorf("expected CLAUDE_CODE_USE_BEDROCK env var in output, got:\n%s", output)
	}
	if !strings.Contains(output, "AWS_REGION") {
		t.Errorf("expected AWS_REGION env var in output, got:\n%s", output)
	}
}

func TestRunCommand_DryRun_NoneCredentialType_ConfigFile(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	cfg := "credentialType: none\n"
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt", "hello",
		"--name", "none-cfg-task",
		"--namespace", "test-ns",
	})

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	if err := cmd.Execute(); err != nil {
		w.Close()
		os.Stdout = old
		t.Fatalf("unexpected error: %v", err)
	}

	w.Close()
	os.Stdout = old
	var out bytes.Buffer
	out.ReadFrom(r)
	output := out.String()

	if !strings.Contains(output, "type: none") {
		t.Errorf("expected credential 'type: none' in output, got:\n%s", output)
	}
	if strings.Contains(output, "secretRef") {
		t.Errorf("none credential type should not include secretRef, got:\n%s", output)
	}
}

func TestRunCommand_DryRun_EnvFromConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	cfg := `secret: my-secret
env:
  - name: CLAUDE_CODE_USE_BEDROCK
    value: "1"
  - name: AWS_REGION
    value: us-west-2
`
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt", "hello",
		"--name", "env-cfg-task",
		"--namespace", "test-ns",
	})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(output, "CLAUDE_CODE_USE_BEDROCK") {
		t.Errorf("expected CLAUDE_CODE_USE_BEDROCK in output, got:\n%s", output)
	}
	if !strings.Contains(output, "AWS_REGION") {
		t.Errorf("expected AWS_REGION in output, got:\n%s", output)
	}
}

func TestRunCommand_DryRun_EnvFlagOverridesConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	cfg := `secret: my-secret
env:
  - name: AWS_REGION
    value: us-west-2
  - name: OTHER_VAR
    value: keep-me
`
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt", "hello",
		"--name", "env-override-task",
		"--namespace", "test-ns",
		"--env", "AWS_REGION=us-east-1",
	})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(output, "us-east-1") {
		t.Errorf("expected overridden AWS_REGION=us-east-1 in output, got:\n%s", output)
	}
	if strings.Contains(output, "us-west-2") {
		t.Errorf("expected config AWS_REGION=us-west-2 to be overridden, got:\n%s", output)
	}
	// The override should appear after OTHER_VAR (last position wins).
	otherIdx := strings.Index(output, "OTHER_VAR")
	regionIdx := strings.Index(output, "AWS_REGION")
	if otherIdx >= 0 && regionIdx >= 0 && regionIdx < otherIdx {
		t.Errorf("expected overridden AWS_REGION to appear after OTHER_VAR (last position wins), got:\n%s", output)
	}
	if !strings.Contains(output, "OTHER_VAR") {
		t.Errorf("expected OTHER_VAR from config to be preserved, got:\n%s", output)
	}
}

func TestRunCommand_DryRun_EnvValueFromConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	cfg := `secret: my-secret
env:
  - name: MY_SECRET
    valueFrom:
      secretKeyRef:
        name: my-k8s-secret
        key: token
`
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt", "hello",
		"--name", "env-vf-task",
		"--namespace", "test-ns",
	})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(output, "MY_SECRET") {
		t.Errorf("expected MY_SECRET env var in output, got:\n%s", output)
	}
	if !strings.Contains(output, "my-k8s-secret") {
		t.Errorf("expected secretKeyRef name in output, got:\n%s", output)
	}
}

func TestRunCommand_DryRun_PromptFile(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("secret: my-secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	promptPath := filepath.Join(dir, "prompt.md")
	if err := os.WriteFile(promptPath, []byte("multi-line\nprompt content\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt-file", promptPath,
		"--name", "prompt-file-task",
		"--namespace", "test-ns",
	})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(output, "kind: Task") {
		t.Errorf("expected 'kind: Task' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "multi-line") {
		t.Errorf("expected prompt content in output, got:\n%s", output)
	}
	if !strings.Contains(output, "prompt content") {
		t.Errorf("expected prompt content in output, got:\n%s", output)
	}
}

func TestRunCommand_DryRun_PromptFile_Missing(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("secret: my-secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt-file", filepath.Join(dir, "nonexistent.md"),
		"--name", "missing-file-task",
		"--namespace", "test-ns",
	})

	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error for missing prompt file")
	}
}

func TestRunCommand_DryRun_PromptFile_Empty(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("secret: my-secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	promptPath := filepath.Join(dir, "empty.md")
	if err := os.WriteFile(promptPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt-file", promptPath,
		"--name", "empty-file-task",
		"--namespace", "test-ns",
	})

	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error for empty prompt file")
	}
}

func TestRunCommand_DryRun_PromptAndPromptFile_MutuallyExclusive(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("secret: my-secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	promptPath := filepath.Join(dir, "prompt.md")
	if err := os.WriteFile(promptPath, []byte("file prompt"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt", "inline prompt",
		"--prompt-file", promptPath,
		"--name", "both-flags-task",
		"--namespace", "test-ns",
	})

	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error when both --prompt and --prompt-file are set")
	}
}

func TestRunCommand_DryRun_NeitherPromptNorPromptFile(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("secret: my-secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--name", "no-prompt-task",
		"--namespace", "test-ns",
	})

	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error when neither --prompt nor --prompt-file is set")
	}
}

func TestRunCommand_DryRun_PromptFile_Stdin(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("secret: my-secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create a pipe to simulate stdin.
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldStdin := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = oldStdin }()

	go func() {
		w.Write([]byte("stdin prompt content\n"))
		w.Close()
	}()

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt-file", "-",
		"--name", "stdin-task",
		"--namespace", "test-ns",
	})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(output, "stdin prompt content") {
		t.Errorf("expected stdin prompt content in output, got:\n%s", output)
	}
}

func TestResolveContent(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		got, err := resolveContent("")
		if err != nil {
			t.Fatal(err)
		}
		if got != "" {
			t.Errorf("expected empty, got %q", got)
		}
	})

	t.Run("plain string", func(t *testing.T) {
		got, err := resolveContent("my-token")
		if err != nil {
			t.Fatal(err)
		}
		if got != "my-token" {
			t.Errorf("expected %q, got %q", "my-token", got)
		}
	})

	t.Run("file reference", func(t *testing.T) {
		dir := t.TempDir()
		f := filepath.Join(dir, "token.txt")
		if err := os.WriteFile(f, []byte("file-content"), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := resolveContent("@" + f)
		if err != nil {
			t.Fatal(err)
		}
		if got != "file-content" {
			t.Errorf("expected %q, got %q", "file-content", got)
		}
	})

	t.Run("file reference trims trailing newline", func(t *testing.T) {
		dir := t.TempDir()
		f := filepath.Join(dir, "token.txt")
		if err := os.WriteFile(f, []byte("file-content\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := resolveContent("@" + f)
		if err != nil {
			t.Fatal(err)
		}
		if got != "file-content" {
			t.Errorf("expected %q, got %q", "file-content", got)
		}
	})

	t.Run("file not found", func(t *testing.T) {
		_, err := resolveContent("@/nonexistent/path")
		if err == nil {
			t.Fatal("expected error for missing file")
		}
	})

	t.Run("file reference expands ~ to home directory", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("HOME", dir)

		f := filepath.Join(dir, "token.txt")
		if err := os.WriteFile(f, []byte("home-content"), 0o600); err != nil {
			t.Fatal(err)
		}

		got, err := resolveContent("@~/token.txt")
		if err != nil {
			t.Fatalf("expected ~ to expand, got error: %v", err)
		}
		if got != "home-content" {
			t.Errorf("expected %q, got %q", "home-content", got)
		}
	})

	t.Run("file reference with ~ for missing file reports original path", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("HOME", dir)

		_, err := resolveContent("@~/does-not-exist")
		if err == nil {
			t.Fatal("expected error for missing file under ~")
		}
		if !strings.Contains(err.Error(), "~/does-not-exist") {
			t.Errorf("expected error to reference original ~ path, got: %v", err)
		}
	})
}

func TestExpandHome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"empty string", "", ""},
		{"absolute path", "/etc/hosts", "/etc/hosts"},
		{"relative path", "rel/path", "rel/path"},
		{"bare tilde", "~", dir},
		{"tilde with slash", "~/", dir},
		{"tilde subpath", "~/.codex/auth.json", filepath.Join(dir, ".codex/auth.json")},
		{"named user not expanded", "~someone/file", "~someone/file"},
		{"tilde in middle not expanded", "/etc/~/foo", "/etc/~/foo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := expandHome(tt.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("expandHome(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestRunCommand_DryRun_CodexOAuthToken_FileRef_HomeDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	authFile := filepath.Join(home, "auth.json")
	if err := os.WriteFile(authFile, []byte(`{"token":"from-home"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	cfgDir := t.TempDir()
	cfgPath := filepath.Join(cfgDir, "config.yaml")
	cfg := "oauthToken: \"@~/auth.json\"\ntype: codex\n"
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCommand()
	cmd.SetArgs([]string{
		"run",
		"--config", cfgPath,
		"--dry-run",
		"--prompt", "hello",
		"--name", "codex-home-task",
		"--namespace", "test-ns",
	})

	output := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(output, "type: oauth") {
		t.Errorf("expected credential 'type: oauth' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "kelos-credentials") {
		t.Errorf("expected 'kelos-credentials' secret reference in output, got:\n%s", output)
	}
}

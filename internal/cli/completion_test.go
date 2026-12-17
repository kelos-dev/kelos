package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestValidArgsFunctionWired(t *testing.T) {
	root := NewRootCommand()

	tests := []struct {
		name string
		path []string
	}{
		{"get task", []string{"get", "task"}},
		{"get taskspawner", []string{"get", "taskspawner"}},
		{"get workspace", []string{"get", "workspace"}},
		{"get workerpool", []string{"get", "workerpool"}},
		{"get session", []string{"get", "session"}},
		{"delete task", []string{"delete", "task"}},
		{"delete workspace", []string{"delete", "workspace"}},
		{"delete taskspawner", []string{"delete", "taskspawner"}},
		{"delete workerpool", []string{"delete", "workerpool"}},
		{"delete session", []string{"delete", "session"}},
		{"logs", []string{"logs"}},
		{"session connect", []string{"session", "connect"}},
		{"session reset", []string{"session", "reset"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := findSubcommand(t, root, tt.path)
			if cmd.ValidArgsFunction == nil {
				t.Errorf("expected ValidArgsFunction to be set on %q", tt.name)
			}
		})
	}
}

func TestValidArgsFunctionNotWired(t *testing.T) {
	root := NewRootCommand()

	tests := []struct {
		name string
		path []string
	}{
		{"create workspace", []string{"create", "workspace"}},
		{"create agentconfig", []string{"create", "agentconfig"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := findSubcommand(t, root, tt.path)
			if cmd.ValidArgsFunction != nil {
				t.Errorf("expected ValidArgsFunction to be unset on %q (create commands should not suggest existing resource names)", tt.name)
			}
		})
	}
}

func TestCompletionWithInvalidKubeconfig(t *testing.T) {
	cfg := &ClientConfig{Kubeconfig: "/nonexistent/kubeconfig"}

	fns := []struct {
		name string
		fn   cobra.CompletionFunc
	}{
		{"completeTaskNames", completeTaskNames(cfg)},
		{"completeTaskSpawnerNames", completeTaskSpawnerNames(cfg)},
		{"completeWorkspaceNames", completeWorkspaceNames(cfg)},
		{"completeWorkerPoolNames", completeWorkerPoolNames(cfg)},
		{"completeSessionNames", completeSessionNames(cfg)},
	}

	for _, tt := range fns {
		t.Run(tt.name, func(t *testing.T) {
			results, directive := tt.fn(nil, nil, "")
			if len(results) != 0 {
				t.Errorf("expected no completions, got %v", results)
			}
			if directive != cobra.ShellCompDirectiveNoFileComp {
				t.Errorf("expected ShellCompDirectiveNoFileComp, got %d", directive)
			}
		})
	}
}

func TestCompletionSkipsAfterFirstArg(t *testing.T) {
	cfg := &ClientConfig{Kubeconfig: "/nonexistent/kubeconfig"}

	fns := []struct {
		name string
		fn   cobra.CompletionFunc
	}{
		{"completeTaskNames", completeTaskNames(cfg)},
		{"completeTaskSpawnerNames", completeTaskSpawnerNames(cfg)},
		{"completeWorkspaceNames", completeWorkspaceNames(cfg)},
		{"completeWorkerPoolNames", completeWorkerPoolNames(cfg)},
		{"completeSessionNames", completeSessionNames(cfg)},
	}

	for _, tt := range fns {
		t.Run(tt.name, func(t *testing.T) {
			results, directive := tt.fn(nil, []string{"already-provided"}, "")
			if len(results) != 0 {
				t.Errorf("expected no completions when arg already provided, got %v", results)
			}
			if directive != cobra.ShellCompDirectiveNoFileComp {
				t.Errorf("expected ShellCompDirectiveNoFileComp, got %d", directive)
			}
		})
	}
}

func TestFlagCompletionOutput(t *testing.T) {
	root := NewRootCommand()

	root.SetArgs([]string{"__complete", "get", "task", "--output", ""})
	out := &strings.Builder{}
	root.SetOut(out)
	root.Execute()

	output := out.String()
	if !strings.Contains(output, "yaml") {
		t.Errorf("expected yaml in output flag completions, got %q", output)
	}
	if !strings.Contains(output, "json") {
		t.Errorf("expected json in output flag completions, got %q", output)
	}
	if !strings.Contains(output, ":4") {
		t.Errorf("expected ShellCompDirectiveNoFileComp (:4) in output, got %q", output)
	}
}

func TestFlagCompletionAgentType(t *testing.T) {
	root := NewRootCommand()

	root.SetArgs([]string{"__complete", "run", "--type", ""})
	out := &strings.Builder{}
	root.SetOut(out)
	root.Execute()

	output := out.String()
	for _, expected := range []string{"claude-code", "codex", "gemini", "copilot"} {
		if !strings.Contains(output, expected) {
			t.Errorf("expected %s in type completions, got %q", expected, output)
		}
	}
	if !strings.Contains(output, ":4") {
		t.Errorf("expected ShellCompDirectiveNoFileComp (:4) in output, got %q", output)
	}
}

func TestFlagCompletionCredentialType(t *testing.T) {
	root := NewRootCommand()

	root.SetArgs([]string{"__complete", "run", "--credential-type", ""})
	out := &strings.Builder{}
	root.SetOut(out)
	root.Execute()

	output := out.String()
	if !strings.Contains(output, "api-key") {
		t.Errorf("expected api-key in credential-type completions, got %q", output)
	}
	if !strings.Contains(output, "oauth") {
		t.Errorf("expected oauth in credential-type completions, got %q", output)
	}
	if !strings.Contains(output, ":4") {
		t.Errorf("expected ShellCompDirectiveNoFileComp (:4) in output, got %q", output)
	}
}

func findSubcommand(t *testing.T, root *cobra.Command, path []string) *cobra.Command {
	t.Helper()
	cmd := root
	for _, name := range path {
		found := false
		for _, sub := range cmd.Commands() {
			if sub.Name() == name {
				cmd = sub
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("subcommand %q not found under %q", name, cmd.Name())
		}
	}
	return cmd
}

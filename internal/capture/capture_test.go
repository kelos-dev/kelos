package capture

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
)

// mockRunner returns predefined outputs for specific commands.
type mockRunner struct {
	commands map[string]mockResult
}

type mockResult struct {
	output string
	err    error
}

func (m mockRunner) run(name string, args ...string) (string, error) {
	key := name + " " + strings.Join(args, " ")
	if r, ok := m.commands[key]; ok {
		return r.output, r.err
	}
	return "", fmt.Errorf("command not mocked: %s", key)
}

func TestCaptureOutputsFullFlow(t *testing.T) {
	r := mockRunner{commands: map[string]mockResult{
		"git rev-parse --is-inside-work-tree": {output: "true"},
		"git branch --show-current":           {output: "feature/test-branch"},
		"gh pr list --head feature/test-branch --json url": {
			output: `[{"url":"https://github.com/org/repo/pull/42"}]`,
		},
		"git rev-parse HEAD":                        {output: "abc1234def5678"},
		"git symbolic-ref refs/remotes/origin/HEAD": {output: "refs/remotes/origin/main"},
	}}

	usage := map[string]string{
		"cost-usd":      "0.05",
		"input-tokens":  "1000",
		"output-tokens": "500",
	}
	t.Setenv("KELOS_BASE_BRANCH", "")

	outputs := captureOutputs(r, usage)

	expected := []string{
		"branch: feature/test-branch",
		"pr: https://github.com/org/repo/pull/42",
		"commit: abc1234def5678",
		"base-branch: main",
		"cost-usd: 0.05",
		"input-tokens: 1000",
		"output-tokens: 500",
	}
	assertOutputLines(t, expected, outputs)
}

func TestCaptureOutputsBaseBranchFromEnv(t *testing.T) {
	r := mockRunner{commands: map[string]mockResult{
		"git rev-parse --is-inside-work-tree": {output: "true"},
		"git branch --show-current":           {output: "my-branch"},
		"gh pr list --head my-branch --json url": {
			output: `[]`,
		},
		"git rev-parse HEAD": {output: "deadbeef"},
	}}

	t.Setenv("KELOS_BASE_BRANCH", "develop")

	outputs := captureOutputs(r, nil)

	expected := []string{
		"branch: my-branch",
		"commit: deadbeef",
		"base-branch: develop",
	}
	assertOutputLines(t, expected, outputs)
}

func TestCaptureOutputsNotGitRepo(t *testing.T) {
	r := mockRunner{commands: map[string]mockResult{
		"git rev-parse --is-inside-work-tree": {err: fmt.Errorf("not a git repo")},
	}}

	t.Setenv("KELOS_BASE_BRANCH", "")

	outputs := captureOutputs(r, nil)

	if len(outputs) != 0 {
		t.Errorf("expected no outputs outside git repo, got %v", outputs)
	}
}

func TestCaptureOutputsMultiplePRs(t *testing.T) {
	r := mockRunner{commands: map[string]mockResult{
		"git rev-parse --is-inside-work-tree": {output: "true"},
		"git branch --show-current":           {output: "feature"},
		"gh pr list --head feature --json url": {
			output: `[{"url":"https://github.com/org/repo/pull/1"},{"url":"https://github.com/org/repo/pull/2"}]`,
		},
		"git rev-parse HEAD":                        {output: "aaa"},
		"git symbolic-ref refs/remotes/origin/HEAD": {output: "refs/remotes/origin/main"},
	}}

	t.Setenv("KELOS_BASE_BRANCH", "")

	outputs := captureOutputs(r, nil)

	expected := []string{
		"branch: feature",
		"pr: https://github.com/org/repo/pull/1",
		"pr: https://github.com/org/repo/pull/2",
		"commit: aaa",
		"base-branch: main",
	}
	assertOutputLines(t, expected, outputs)
}

func TestCaptureOutputsDetachedHead(t *testing.T) {
	r := mockRunner{commands: map[string]mockResult{
		"git rev-parse --is-inside-work-tree":       {output: "true"},
		"git branch --show-current":                 {output: ""},
		"git rev-parse HEAD":                        {output: "abc123"},
		"git symbolic-ref refs/remotes/origin/HEAD": {output: "refs/remotes/origin/main"},
	}}

	t.Setenv("KELOS_BASE_BRANCH", "")

	outputs := captureOutputs(r, nil)

	expected := []string{
		"commit: abc123",
		"base-branch: main",
	}
	assertOutputLines(t, expected, outputs)
}

func TestCaptureOutputsGhFails(t *testing.T) {
	r := mockRunner{commands: map[string]mockResult{
		"git rev-parse --is-inside-work-tree":       {output: "true"},
		"git branch --show-current":                 {output: "branch"},
		"gh pr list --head branch --json url":       {err: fmt.Errorf("gh not found")},
		"git rev-parse HEAD":                        {output: "abc"},
		"git symbolic-ref refs/remotes/origin/HEAD": {output: "refs/remotes/origin/main"},
	}}

	t.Setenv("KELOS_BASE_BRANCH", "")

	outputs := captureOutputs(r, nil)

	expected := []string{
		"branch: branch",
		"commit: abc",
		"base-branch: main",
	}
	assertOutputLines(t, expected, outputs)
}

func TestCaptureOutputsMarkers(t *testing.T) {
	// Verify that Run() would emit markers by checking captureOutputs returns non-empty.
	r := mockRunner{commands: map[string]mockResult{
		"git rev-parse --is-inside-work-tree":       {output: "true"},
		"git branch --show-current":                 {output: "test"},
		"gh pr list --head test --json url":         {output: "[]"},
		"git rev-parse HEAD":                        {output: "abc"},
		"git symbolic-ref refs/remotes/origin/HEAD": {err: fmt.Errorf("no remote")},
	}}

	t.Setenv("KELOS_BASE_BRANCH", "")

	outputs := captureOutputs(r, nil)

	if len(outputs) == 0 {
		t.Fatal("expected non-empty outputs")
	}
	// Markers should NOT be in the output slice; Run() adds them when printing.
	for _, line := range outputs {
		if strings.Contains(line, "KELOS_OUTPUTS") {
			t.Errorf("markers should not be in output slice: %s", line)
		}
	}
}

func TestCaptureOutputsNoMarkersWhenEmpty(t *testing.T) {
	r := mockRunner{commands: map[string]mockResult{
		"git rev-parse --is-inside-work-tree": {err: fmt.Errorf("not a git repo")},
	}}

	t.Setenv("KELOS_BASE_BRANCH", "")

	outputs := captureOutputs(r, nil)

	if len(outputs) != 0 {
		t.Errorf("expected empty outputs, got %v", outputs)
	}
}

func TestCapturePRsInvalidJSON(t *testing.T) {
	r := mockRunner{commands: map[string]mockResult{
		"gh pr list --head branch --json url": {output: "not json"},
	}}

	prs := capturePRs(r, "branch")
	if prs != nil {
		t.Errorf("expected nil for invalid JSON, got %v", prs)
	}
}

func assertOutputLines(t *testing.T, expected, got []string) {
	t.Helper()
	if len(expected) != len(got) {
		t.Errorf("output line count mismatch: want %d, got %d\n  want: %v\n  got:  %v",
			len(expected), len(got), expected, got)
		return
	}
	for i, want := range expected {
		if got[i] != want {
			t.Errorf("line %d: want %q, got %q", i, want, got[i])
		}
	}
}

func TestCaptureOutputsWithUpstreamRepo(t *testing.T) {
	r := mockRunner{commands: map[string]mockResult{
		"git rev-parse --is-inside-work-tree": {output: "true"},
		"git branch --show-current":           {output: "fix-branch"},
		"gh pr list --head fix-branch --json url": {
			output: `[{"url":"https://github.com/my-fork/repo/pull/1"}]`,
		},
		"gh pr list --head fix-branch --json url --repo upstream-org/repo": {
			output: `[{"url":"https://github.com/upstream-org/repo/pull/99"}]`,
		},
		"git rev-parse HEAD":                        {output: "abc123"},
		"git symbolic-ref refs/remotes/origin/HEAD": {output: "refs/remotes/origin/main"},
	}}

	t.Setenv("KELOS_BASE_BRANCH", "")
	t.Setenv("KELOS_UPSTREAM_REPO", "upstream-org/repo")

	outputs := captureOutputs(r, nil)

	expected := []string{
		"branch: fix-branch",
		"pr: https://github.com/my-fork/repo/pull/1",
		"pr: https://github.com/upstream-org/repo/pull/99",
		"commit: abc123",
		"base-branch: main",
	}
	assertOutputLines(t, expected, outputs)
}

func TestCaptureOutputsUpstreamRepoNoPRs(t *testing.T) {
	r := mockRunner{commands: map[string]mockResult{
		"git rev-parse --is-inside-work-tree": {output: "true"},
		"git branch --show-current":           {output: "fix-branch"},
		"gh pr list --head fix-branch --json url": {
			output: `[]`,
		},
		"gh pr list --head fix-branch --json url --repo upstream-org/repo": {
			output: `[]`,
		},
		"git rev-parse HEAD":                        {output: "abc123"},
		"git symbolic-ref refs/remotes/origin/HEAD": {output: "refs/remotes/origin/main"},
	}}

	t.Setenv("KELOS_BASE_BRANCH", "")
	t.Setenv("KELOS_UPSTREAM_REPO", "upstream-org/repo")

	outputs := captureOutputs(r, nil)

	expected := []string{
		"branch: fix-branch",
		"commit: abc123",
		"base-branch: main",
	}
	assertOutputLines(t, expected, outputs)
}

func TestRunClaudeCodeResultStatus(t *testing.T) {
	tests := []struct {
		name       string
		detection  string
		input      string
		wantCode   int
		wantStderr string
		// wantOutputs are additional captured output lines the marker
		// block must contain.
		wantOutputs []string
		// unwantOutputs are captured output keys the marker block must
		// not contain.
		unwantOutputs []string
	}{
		{
			name:          "short completed result after many turns",
			wantOutputs:   []string{"response: T1BTLTEyMzQ=\n"},
			input:         `{"type":"result","subtype":"success","is_error":false,"stop_reason":"end_turn","terminal_reason":"completed","num_turns":41,"result":"OPS-1234","total_cost_usd":0.01}` + "\n",
			wantCode:      0,
			wantStderr:    "",
			unwantOutputs: []string{"degenerate: "},
		},
		{
			name: "manual fallback fails even after a successful result",
			input: `{"type":"system","subtype":"init","permissionMode":"default","parent_tool_use_id":null}
{"type":"result","subtype":"success","total_cost_usd":0.01,"usage":{"input_tokens":42},"result":"Read the files"}` + "\n",
			wantCode:    1,
			wantStderr:  "kelos-capture: Claude Code started in permission mode \"default\" instead of auto\n",
			wantOutputs: []string{"input-tokens: 42\n", "response: "},
		},
		{
			name:      "startup mode mismatch takes precedence over short output",
			detection: "true",
			input: `{"type":"system","subtype":"init","permissionMode":"default"}
{"type":"result","subtype":"success","num_turns":41,"total_cost_usd":0.01,"usage":{"input_tokens":42,"output_tokens":8},"result":"OPS-1234"}` + "\n",
			wantCode:      1,
			wantStderr:    "kelos-capture: Claude Code started in permission mode \"default\" instead of auto\n",
			wantOutputs:   []string{"input-tokens: 42\n", "output-tokens: 8\n", "response: T1BTLTEyMzQ=\n"},
			unwantOutputs: []string{"degenerate: "},
		},
		{
			name: "subagent modes and later changes are not startup failures",
			input: `{"type":"system","subtype":"init","permissionMode":"default","parent_tool_use_id":"tool-1"}
{"type":"system","subtype":"init","permissionMode":"default","owned_by_subagent":true}
{"type":"system","subtype":"init","permissionMode":"auto"}
{"type":"system","subtype":"status","permissionMode":"plan"}
{"type":"result","subtype":"success","total_cost_usd":0.01}` + "\n",
			wantCode: 0,
		},
		{
			name:          "completed after a denied tool call",
			input:         `{"type":"result","subtype":"success","is_error":false,"stop_reason":"end_turn","total_cost_usd":0.01,"permission_denials":[{"tool_name":"Bash"}]}` + "\n",
			wantCode:      0,
			unwantOutputs: []string{"degenerate: "},
		},
		{
			name:          "incomplete result with detection enabled",
			detection:     "true",
			input:         `{"type":"result","subtype":"success","is_error":false,"stop_reason":"tool_use","num_turns":41,"result":"Starting the next tool","total_cost_usd":0.01}` + "\n",
			wantCode:      1,
			wantStderr:    "kelos-capture: Claude Code run incomplete (stop_reason=tool_use)\n",
			unwantOutputs: []string{"degenerate: "},
		},
		{
			// The degenerate marker and the response are both emitted
			// on the failing attempt so downstream consumers can tell
			// this failure apart from any other.
			name:        "degenerate result with detection enabled",
			detection:   "true",
			input:       `{"type":"result","subtype":"success","is_error":false,"stop_reason":"end_turn","terminal_reason":"completed","num_turns":41,"result":"` + garbledResultJSON + `","total_cost_usd":0.01}` + "\n",
			wantCode:    1,
			wantStderr:  "kelos-capture: Claude Code returned a degenerate final message (degenerate_output=turns=41,chars=44)\n",
			wantOutputs: []string{"degenerate: true\n", "response: "},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("KELOS_BASE_BRANCH", "")
			commandRunner := mockRunner{commands: map[string]mockResult{
				"git rev-parse --is-inside-work-tree": {err: fmt.Errorf("not a git repo")},
			}}
			var stdout, stderr bytes.Buffer
			gotCode := run("claude-code", tt.detection, strings.NewReader(tt.input), &stdout, &stderr, commandRunner)
			if gotCode != tt.wantCode {
				t.Fatalf("run() exit code = %d, want %d", gotCode, tt.wantCode)
			}
			if stderr.String() != tt.wantStderr {
				t.Fatalf("stderr = %q, want %q", stderr.String(), tt.wantStderr)
			}
			if !strings.HasPrefix(stdout.String(), tt.input) {
				t.Fatalf("stdout does not preserve agent output: %q", stdout.String())
			}
			if !strings.Contains(stdout.String(), markerStart+"\n") ||
				!strings.Contains(stdout.String(), "cost-usd: 0.01\n") ||
				!strings.Contains(stdout.String(), markerEnd+"\n") {
				t.Fatalf("stdout is missing captured outputs: %q", stdout.String())
			}
			for _, want := range tt.wantOutputs {
				if !strings.Contains(stdout.String(), want) {
					t.Fatalf("stdout is missing %q: %q", want, stdout.String())
				}
			}
			for _, unwant := range tt.unwantOutputs {
				if strings.Contains(stdout.String(), unwant) {
					t.Fatalf("stdout unexpectedly contains %q: %q", unwant, stdout.String())
				}
			}
		})
	}
}

func TestMain(m *testing.M) {
	// Ensure env vars don't leak between tests by clearing them.
	os.Unsetenv("KELOS_BASE_BRANCH")
	os.Unsetenv("KELOS_AGENT_TYPE")
	os.Unsetenv("KELOS_UPSTREAM_REPO")
	os.Exit(m.Run())
}

func TestRunInvalidDetectionSetting(t *testing.T) {
	var stderr bytes.Buffer
	code := run("claude-code", "sometimes", strings.NewReader(""), &bytes.Buffer{}, &stderr, mockRunner{})
	if code != 1 || !strings.Contains(stderr.String(), detectDegenerateOutputEnv) {
		t.Fatalf("run() returned %d, stderr = %q", code, stderr.String())
	}
}

func TestResultsCaptureKeepsResponseOnlyInLogs(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("KELOS_RESULTS_DIR", dir)
	t.Setenv("KELOS_RESULTS_RECEIPT", dir+"/receipt")
	t.Setenv("KELOS_RESULTS_TASK_UID", "abc")
	t.Setenv("KELOS_BASE_BRANCH", "")
	input := `{"type":"result","result":"private text","usage":{"inputTokens":42}}`
	var stdout, stderr bytes.Buffer
	if run("cursor", "", strings.NewReader(input), &stdout, &stderr, mockRunner{}) != 0 {
		t.Fatal(stderr.String())
	}
	if stdout.String() != input+"\n" {
		t.Fatalf("unexpected stdout %q", stdout.String())
	}
	data, err := os.ReadFile(dir + "/receipt")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"uid":"abc","outputs":["input-tokens: 42"]}` {
		t.Fatalf("unexpected receipt %s", data)
	}
}

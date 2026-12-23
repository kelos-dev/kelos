package sessionruntime

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestClaudeCommandArgsAutoPermissions(t *testing.T) {
	for _, resume := range []bool{false, true} {
		args := claudeCommandArgs(ProviderConfig{}, "session-id", resume)
		for flag, value := range map[string]string{"--permission-mode": "auto", "--permission-prompt-tool": "stdio"} {
			if i := slices.Index(args, flag); i < 0 || i+1 >= len(args) || args[i+1] != value {
				t.Fatalf("Claude Code arguments = %v, want %s %s", args, flag, value)
			}
		}
		if slices.Contains(args, "--dangerously-skip-permissions") || slices.Contains(args, "--permission-prompts") {
			t.Fatalf("Claude Code arguments = %v, want auto permissions with interactive questions", args)
		}
	}
}

func TestClaudeDeniesToolApproval(t *testing.T) {
	stdin := &channelWriteCloser{writes: make(chan []byte, 1)}
	provider := ClaudeProvider{stdin: stdin, sessionID: "session-1"}
	provider.handleControlRequest([]byte(`{"type":"control_request","request_id":"request-1","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":"secret"}}}`))
	var response struct {
		Type     string `json:"type"`
		Response struct {
			Subtype   string            `json:"subtype"`
			RequestID string            `json:"request_id"`
			Response  map[string]string `json:"response"`
		} `json:"response"`
	}
	if err := json.Unmarshal(<-stdin.writes, &response); err != nil {
		t.Fatal(err)
	}
	reply := response.Response
	if response.Type != "control_response" || reply.Subtype != "success" || reply.RequestID != "request-1" ||
		reply.Response["behavior"] != "deny" || reply.Response["message"] != "Kelos Sessions cannot grant tool approvals" {
		t.Fatalf("Claude Code control response = %+v", response)
	}
}

func TestCodexThreadParamsBypassApprovalsAndSandbox(t *testing.T) {
	provider := CodexProvider{config: ProviderConfig{WorkingDir: "/workspace/repo"}}
	params := provider.threadParams(map[string]any{})
	if params["approvalPolicy"] != "never" {
		t.Fatalf("approvalPolicy = %v, want never", params["approvalPolicy"])
	}
	if params["sandbox"] != "danger-full-access" {
		t.Fatalf("sandbox = %v, want danger-full-access", params["sandbox"])
	}
	if reviewer, ok := params["approvalsReviewer"]; ok {
		t.Fatalf("approvalsReviewer = %v, want unset", reviewer)
	}
}

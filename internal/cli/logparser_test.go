package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestParseAndFormatLogs(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantStdout string
		wantStderr string
	}{
		{
			name:       "system init event",
			input:      `{"type":"system","subtype":"init","model":"claude-sonnet-4-20250514"}`,
			wantStdout: "",
			wantStderr: "[init] model=claude-sonnet-4-20250514\n",
		},
		{
			name: "permission warnings exclude denial details",
			input: strings.Join([]string{
				`{"type":"system","subtype":"init","permissionMode":"default"}`,
				`{"type":"system","subtype":"permission_denied","tool_name":"Bash","message":"secret command","decision_reason":"secret reason"}`,
				`{"type":"result","subtype":"success","is_error":false,"num_turns":2,"permission_denials":[{"tool_name":"Bash","tool_input":{"command":"secret command"}}]}`,
			}, "\n"),
			wantStderr: "[warning] Claude Code reported permission mode \"default\" instead of auto\n" +
				"[warning] Claude Code blocked a call to \"Bash\"\n" +
				"[warning] Claude Code reported blocked calls to \"Bash\". Verify that required actions completed\n" +
				"\n[result] completed (2 turns, $0.0000)\n",
		},
		{
			name:       "assistant text",
			input:      `{"type":"assistant","message":{"content":[{"type":"text","text":"Hello world"}]}}`,
			wantStdout: "Hello world\n",
			wantStderr: "\n--- Turn 1 ---\n",
		},
		{
			name:       "assistant tool_use without input",
			input:      `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read"}]}}`,
			wantStdout: "",
			wantStderr: "\n--- Turn 1 ---\n[tool] Read\n",
		},
		{
			name:       "assistant tool_use with input",
			input:      `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"/src/main.go"}}]}}`,
			wantStdout: "",
			wantStderr: "\n--- Turn 1 ---\n[tool] Read: /src/main.go\n",
		},
		{
			name:       "assistant text and tool_use with input",
			input:      `{"type":"assistant","message":{"content":[{"type":"text","text":"Let me check."},{"type":"tool_use","name":"Edit","input":{"file_path":"/src/main.go","old_string":"foo","new_string":"bar"}}]}}`,
			wantStdout: "Let me check.\n",
			wantStderr: "\n--- Turn 1 ---\n[tool] Edit: /src/main.go\n",
		},
		{
			name: "one turn per visible assistant response",
			input: strings.Join([]string{
				`{"type":"assistant","message":{"id":"msg_A","content":[{"type":"thinking","thinking":"","signature":"abc"}]}}`,
				`{"type":"assistant","message":{"id":"msg_A","content":[{"type":"tool_use","name":"Bash","input":{"command":"ls"}}]}}`,
				`{"type":"assistant","message":{"id":"msg_A","content":[{"type":"tool_use","name":"Read","input":{"file_path":"main.go"}}]}}`,
				`{"type":"assistant","message":{"id":"msg_B","content":[{"type":"thinking","thinking":"","signature":"def"}]}}`,
				`{"type":"assistant","message":{"id":"msg_C","content":[{"type":"text","text":"Done."}]}}`,
				`{"type":"result","subtype":"success","num_turns":3,"total_cost_usd":0.05}`,
			}, "\n"),
			wantStdout: "Done.\n",
			wantStderr: "\n--- Turn 1 ---\n[tool] Bash: ls\n[tool] Read: main.go\n\n--- Turn 2 ---\n\n[result] completed (3 turns, $0.0500)\n",
		},
		{
			name: "server tool call and text share a turn",
			input: strings.Join([]string{
				`{"type":"assistant","message":{"id":"msg_A","content":[{"type":"server_tool_use","name":"web_search","input":{"query":"kelos"}}]}}`,
				`{"type":"assistant","message":{"id":"msg_A","content":[{"type":"web_search_tool_result","content":[]}]}}`,
				`{"type":"assistant","message":{"id":"msg_A","content":[{"type":"text","text":"Found it."}]}}`,
			}, "\n"),
			wantStdout: "Found it.\n",
			wantStderr: "\n--- Turn 1 ---\n[tool] web_search\n",
		},
		{
			name: "assistant events without IDs start separate turns only for visible content",
			input: strings.Join([]string{
				`{"type":"assistant"}`,
				`{"type":"assistant","message":{"content":[{"type":"text","text":""}]}}`,
				`{"type":"assistant","message":{"content":[{"type":"text","text":"First"}]}}`,
				`{"type":"assistant","message":{"content":[{"type":"text","text":"Second"}]}}`,
			}, "\n"),
			wantStdout: "First\nSecond\n",
			wantStderr: "\n--- Turn 1 ---\n\n--- Turn 2 ---\n",
		},
		{
			name:       "bash tool shows command",
			input:      `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"go test ./..."}}]}}`,
			wantStdout: "",
			wantStderr: "\n--- Turn 1 ---\n[tool] Bash: go test ./...\n",
		},
		{
			name:       "glob tool shows pattern",
			input:      `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Glob","input":{"pattern":"**/*.go"}}]}}`,
			wantStdout: "",
			wantStderr: "\n--- Turn 1 ---\n[tool] Glob: **/*.go\n",
		},
		{
			name:       "grep tool shows pattern",
			input:      `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Grep","input":{"pattern":"func main","path":"/src"}}]}}`,
			wantStdout: "",
			wantStderr: "\n--- Turn 1 ---\n[tool] Grep: func main\n",
		},
		{
			name:       "unknown tool shows only name",
			input:      `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"CustomTool","input":{"foo":"bar"}}]}}`,
			wantStdout: "",
			wantStderr: "\n--- Turn 1 ---\n[tool] CustomTool\n",
		},
		{
			name:       "result success",
			input:      `{"type":"result","subtype":"success","result":"done","is_error":false,"num_turns":3,"total_cost_usd":0.0142}`,
			wantStdout: "",
			wantStderr: "\n[result] completed (3 turns, $0.0142)\n",
		},
		{
			name:       "result incomplete tool use",
			input:      `{"type":"result","subtype":"success","result":"Starting the next tool","is_error":false,"stop_reason":"tool_use","num_turns":9,"total_cost_usd":0.0142}`,
			wantStdout: "",
			wantStderr: "\n[result] incomplete (stop_reason=tool_use) (9 turns, $0.0142)\n",
		},
		{
			name:       "result incomplete terminal reason",
			input:      `{"type":"result","subtype":"success","result":"Starting the next tool","is_error":false,"stop_reason":"tool_use","terminal_reason":"aborted_tools","num_turns":9,"total_cost_usd":0.0142}`,
			wantStdout: "",
			wantStderr: "\n[result] incomplete (terminal_reason=aborted_tools, stop_reason=tool_use) (9 turns, $0.0142)\n",
		},
		{
			name:       "result error",
			input:      `{"type":"result","result":"something went wrong","is_error":true,"num_turns":1,"total_cost_usd":0.001}`,
			wantStdout: "something went wrong\n",
			wantStderr: "\n[result] error (1 turns, $0.0010)\n",
		},
		{
			name:       "non-JSON line passes through",
			input:      "this is plain text",
			wantStdout: "this is plain text\n",
			wantStderr: "",
		},
		{
			name:       "unknown type ignored",
			input:      `{"type":"user","message":{"content":[{"type":"tool_result"}]}}`,
			wantStdout: "",
			wantStderr: "",
		},
		{
			name: "mixed events sequence with tool inputs",
			input: strings.Join([]string{
				`{"type":"system","subtype":"init","model":"claude-sonnet-4-6","permissionMode":"auto"}`,
				`{"type":"assistant","message":{"content":[{"type":"text","text":"I'll fix the bug."},{"type":"tool_use","name":"Read","input":{"file_path":"/src/main.go"}}]}}`,
				`{"type":"user","message":{"content":[{"type":"tool_result"}]}}`,
				`{"type":"assistant","message":{"content":[{"type":"text","text":"Done."},{"type":"tool_use","name":"Edit","input":{"file_path":"/src/main.go","old_string":"old","new_string":"new"}}]}}`,
				`{"type":"result","subtype":"success","result":"done","is_error":false,"num_turns":2,"total_cost_usd":0.05}`,
			}, "\n"),
			wantStdout: "I'll fix the bug.\nDone.\n",
			wantStderr: "[init] model=claude-sonnet-4-6\n\n--- Turn 1 ---\n[tool] Read: /src/main.go\n\n--- Turn 2 ---\n[tool] Edit: /src/main.go\n\n[result] completed (2 turns, $0.0500)\n",
		},
		{
			name:       "empty lines skipped",
			input:      "\n\n" + `{"type":"system","subtype":"init","model":"test"}` + "\n\n",
			wantStdout: "",
			wantStderr: "[init] model=test\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			err := ParseAndFormatLogs(strings.NewReader(tt.input), &stdout, &stderr)
			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}
			if got := stdout.String(); got != tt.wantStdout {
				t.Errorf("stdout:\n got: %q\nwant: %q", got, tt.wantStdout)
			}
			if got := stderr.String(); got != tt.wantStderr {
				t.Errorf("stderr:\n got: %q\nwant: %q", got, tt.wantStderr)
			}
		})
	}
}

// TestParseAndFormatLogs_LargeLine verifies the scanner handles NDJSON lines
// larger than 1 MB without returning bufio.ErrTooLong. A single stream-json
// line (e.g., a Read tool result on a large file) can easily exceed 1 MB.
func TestParseAndFormatLogs_LargeLine(t *testing.T) {
	largeText := strings.Repeat("a", 2*1024*1024)
	event := map[string]interface{}{
		"type": "assistant",
		"message": map[string]interface{}{
			"content": []map[string]interface{}{
				{"type": "text", "text": largeText},
			},
		},
	}
	line, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("Failed to marshal event: %v", err)
	}

	var stdout, stderr bytes.Buffer
	if err := ParseAndFormatLogs(bytes.NewReader(line), &stdout, &stderr); err != nil {
		t.Fatalf("ParseAndFormatLogs returned error on >1MB line: %v", err)
	}
	if !strings.Contains(stdout.String(), largeText) {
		t.Errorf("stdout did not contain the large text payload")
	}
}

func TestToolInputSummary(t *testing.T) {
	tests := []struct {
		name     string
		toolName string
		input    interface{}
		rawJSON  string // if set, used directly instead of marshaling input
		want     string
	}{
		{
			name:     "Read with file_path",
			toolName: "Read",
			input:    map[string]interface{}{"file_path": "/workspace/main.go"},
			want:     "/workspace/main.go",
		},
		{
			name:     "Write with file_path",
			toolName: "Write",
			input:    map[string]interface{}{"file_path": "/workspace/out.txt", "content": "hello"},
			want:     "/workspace/out.txt",
		},
		{
			name:     "Edit with file_path",
			toolName: "Edit",
			input:    map[string]interface{}{"file_path": "/workspace/main.go", "old_string": "a", "new_string": "b"},
			want:     "/workspace/main.go",
		},
		{
			name:     "Bash with command",
			toolName: "Bash",
			input:    map[string]interface{}{"command": "make test"},
			want:     "make test",
		},
		{
			name:     "Glob with pattern",
			toolName: "Glob",
			input:    map[string]interface{}{"pattern": "**/*.ts"},
			want:     "**/*.ts",
		},
		{
			name:     "Grep with pattern",
			toolName: "Grep",
			input:    map[string]interface{}{"pattern": "TODO", "path": "/src"},
			want:     "TODO",
		},
		{
			name:     "WebFetch with url",
			toolName: "WebFetch",
			input:    map[string]interface{}{"url": "https://example.com"},
			want:     "https://example.com",
		},
		{
			name:     "Task with description",
			toolName: "Task",
			input:    map[string]interface{}{"description": "Run unit tests"},
			want:     "Run unit tests",
		},
		{
			name:     "WebSearch with query",
			toolName: "WebSearch",
			input:    map[string]interface{}{"query": "golang context"},
			want:     "golang context",
		},
		{
			name:     "nil input returns empty",
			toolName: "Read",
			input:    nil,
			want:     "",
		},
		{
			name:     "empty input object returns empty",
			toolName: "Read",
			input:    map[string]interface{}{},
			want:     "",
		},
		{
			name:     "unknown tool returns empty",
			toolName: "CustomTool",
			input:    map[string]interface{}{"query": "hello"},
			want:     "",
		},
		{
			name:     "invalid JSON input returns empty",
			toolName: "Read",
			rawJSON:  `{invalid json}`,
			want:     "",
		},
		{
			name:     "long summary is truncated",
			toolName: "Bash",
			input:    map[string]interface{}{"command": strings.Repeat("a", 200)},
			want:     strings.Repeat("a", 120) + "...",
		},
		{
			name:     "multibyte runes are not split on truncation",
			toolName: "Bash",
			input:    map[string]interface{}{"command": strings.Repeat("\u4e16", 200)},
			want:     strings.Repeat("\u4e16", 120) + "...",
		},
		{
			name:     "newlines in summary are escaped",
			toolName: "Bash",
			input:    map[string]interface{}{"command": "echo hello\necho world"},
			want:     "echo hello\\necho world",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var raw json.RawMessage
			if tt.rawJSON != "" {
				raw = json.RawMessage(tt.rawJSON)
			} else if tt.input != nil {
				b, err := json.Marshal(tt.input)
				if err != nil {
					t.Fatalf("Failed to marshal input: %v", err)
				}
				raw = b
			}
			got := toolInputSummary(tt.toolName, raw)
			if got != tt.want {
				t.Errorf("toolInputSummary(%q, ...):\n got: %q\nwant: %q", tt.toolName, got, tt.want)
			}
		})
	}
}

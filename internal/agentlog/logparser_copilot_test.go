package agentlog

import (
	"strings"
	"testing"
)

func TestParseAndFormatCopilotLogs(t *testing.T) {
	const logs = `setup output
{"type":"session.start","data":{"selectedModel":"test-model"}}
{"type":"user.message","data":{"content":"check file"}}
{"type":"tool.execution_start","data":{"toolName":"view"}}
{"type":"assistant.message_delta","data":{"deltaContent":"done"}}
{"type":"assistant.message","data":{"content":"done"}}
{"type":"result","exitCode":0}
`
	var stdout, stderr strings.Builder
	if err := parseAndFormatCopilotLogs(strings.NewReader(logs), &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if got := stdout.String(); got != "setup output\ndone\n" {
		t.Errorf("stdout = %q", got)
	}
	if got := stderr.String(); got != "[init] model=test-model\n[tool] view\n[result] completed\n" {
		t.Errorf("stderr = %q", got)
	}
}

func TestCopilotLogsReportFailure(t *testing.T) {
	const logs = `{"type":"session.error","data":{"message":"Invalid request"}}
{"type":"result","exitCode":1}
`
	var stdout, stderr strings.Builder
	if err := parseAndFormatCopilotLogs(strings.NewReader(logs), &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if got := stderr.String(); got != "[error] Invalid request\n[result] error (exit=1)\n" {
		t.Errorf("stderr = %q", got)
	}
}

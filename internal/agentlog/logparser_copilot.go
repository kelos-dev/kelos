package agentlog

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
)

func parseAndFormatCopilotLogs(r io.Reader, stdout, stderr io.Writer) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var event struct {
			Type     string `json:"type"`
			ExitCode int    `json:"exitCode"`
			Data     struct {
				SelectedModel string `json:"selectedModel"`
				Content       string `json:"content"`
				ToolName      string `json:"toolName"`
				Message       string `json:"message"`
			} `json:"data"`
		}
		if err := json.Unmarshal(line, &event); err != nil {
			fmt.Fprintf(stdout, "%s\n", line)
			continue
		}
		switch event.Type {
		case "session.start":
			if event.Data.SelectedModel != "" {
				fmt.Fprintf(stderr, "[init] model=%s\n", event.Data.SelectedModel)
			}
		case "assistant.message":
			if event.Data.Content != "" {
				fmt.Fprintln(stdout, event.Data.Content)
			}
		case "tool.execution_start":
			fmt.Fprintf(stderr, "[tool] %s\n", event.Data.ToolName)
		case "session.error":
			fmt.Fprintf(stderr, "[error] %s\n", event.Data.Message)
		case "result":
			if event.ExitCode == 0 {
				fmt.Fprintln(stderr, "[result] completed")
			} else {
				fmt.Fprintf(stderr, "[result] error (exit=%d)\n", event.ExitCode)
			}
		}
	}
	return scanner.Err()
}

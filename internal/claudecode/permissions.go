package claudecode

import (
	"fmt"
	"strings"
)

// PermissionEvent excludes the tool inputs and free-form reasons that can
// contain sensitive arguments in Claude Code's permission messages.
type PermissionEvent struct {
	ParentToolUseID   string `json:"parent_tool_use_id"`
	OwnedBySubagent   bool   `json:"owned_by_subagent"`
	PermissionMode    string `json:"permissionMode"`
	ToolName          string `json:"tool_name"`
	PermissionDenials []struct {
		ToolName string `json:"tool_name"`
	} `json:"permission_denials"`
}

// PermissionWarning reports blocked calls independently of turn completion.
func (e PermissionEvent) PermissionWarning(eventType, subtype string) string {
	switch eventType {
	case "system":
		switch subtype {
		case "init", "status":
			if e.ParentToolUseID == "" && !e.OwnedBySubagent && e.PermissionMode != "" && e.PermissionMode != "auto" {
				return fmt.Sprintf("Claude Code reported permission mode %q instead of auto", e.PermissionMode)
			}
		case "permission_denied":
			if e.ToolName != "AskUserQuestion" {
				return fmt.Sprintf("Claude Code blocked a call to %q", e.ToolName)
			}
		}
	case "result":
		// A denial can appear only in the final result, including on success.
		var tools []string
		for _, denial := range e.PermissionDenials {
			// Claude Code records cancelled Session questions as denials.
			if denial.ToolName != "AskUserQuestion" {
				tools = append(tools, fmt.Sprintf("%q", denial.ToolName))
			}
		}
		if len(tools) > 0 {
			return fmt.Sprintf("Claude Code reported blocked calls to %s. Verify that required actions completed", strings.Join(tools, ", "))
		}
	}
	return ""
}

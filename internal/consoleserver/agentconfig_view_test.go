package consoleserver

import (
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

func TestNewConsoleAgentConfigViewSummarizesEverything(t *testing.T) {
	config := &kelos.AgentConfig{
		ObjectMeta: metav1.ObjectMeta{Name: "aidlc-config"},
		Spec: kelos.AgentConfigSpec{
			AgentsMD: "## Conductor\nDo the thing.",
			Plugins: []kelos.PluginSpec{{
				Name: "team",
				Skills: []kelos.SkillDefinition{
					{Name: "aidlc-requirements", Content: "---\nname: aidlc-requirements\ndescription: Turns the issue into requirements\n---\n# Body", Files: []kelos.SkillFile{{Path: "a.md", Content: "12345"}}},
					{Name: "plain", Content: "# Title\n\nFirst real line.\nSecond."},
				},
				Agents: []kelos.AgentDefinition{
					{Name: "reviewer", Content: "---\nname: reviewer\ndescription: >\n  Independent reviewer\n  of stage artifacts\ntools: Read, Grep\n---\nbody"},
				},
			}},
			MCPServers: []kelos.MCPServerSpec{{Name: "docs", Type: "http"}},
			Skills:     []kelos.SkillsShSpec{{Source: "owner/repo", Skill: "lint"}},
		},
	}

	view := newConsoleAgentConfigView(config)
	if view.Instructions != "## Conductor\nDo the thing." || view.InstructionsTruncated {
		t.Errorf("instructions = %q truncated=%v", view.Instructions, view.InstructionsTruncated)
	}
	if len(view.Plugins) != 1 || view.Plugins[0] != "team" {
		t.Errorf("plugins = %v", view.Plugins)
	}
	if len(view.Skills) != 2 {
		t.Fatalf("got %d skills, want 2", len(view.Skills))
	}
	if got := view.Skills[0]; got.Name != "aidlc-requirements" || got.Description != "Turns the issue into requirements" || got.Plugin != "team" || got.Files != 1 {
		t.Errorf("skill 0 = %+v", got)
	}
	if got := view.Skills[1].Description; got != "First real line." {
		t.Errorf("a skill without front matter must fall back to its first plain line, got %q", got)
	}
	if got := view.Agents[0]; got.Description != "Independent reviewer of stage artifacts" || got.Tools != "Read, Grep" {
		t.Errorf("folded description and tools not parsed: %+v", got)
	}
	if got := view.MCPServers[0]; got.Name != "docs" || got.Type != "http" {
		t.Errorf("mcp server = %+v", got)
	}
	if len(view.Packages) != 1 || view.Packages[0] != "owner/repo (lint)" {
		t.Errorf("packages = %v", view.Packages)
	}
	if got, want := consoleAgentConfigSummary(config), "2 skills · 1 subagent · 1 MCP server · 1 skill package · instructions 26 B"; got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
}

func TestNewConsoleAgentConfigViewNeverReturnsNullLists(t *testing.T) {
	view := newConsoleAgentConfigView(&kelos.AgentConfig{})
	if view.Plugins == nil || view.Skills == nil || view.Agents == nil || view.MCPServers == nil || view.Packages == nil {
		t.Errorf("lists must be empty, not nil, so the JSON has [] and not null: %+v", view)
	}
	if got := consoleAgentConfigSummary(&kelos.AgentConfig{}); !strings.HasPrefix(got, "Empty") {
		t.Errorf("an empty config must say so, got %q", got)
	}
}

func TestNewConsoleAgentConfigViewTruncatesLargeInstructions(t *testing.T) {
	config := &kelos.AgentConfig{Spec: kelos.AgentConfigSpec{AgentsMD: strings.Repeat("é", maxConsoleInstructionsBytes)}}
	view := newConsoleAgentConfigView(config)
	if !view.InstructionsTruncated || len(view.Instructions) > maxConsoleInstructionsBytes {
		t.Errorf("instructions must be capped, got %d bytes truncated=%v", len(view.Instructions), view.InstructionsTruncated)
	}
	if strings.ToValidUTF8(view.Instructions, "") != view.Instructions {
		t.Error("truncation must not split a multi-byte character")
	}
}

func TestConsoleWorkspaceDetailHidesEmbeddedCredentials(t *testing.T) {
	workspace := &kelos.Workspace{Spec: kelos.WorkspaceSpec{Repo: "https://user:secret@github.com/acme/app.git", Ref: "main"}}
	_, detail := consoleResourceDisplay(workspace)
	if detail != "https://github.com/acme/app.git @ main" {
		t.Errorf("detail = %q, want the URL without credentials and with the ref", detail)
	}
}

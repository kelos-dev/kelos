package consoleserver

import (
	"fmt"
	"strings"
	"unicode/utf8"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

const (
	maxConsoleInstructionsBytes = 20000
	maxConsoleDescriptionRunes  = 200
)

// consoleAgentConfigView is a read-only, human-friendly summary of an
// AgentConfig for the Console. It carries names, descriptions and sizes only:
// MCP server settings, which can hold credentials, are never included.
type consoleAgentConfigView struct {
	CanEdit               bool                     `json:"canEdit,omitempty"`
	Instructions          string                   `json:"instructions,omitempty"`
	InstructionsTruncated bool                     `json:"instructionsTruncated,omitempty"`
	Plugins               []string                 `json:"plugins"`
	Skills                []consoleAgentConfigItem `json:"skills"`
	Agents                []consoleAgentConfigItem `json:"agents"`
	MCPServers            []consoleAgentConfigItem `json:"mcpServers"`
	Packages              []string                 `json:"packages"`
}

type consoleAgentConfigItem struct {
	Plugin      string `json:"plugin,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Tools       string `json:"tools,omitempty"`
	Type        string `json:"type,omitempty"`
	Files       int    `json:"files,omitempty"`
	Bytes       int    `json:"bytes,omitempty"`
	// Editable items carry what the guided editor needs to prefill its form:
	// the full one-line description and the Markdown after the front matter.
	Editable       bool   `json:"editable,omitempty"`
	RawDescription string `json:"rawDescription,omitempty"`
	Body           string `json:"body,omitempty"`
}

func newConsoleAgentConfigView(config *kelos.AgentConfig) *consoleAgentConfigView {
	view := &consoleAgentConfigView{
		Plugins:    []string{},
		Skills:     []consoleAgentConfigItem{},
		Agents:     []consoleAgentConfigItem{},
		MCPServers: []consoleAgentConfigItem{},
		Packages:   []string{},
	}
	view.Instructions = config.Spec.AgentsMD
	if len(view.Instructions) > maxConsoleInstructionsBytes {
		view.Instructions = strings.ToValidUTF8(view.Instructions[:maxConsoleInstructionsBytes], "")
		view.InstructionsTruncated = true
	}
	for _, plugin := range config.Spec.Plugins {
		view.Plugins = append(view.Plugins, plugin.Name)
		for _, skill := range plugin.Skills {
			size := len(skill.Content)
			for _, file := range skill.Files {
				size += len(file.Content)
			}
			item := consoleAgentConfigItem{
				Plugin:      plugin.Name,
				Name:        skill.Name,
				Description: consoleDescription(skill.Content),
				Files:       len(skill.Files),
				Bytes:       size,
			}
			fillEditableItem(&item, skill.Content)
			view.Skills = append(view.Skills, item)
		}
		for _, agent := range plugin.Agents {
			item := consoleAgentConfigItem{
				Plugin:      plugin.Name,
				Name:        agent.Name,
				Description: consoleDescription(agent.Content),
				Tools:       consoleFrontMatterValue(agent.Content, "tools"),
				Bytes:       len(agent.Content),
			}
			fillEditableItem(&item, agent.Content)
			view.Agents = append(view.Agents, item)
		}
	}
	for _, server := range config.Spec.MCPServers {
		view.MCPServers = append(view.MCPServers, consoleAgentConfigItem{Name: server.Name, Type: server.Type})
	}
	for _, pkg := range config.Spec.Skills {
		source := pkg.Source
		if pkg.Skill != "" {
			source += " (" + pkg.Skill + ")"
		}
		view.Packages = append(view.Packages, source)
	}
	return view
}

// consoleAgentConfigSummary is the one-line summary shown in lists.
func consoleAgentConfigSummary(config *kelos.AgentConfig) string {
	view := newConsoleAgentConfigView(config)
	var parts []string
	if count := len(view.Skills); count > 0 {
		parts = append(parts, consolePlural(count, "skill"))
	}
	if count := len(view.Agents); count > 0 {
		parts = append(parts, consolePlural(count, "subagent"))
	}
	if count := len(view.MCPServers); count > 0 {
		parts = append(parts, consolePlural(count, "MCP server"))
	}
	if count := len(view.Packages); count > 0 {
		parts = append(parts, consolePlural(count, "skill package"))
	}
	if config.Spec.AgentsMD != "" {
		parts = append(parts, "instructions "+consoleSize(len(config.Spec.AgentsMD)))
	}
	if len(parts) == 0 {
		return "Empty: no instructions, skills or subagents"
	}
	return strings.Join(parts, " · ")
}

func consolePlural(count int, noun string) string {
	if count == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", count, noun)
}

func consoleSize(bytes int) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	return fmt.Sprintf("%.1f KB", float64(bytes)/1024)
}

// consoleDescription returns the front matter description of a Markdown
// document, or its first plain line when it has none.
func consoleDescription(content string) string {
	description := consoleFrontMatterValue(content, "description")
	if description == "" {
		description = consoleFirstParagraphLine(content)
	}
	return truncateConsoleRunes(description, maxConsoleDescriptionRunes)
}

// consoleFrontMatterValue reads one key of a leading "---" block. It supports
// plain values and the folded and literal block forms of a multi-line value.
func consoleFrontMatterValue(content, key string) string {
	lines := strings.Split(content, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return ""
	}
	for index := 1; index < len(lines); index++ {
		line := strings.TrimRight(lines[index], "\r")
		if strings.TrimSpace(line) == "---" {
			return ""
		}
		value, found := strings.CutPrefix(line, key+":")
		if !found {
			continue
		}
		value = strings.TrimSpace(value)
		if strings.HasPrefix(value, ">") || strings.HasPrefix(value, "|") {
			var parts []string
			for _, next := range lines[index+1:] {
				next = strings.TrimRight(next, "\r")
				if next == "" || (next[0] != ' ' && next[0] != '\t') {
					break
				}
				parts = append(parts, strings.TrimSpace(next))
			}
			return strings.Join(parts, " ")
		}
		return strings.Trim(value, `"'`)
	}
	return ""
}

func consoleFirstParagraphLine(content string) string {
	lines := strings.Split(content, "\n")
	start := 0
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for index := 1; index < len(lines); index++ {
			if strings.TrimSpace(lines[index]) == "---" {
				start = index + 1
				break
			}
		}
	}
	for _, line := range lines[start:] {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ">") || strings.HasPrefix(line, "```") {
			continue
		}
		return line
	}
	return ""
}

func truncateConsoleRunes(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return strings.TrimSpace(string(runes[:limit-1])) + "…"
}

// fillEditableItem adds the form prefill for items small enough to edit safely
// in the Console. Larger items stay editable in YAML only, so a form can never
// silently cut their content.
func fillEditableItem(item *consoleAgentConfigItem, content string) {
	if len(content) > maxEditableItemBytes {
		return
	}
	item.Editable = true
	item.RawDescription = consoleFrontMatterValue(content, "description")
	item.Body = consoleBody(content)
}

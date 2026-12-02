package consoleserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

// defaultAgentConfigPlugin names the plugin the Console creates when an
// AgentConfig has none, matching the name the Kelos CLI uses.
const defaultAgentConfigPlugin = "kelos"

var (
	agentConfigItemName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)
	agentConfigName     = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
	plainYAMLScalar     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 .,()/_+=-]*$`)
	reservedYAMLScalars = map[string]bool{"true": true, "false": true, "yes": true, "no": true, "null": true, "on": true, "off": true, "y": true, "n": true, "~": true}
)

const (
	maxEditableItemBytes       = 60000
	maxItemDescriptionRunes    = 300
	maxItemToolsRunes          = 200
	agentConfigOpCreate        = "create"
	agentConfigOpSetAgentsMD   = "setInstructions"
	agentConfigOpUpsertSkill   = "upsertSkill"
	agentConfigOpRemoveSkill   = "removeSkill"
	agentConfigOpUpsertSubagnt = "upsertAgent"
	agentConfigOpRemoveSubagnt = "removeAgent"
)

// agentConfigPatch is one guided edit of an AgentConfig. Each operation
// touches only the item it names and leaves the rest of the spec as it was.
type agentConfigPatch struct {
	Op          string  `json:"op"`
	Plugin      string  `json:"plugin,omitempty"`
	Name        string  `json:"name,omitempty"`
	Description string  `json:"description,omitempty"`
	Tools       string  `json:"tools,omitempty"`
	Body        string  `json:"body,omitempty"`
	AgentsMD    *string `json:"agentsMD,omitempty"`
}

// applyAgentConfigPatch applies a guided edit to spec.
func applyAgentConfigPatch(spec *kelos.AgentConfigSpec, patch agentConfigPatch) error {
	switch patch.Op {
	case agentConfigOpSetAgentsMD:
		if patch.AgentsMD == nil {
			return errors.New("agentsMD is required")
		}
		spec.AgentsMD = *patch.AgentsMD
		return nil
	case agentConfigOpUpsertSkill:
		return upsertAgentConfigItem(spec, patch, true)
	case agentConfigOpUpsertSubagnt:
		return upsertAgentConfigItem(spec, patch, false)
	case agentConfigOpRemoveSkill:
		return removeAgentConfigItem(spec, patch, true)
	case agentConfigOpRemoveSubagnt:
		return removeAgentConfigItem(spec, patch, false)
	default:
		return fmt.Errorf("unknown operation %q", patch.Op)
	}
}

func validateAgentConfigItem(patch agentConfigPatch, skill bool) error {
	if !agentConfigItemName.MatchString(patch.Name) {
		return errors.New("name must start with a letter or digit and use only letters, digits, dots, underscores and hyphens (up to 63 characters)")
	}
	description := strings.TrimSpace(patch.Description)
	if description == "" {
		return errors.New("description is required: say in one line when this should be used")
	}
	if strings.ContainsAny(description, "\r\n") || len([]rune(description)) > maxItemDescriptionRunes {
		return fmt.Errorf("description must be one line of at most %d characters", maxItemDescriptionRunes)
	}
	if skill && patch.Tools != "" {
		return errors.New("tools apply to subagents only")
	}
	if strings.ContainsAny(patch.Tools, "\r\n") || len([]rune(patch.Tools)) > maxItemToolsRunes {
		return fmt.Errorf("tools must be one line of at most %d characters", maxItemToolsRunes)
	}
	if len(patch.Body) > maxEditableItemBytes {
		return fmt.Errorf("body must be at most %d bytes; use the YAML editor for larger content", maxEditableItemBytes)
	}
	return nil
}

// resolvePlugin finds the plugin a skill or subagent belongs to. When name is
// given, the item must exist there; otherwise an explicit plugin is required
// as soon as there is more than one to choose from.
func resolvePlugin(spec *kelos.AgentConfigSpec, patch agentConfigPatch, skill, create bool) (*kelos.PluginSpec, error) {
	if patch.Plugin != "" {
		for index := range spec.Plugins {
			if spec.Plugins[index].Name == patch.Plugin {
				return &spec.Plugins[index], nil
			}
		}
		if !create {
			return nil, fmt.Errorf("plugin %q not found", patch.Plugin)
		}
		spec.Plugins = append(spec.Plugins, kelos.PluginSpec{Name: patch.Plugin})
		return &spec.Plugins[len(spec.Plugins)-1], nil
	}
	var holders []int
	for index := range spec.Plugins {
		if pluginHasItem(&spec.Plugins[index], patch.Name, skill) {
			holders = append(holders, index)
		}
	}
	switch {
	case len(holders) == 1:
		return &spec.Plugins[holders[0]], nil
	case len(holders) > 1:
		return nil, fmt.Errorf("%q exists in several plugins; choose which plugin to change", patch.Name)
	case !create:
		return nil, fmt.Errorf("%q not found", patch.Name)
	case len(spec.Plugins) == 1:
		return &spec.Plugins[0], nil
	case len(spec.Plugins) == 0:
		spec.Plugins = append(spec.Plugins, kelos.PluginSpec{Name: defaultAgentConfigPlugin})
		return &spec.Plugins[0], nil
	default:
		names := make([]string, 0, len(spec.Plugins))
		for _, plugin := range spec.Plugins {
			names = append(names, plugin.Name)
		}
		return nil, fmt.Errorf("choose a plugin for the new item: %s", strings.Join(names, ", "))
	}
}

func pluginHasItem(plugin *kelos.PluginSpec, name string, skill bool) bool {
	if skill {
		for _, item := range plugin.Skills {
			if item.Name == name {
				return true
			}
		}
		return false
	}
	for _, item := range plugin.Agents {
		if item.Name == name {
			return true
		}
	}
	return false
}

func upsertAgentConfigItem(spec *kelos.AgentConfigSpec, patch agentConfigPatch, skill bool) error {
	if err := validateAgentConfigItem(patch, skill); err != nil {
		return err
	}
	plugin, err := resolvePlugin(spec, patch, skill, true)
	if err != nil {
		return err
	}
	updates := []frontMatterUpdate{{Key: "name", Value: patch.Name}, {Key: "description", Value: strings.TrimSpace(patch.Description)}}
	if !skill {
		updates = append(updates, frontMatterUpdate{Key: "tools", Value: strings.TrimSpace(patch.Tools)})
	}
	if skill {
		for index := range plugin.Skills {
			if plugin.Skills[index].Name == patch.Name {
				plugin.Skills[index].Content = rewriteFrontMatter(plugin.Skills[index].Content, updates, patch.Body)
				return nil
			}
		}
		plugin.Skills = append(plugin.Skills, kelos.SkillDefinition{Name: patch.Name, Content: rewriteFrontMatter("", updates, patch.Body)})
		return nil
	}
	for index := range plugin.Agents {
		if plugin.Agents[index].Name == patch.Name {
			plugin.Agents[index].Content = rewriteFrontMatter(plugin.Agents[index].Content, updates, patch.Body)
			return nil
		}
	}
	plugin.Agents = append(plugin.Agents, kelos.AgentDefinition{Name: patch.Name, Content: rewriteFrontMatter("", updates, patch.Body)})
	return nil
}

func removeAgentConfigItem(spec *kelos.AgentConfigSpec, patch agentConfigPatch, skill bool) error {
	plugin, err := resolvePlugin(spec, patch, skill, false)
	if err != nil {
		return err
	}
	if skill {
		for index := range plugin.Skills {
			if plugin.Skills[index].Name == patch.Name {
				plugin.Skills = append(plugin.Skills[:index], plugin.Skills[index+1:]...)
				return nil
			}
		}
		return fmt.Errorf("skill %q not found", patch.Name)
	}
	for index := range plugin.Agents {
		if plugin.Agents[index].Name == patch.Name {
			plugin.Agents = append(plugin.Agents[:index], plugin.Agents[index+1:]...)
			return nil
		}
	}
	return fmt.Errorf("subagent %q not found", patch.Name)
}

// frontMatterUpdate sets a front matter key, or removes it when Value is empty.
type frontMatterUpdate struct {
	Key   string
	Value string
}

// rewriteFrontMatter returns content with the given front matter keys updated
// and the body replaced. Front matter keys that are not listed, such as
// allowed-tools or model, are kept exactly as they were.
func rewriteFrontMatter(existing string, updates []frontMatterUpdate, body string) string {
	lines, _, _ := splitFrontMatter(existing)
	for _, update := range updates {
		lines = setFrontMatterKey(lines, update.Key, update.Value)
	}
	var builder strings.Builder
	builder.WriteString("---\n")
	for _, line := range lines {
		builder.WriteString(line)
		builder.WriteString("\n")
	}
	builder.WriteString("---\n")
	builder.WriteString(body)
	return builder.String()
}

// splitFrontMatter separates a leading "---" block from the body. When the
// content has none, it returns no lines and the whole content as the body.
func splitFrontMatter(content string) (lines []string, body string, ok bool) {
	all := strings.Split(content, "\n")
	if len(all) == 0 || strings.TrimRight(all[0], "\r") != "---" {
		return nil, content, false
	}
	for index := 1; index < len(all); index++ {
		if strings.TrimRight(all[index], "\r") == "---" {
			return all[1:index], strings.Join(all[index+1:], "\n"), true
		}
	}
	return nil, content, false
}

func setFrontMatterKey(lines []string, key, value string) []string {
	prefix := key + ":"
	for index, line := range lines {
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		// A block scalar (">" or "|") owns the indented lines that follow it.
		end := index + 1
		for end < len(lines) && lines[end] != "" && (lines[end][0] == ' ' || lines[end][0] == '\t') {
			end++
		}
		result := append([]string{}, lines[:index]...)
		if value != "" {
			result = append(result, prefix+" "+yamlScalar(value))
		}
		return append(result, lines[end:]...)
	}
	if value == "" {
		return lines
	}
	return append(append([]string{}, lines...), prefix+" "+yamlScalar(value))
}

// yamlScalar writes value as a YAML scalar, quoting it only when plain text
// could be misread.
func yamlScalar(value string) string {
	if plainYAMLScalar.MatchString(value) && !reservedYAMLScalars[strings.ToLower(value)] && !strings.HasSuffix(value, " ") {
		if _, err := fmt.Sscanf(value, "%f", new(float64)); err != nil {
			return value
		}
	}
	quoted, _ := json.Marshal(value)
	return string(quoted)
}

// consoleBody returns the Markdown after the front matter.
func consoleBody(content string) string {
	if _, body, ok := splitFrontMatter(content); ok {
		return body
	}
	return content
}

func validAgentConfigName(name string) bool {
	return len(name) <= 63 && agentConfigName.MatchString(name)
}

// patchAgentConfig applies one guided edit to an AgentConfig, or creates a new
// one, with the same permission checks as the YAML editor.
func (s *Server) patchAgentConfig(writer http.ResponseWriter, request *http.Request, namespace, name string) {
	var patch agentConfigPatch
	if err := decodeJSON(request.Body, &patch); err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	if patch.Op == agentConfigOpCreate {
		s.createAgentConfig(writer, request, namespace, name, patch)
		return
	}
	if !s.requireAccess(writer, request, access("get", "agentconfigs", namespace, name), access("update", "agentconfigs", namespace, name)) {
		return
	}
	var config kelos.AgentConfig
	if err := s.client.Get(request.Context(), client.ObjectKey{Namespace: namespace, Name: name}, &config); err != nil {
		writeAdminError(writer, "AgentConfig", name, err)
		return
	}
	if err := applyAgentConfigPatch(&config.Spec, patch); err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.client.Update(request.Context(), &config); err != nil {
		writeAdminError(writer, "AgentConfig", name, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]string{"name": name, "namespace": namespace})
}

func (s *Server) createAgentConfig(writer http.ResponseWriter, request *http.Request, namespace, name string, patch agentConfigPatch) {
	if !s.requireAccess(writer, request, access("create", "agentconfigs", namespace, name)) {
		return
	}
	if !validAgentConfigName(name) {
		writeError(writer, http.StatusBadRequest, "name must be lowercase letters, digits and hyphens, starting and ending with a letter or digit (up to 63 characters)")
		return
	}
	config := &kelos.AgentConfig{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}}
	if patch.AgentsMD != nil {
		config.Spec.AgentsMD = *patch.AgentsMD
	}
	if err := s.client.Create(request.Context(), config); err != nil {
		writeAdminError(writer, "AgentConfig", name, err)
		return
	}
	writeJSON(writer, http.StatusCreated, map[string]string{"name": name, "namespace": namespace})
}

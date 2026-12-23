package controller

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentEntrypointsHandleKelosEffort(t *testing.T) {
	tests := []struct {
		path  string
		parts []string
	}{
		{
			path: "../..//codex/kelos_entrypoint.sh",
			parts: []string{
				"KELOS_EFFORT",
				"model_reasoning_effort",
			},
		},
		{
			path: "../..//claude-code/kelos_entrypoint.sh",
			parts: []string{
				"KELOS_EFFORT",
				"--effort",
			},
		},
		{
			path: "../..//gemini/kelos_entrypoint.sh",
			parts: []string{
				"KELOS_EFFORT",
				"thinkingConfig",
				"thinkingBudget",
				"thinkingLevel",
			},
		},
		{
			path: "../..//opencode/kelos_entrypoint.sh",
			parts: []string{
				"KELOS_EFFORT",
				"reasoningEffort",
				"variant",
			},
		},
		{
			path: "../..//cursor/kelos_entrypoint.sh",
			parts: []string{
				"KELOS_EFFORT",
				"Kelos Effort",
			},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.path, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Clean(tt.path))
			if err != nil {
				t.Fatalf("reading entrypoint: %v", err)
			}
			content := string(data)
			for _, part := range tt.parts {
				if !strings.Contains(content, part) {
					t.Fatalf("expected %s to contain %q", tt.path, part)
				}
			}
		})
	}
}

func TestSessionEntrypointsRemoveManagedAgentConfig(t *testing.T) {
	for _, tt := range []struct {
		provider, configEnv, instructions, agent string
	}{
		{"claude-code", "CLAUDE_CONFIG_DIR", "CLAUDE.md", ""},
		{"codex", "CODEX_HOME", "AGENTS.md", ""},
		{"copilot", "COPILOT_HOME", "copilot-instructions.md", "team:reviewer.agent.md"},
		{"opencode", "OPENCODE_CONFIG_DIR", "AGENTS.md", "reviewer.md"},
	} {
		t.Run(tt.provider, func(t *testing.T) {
			home := t.TempDir()
			dir := filepath.Join(home, "config")
			plugins := filepath.Join(home, "plugins")
			writeFile(t, filepath.Join(plugins, "team", "skills", "review", "SKILL.md"), "review")
			writeFile(t, filepath.Join(plugins, "team", "agents", "reviewer.md"), "reviewer")
			writeFile(t, filepath.Join(dir, "skills", "local:example", "SKILL.md"), "local")
			writeFile(t, filepath.Join(dir, "sessions", "conversation"), "history")
			if tt.provider == "claude-code" {
				writeFile(t, filepath.Join(dir, ".claude.json"), `{"mcpServers":{"local":{"command":"local"}}}`)
			}

			setup := func(env ...string) {
				t.Helper()
				cmd := exec.Command("bash", filepath.Join("..", "..", tt.provider, "kelos_entrypoint.sh"))
				cmd.Env = append([]string{
					"HOME=" + home, "PATH=" + os.Getenv("PATH"), tt.configEnv + "=" + dir,
					"KELOS_SESSION_SETUP_ONLY=1", "COPILOT_GITHUB_TOKEN=test",
				}, env...)
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("Session setup failed: %v\n%s", err, output)
				}
			}
			setup("KELOS_AGENTS_MD=Instructions", "KELOS_PLUGIN_DIR="+plugins,
				`KELOS_MCP_SERVERS={"mcpServers":{"team":{"command":"team-server"}}}`)
			skill := filepath.Join(dir, "skills", "team:review")
			if tt.provider != "claude-code" {
				assertFileContent(t, filepath.Join(skill, "SKILL.md"), "review")
			}
			if tt.agent != "" {
				assertFileContent(t, filepath.Join(dir, "agents", tt.agent), "reviewer")
			}

			setup()
			assertPathMissing(t, filepath.Join(dir, tt.instructions))
			assertPathMissing(t, skill)
			if tt.agent != "" {
				assertPathMissing(t, filepath.Join(dir, "agents", tt.agent))
			}
			switch tt.provider {
			case "claude-code":
				data, err := os.ReadFile(filepath.Join(dir, ".claude.json"))
				if err != nil {
					t.Fatal(err)
				}
				var config struct{ MCPServers map[string]json.RawMessage }
				if err := json.Unmarshal(data, &config); err != nil || len(config.MCPServers) != 1 || config.MCPServers["local"] == nil {
					t.Fatalf("expected only the local MCP server, got %s: %v", data, err)
				}
			case "copilot":
				assertPathMissing(t, filepath.Join(dir, "mcp-config.json"))
			case "codex":
				assertFileContent(t, filepath.Join(dir, "config.toml"), "")
			}
			assertFileContent(t, filepath.Join(dir, "skills", "local:example", "SKILL.md"), "local")
			assertFileContent(t, filepath.Join(dir, "sessions", "conversation"), "history")
		})
	}
}

func TestCodexEntrypointUsesPersistentSessionHome(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	codexHome := filepath.Join(tmp, "session-state", "codex-home")
	workdir := filepath.Join(tmp, "work")
	writeFile(t, filepath.Join(codexHome, "config.toml"), "stale = true\n")
	writeFile(t, filepath.Join(codexHome, "sessions", "retained.jsonl"), "retained\n")
	if err := os.MkdirAll(home, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workdir, 0755); err != nil {
		t.Fatal(err)
	}
	entrypoint, err := filepath.Abs("../../codex/kelos_entrypoint.sh")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command("bash", entrypoint)
	command.Dir = workdir
	command.Env = append(os.Environ(),
		"HOME="+home,
		"CODEX_HOME="+codexHome,
		"KELOS_SESSION_SETUP_ONLY=1",
		"KELOS_AGENTS_MD=session instructions",
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("running Codex Session setup: %v\n%s", err, output)
	}
	assertFileContent(t, filepath.Join(codexHome, "AGENTS.md"), "session instructions")
	assertFileContent(t, filepath.Join(codexHome, "config.toml"), "")
	assertFileContent(t, filepath.Join(codexHome, "sessions", "retained.jsonl"), "retained\n")
	assertPathMissing(t, filepath.Join(home, ".codex"))
}

func TestClaudeEntrypointUsesPersistentSessionConfig(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	configDir := filepath.Join(tmp, "session-state", "claude-config")
	workdir := filepath.Join(tmp, "work")
	if err := os.MkdirAll(home, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workdir, 0755); err != nil {
		t.Fatal(err)
	}
	entrypoint, err := filepath.Abs("../../claude-code/kelos_entrypoint.sh")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command("bash", entrypoint)
	command.Dir = workdir
	command.Env = append(os.Environ(),
		"HOME="+home,
		"CLAUDE_CONFIG_DIR="+configDir,
		"KELOS_SESSION_SETUP_ONLY=1",
		"KELOS_AGENTS_MD=session instructions",
		`KELOS_MCP_SERVERS={"mcpServers":{"tools":{"command":"tools-server"}}}`,
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("running Claude Session setup: %v\n%s", err, output)
	}
	assertFileContent(t, filepath.Join(configDir, "CLAUDE.md"), "session instructions")
	data, err := os.ReadFile(filepath.Join(configDir, ".claude.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		MCPServers map[string]struct {
			Command string `json:"command"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	if config.MCPServers["tools"].Command != "tools-server" {
		t.Fatalf("Claude MCP config = %#v", config.MCPServers)
	}
	assertPathMissing(t, filepath.Join(home, ".claude"))
	assertPathMissing(t, filepath.Join(home, ".claude.json"))
}

func TestClaudeTaskEntrypoint(t *testing.T) {
	tests := []struct {
		name            string
		agentExitCode   string
		captureExitCode string
		wantExitCode    int
	}{
		{name: "success", agentExitCode: "0", captureExitCode: "0", wantExitCode: 0},
		{name: "capture failure", agentExitCode: "0", captureExitCode: "7", wantExitCode: 7},
		{name: "agent failure takes precedence", agentExitCode: "6", captureExitCode: "7", wantExitCode: 6},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmp := t.TempDir()
			home := filepath.Join(tmp, "home")
			if err := os.MkdirAll(home, 0o755); err != nil {
				t.Fatal(err)
			}

			writeFile(t, filepath.Join(tmp, "claude"), `#!/bin/bash
printf '%s\n' "$@" > "$HOME/args"
printf '%s\n' '{"type":"result"}'
exit "$FAKE_AGENT_EXIT_CODE"
`)
			if err := os.Chmod(filepath.Join(tmp, "claude"), 0o755); err != nil {
				t.Fatal(err)
			}
			capturePath := filepath.Join(tmp, "kelos-capture")
			writeFile(t, capturePath, "#!/bin/bash\ncat\nexit \"$FAKE_CAPTURE_EXIT_CODE\"\n")
			if err := os.Chmod(capturePath, 0o755); err != nil {
				t.Fatal(err)
			}

			entrypointData, err := os.ReadFile("../../claude-code/kelos_entrypoint.sh")
			if err != nil {
				t.Fatal(err)
			}
			entrypointPath := filepath.Join(tmp, "kelos_entrypoint.sh")
			entrypointContent := strings.ReplaceAll(string(entrypointData), "/kelos/kelos-capture", capturePath)
			writeFile(t, entrypointPath, entrypointContent)
			if err := os.Chmod(entrypointPath, 0o755); err != nil {
				t.Fatal(err)
			}

			command := exec.Command("bash", entrypointPath, "test prompt")
			command.Env = []string{
				"HOME=" + home,
				"PATH=" + tmp + ":/usr/bin:/bin",
				"FAKE_AGENT_EXIT_CODE=" + tt.agentExitCode,
				"FAKE_CAPTURE_EXIT_CODE=" + tt.captureExitCode,
			}
			output, runErr := command.CombinedOutput()
			gotExitCode := command.ProcessState.ExitCode()
			if gotExitCode != tt.wantExitCode {
				t.Fatalf("entrypoint exit code = %d, want %d: %v\n%s", gotExitCode, tt.wantExitCode, runErr, output)
			}
			assertFileContent(t, filepath.Join(home, "args"), "--permission-mode\nauto\n--permission-prompts\nnone\n--output-format\nstream-json\n--verbose\n-p\ntest prompt\n")
		})
	}
}

func TestOpenCodeEntrypointUsesAutoPermissions(t *testing.T) {
	section := extractEntrypointSection(
		t,
		"../..//opencode/kelos_entrypoint.sh",
		"ARGS=(",
		"opencode \"${ARGS[@]}\"",
	)
	if !strings.Contains(section, "\"--auto\"") {
		t.Fatalf("expected OpenCode entrypoint args to include --auto, got:\n%s", section)
	}
}

func TestOpenCodeEntrypointUsesPersistentSessionConfig(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	configDir := filepath.Join(tmp, "session-state", "opencode-config")
	workdir := filepath.Join(tmp, "work")
	if err := os.MkdirAll(home, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workdir, 0755); err != nil {
		t.Fatal(err)
	}
	entrypoint, err := filepath.Abs("../../opencode/kelos_entrypoint.sh")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command("bash", entrypoint)
	command.Dir = workdir
	command.Env = append(os.Environ(),
		"HOME="+home,
		"OPENCODE_CONFIG_DIR="+configDir,
		"KELOS_SESSION_SETUP_ONLY=1",
		"KELOS_AGENTS_MD=session instructions",
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("running OpenCode Session setup: %v\n%s", err, output)
	}
	assertFileContent(t, filepath.Join(configDir, "AGENTS.md"), "session instructions")
	assertPathMissing(t, filepath.Join(home, ".config", "opencode"))
}

func TestOpenCodeEntrypointMapsZAIProviderKey(t *testing.T) {
	tests := []struct {
		name  string
		model string
	}{
		{name: "zai", model: "zai/glm-5.2"},
		{name: "zai coding plan", model: "zai-coding-plan/glm-5.2"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			tmp := t.TempDir()
			section := extractEntrypointSection(t, "../..//opencode/kelos_entrypoint.sh", "# Map OPENCODE_API_KEY to the correct provider environment variable", "if [ -n \"${KELOS_EFFORT:-}\" ]; then")
			script := filepath.Join(tmp, "map-opencode-key.sh")
			writeFile(t, script, "#!/usr/bin/env bash\nset -euo pipefail\n"+section+"\nprintf '%s' \"${ZHIPU_API_KEY:-}\"\n")
			if err := os.Chmod(script, 0o755); err != nil {
				t.Fatalf("chmod script: %v", err)
			}

			cmd := exec.Command("bash", script)
			cmd.Env = append(os.Environ(),
				"KELOS_MODEL="+tt.model,
				"OPENCODE_API_KEY=test-zai-key",
			)
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("running OpenCode provider key mapping: %v\n%s", err, output)
			}
			if got := string(output); got != "test-zai-key" {
				t.Fatalf("ZHIPU_API_KEY = %q, want test-zai-key", got)
			}
		})
	}
}

func TestAgentEntrypointsPreserveSkillReferenceFiles(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		start      string
		end        string
		targetPath func(home, workdir string) string
	}{
		{
			name:  "codex",
			path:  "../..//codex/kelos_entrypoint.sh",
			start: "# Install each plugin as a skill directory under the configured Codex home.",
			end:   "# Write MCP server configuration",
			targetPath: func(home, workdir string) string {
				return filepath.Join(home, ".codex", "skills", "team-tools:deploy")
			},
		},
		{
			name:  "opencode",
			path:  "../..//opencode/kelos_entrypoint.sh",
			start: "# Install each plugin's skills and agents into OpenCode's global config",
			end:   "# Run pre-agent setup command",
			targetPath: func(home, workdir string) string {
				return filepath.Join(home, ".config", "opencode", "skills", "team-tools:deploy")
			},
		},
		{
			name:  "cursor",
			path:  "../..//cursor/kelos_entrypoint.sh",
			start: "# Install each plugin's skills and agents into Cursor's config directories.",
			end:   "# Write MCP server configuration",
			targetPath: func(home, workdir string) string {
				return filepath.Join(workdir, ".cursor", "skills", "team-tools:deploy")
			},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			tmp := t.TempDir()
			home := filepath.Join(tmp, "home")
			workdir := filepath.Join(tmp, "work")
			pluginDir := filepath.Join(tmp, "plugins")

			writeFile(t, filepath.Join(pluginDir, "team-tools", "skills", "deploy", "SKILL.md"), "# Deploy\n")
			writeFile(t, filepath.Join(pluginDir, "team-tools", "skills", "deploy", "references", "task.yaml"), "apiVersion: kelos.io/v1alpha2\n")
			writeFile(t, filepath.Join(pluginDir, "team-tools", "skills", "deploy", "references", "nested", "workspace.yaml"), "kind: Workspace\n")
			writeFile(t, filepath.Join(pluginDir, "team-tools", "skills", "inline", "SKILL.md"), "# Inline\n")

			if err := os.MkdirAll(home, 0o755); err != nil {
				t.Fatalf("creating home: %v", err)
			}
			if err := os.MkdirAll(workdir, 0o755); err != nil {
				t.Fatalf("creating workdir: %v", err)
			}
			stalePath := filepath.Join(tt.targetPath(home, workdir), "references", "stale.yaml")
			writeFile(t, stalePath, "stale\n")

			section := extractEntrypointSection(t, tt.path, tt.start, tt.end)
			script := filepath.Join(tmp, "install-skills.sh")
			writeFile(t, script, "#!/usr/bin/env bash\nset -euo pipefail\nopencode_config_dir=\"${OPENCODE_CONFIG_DIR:-$HOME/.config/opencode}\"\n"+section)
			if err := os.Chmod(script, 0o755); err != nil {
				t.Fatalf("chmod script: %v", err)
			}

			cmd := exec.Command("bash", script)
			cmd.Dir = workdir
			cmd.Env = append(os.Environ(),
				"HOME="+home,
				"KELOS_PLUGIN_DIR="+pluginDir,
			)
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("running entrypoint skill install section: %v\n%s", err, output)
			}

			target := tt.targetPath(home, workdir)
			assertFileContent(t, filepath.Join(target, "SKILL.md"), "# Deploy\n")
			assertFileContent(t, filepath.Join(target, "references", "task.yaml"), "apiVersion: kelos.io/v1alpha2\n")
			assertFileContent(t, filepath.Join(target, "references", "nested", "workspace.yaml"), "kind: Workspace\n")
			assertPathMissing(t, stalePath)

			inlineTarget := filepath.Join(filepath.Dir(target), "team-tools:inline")
			assertFileContent(t, filepath.Join(inlineTarget, "SKILL.md"), "# Inline\n")
		})
	}
}

func TestAgentEntrypointsFailOnSkillTargetConflict(t *testing.T) {
	tests := []struct {
		name  string
		path  string
		start string
		end   string
	}{
		{
			name:  "codex",
			path:  "../..//codex/kelos_entrypoint.sh",
			start: "# Install each plugin as a skill directory under the configured Codex home.",
			end:   "# Write MCP server configuration",
		},
		{
			name:  "opencode",
			path:  "../..//opencode/kelos_entrypoint.sh",
			start: "# Install each plugin's skills and agents into OpenCode's global config",
			end:   "# Run pre-agent setup command",
		},
		{
			name:  "cursor",
			path:  "../..//cursor/kelos_entrypoint.sh",
			start: "# Install each plugin's skills and agents into Cursor's config directories.",
			end:   "# Write MCP server configuration",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			tmp := t.TempDir()
			home := filepath.Join(tmp, "home")
			workdir := filepath.Join(tmp, "work")
			pluginDir := filepath.Join(tmp, "plugins")

			writeFile(t, filepath.Join(pluginDir, "alpha", "skills", "bravo:charlie", "SKILL.md"), "# Conflict A\n")
			writeFile(t, filepath.Join(pluginDir, "alpha:bravo", "skills", "charlie", "SKILL.md"), "# Conflict B\n")

			if err := os.MkdirAll(home, 0o755); err != nil {
				t.Fatalf("creating home: %v", err)
			}
			if err := os.MkdirAll(workdir, 0o755); err != nil {
				t.Fatalf("creating workdir: %v", err)
			}

			section := extractEntrypointSection(t, tt.path, tt.start, tt.end)
			script := filepath.Join(tmp, "install-skills.sh")
			writeFile(t, script, "#!/usr/bin/env bash\nset -euo pipefail\nopencode_config_dir=\"${OPENCODE_CONFIG_DIR:-$HOME/.config/opencode}\"\n"+section)
			if err := os.Chmod(script, 0o755); err != nil {
				t.Fatalf("chmod script: %v", err)
			}

			cmd := exec.Command("bash", script)
			cmd.Dir = workdir
			cmd.Env = append(os.Environ(),
				"HOME="+home,
				"KELOS_PLUGIN_DIR="+pluginDir,
			)
			output, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("expected entrypoint skill install section to fail on conflict")
			}
			outputText := string(output)
			if !strings.Contains(outputText, "Error: Skill target conflict:") ||
				!strings.Contains(outputText, "alpha/bravo:charlie") ||
				!strings.Contains(outputText, "alpha:bravo/charlie") {
				t.Fatalf("expected skill target conflict error, got:\n%s", output)
			}
		})
	}
}

func extractEntrypointSection(t *testing.T, path, start, end string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("reading entrypoint: %v", err)
	}
	content := string(data)
	startIndex := strings.Index(content, start)
	if startIndex == -1 {
		t.Fatalf("expected %s to contain start marker %q", path, start)
	}
	endIndex := strings.Index(content[startIndex:], end)
	if endIndex == -1 {
		t.Fatalf("expected %s to contain end marker %q after skill install section", path, end)
	}

	return content[startIndex : startIndex+endIndex]
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("creating parent directory for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

func assertFileContent(t *testing.T, path, want string) {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	if got := string(data); got != want {
		t.Fatalf("expected %s content %q, got %q", path, want, got)
	}
}

func assertPathMissing(t *testing.T, path string) {
	t.Helper()

	if _, err := os.Stat(path); err == nil {
		t.Fatalf("expected %s to be removed", path)
	} else if !os.IsNotExist(err) {
		t.Fatalf("checking %s: %v", path, err)
	}
}

func TestCopilotEntrypoint(t *testing.T) {
	script, err := os.ReadFile("../../copilot/kelos_entrypoint.sh")
	if err != nil {
		t.Fatal(err)
	}
	entry := strings.Replace(string(script), "/kelos/kelos-capture", "capture", 1)
	const fakeCommands = `capture() {
  cat
  return "$capture_exit"
}
copilot() {
  printf '%s\n' "$@" >args
  while [ "$1" != "--usage-output-file" ]; do shift; done
  printf '{"modelMetrics":{"test":{"usage":{"inputTokens":10,"outputTokens":2}}}}' >"$2"
  echo '{"type":"assistant.message","data":{"content":"done"}}'
  return "$agent_exit"
}
`
	for _, tt := range []struct {
		name, token                 string
		setup, agent, capture, want int
	}{
		{name: "success", token: "test"},
		{name: "agent failure", token: "test", agent: 7, want: 7},
		{name: "capture failure", token: "test", capture: 8, want: 8},
		{name: "setup failure", token: "test", setup: 9, want: 9},
		{name: "missing Copilot token", want: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			plugins := filepath.Join(home, "plugins")
			writeFile(t, filepath.Join(plugins, "tools", "skills", "review", "SKILL.md"), "review")
			writeFile(t, filepath.Join(plugins, "tools", "skills", "review", "references", "guide.md"), "guide")
			writeFile(t, filepath.Join(plugins, "tools", "agents", "reviewer.md"), "reviewer")
			const mcp = `{"mcpServers":{"tools":{"type":"stdio","command":"test-server"}}}`
			cmd := exec.Command("bash", "-c", fakeCommands+entry, "entrypoint", "--review this")
			cmd.Dir = home
			cmd.Env = []string{
				"PATH=" + os.Getenv("PATH"),
				"HOME=" + home,
				"GH_TOKEN=workspace",
				"COPILOT_GITHUB_TOKEN=" + tt.token,
				"KELOS_MODEL=test-model",
				"KELOS_EFFORT=high",
				"KELOS_AGENTS_MD=be thorough",
				"KELOS_PLUGIN_DIR=" + plugins,
				"KELOS_MCP_SERVERS=" + mcp,
				fmt.Sprintf(`KELOS_SETUP_COMMAND=["sh","-c","exit %d"]`, tt.setup),
				fmt.Sprintf("agent_exit=%d", tt.agent),
				fmt.Sprintf("capture_exit=%d", tt.capture),
			}
			out, err := cmd.CombinedOutput()
			if cmd.ProcessState.ExitCode() != tt.want {
				t.Fatalf("entrypoint exit = %d, want %d: %v\n%s", cmd.ProcessState.ExitCode(), tt.want, err, out)
			}
			if tt.setup != 0 || tt.token == "" {
				assertPathMissing(t, filepath.Join(home, "args"))
				return
			}
			assertFileContent(t, filepath.Join(home, ".copilot", "copilot-instructions.md"), "be thorough\n")
			assertFileContent(t, filepath.Join(home, ".copilot", "mcp-config.json"), mcp+"\n")
			assertFileContent(t, filepath.Join(home, ".copilot", "skills", "tools:review", "references", "guide.md"), "guide")
			assertFileContent(t, filepath.Join(home, ".copilot", "agents", "tools:reviewer.agent.md"), "reviewer")
			args, err := os.ReadFile(filepath.Join(home, "args"))
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"--allow-all\n", "--output-format\njson\n", "--prompt=--review this\n", "--model\ntest-model\n", "--reasoning-effort\nhigh\n", "--usage-output-file\n"} {
				if !strings.Contains(string(args), want) {
					t.Errorf("args missing %q: %s", want, args)
				}
			}
			for _, want := range []string{`{"type":"assistant.message","data":{"content":"done"}}`, `{"type":"kelos.usage","usage":{"inputTokens":10,"outputTokens":2}}`} {
				if !strings.Contains(string(out), want) {
					t.Errorf("output missing %q: %s", want, out)
				}
			}
		})
	}
}

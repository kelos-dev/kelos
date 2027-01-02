#!/bin/bash
set -euo pipefail

# Otherwise Copilot can silently use the workspace's GH_TOKEN or GITHUB_TOKEN.
: "${COPILOT_GITHUB_TOKEN:?COPILOT_GITHUB_TOKEN is required}"

config_dir="${COPILOT_HOME:-$HOME/.copilot}"
mkdir -p "$config_dir"
if [ "${KELOS_SESSION_SETUP_ONLY:-}" = "1" ]; then
  source "$(dirname "$0")/../hack/session-agent-config.sh" || exit 1
  prepare_session_agent_config "$config_dir" copilot-instructions.md || exit 1
  if [ -n "${KELOS_MCP_SERVERS:-}" ]; then
    touch "$kelos_managed/mcp-config.json"
  elif [ -f "$kelos_managed/mcp-config.json" ]; then
    rm -f "$config_dir/mcp-config.json" "$kelos_managed/mcp-config.json"
  fi
fi
if [ -n "${KELOS_AGENTS_MD:-}" ]; then
  printf '%s\n' "$KELOS_AGENTS_MD" >"$config_dir/copilot-instructions.md"
fi
if [ -n "${KELOS_MCP_SERVERS:-}" ]; then
  printf '%s\n' "$KELOS_MCP_SERVERS" >"$config_dir/mcp-config.json"
fi

if [ -n "${KELOS_PLUGIN_DIR:-}" ]; then
  mkdir -p "$config_dir/skills" "$config_dir/agents"
  declare -A installed_skills
  for plugin in "$KELOS_PLUGIN_DIR"/*/; do
    [ -d "$plugin" ] || continue
    name=$(basename "$plugin")
    for skill in "$plugin"skills/*/; do
      [ -f "${skill}SKILL.md" ] || continue
      skill_name=$(basename "$skill")
      target="$config_dir/skills/$name:$skill_name"
      if [ -n "${installed_skills[$target]:-}" ]; then
        printf 'Error: Skill target conflict: %s and %s both install to %s\n' "${installed_skills[$target]}" "$name/$skill_name" "$target" >&2
        exit 1
      fi
      installed_skills[$target]="$name/$skill_name"
      if [ "${KELOS_SESSION_SETUP_ONLY:-}" = "1" ]; then
        touch "$kelos_managed/skills/${target##*/}"
      fi
      rm -rf "$target"
      cp -R "$skill" "$target"
    done
    for agent in "$plugin"agents/*.md; do
      [ -f "$agent" ] || continue
      target="$name:$(basename "$agent" .md).agent.md"
      if [ "${KELOS_SESSION_SETUP_ONLY:-}" = "1" ]; then
        touch "$kelos_managed/agents/$target"
      fi
      cp "$agent" "$config_dir/agents/$target"
    done
  done
fi

if [ -n "${KELOS_SETUP_COMMAND:-}" ]; then
  printf '\n---KELOS_SETUP_COMMAND_START---\n' >&2
  set +e
  node -e '
const { spawnSync } = require("child_process");
const cmd = JSON.parse(process.env.KELOS_SETUP_COMMAND);
if (!Array.isArray(cmd) || cmd.length === 0 || cmd.some(a => typeof a !== "string")) {
  console.error("KELOS_SETUP_COMMAND must be a non-empty JSON array of strings");
  process.exit(2);
}
const r = spawnSync(cmd[0], cmd.slice(1), { stdio: "inherit" });
if (r.error) { console.error(r.error.message); process.exit(127); }
process.exit(r.status ?? 1);
'
  SETUP_EXIT_CODE=$?
  set -e
  if [ "$SETUP_EXIT_CODE" -ne 0 ]; then
    printf '\n---KELOS_SETUP_COMMAND_FAILED--- exit=%s\n' "$SETUP_EXIT_CODE" >&2
    exit "$SETUP_EXIT_CODE"
  fi
  printf '\n---KELOS_SETUP_COMMAND_DONE---\n' >&2
fi

if [ "${KELOS_SESSION_SETUP_ONLY:-}" = "1" ]; then
  exit 0
fi

prompt="${1:?Prompt argument is required}"
args=(--no-auto-update --allow-all --output-format json --prompt="$prompt")
if [ -n "${KELOS_MODEL:-}" ]; then
  args+=(--model "$KELOS_MODEL")
fi
if [ -n "${KELOS_EFFORT:-}" ]; then
  args+=(--reasoning-effort "$KELOS_EFFORT")
fi

# Copilot reports per-model token counts only in its usage file.
usage_file=$(mktemp)
trap 'rm -f "$usage_file"' EXIT
run_copilot() {
  local status=0
  copilot "${args[@]}" --usage-output-file "$usage_file" || status=$?
  if [ -s "$usage_file" ]; then
    node -e '
const { modelMetrics } = JSON.parse(require("fs").readFileSync(process.argv[1]));
for (const { usage } of Object.values(modelMetrics)) {
  console.log(JSON.stringify({ type: "kelos.usage", usage }));
}
' "$usage_file"
  fi
  return "$status"
}

set +e
run_copilot | /kelos/kelos-capture
codes=("${PIPESTATUS[@]}")
if [ "${codes[0]}" -ne 0 ]; then
  exit "${codes[0]}"
fi
if [ -n "${KELOS_RESULTS_DIR:-}" ] && [ "${codes[1]}" -eq 0 ]; then
  /kelos/kelos-capture publish
  exit $?
fi
exit "${codes[1]}"

# Standardized Agent Interface

This document describes the interface that custom agent images must implement
to be compatible with the Kelos orchestration framework.

## Overview

Kelos orchestrates agent tasks as Kubernetes Jobs. By providing a standardized
execution interface, Kelos allows any compatible image to be used as a drop-in
replacement for the default agents.

## Requirements

### 1. Entrypoint

The image must provide an executable at `/kelos_entrypoint.sh`. Kelos sets
the container command to launch this executable, overriding any `ENTRYPOINT`
in the Dockerfile.

Kelos launches processes in the bundled agent images beneath `/usr/bin/tini`
with process-group signal forwarding. Task Jobs launch `/kelos_entrypoint.sh`
beneath Tini; WorkerPools and Sessions launch their long-running Kelos runtimes
beneath the same init process. The bundled agent images install Tini.

Kelos launches custom and configured non-bundled images directly. This
preserves compatibility with images that provide only the required executable:
custom images do not need `/bin/sh` or Tini. A custom Task image can implement
its own init behavior in `/kelos_entrypoint.sh` if desired.

### 2. Prompt argument

The task prompt is passed as the first positional argument (`$1`). Kelos sets
`Args: ["<prompt>"]` on the container.

For a `Session`, Kelos injects its own long-running process as the container
command. That process invokes `/kelos_entrypoint.sh` when the runtime starts with
`KELOS_SESSION_SETUP_ONLY=1` and no prompt. In this mode the entrypoint must
prepare credentials, instructions, plugins, MCP configuration, and the
workspace setup command, then exit successfully without starting the provider.
The Session's AgentConfig references can change between starts. On each start,
remove instructions, plugins, and MCP servers installed by the entrypoint that
are absent from the current configuration, preserving unrelated provider state.
Kelos runs the workspace setup command whenever the Session runtime container
starts, including in a replacement Pod, because setup can install into the
container's writable layer. Setup commands must therefore be safe to run again.
The built-in repository clone, remotes, branch, and workspace-file initialization
are skipped when a replacement Pod resumes an initialized workspace.
The corresponding `claude`, `codex`, `copilot`, or `opencode` executable must
remain available on `PATH` for the Session runtime.

The provider-state paths below are stored on the Session workspace. They survive
container restarts. They survive Pod replacement only when
`Session.spec.volumeClaimTemplate` is configured; an `emptyDir` workspace is
discarded with the Pod.

The Claude Code Task entrypoint uses `--permission-mode auto --permission-prompts none`.
Custom images that reuse it need Claude Code v2.1.259 or later for
[`--permission-prompts`](https://code.claude.com/docs/en/cli-reference).
Sessions use `--permission-mode auto --permission-prompt-tool stdio` to support
interactive questions. See [Claude Code permissions](reference.md#claude-code-permissions).

For Claude Code Sessions, Kelos sets `CLAUDE_CONFIG_DIR` to the Session workspace
so provider credentials and conversation state can be reused by a restarted
runtime. Claude-compatible entrypoints must honor this variable.

For Codex Sessions, Kelos sets `CODEX_HOME` to the Session workspace so the
app-server thread can resume from retained state. Codex-compatible entrypoints
must write authentication, configuration, instructions, and skills under
`CODEX_HOME` when it is set.

For GitHub Copilot Sessions, Kelos sets `COPILOT_HOME` on the Session workspace.
The entrypoint must use it for configuration, instructions, agents, and skills.
The CLI must support the [Agent Client Protocol](https://docs.github.com/en/copilot/reference/copilot-cli-reference/acp-server)
over stdio with `copilot --acp`.

For OpenCode Sessions, Kelos sets `OPENCODE_CONFIG_DIR` and `XDG_DATA_HOME` to
the Session workspace so configuration and the provider conversation can be
reused by a restarted runtime. OpenCode-compatible entrypoints must honor these
variables.

Before invoking the Session entrypoint, the runtime links the conventional
user paths to these workspace-backed locations:

| Agent | User path | Session target |
|---|---|---|
| Claude Code | `~/.claude` | `$CLAUDE_CONFIG_DIR` |
| Claude Code | `~/.claude.json` | `$CLAUDE_CONFIG_DIR/.claude.json` |
| Codex | `~/.codex` | `$CODEX_HOME` |
| GitHub Copilot | `~/.copilot` | `$COPILOT_HOME` |
| OpenCode | `~/.config/opencode` | `$OPENCODE_CONFIG_DIR` |
| OpenCode | `~/.local/share/opencode` | `$XDG_DATA_HOME/opencode` |

Workspace setup commands can use these user paths in both Tasks and Sessions.
The Session image must provide an absolute `HOME` and writable user paths.
Files already present in those paths are copied into the retained directories
when absent there; retained files take precedence over image defaults.
An existing symlink to a different target fails Session setup.
`Session.spec.worker.podOverrides.volumeMounts` must not target these user paths
or their children: mounted files and directories cannot be replaced by links.
The runtime checks mount points before seeding or replacing any user path and
fails setup without modifying those paths if it finds a conflicting mount.
Mount configuration elsewhere and copy it into these paths from the workspace
setup command instead.

The bundled Codex Session entrypoint regenerates `config.toml` on each start.
Apply custom Codex configuration in the workspace setup command, which runs
after this regeneration, rather than relying on an image-provided `config.toml`.

### 3. Environment variables

Kelos sets the following reserved environment variables on agent containers:

| Variable | Description | Always set? |
|---|---|---|
| `KELOS_MODEL` | The model name to use | Only when `model` is specified |
| `KELOS_EFFORT` | Agent reasoning effort to use | Only when `effort` is specified |
| `ANTHROPIC_API_KEY` | API key for Anthropic (`claude-code` agent, api-key credential type) | When credential type is `api-key` and agent type is `claude-code` |
| `CODEX_API_KEY` | API key for OpenAI Codex (`codex` agent, `api-key` credential type) | When credential type is `api-key` and agent type is `codex` |
| `CODEX_AUTH_JSON` | Contents of `~/.codex/auth.json` (`codex` agent, `oauth` credential type) | When credential type is `oauth` and agent type is `codex` |
| `GEMINI_API_KEY` | API key for Google Gemini (`gemini` agent, api-key or oauth credential type) | When agent type is `gemini` |
| `OPENCODE_API_KEY` | API key for OpenCode (`opencode` agent, api-key or oauth credential type). The OpenCode entrypoint maps this for supported provider prefixes, including `ZHIPU_API_KEY` for `zai/*` models. | When agent type is `opencode` |
| `CURSOR_API_KEY` | API key for Cursor CLI (`cursor` agent, api-key or oauth credential type) | When agent type is `cursor` |
| `COPILOT_GITHUB_TOKEN` | GitHub Copilot CLI token (`copilot` agent, api-key or oauth credential type) | When agent type is `copilot` and using built-in credentials |
| `CLAUDE_CODE_OAUTH_TOKEN` | OAuth token (`claude-code` agent, oauth credential type) | When credential type is `oauth` and agent type is `claude-code` |
| `GITHUB_TOKEN` | GitHub token for workspace access. **Captured at pod start and not refreshed in-process — custom images should read `KELOS_GITHUB_TOKEN_FILE` instead (see [GitHub token freshness](#github-token-freshness)).** | When workspace has a `secretRef` and `Workspace.spec.agentGitHubToken` is not `None` |
| `GH_TOKEN` | GitHub token for `gh` CLI (github.com). Same freshness caveat as `GITHUB_TOKEN`; the bundled `gh` wrapper in reference images overrides it from the token file on each call. | When workspace has a `secretRef`, `Workspace.spec.agentGitHubToken` is not `None`, and repo is on github.com |
| `GH_ENTERPRISE_TOKEN` | GitHub token for `gh` CLI (GitHub Enterprise). Same freshness caveat as `GH_TOKEN`. | When workspace has a `secretRef`, `Workspace.spec.agentGitHubToken` is not `None`, and repo is on a GitHub Enterprise host |
| `GH_HOST` | Hostname for GitHub Enterprise | When repo is on a GitHub Enterprise host |
| `KELOS_GITHUB_TOKEN_FILE` | Path to a file containing the current GitHub token. The file is kubelet-synced from the underlying Secret, so re-reading it on each GitHub call picks up refreshed installation tokens without a pod restart. **Recommended source of truth for custom agent images.** | When workspace has a `secretRef` and `Workspace.spec.agentGitHubToken` is not `None` |
| `KELOS_AGENT_TYPE` | The agent type (`claude-code`, `codex`, `gemini`, `opencode`, `cursor`, `copilot`) | Always |
| `KELOS_TASK_NAME` | The name of the Task being run, so an image can correlate its run with the Task that launched it (progress streaming, steering, cancellation against an external control plane). Set by the worker-runner on each Task a pooled worker executes. The worker pod is long-lived and serves many Tasks, so read this at agent start rather than caching it per pod. Job-backed Tasks can supply the same information themselves through `podOverrides.env`, which pooled Tasks cannot use. | Worker pool Tasks |
| `KELOS_BASE_BRANCH` | The base branch (workspace `ref`) for the task | When workspace has a non-empty `ref` |
| `KELOS_AGENTS_MD` | User-level instructions from AgentConfig | When `agentConfigRefs` is set and `agentsMD` is non-empty |
| `KELOS_PLUGIN_DIR` | Path to plugin directory containing skills and agents. Each subdirectory is one plugin in the `<plugin>/skills/<skill>/SKILL.md` layout; skills.sh packages from `spec.skills` appear under the `skills-sh` plugin | When `agentConfigRefs` is set and `plugins` or `skills` is non-empty |
| `KELOS_SETUP_COMMAND` | JSON-encoded exec-form array from `Workspace.spec.setupCommand`, executed by the entrypoint before the agent starts | When the workspace defines `setupCommand` |
| `KELOS_SESSION_SETUP_ONLY` | Requests environment preparation without starting an agent process | Set by the Session runtime only while invoking the entrypoint |
| `KELOS_SESSION_NAME` | Name of the owning Session resource | Sessions only |
| `KELOS_SESSION_NAMESPACE` | Namespace of the owning Session resource | Sessions only |
| `KELOS_SESSION_POD_UID` | UID of the current Session Pod | Sessions only |

> The names listed in this table are reserved for Kelos behavior. When Kelos
> sets one on a workload, `PodOverrides.Env` entries that reuse the same name are
> dropped so the built-in value wins; do not set them manually.
> `KELOS_SETUP_COMMAND` is additionally dropped from `PodOverrides.Env` even
> when the workspace does not define `setupCommand`, because it drives
> entrypoint command execution.

The bundled agent images handle `KELOS_EFFORT` as follows:

- `codex`: sets Codex `model_reasoning_effort`.
- `claude-code`: passes `--effort`.
- `gemini`: writes a temporary model alias with `thinkingConfig` when the model family supports it, otherwise adds effort guidance to user-level instructions.
- `opencode`: writes agent model options including `reasoningEffort` and provider variants where available.
- `copilot`: passes `--reasoning-effort`. The selected model determines the supported levels.
- `cursor`: adds effort guidance to user-level instructions because Cursor CLI does not expose a documented effort flag.

### 4. User ID

The agent image must be configured to run as **UID 61100**. This UID is shared
between the `git-clone` init container and the agent container so that both can
read and write workspace files without additional permission workarounds.

Set this in your Dockerfile:

```dockerfile
RUN useradd -u 61100 -m -s /bin/bash agent
USER agent
```

#### Passwordless sudo

Bundled agent images (`claude-code`, `codex`, `gemini`, `opencode`, `cursor`,
and `copilot`) include passwordless sudo. The agent starts as UID 61100 and can
run any command as root inside the container using sudo, for example
`sudo -n apt-get update && sudo -n apt-get install -y jq`. This also works
in `Workspace.spec.setupCommand`. Prefer baking frequently used packages
into the image to avoid installing them for every task.

Sudo requires security settings that permit privilege escalation and the
capabilities needed to switch users; `allowPrivilegeEscalation: false` or
dropping all capabilities prevents it. Installing system packages also
requires a writable root filesystem. These images cannot provide sudo in
namespaces enforcing the Kubernetes Restricted Pod Security Standard.
Installed packages live in the container's writable layer and must be
installed again when the container is replaced.

### 5. Working directory

When a workspace is configured, Kelos mounts the cloned repository at
`/workspace/repo` and sets `WorkingDir` on the container accordingly. The
entrypoint script does not need to handle directory changes.

### 6. User-writable bin directory on PATH

The image must provide a writable directory on `PATH` so that `setupCommand`
can install additional tools and have them resolved by name from the agent
process. The reference images use `$HOME/.local/bin` (the conventional XDG /
PEP 370 user-install location used by `pip install --user`, `npm config set
prefix ~/.local`, and similar tooling). The directory is pre-created and
owned by the agent user, and `PATH` is set so that it (and `$GOPATH/bin`)
take precedence over system directories.

Custom images should follow the same convention. Example:

```dockerfile
RUN useradd -u 61100 -m -s /bin/bash agent
RUN mkdir -p /home/agent/.local/bin && chown -R agent:agent /home/agent
USER agent
ENV GOPATH="/home/agent/go"
ENV PATH="/home/agent/.local/bin:${GOPATH}/bin:${PATH}"
```

With this in place, a workspace `setupCommand` such as
`["sh","-c","pip install --user some-tool"]` will land the binary on `PATH`
for the agent process that follows.

### 7. Pre-agent setup command

When a workspace defines `Workspace.spec.setupCommand`, the controller
JSON-encodes the exec-form array and sets it on `KELOS_SETUP_COMMAND`. The
entrypoint must decode it and exec the command from the working directory
before invoking the agent. The semantics match Kubernetes
`lifecycle.postStart.exec.command`: the array is passed directly to exec
with no shell interpretation, and a non-zero exit aborts the task before
the agent runs (the entrypoint must propagate the exit code).

The reference entrypoints emit `---KELOS_SETUP_COMMAND_START---`,
`---KELOS_SETUP_COMMAND_DONE---`, and `---KELOS_SETUP_COMMAND_FAILED---`
banners on stderr so users can distinguish setup failures from agent
failures when tailing pod logs.

### 8. GitHub token freshness

For GitHub App-backed workspaces, the installation token has a ~1h TTL but
the controller re-mints it in place while the workload is running. This
applies to per-Task Jobs and long-lived Session and WorkerPool StatefulSets. The
`GITHUB_TOKEN`, `GH_TOKEN`, and `GH_ENTERPRISE_TOKEN` env vars are still
set for compatibility, but their values are frozen at pod start and will
expire mid-run for Sessions, long-running Tasks, and pooled workers.

**Custom agent images should read `$KELOS_GITHUB_TOKEN_FILE` on each
GitHub call** instead of capturing the env var once. The file is mounted
from the derived token Secret — `<task-name>-github-token` for per-Task
Jobs and `<pool-name>-github-token` for WorkerPools — and the kubelet
auto-syncs its contents (~60s latency) so each read returns the current
token.

Two concrete recommendations:

- **In-process GitHub clients.** Re-read `$KELOS_GITHUB_TOKEN_FILE`
  before each request rather than caching the env var at startup.
- **`gh` CLI.** Ship a wrapper ahead of `/usr/bin/gh` in `PATH` that
  exports `GH_TOKEN` / `GH_ENTERPRISE_TOKEN` from the file on each
  invocation. The reference images install
  [`hack/agent-gh-wrapper.sh`](../hack/agent-gh-wrapper.sh) at
  `/usr/local/bin/gh` — custom images can copy or adapt it.

`git` is handled automatically: the credential helper Kelos injects
already reads the file on each invocation, with the `$GITHUB_TOKEN` env
var as a fallback for images that have not adopted the file.

## External file results

For [external results storage](reference.md#external-results-storage), ship the
matching `/kelos/kelos-capture` and put `kelos-results` on PATH. Kelos supplies
`KELOS_RESULTS_DIR` for regular result files, `KELOS_RESULTS_TASK_UID` for the
assignment and `KELOS_RESULTS_RECEIPT` for completion metadata. Leave these
variables and the read-only mount at `/var/run/kelos-results` intact. Never log
the credential file. WorkerPool images must use each assignment's environment
and cleanly exit after one execution.

The capture process streams agent output to logs and writes metadata to the
receipt. After both commands succeed, run the publication step and propagate
its exit status. For example, in Bash with `errexit` disabled

```bash
agent "${ARGS[@]}" | /kelos/kelos-capture
codes=("${PIPESTATUS[@]}")
if [ "${codes[0]}" -ne 0 ]; then exit "${codes[0]}"; fi
if [ "${codes[1]}" -ne 0 ]; then exit "${codes[1]}"; fi
if [ -n "${KELOS_RESULTS_DIR:-}" ]; then
  exec /kelos/kelos-capture publish
fi
```

A missing, truncated or mismatched publication receipt fails the Task. Keep
output metadata small. The agent's final text never becomes a file automatically.

## Output Capture

The following marker protocol applies to built-in Kubernetes storage.

The entrypoint should pipe the agent's stdout into `/kelos/kelos-capture`,
which forwards the stream unchanged to its own stdout and emits
deterministic outputs (branch name, PR URLs, token usage) at EOF. The
controller reads Pod logs and extracts lines between the following markers:

```
---KELOS_OUTPUTS_START---
branch: <branch-name>
pr: https://github.com/org/repo/pull/123
commit: <sha>
base-branch: <name>
input-tokens: <number>
output-tokens: <number>
cost-usd: <number>
---KELOS_OUTPUTS_END---
```

Output lines use `key: value` format (separated by `: `). The controller stores
these lines in `TaskStatus.Outputs` and also parses them into a
`TaskStatus.Results` map for structured access. Lines without `: ` are kept
in Outputs but skipped when building Results.

The `commit` and `base-branch` keys are captured by `kelos-capture`.
Token usage and cost keys (`input-tokens`, `output-tokens`, `cost-usd`) are
also extracted by `kelos-capture`, which consumes the agent's JSON output
from stdin and uses `KELOS_AGENT_TYPE` to parse agent-specific formats. All
agents emit `input-tokens` and `output-tokens`; `claude-code` additionally
emits `cost-usd`.

The Copilot entrypoint appends one `kelos.usage` event per model from
Copilot's `--usage-output-file`. Capture sums these counts and takes the
last non-empty `assistant.message` as the response.

Results can be referenced in dependency prompt templates:

```
{{ index .Deps "task-a" "Results" "branch" }}
```

The `/kelos/kelos-capture` binary is included in all reference images and handles
this automatically. Custom images should either:

1. Include the binary and pipe the agent's stdout through it, or
2. Emit the markers directly from their entrypoint.

The entrypoint must **not** use `exec` to run the agent, so that
`kelos-capture` can emit markers after the agent exits. Use the following
pattern:

```bash
<agent> "${ARGS[@]}" | /kelos/kelos-capture
AGENT_EXIT_CODE=${PIPESTATUS[0]}

exit $AGENT_EXIT_CODE
```

`kelos-capture` forwards every line of the agent stream to its own stdout
unchanged, so pod logs remain identical to the agent's raw output. It
accumulates token usage in memory as the stream is read, so there is no
on-disk copy of the stream and the pod does not need ephemeral storage for
agent output. `PIPESTATUS[0]` captures the agent's exit code correctly with
`set -uo pipefail`.

Copilot reports per-model token counts in a separate usage file. The bundled
entrypoint appends a `kelos.usage` event for each model to the stream sent to
`kelos-capture` and removes the temporary usage file on exit.

The Claude Code reference entrypoint also checks the capture process exit code.
If the main Claude process reports a startup permission mode other than `auto`,
`kelos-capture` preserves the usage and response but exits non-zero at the end
of the stream. An omitted mode or a denied tool call alone does not fail capture.

`kelos-capture` returns non-zero when Claude Code emits a terminal result that
does not represent normal completion, such as `stop_reason: tool_use`. The
entrypoint preserves Claude Code's own non-zero exit code when present;
otherwise, it propagates the capture failure so the Task is not reported as
successful.

By default, a successfully completed Claude Code Task can return a short answer
such as a ticket ID. To enable the short-response check for a Job-backed Task,
add this entry to `Task.spec.worker.podOverrides.env`. To enable it for every
Task in a pool, add the entry to `WorkerPool.spec.worker.podOverrides.env`.

```yaml
- name: KELOS_CLAUDE_CODE_DETECT_DEGENERATE_OUTPUT
  value: "true"
```

With the check enabled, `kelos-capture` flags an otherwise successful run if it
took at least 10 turns and the final message contains fewer than 200 Unicode
characters after trimming whitespace. It emits `degenerate: true`, preserves
the usual outputs including any response, and exits non-zero. If the variable
is non-empty and cannot be parsed as a boolean, `kelos-capture` exits non-zero
before reading the stream.

Also use `set -uo pipefail` (without `-e`) so the capture step runs even if
the agent exits non-zero.

## Reference implementations

If you reuse the Claude Code, Codex, OpenCode, or Copilot entrypoint in a custom
Session image, copy [`hack/session-agent-config.sh`](../hack/session-agent-config.sh)
to `/hack/session-agent-config.sh` in the image. These entrypoints source the
helper during Session setup to remove configuration from dropped AgentConfigs.

- `claude-code/kelos_entrypoint.sh` — wraps the `claude` CLI (Anthropic Claude Code).
- `codex/kelos_entrypoint.sh` — wraps the `codex` CLI (OpenAI Codex).
- `gemini/kelos_entrypoint.sh` — wraps the `gemini` CLI (Google Gemini).
- `opencode/kelos_entrypoint.sh` — wraps the `opencode` CLI (OpenCode).
- `copilot/kelos_entrypoint.sh` — wraps the `copilot` CLI (GitHub Copilot).
- `cursor/kelos_entrypoint.sh` — wraps the `agent` CLI (Cursor).

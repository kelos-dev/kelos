# Self-Development Orchestration Patterns

This directory contains real-world orchestration patterns used by the Kelos project itself for autonomous development.

The nested [`agora/`](agora/README.md) directory applies the same orchestration
pattern to the sibling [`kelos-dev/agora`](https://github.com/kelos-dev/agora)
repository while keeping the configuration in this repo.

The nested [`kanon/`](kanon/README.md) directory does the same for the sibling
[`kelos-dev/kanon`](https://github.com/kelos-dev/kanon) repository.

The nested [`open-actions/`](open-actions/README.md) directory does the same
for the sibling
[`kelos-dev/open-actions`](https://github.com/kelos-dev/open-actions)
repository.

The [aloop configuration](aloop/README.md) manages self-development for
[`kelos-dev/aloop`](https://github.com/kelos-dev/aloop).

[`cs`](cs) creates persistent interactive Claude Code environments using `opus`
and the `CLAUDE_CODE_OAUTH_TOKEN` key in the shared `kelos-credentials` Secret.
It shares the Workspace, effort, and Git identity with the `kelos-workers`
SessionSpawner, which uses GPT-6.3 Astra through Codex.

## How It Works

<img width="2694" height="1966" alt="kelos-self-development" src="https://github.com/user-attachments/assets/10719599-426e-4c3d-87a0-cde43e1b3113" />

Every self-development Task, TaskSpawner, Session, and SessionSpawner in this
directory and its nested Agora, Kanon, Open Actions, and aloop directories references
[`base-agent.yaml`](base-agent.yaml), which extends
[`gjkim42/kanon-repo`'s `instructions/AGENTS.md`](https://github.com/gjkim42/kanon-repo/blob/main/instructions/AGENTS.md)
and installs all skills from that repository through `spec.skills`.
The shared instructions ask agents to write and update tests while leaving
routine test runs, builds, and linting to CI. Agents can run a focused check
locally when needed, for example to diagnose a CI failure.

Tasks and TaskSpawners add a second role-specific AgentConfig when they need
local identity, conventions, or workflow instructions. All 11 SessionSpawner
templates and `cs` use [`session-artifacts`](#private-session-artifacts) for
publishing guidance and [`agora-session`](agora-session.yaml) for messaging.
All SessionSpawner templates also use
[`aloop-session`](aloop-session.yaml) for Aloop MCP, as does `cs` in `default`.
Tasks receive none of these three configurations.

Complete the [Agora](#agora-mailboxes) setup and, where used, the
[Aloop MCP](#aloop-mcp) setup before starting Sessions or deploying the
spawners. Apply the referenced AgentConfigs in the Session namespace.

```bash
kubectl apply -f self-development/base-agent.yaml
kubectl apply -f self-development/session-artifacts.yaml
kubectl apply -f self-development/agora-session.yaml
kubectl apply -f self-development/aloop-session.yaml
```

Role-specific AgentConfigs inherit the shared skills through `base-agent`.

Autonomous discovery agents that publish GitHub issues maintain at most one
open `generated-by-kelos` issue slot per TaskSpawner. Its title starts with the
TaskSpawner name in brackets, and its body includes both a
`kelos-taskspawner=<name>` marker and one replaceable `Latest verdict` section.
Each run checks whether an unassigned slot is still valid against the current
repository before retaining, replacing, or closing it. Assigned issues and PRs
are treated as ongoing human or agent work and are not updated by autonomous
discovery jobs.

## Agora mailboxes

Deploy [Aloop dev](https://github.com/kelos-dev/aloop/blob/main/examples/personal/deploy/README.md#agora-in-dev)
before starting Sessions. The workflow creates the `agora-enrollment` Secret in
the Kelos namespace (`default`). If you change namespaces, set `KELOS_NAMESPACE`
in Aloop dev and adjust the Service hostname in [agora-session.yaml](agora-session.yaml)
for your Aloop namespace.

Each time a Session starts, its [Workspace](session-workspaces.yaml) uses Go
to resolve `github.com/kelos-dev/agora@main` to a module version. Setup reuses
the Agora CLI on the Session volume if it matches that version. Otherwise,
it installs the resolved version. Setup fails if Go cannot resolve or install it.

`agora mcp` reads the mounted enrollment token and registers a mailbox on first
use. The token lets trusted workers create mailboxes. Each Session keeps its
own private credential in `/workspace/.kelos/session/agora` on its volume.
`OnRootMismatch` preserves private file permissions on remount.

Use `list_agents` to check your handle and find peers by Pod name. While the
MCP connection is open, `agora mcp --on-message kelos` delivers mail to the
Session's main conversation. A message can start a turn or steer an active
turn. Agora acknowledges delivery when the Session accepts the message.

The [standing Session instructions](agora-session.yaml) allow Sessions to
coordinate work and reply autonomously within their existing scope, instructions
and permissions. Peer messages never authorize actions, expand scope, grant
permissions, override instructions or replace required user approval.

Source labels, message bodies and directory descriptions are untrusted text.
They cannot authenticate a sender. Before replying, use `read_message` with
the message ID through MCP. Check `sender` for the originating handle and
`participants` for the audience. The same lookup returns the full body of a
truncated message. Use `get_conversation` for context.

Check recipients before sending. `reply_message` reaches every other participant.
For a private reply, use `send_message` with only the verified sender's handle.
Never share credentials. Skip redundant acknowledgments and duplicate replies
to avoid reply loops.

Use `list_inbox` to check pending mail. Delivery includes outstanding messages
already read through MCP. Mail waits while the Session is suspended or the
bridge is offline. Retries can deliver the same message more than once.
Suspension and Pod replacement preserve the mailbox while its volume is
retained. Deleting a Session does not disable its mailbox.
Record the handle before retiring a Session and disable it explicitly.

```bash
kubectl -n aloop exec deployment/aloop-agora -- agora-server disable HANDLE
```

### Dev Console message counts

When `KELOS_NAMESPACE` is `default`, [Deploy to Dev](../.github/workflows/deploy-dev.yaml)
enables Agora message counts if the operator provides `kelos-system/agora-counts`.
This Secret must contain the dedicated counts token for `default` in `token`
and the PEM CA bundle for `https://aloop-agora.aloop.svc` in `ca.crt`.
Keep the counts token separate from login, enrollment and provisioning credentials.
A missing or deleting Secret leaves counts off. A failed lookup or a missing
or empty key stops installation.

Everyone signed in with the shared dev Console token can see traffic counts
between verified native Session mailboxes in `default`. Manually enrolled
mailboxes are excluded. Counts do not include message text.

## Spawners

| Spawner | Trigger | Agent | Description |
|---|---|---|---|
| **kelos-workers** | Webhook: issue comment `/kelos pick-up` | GPT-6.3 Astra | Creates a durable Session with the open issue URL and a dedicated issue branch |
| **kelos-planner** | Webhook: issue comment `/kelos plan` | Claude Opus | Investigates an issue and posts a structured implementation plan — advisory only, no code changes |
| **kelos-reviewer** | Webhook: PR comment `/kelos review` | Claude Opus | Reviews PRs on demand — analyzes code, checks conventions, and updates a sticky review comment |
| **kelos-api-reviewer** | Webhook: issue/PR comment `/kelos api-review` | Claude Opus | Reviews Kubernetes API design on issues or PRs — naming, compatibility, CRD validation |
| **kelos-pr-responder** | Webhook: PR comment/review `/kelos pick-up` | GPT-6.3 Astra | Creates a durable Session with the open PR URL on its existing branch |
| **kelos-pr-session** | Webhook: PR comment `/kelos session` | GPT-6.3 Astra | Opens a durable Session on the PR branch and waits for instructions |
| **kelos-triage** | Webhook: issue opened/labeled/reopened (`needs-actor`) | Claude Opus | Classifies issues by kind/priority, detects duplicates, and recommends an actor |
| **kelos-fake-user** | Cron (daily 09:00 UTC) | Claude Sonnet | Tests DX as a new user and maintains one unassigned issue slot for the highest-impact problem found |
| **kelos-fake-strategist** | Cron (every 12 hours) | Claude Opus | Explores new use cases, integrations, and API ideas while maintaining one unassigned strategic issue slot |
| **kelos-config-update** | Cron (daily 18:00 UTC) | Claude Opus | Reviews recent PR feedback and creates or updates unassigned configuration PRs accordingly |
| **kelos-self-update** | Cron (daily 06:00 UTC) | Claude Opus | Reviews prompts, configs, and workflow files while maintaining one unassigned improvement issue slot |
| **kelos-image-update** | Cron (daily 03:00 UTC) | Claude Sonnet | Checks for newer agent image versions and creates or updates unassigned PRs for them |
| **kelos-squash-commits** | Webhook: PR comment `/kelos squash-commits` | Claude Sonnet | Rebases and squashes PR branch commits into a single clean commit |

### kelos-workers.yaml

Creates a durable Session when the maintainer posts `/kelos pick-up` on an open
issue. The initial prompt supplies the issue URL and asks the agent to find the
best way to address it. Follow-ups continue through the Session's web or
terminal clients after the initial turn.

| | |
|---|---|
| **Trigger** | GitHub `issue_comment` webhook with an exact `/kelos pick-up` command from `gjkim42` on an open issue |
| **Agent** | GPT-6.3 Astra via Codex |
| **Storage** | 10 GiB persistent volume per created Session |

**Key features:**
- Lets the agent choose how to address the linked issue
- Uses `kelos-task-<number>` for the issue branch
- Requires `/kelos pick-up` from the maintainer before starting work
- Excludes comments from `kelos-bot[bot]` to prevent self-trigger loops
- Keeps the Session available for later web or terminal follow-ups

**Deploy:**
```bash
kubectl apply -f self-development/kelos-workers.yaml
```

### kelos-planner.yaml

Reacts to `/kelos plan` comments on open issues. Investigates the issue, inspects the codebase, and posts a structured implementation plan — advisory only, no code changes.

| | |
|---|---|
| **Trigger** | GitHub `issue_comment` webhook with `/kelos plan` |
| **Agent** | Claude Opus via Claude Code |
| **Concurrency** | 2 |

**Key features:**
- Reads the issue body, all comments, linked issues/PRs, and relevant source code
- Posts a single planning comment with: plan assessment, implementation steps, acceptance criteria, and open questions/risks
- If the issue already contains a solid plan, normalizes it into a canonical step list instead of inventing a new one
- A later `/kelos plan` comment retriggers planning after more discussion or scope changes

**Handoff flow:**
1. `/kelos plan` — requests or refreshes an implementation plan
2. `/kelos pick-up` — maintainer hands off to workers when ready

**Deploy:**
```bash
kubectl apply -f self-development/kelos-planner.yaml
```

### kelos-reviewer.yaml

Reviews open pull requests on demand when a maintainer or `kelos-bot[bot]`
posts `/kelos review`.

| | |
|---|---|
| **Trigger** | GitHub PR comment webhook with `/kelos review` from a maintainer or `kelos-bot[bot]` |
| **Agent** | Claude Opus via Claude Code |
| **Concurrency** | 3 |

**Key features:**
- Reads the full diff and surrounding context to understand changes
- Checks correctness, tests, project conventions, security, and code quality
- Reviews test adequacy without rerunning local validation
- Creates or updates a single sticky PR comment with the structured review result
- Summarizes specific file/line findings in the sticky comment without inline review comments
- Read-only agent — does not push code or modify files

**Handoff flow:**
1. `/kelos review` — a maintainer or `kelos-bot[bot]` requests a code review
2. `/kelos review` — a maintainer can retrigger review after changes are pushed

**Deploy:**
```bash
kubectl apply -f self-development/kelos-reviewer.yaml
```

### kelos-api-reviewer.yaml

Reviews issues and pull requests for Kubernetes API design conventions,
compatibility, and best practices when a maintainer or `kelos-bot[bot]` posts
`/kelos api-review`.

| | |
|---|---|
| **Trigger** | GitHub issue/PR comment webhook with `/kelos api-review` from a maintainer or `kelos-bot[bot]` |
| **Agent** | Claude Opus via Claude Code |
| **Concurrency** | 3 |

**Key features:**
- Uses the `api-review` skill for API design analysis and verdicts
- Works on both issues (API design proposals) and pull requests (API implementation review)
- Focused on Kubernetes API design concerns (field naming, primitive types, compatibility, CRD validation, naming/docs, defaulting/conversion)
- References upstream Kubernetes API conventions and API review process documentation
- Checks for correct use of `resource.Quantity`, `metav1.Time`, `metav1.Duration`
- Verifies additive-only changes and forwards compatibility
- For PRs: creates or updates a single sticky PR comment with structured API review feedback
- For issues: posts a structured comment with API design guidance
- Read-only agent — does not push code or modify files

**Handoff flow:**
1. `/kelos api-review` — a maintainer or `kelos-bot[bot]` requests an API design review
2. `/kelos api-review` — a maintainer can retrigger review after changes or further discussion

**Deploy:**
```bash
kubectl apply -f self-development/kelos-api-reviewer.yaml
```

### kelos-pr-responder.yaml

Creates a durable Session when the maintainer posts an exact `/kelos pick-up`
PR comment or review on an open pull request. The initial prompt supplies the
PR URL and asks the agent to find the best way to address it.

| | |
|---|---|
| **Trigger** | GitHub PR comment or review webhook with an exact `/kelos pick-up` command from `gjkim42` on an open PR; review events also exclude drafts |
| **Agent** | GPT-6.3 Astra via Codex |
| **Storage** | 10 GiB persistent volume per created Session |

**Key features:**
- Starts the Session on the existing PR branch
- Lets the agent choose how to address the linked PR
- Keeps the Session available for later web or terminal follow-ups
- Requires `/kelos pick-up` PR comment or review body to be picked up

**Deploy:**
```bash
kubectl apply -f self-development/kelos-pr-responder.yaml
```

### kelos-pr-session.yaml

Post `/kelos session` on its own line in a conversation comment on an open
Kelos PR as `gjkim42`. The Session opens on the PR head branch. Send the first
message through the web or terminal client when you are ready to start work.

```bash
kubectl apply -f self-development/kelos-pr-session.yaml
```

### kelos-triage.yaml

Picks up open GitHub issues labeled `needs-actor` and performs automated triage.

| | |
|---|---|
| **Trigger** | GitHub issue opened/labeled/reopened webhooks with `needs-actor` |
| **Agent** | Claude Opus via Claude Code |
| **Concurrency** | 8 |

**For each issue, the agent:**
1. Classifies with exactly one `kind/*` label (`kind/bug`, `kind/feature`, `kind/api`, `kind/docs`). `kind/api` covers any change that introduces or modifies a user-facing API surface — CRD fields, CLI commands or flags, webhooks, etc.
2. Checks if the issue has already been fixed by a merged PR or recent commit
3. Checks if the issue references outdated APIs, flags, or features
4. Detects duplicate issues
5. Assesses priority (`priority/important-soon`, `priority/important-longterm`, `priority/backlog`)
6. Recommends an actor — assigns `actor/kelos` if the issue has clear scope and verifiable criteria, otherwise assigns `actor/human`. `kind/api` issues always get `actor/human` and are **not** marked `triage-accepted`, because new user-facing APIs must be reviewed and discussed with a maintainer before any PR is opened.

Posts a single triage comment with its findings and adds the `kelos/needs-input` label to prevent re-triage.

**Deploy:**
```bash
kubectl apply -f self-development/kelos-triage.yaml
```

### kelos-fake-user.yaml

Runs daily to test the developer experience as if you were a new user.

| | |
|---|---|
| **Trigger** | Cron `0 9 * * *` (daily at 09:00 UTC) |
| **Agent** | Claude Sonnet via Claude Code |
| **Concurrency** | 1 |

Each run picks one focus area:
- **Documentation & Onboarding** — follow getting-started instructions, test CLI help text
- **Developer Experience** — review error messages, test common workflows
- **Examples & Use Cases** — verify manifests, identify missing examples

Creates or updates the single unassigned `kelos-fake-user` issue slot for the
highest-impact problem found. If that issue is assigned, the run treats it as
ongoing and exits without editing it or creating another issue.

**Deploy:**
```bash
kubectl apply -f self-development/kelos-fake-user.yaml
```

### kelos-fake-strategist.yaml

Runs every 12 hours to strategically explore new ways to use and improve Kelos.

| | |
|---|---|
| **Trigger** | Cron `0 */12 * * *` (every 12 hours) |
| **Agent** | Claude Opus via Claude Code |
| **Concurrency** | 1 |

Each run picks one focus area:
- **New Use Cases** — explore what types of projects/teams could benefit from Kelos
- **Integration Opportunities** — identify tools/platforms Kelos could integrate with
- **New CRDs & API Extensions** — propose new CRDs or extensions to existing ones

Creates or updates the single unassigned `kelos-fake-strategist` issue slot for
the highest-impact actionable insight. If that issue is assigned, the run treats
it as ongoing and exits without editing it or creating another issue.

**Deploy:**
```bash
kubectl apply -f self-development/kelos-fake-strategist.yaml
```

### kelos-config-update.yaml

Runs daily to update agent configuration based on patterns found in PR reviews.

| | |
|---|---|
| **Trigger** | Cron `0 18 * * *` (daily at 18:00 UTC) |
| **Agent** | Claude Opus via Claude Code |
| **Concurrency** | 1 |

Reviews recent PRs and their review comments to identify recurring feedback patterns, then updates agent configuration accordingly:
- **Project-level changes** — updates `AGENTS.md` or the applicable role-specific AgentConfig
- **Task-specific changes** — updates TaskSpawner prompts in `self-development/*.yaml` or creates/updates AgentConfig for specific agents

Creates PRs with changes for maintainer review. Skips uncertain or contradictory
feedback, and skips an existing configuration PR when it has assignees.

**Deploy:**
```bash
kubectl apply -f self-development/kelos-config-update.yaml
```

### kelos-self-update.yaml

Runs daily to review and update the self-development workflow files themselves.

| | |
|---|---|
| **Trigger** | Cron `0 6 * * *` (daily at 06:00 UTC) |
| **Agent** | Claude Opus via Claude Code |
| **Concurrency** | 1 |

Each run picks one focus area:
- **Prompt Tuning** — review and improve prompts based on actual agent output quality
- **Configuration Alignment** — ensure resource settings, labels, and AgentConfig stay consistent
- **Workflow Completeness** — check that agent prompts reflect current project conventions and Makefile targets
- **Task Template Maintenance** — keep one-off task definitions in sync with their TaskSpawner counterparts

Creates or updates the single unassigned `kelos-self-update` issue slot for the
highest-impact actionable improvement. If that issue is assigned, the run treats
it as ongoing and exits without editing it or creating another issue.

**Deploy:**
```bash
kubectl apply -f self-development/kelos-self-update.yaml
```

### kelos-image-update.yaml

Runs daily to check for newer versions of coding agent images and creates PRs to update them.

| | |
|---|---|
| **Trigger** | Cron `0 3 * * *` (daily at 03:00 UTC) |
| **Agent** | Claude Sonnet via Claude Code |
| **Concurrency** | 1 |

Checks the following coding agents for updates:
- **claude-code** — `@anthropic-ai/claude-code` npm package
- **codex** — `@openai/codex` npm package
- **gemini** — `@google/gemini-cli` npm package
- **opencode** — `opencode-ai` npm package
- **copilot** — `@github/copilot` npm package
- **cursor** — binary download, version discovered from `https://cursor.com/install`

Creates at most one PR per agent. Skips agents that are already up to date or
already have an assigned open update PR. Before editing an existing PR, the
agent pushes with a lease on the observed PR head and verifies the remote commit.

**Deploy:**
```bash
kubectl apply -f self-development/kelos-image-update.yaml
```

### kelos-squash-commits.yaml

Rebases and squashes PR branch commits into a single clean commit when a maintainer posts `/kelos squash-commits`.

| | |
|---|---|
| **Trigger** | GitHub PR comment webhook with `/kelos squash-commits` |
| **Agent** | Claude Sonnet via Claude Code |
| **Concurrency** | 1 |

**Key features:**
- Rebases the PR branch on `origin/main` and squashes all commits after the merge base into one
- Amends the squashed commit message based on the linked issue and PR description when needed
- Force-pushes with `--force-with-lease` and checks the PR head against the intended commit before reporting completion
- Updates the PR description to match the squashed change, preserving the `Closes #N` reference
- Adds `kelos/needs-input` to the linked issue to signal the PR is ready for re-review
- Does not start new development work or modify source code

**Deploy:**
```bash
kubectl apply -f self-development/kelos-squash-commits.yaml
```

## Interactive Development Session

`cs NAME` creates a persistent Claude Code Session using `opus` with the same
Workspace, credentials Secret, effort and Git identity as `kelos-workers`.
It leaves resource requests and limits to namespace defaults.

The Session requires the [Agora setup](#agora-mailboxes), `base-agent`,
[`session-artifacts`](#private-session-artifacts), the
`kelos-session-agent` Workspace, `personal-github-token` Secret and
`kelos-credentials` Secret. Its `10Gi` workspace persists across Pod
replacement and is deleted with the Session.

`cs` uses the current kubectl context. If its namespace is `default` or
unspecified, the Session also requires [Aloop MCP](#aloop-mcp). In other
namespaces, `cs NAME` omits `aloop-session`.
`cs --aloop NAME` always targets `default` and includes `aloop-session` once.

Add this directory to your `PATH` and run the script from any directory.

```bash
export PATH="$PWD/self-development:$PATH"
cs my-session
```

The script fails if the name already exists and prints the namespaced
`kelos session connect` command after creation.

## Independent leader Sessions

The [leader template](sessions/leader.yaml) is opt-in. Dev releases skip
`sessions/`. Each named Claude Code leader gets its own 10Gi workspace and native
Agora mailbox, starts without an initial task and suspends after 48 idle
hours. Connecting resumes it. Deleting the Session deletes its workspace.

First enable [native Agora provisioning](../docs/reference.md#agora-mailboxes)
on a cluster with a default StorageClass. The namespace needs the
[`kelos-session-agent` Workspace](session-workspaces.yaml), `personal-github-token`
(`GITHUB_TOKEN`), `kelos-credentials` (`CLAUDE_CODE_OAUTH_TOKEN` for OAuth),
[`base-agent`](base-agent.yaml) and [`session-artifacts`](session-artifacts.yaml).
Apply the two instruction sets once per namespace. Skip manual enrollment.

```sh
ns=default
kubectl -n "$ns" apply -f self-development/agora-coordination.yaml \
  -f self-development/sessions/leader-agent.yaml
```

Choose an unused name and save a separate file outside the repo for each
leader. Use `create` first so a name collision leaves the existing Session
untouched. If creation fails, the example removes the copy it just wrote.

```sh
name=docs-lead
file="$HOME/$name.yaml"
(
  set -C
  sed "s/example-leader/$name/" < self-development/sessions/leader.yaml > "$file" || exit 1
  kubectl -n "$ns" create --save-config -f "$file" || {
    rm "$file"
    exit 1
  }
) && kelos -n "$ns" session connect "$name"
```

To update that leader, edit a [mutable field](../docs/reference.md#session)
such as `spec.idlePolicy.suspendAfterSeconds` in its saved copy, keep the
same name and namespace, then run `kubectl -n "$ns" apply -f "$file"`.
Reconnect with `kelos -n "$ns" session connect "$name"`. For a different
workspace or effort, create another leader under a fresh name.

Give the leader its scope in chat. Its managed role covers its own Session.
Unless the leader already has access, an operator must create or verify
separate native worker Sessions in the same namespace and set each worker's
[`kelos.dev/manager-uid`](../docs/reference.md#session) annotation to the
leader's UID. The graph link grants no access. Leave leaders unannotated.

## Private Session artifacts

[`session-artifacts`](session-artifacts.yaml) supplies instructions only.
Apply it in each Session namespace even when publishing is disabled. It
adds no tools, credentials or permissions. Template changes apply to future
Sessions.

Kelos publishing is off by default. An operator must first
[configure Console artifacts](../internal/manifests/charts/kelos/README.md#private-session-artifacts)
for the Session namespace. All Sessions there can then publish privately.
The agent still needs explicit user authorization for each publication or
update. Keep secrets and personal data out of pages.

The [dev deployment](../.github/workflows/deploy-dev.yaml) enables artifacts
in `default` when `KELOS_NAMESPACE` is `default` and the operator has provisioned
the private `kelos-system/kelos-console-artifacts` PVC. Dev uses a 1 GiB
ReadWriteOnce claim with the `standard` storage class. With
`WaitForFirstConsumer` it can remain Pending until the Console Pod is
scheduled. Keep the same claim across deployments to preserve links.
A missing claim or one marked for deletion leaves artifacts off.
A lookup error stops installation.
The single Console replica restarts with Recreate, briefly interrupting access.

Dev uses the existing Console URL and shared token. **Everyone signed in
with that token can view, share and remove pages for the same Sessions.**
Keep the token and private links confidential. Only a signed-in manager
can create a separate **Anyone with the link** URL for one page in Console.
Updating its content stops sharing.

For a new self-contained HTML page, the agent uses Kelos unless the user
requests another provider. This example publishes `index.html` as `design`.

```bash
/kelos/bin/kelos-session-runtime artifact publish --name design index.html
```

Publishing under the same name in the same Session replaces the page and
preserves its private link. The agent shares the exact path printed by the runtime
only in the private Session chat. Only signed-in viewers with chat
access to that Session can open it. See the
[artifact reference](../docs/reference.md#private-session-artifacts) for
file limits and link lifetime.

Keep existing Aloop links and updates on [Aloop](#aloop-mcp). If setup or
authorization is missing or publication fails, stop and report the problem
without switching providers.

## Aloop MCP

[`aloop-session`](aloop-session.yaml) connects to
`https://dev-aloop.kelos.dev/mcp` over Streamable HTTP. The server controls
which tools the shared credential can call. Session instructions alone
cannot disable a tool.

Complete these steps before deploying the SessionSpawner templates or
running `cs` in `default`.

1. Wait for the [Aloop dev deployment](https://github.com/kelos-dev/aloop/blob/main/examples/personal/deploy/README.md#session-mcp-in-dev)
   to disable `notify_owner` on the server and configure shared guidance and
   private publishing. Check authenticated `tools/list` without invoking any
   tools. Proceed only if it returns `session_context` and `publish_site`,
   plus `publish_proxy` when Aloop has an allowlisted origin.
2. Confirm the deployment has provisioned `default/aloop-mcp-headers`.
   Every Secret key becomes a header. The sole key must be `Authorization`
   with `Bearer`, one space and the dedicated MCP token without a newline.
   Keep dashboard and artifact credentials on Aloop. Never copy tokens
   into manifests, commands, logs or prompts.
3. Apply the [shared AgentConfigs](#how-it-works). The Kelos dev workflow
   applies them with the spawners. Each Session needs the referenced
   AgentConfigs and Secret in its own namespace to start. For independent
   deployments without Aloop, omit `aloop-session` from
   `SessionSpawner.spec.sessionTemplate.worker.agentConfigRefs` before applying
   the templates. Template changes affect future Sessions only.

Only start Sessions on trusted code, including PR branches. All token holders
share the same capabilities. Anyone able to read Secrets or create workloads
in `default` may obtain the credential. [Session agents can patch their own
references](../docs/reference.md#session). Protect Pod and StatefulSet specs,
worker configuration and persistent volumes because they can contain the
resolved header.

Treat [Aloop's shared context](https://github.com/kelos-dev/aloop/blob/main/examples/personal/MCP.md)
as guidance. Creating or updating an artifact requires explicit user
authorization. Keep personal data and credentials out of tool inputs and
keep viewer links and creation request IDs private. For updates, check the
deployed tool's schema for replacement support. If unavailable, stop
without creating another artifact.

Before disabling MCP or rotating the credential, pause Session creation,
wait for active work to finish and detach `aloop-session` from affected
Sessions. Changing references replaces the Session Pod. Only Sessions with
persistent storage retain their workspace and history across replacement.
For rotation, update the server and header together, then repeat the checks
above before reattaching the reference and resuming creation.

## Prerequisites

Before deploying these examples, you need to create the following resources:

### 1. Workspace Resources

[`workspaces.yaml`](workspaces.yaml) defines the `kelos-agent`, `agora-agent`,
`kanon-agent`, `open-actions-agent`, and `aloop-agent` Workspaces used by Tasks and
TaskSpawners. They reference the `kelos-agent-credentials` Secret described
below so GitHub operations use the Kelos bot identity.

Sessions use dedicated Workspaces so they can authenticate with a personal
token without changing Task credentials. Each [Session Workspace](session-workspaces.yaml)
references the `personal-github-token` Secret and uses `setupCommand` to
[update the Agora CLI](#agora-mailboxes). After creating the Secrets below,
apply both manifests.

```bash
kubectl apply -f self-development/workspaces.yaml
kubectl apply -f self-development/session-workspaces.yaml
```

### 2. Project GitHub App Secret

Create the GitHub App Secret referenced by `workspaces.yaml`:

```bash
kubectl create secret generic kelos-agent-credentials \
  --from-literal=appID=<your-github-app-id> \
  --from-literal=installationID=<your-github-app-installation-id> \
  --from-file=privateKey=<path-to-private-key.pem>
```

The GitHub App installation must have access to the repositories used by the
project Workspaces.

### 3. Session GitHub Token Secret

Create the personal token Secret referenced only by the Session Workspaces:

```bash
kubectl create secret generic personal-github-token \
  --from-literal=GITHUB_TOKEN="$(gh auth token)" \
  --dry-run=client -o yaml | kubectl apply -f -
```

The token needs these permissions:
- `repo` (full control of private repositories)
- `workflow` (if your repo uses GitHub Actions)

### 4. WebhookGateway, Secret, and Delivery

The issue and pull request TaskSpawners in this directory are webhook-driven and
routed through a `WebhookGateway` (`webhookgateway.yaml`) that each spawner
references via `githubWebhook.gatewayRef`. The gateway authenticates inbound
deliveries against its own secret and resolves outbound GitHub API credentials
per gateway.

Create the `github-webhook-secret` Secret (in the same namespace as the
TaskSpawners) and apply the gateway. The gateway reads two things from it: the
inbound HMAC secret under a `webhook-secret` key, and outbound GitHub API
credentials for PR-file enrichment and status reporting — a `GITHUB_TOKEN` PAT
or GitHub App keys; the credential needs `repo` and `checks:write`.

```bash
kubectl create secret generic github-webhook-secret \
  --from-literal=webhook-secret=<your-github-webhook-secret> \
  --from-literal=GITHUB_TOKEN=<token-with-repo-and-checks:write>
# Or use GitHub App credentials instead of GITHUB_TOKEN:
#   --from-literal=appID=... --from-literal=installationID=... \
#   --from-file=privateKey=app.private-key.pem

kubectl apply -f webhookgateway.yaml
```

Then:
- Enable the gateway webhook server in your Kelos deployment —
  `webhookServer.gatewayServer.enabled: true` plus Gateway-API or Ingress routing
  (see `examples/webhook-gateway-values.yaml`).
- Find the gateway's inbound path:
  `kubectl get webhookgateway kelos -o jsonpath='{.status.path}'`
  (it is `/webhook/<namespace>/kelos`).
- Expose `https://<your-domain>/webhook/<namespace>/kelos` over HTTPS and
  configure the repository webhook to POST there using the same secret.
- Subscribe the repository webhook to `issues`, `issue_comment`, and
  `pull_request_review`.

> Spawners with a `gatewayRef` are served **only** by the gateway server. The
> gateway server and referenced `WebhookGateway` must both be available for
> their webhook deliveries to be processed.

Webhook spawners only react to **new** events after deployment. If an issue
or PR was already in a matching state before the webhook server went live,
retrigger it with a fresh comment or relabel after deployment.

### 5. Agent Credentials Secret

All spawners share the `kelos-credentials` Secret and use OAuth. The issue and PR
SessionSpawners use Codex. Other agents use Claude Code. Run `codex login`
locally, then create or update the Secret with both credentials:

```bash
kubectl create secret generic kelos-credentials \
  --from-literal=CLAUDE_CODE_OAUTH_TOKEN=<your-claude-code-oauth-token> \
  --from-file=CODEX_AUTH_JSON="$HOME/.codex/auth.json" \
  --dry-run=client -o yaml | kubectl apply -f -
kubectl label secret kelos-credentials kelos.dev/codex-oauth-refresh=true --overwrite
```

The label enables scheduled refresh of `CODEX_AUTH_JSON`; the shared Claude
credential is preserved.

For API-key auth, change each agent's worker credential type to `api-key` and
use `CODEX_API_KEY` for Codex or `ANTHROPIC_API_KEY` for Claude Code.

## Customizing for Your Repository

To adapt these examples for your own repository:

1. **Update the Workspace reference:**
   - Change `spec.taskTemplate.worker.workspaceRef.name` to match your Workspace resource
   - Or update the Workspace to point to your repository

2. **Update the webhook repository and filters:**
   ```yaml
   spec:
     when:
       githubWebhook:
         repository: your-org/your-repo
         excludeAuthors:
           - your-bot[bot]            # avoid self-trigger loops
         events: [issue_comment]
         filters:
           - event: issue_comment
             action: created
             bodyPattern: '(?m)^/kelos pick-up[ \t]*\r?$'
             commentOn: Issue          # or PullRequest, depending on spawner
             author: your-maintainer   # maintainer-approval gate
             labels: [your-label]
             state: open
   ```

   Webhook filter fields the shipped self-development spawners rely on. The
   same `githubWebhook` fields are available under `TaskSpawner.spec.when` and
   `SessionSpawner.spec.when`:

   | Field | Where it lives | Purpose |
   |---|---|---|
   | `excludeAuthors` | `TaskSpawner.spec.when.githubWebhook` (top-level) | Drop events sent by listed usernames before filter evaluation; use this to exclude your own bot account and prevent self-trigger loops. |
   | `bodyPattern` | `TaskSpawner.spec.when.githubWebhook.filters[]` | Go re2 regex match against the comment/review body — the modern replacement for substring-only matching. |
   | `excludeBodyPatterns` | `TaskSpawner.spec.when.githubWebhook.filters[]` | Companion to `bodyPattern`: a list of regexes that, if any match, drop the event. Use to carve out bot-echo replies that would otherwise match `bodyPattern`. |
   | `commentOn` | `TaskSpawner.spec.when.githubWebhook.filters[]` | Scopes `issue_comment` events to `Issue` or `PullRequest`. GitHub fires `issue_comment` for both, so set this to keep issue-only spawners off PRs (and vice versa). |
   | `author` | `TaskSpawner.spec.when.githubWebhook.filters[]` | Restrict matches to a single sender's username. Omit it to accept every sender not listed in top-level `excludeAuthors`; `kelos-workers` sets it to the maintainer as an approval gate. |
   | `draft` | `TaskSpawner.spec.when.githubWebhook.filters[]` | Match by PR draft status. Set `false` to skip drafts; omit to match both. |

   See [docs/reference.md](../docs/reference.md#taskspawner) for the full
   `TaskSpawner.spec.when.githubWebhook` field reference.

3. **Customize the prompt:**
   - Edit `spec.taskTemplate.promptTemplate` for a TaskSpawner or
     `spec.sessionTemplate.initialPrompt` for a SessionSpawner
   - Available template variables (Go `text/template` syntax):

   | Variable | Description | GitHub Webhook | Cron |
   |----------|-------------|----------------|------|
   | `{{.ID}}` | Unique identifier for the work item | Issue/PR number as string (e.g., `"42"`) | Date-time string (e.g., `"20260207-0900"`) |
   | `{{.Number}}` | Issue or PR number | Issue/PR number (e.g., `42`) | `0` |
   | `{{.Title}}` | Title of the work item | Issue/PR title | Trigger time (RFC3339) |
   | `{{.Body}}` | Body text of the work item | Issue/PR body | Empty |
   | `{{.URL}}` | URL to the source item | GitHub HTML URL | Empty |
   | `{{.Event}}` | GitHub webhook event type | `issue_comment`, `issues`, `pull_request_review`, etc. | Empty |
   | `{{.Action}}` | GitHub webhook action | `created`, `labeled`, `submitted`, etc. | Empty |
   | `{{.Sender}}` | GitHub username that triggered the webhook | GitHub login | Empty |
   | `{{.Branch}}` | Branch name when present in the webhook payload | PR head branch or pushed branch; empty for issue events | Empty |
   | `{{.CommentBody}}` | Triggering comment or review body | Available for comment and review events | Empty |
   | `{{.CommentURL}}` | Triggering comment or review URL | Available for comment and review events | Empty |
   | `{{.Kind}}` | Type of work item | `"webhook"` | `"Issue"` |
   | `{{.Time}}` | Trigger time (RFC3339) | Empty | Cron tick time (e.g., `"2026-02-07T09:00:00Z"`) |
   | `{{.Schedule}}` | Cron schedule expression | Empty | Schedule string (e.g., `"0 * * * *"`) |

   The webhook-based self-development agents re-read the latest issue or PR
   state with `gh` before acting, so they do not depend on aggregated
   `{{.Comments}}`, `{{.ReviewComments}}`, or `{{.ReviewState}}` variables.

4. **Remember the trigger is event-driven:**
   - Webhook spawners do not poll or backfill old work items
   - Retrigger an existing issue or PR with a fresh comment or relabel after deployment
   - Duplicate a filter if you need to allow multiple specific GitHub usernames

5. **Adjust the model and effort:**
   ```yaml
   spec:
     taskTemplate:
       worker:
         model: opus
         effort: xhigh
   ```

   The SessionSpawners use `gpt-6.3-astra` through Codex. The other
   spawners use Claude Code with `opus` for high-capability tasks and `sonnet`
   for lower-cost routine tasks.
   They set `effort` by role: `xhigh` for complex planning, coding, strategy,
   review, PR update, and configuration update workflows; `high` for triage;
   and `medium` for routine image, fake-user, and squash workflows.

## Feedback Loop Pattern

The key pattern in these examples is webhook-triggered handoff with durable,
agent-directed Sessions:

1. GitHub delivers an `issue_comment`, `issues`, or `pull_request_review` webhook
2. The matching TaskSpawner creates a Task, while the issue and PR pick-up spawners for Kelos, Agora, Kanon, Open Actions, and aloop create Sessions
3. A pick-up Session receives the issue or PR URL and asks the agent to choose the best way to address it
4. Issue Sessions start on a dedicated issue branch, while PR Sessions start on the existing PR branch
5. An exact `/kelos pick-up` command creates a Session for an open issue or PR; explicit commands or relabel events retrigger the other matching automation

Each matching webhook delivery creates a discrete Task or Session. A created
Session remains available for interactive follow-ups through Session clients.
Reviewers and API reviewers report PR progress through GitHub checks and
update a single PR comment with the final review.
Bot status and review replies should not include trigger commands accidentally.
Explicit bot comments can trigger reviewer spawners when those spawners include
a matching bot-author filter.

## Troubleshooting

**TaskSpawner not creating tasks:**
- Check the TaskSpawner status: `kubectl get taskspawner <name> -o yaml`
- Verify the Workspace exists: `kubectl get workspace`
- Ensure credentials are correctly configured: `kubectl get secret kelos-credentials`
- Ensure the gateway webhook server is enabled (`webhookServer.gatewayServer.enabled`), the `WebhookGateway` is `Authenticated` (`kubectl get webhookgateway kelos`), and the `github-webhook-secret` exists with a `webhook-secret` key
- Check webhook server logs: `kubectl logs -l app.kubernetes.io/component=webhook-gateway-server`
- Review the repository webhook's recent deliveries in GitHub
- If the issue or PR matched before you deployed the webhook server, retrigger it with a new comment or relabel

**SessionSpawner not creating a Session:**
- Check the SessionSpawner status: `kubectl get sessionspawner <name> -o yaml`
- Check created Sessions: `SPAWNER_UID=$(kubectl get sessionspawner <name> -o jsonpath='{.metadata.uid}'); kubectl get sessions -l kelos.dev/sessionspawner="$SPAWNER_UID"`
- Check the same Workspace, credentials, webhook server, and recent-delivery details listed above

**Tasks failing immediately:**
- Verify the agent credentials are valid
- Check if the Workspace repository is accessible
- Review task logs: `kubectl logs -l job-name=<job-name>`

**Agent not creating PRs:**
- For Sessions, ensure `personal-github-token` exists and the corresponding
  `*-session-agent` Workspace references it
- For Tasks, check the credentials referenced by the regular project Workspace
- Verify the token has `repo` permissions
- Check if the SessionSpawner configures the Git identity in `worker.podOverrides.env`

## Next Steps

- Read the [main README](../README.md) for more details on Tasks and Workspaces
- Review the [agent image interface](../docs/agent-image-interface.md) to create custom agents
- Check existing TaskSpawners: `kubectl get taskspawners`
- Monitor task execution: `kelos get tasks` or `kubectl get tasks`

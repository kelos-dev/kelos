# Reference

The validation, defaulting and immutability rules below describe the full
CRDs with admission enabled. The [namespace-scoped installation guide](../internal/manifests/charts/kelos/README.md#namespace-scoped-installation)
explains how to limit access, disable admission or install minimal CRDs and
which checks those settings omit.

## Task

Exactly one execution source is required: `spec.worker` (preferred), `spec.workerPoolRef`, or legacy flat fields (`spec.type` + `spec.credentials`).

| Field | Description | Required |
|-------|-------------|----------|
| `spec.worker` | Execution environment (see [WorkerSpec](#workerspec) below). Creates a Job. Mutually exclusive with `workerPoolRef` | One of worker, workerPoolRef, or type+credentials |
| `spec.workerPoolRef.name` | Name of a WorkerPool resource. Task is dispatched to a pre-warmed worker pod instead of creating a Job | One of worker, workerPoolRef, or type+credentials |
| `spec.prompt` | Task prompt for the agent | Yes |
| `spec.type` | **(Deprecated)** Agent type — use `spec.worker.type` instead | Legacy |
| `spec.credentials.type` | **(Deprecated)** Credential type — use `spec.worker.credentials` instead | Legacy |
| `spec.credentials.secretRef.name` | **(Deprecated)** Secret name — use `spec.worker.credentials.secretRef` instead | Legacy |
| `spec.model` | **(Deprecated)** Model override — use `spec.worker.model` instead | Legacy |
| `spec.effort` | **(Deprecated)** Reasoning effort — use `spec.worker.effort` instead | Legacy |
| `spec.image` | **(Deprecated)** Custom agent image — use `spec.worker.image` instead | Legacy |
| `spec.workspaceRef.name` | **(Deprecated)** Workspace reference — use `spec.worker.workspaceRef` instead | Legacy |
| `spec.agentConfigRefs[].name` | **(Deprecated)** AgentConfig references — use `spec.worker.agentConfigRefs` instead | Legacy |
| `spec.dependsOn` | Task names that must succeed before this Task starts (creates `Waiting` phase). Not supported with `workerPoolRef` | No |
| `spec.branch` | Git branch to work on. Unless `spec.concurrency` is set, the Task joins the concurrency group `<workspace>:<branch>`, so only one such Task with the same workspace and branch runs at a time. Not supported with `workerPoolRef` | No |
| `spec.concurrency.group` | Concurrency group for the Task (1–256 characters). At most one Task per group runs at a time within a namespace; the others wait in the `Waiting` phase in creation order. Setting a group replaces the default `<workspace>:<branch>` group, so a Task that only reads the branch (for example a PR reviewer) can use a group of its own to neither wait for nor block Tasks that push to it. Omit `spec.concurrency` to use the default group when `spec.branch` is set, or no group when it is not. An explicit group equal to a default group, such as `my-workspace:main`, shares that branch's lock. Not supported with `workerPoolRef` | No |
| `spec.ttlSecondsAfterFinished` | Auto-delete task after N seconds (0 for immediate) | No |
| `spec.podFailurePolicy` | Kubernetes Job pod failure policy copied to `Job.spec.podFailurePolicy`. If omitted, Kelos leaves it unset and Kubernetes default Job failure handling applies | No |
| `spec.podOverrides` | **(Deprecated)** Pod customization — use `spec.worker.podOverrides` instead | Legacy |
| `spec.podOverrides.labels` | Additional labels to apply to the Job and its Pod. Merged with built-in labels; built-in labels take precedence on conflict | No |
| `spec.podOverrides.resources` | CPU/memory requests and limits for the agent container | No |
| `spec.podOverrides.activeDeadlineSeconds` | Maximum duration in seconds before the agent pod is terminated | No |
| `spec.podOverrides.env` | Additional environment variables (built-in vars take precedence on conflict) | No |
| `spec.podOverrides.nodeSelector` | Node selection labels to constrain which nodes run agent pods | No |
| `spec.podOverrides.tolerations` | Tolerations for the agent pod; use with `nodeSelector` or `affinity` to target dedicated node pools (e.g., GPU nodes, agent-specific pools) | No |
| `spec.podOverrides.affinity` | Node, pod, and pod-anti-affinity rules. Use for spreading agents across nodes or expressing scheduling preferences beyond `nodeSelector` | No |
| `spec.podOverrides.imagePullSecrets` | Secrets used to pull container images from private registries. Required when the agent image or any init container image is in a private registry | No |
| `spec.podOverrides.runtimeClassName` | RuntimeClass for the agent pod, e.g. a gVisor or Kata Containers sandbox. Must be a DNS subdomain name. The RuntimeClass must already exist in the cluster; otherwise Pod creation fails and the Job records `FailedCreate` events | No |
| `spec.podOverrides.serviceAccountName` | Service account name for the agent pod; use with workload identity systems (IRSA, GKE Workload Identity, Azure) | No |
| `spec.podOverrides.volumes` | Additional volumes to attach to the agent pod. Names must not be `workspace` or use the Kelos-reserved `kelos-` prefix | No |
| `spec.podOverrides.volumeMounts` | Additional volume mounts on the agent container; names must reference either a user-supplied volume from `volumes` or a Kelos-managed volume (`workspace` or a `kelos-` volume such as `kelos-plugin` or `kelos-github-token`) | No |
| `spec.podOverrides.podSecurityContext` | Pod-level security context applied to the agent pod. Fields set here override Kelos defaults; `fsGroup` retains the Kelos default when unset so the agent user keeps workspace access | No |
| `spec.podOverrides.containerSecurityContext` | Security context applied to the agent container. See [Restricted Pod Security](#restricted-pod-security) for a configuration example | No |
| `spec.podOverrides.extraContainers` | Additional containers to run alongside the agent container in the same pod (max 8). They share the pod's network namespace (reachable via `localhost`) and can mount user-supplied volumes from `volumes`. Use for sidecars such as a database for integration tests or a proxy. Names must not use the Kelos-reserved `kelos-` prefix, collide with a built-in init container name (`git-clone`, `remote-setup`, `branch-setup`, `workspace-files`, `plugin-setup`, `skills-install`), duplicate another entry, or appear in `extraInitContainers` (see [Extra Containers](#task-extra-containers) below) | No |
| `spec.podOverrides.extraInitContainers` | Additional init containers (max 8), appended after all Kelos built-in init containers so the workspace is ready before they run. Set `restartPolicy: Always` for sidecar semantics (long-running services, K8s 1.29+) or leave it unset for one-shot pre-agent setup. They can mount user-supplied volumes from `volumes` as well as Kelos-managed volumes (`workspace` or a `kelos-` volume such as `kelos-plugin` or `kelos-github-token`); workspace write access requires running as a UID in the pod's `fsGroup`. Same name constraints as `extraContainers` (see [Extra Containers](#task-extra-containers) below) | No |

### Restricted Pod Security

The built-in init containers for Tasks, Sessions, and WorkerPools meet the Kubernetes Restricted Pod Security Standard, including when installing skills.sh packages. In a namespace that enforces this standard, configure the agent container as well. Use UID 61100 for both bundled and [custom agent images](agent-image-interface.md#4-user-id) so the agent can write to the cloned workspace.

```yaml
spec:
  worker:
    podOverrides:
      containerSecurityContext:
        runAsUser: 61100
        runAsNonRoot: true
        allowPrivilegeEscalation: false
        capabilities:
          drop: ["ALL"]
        seccompProfile:
          type: RuntimeDefault
```

These settings disable sudo in the agent container. Any extra containers, init containers, and volumes you supply must also satisfy the namespace policy.

Restricted admission rejects the default Pods for polling and cron TaskSpawners, the Workspace `ghproxy` Deployment, and the Codex auth refresher CronJob.

### Pod Override Volumes

`Task.spec.podOverrides.volumes` and `TaskSpawner.spec.taskTemplate.podOverrides.volumes` are for user-managed volumes. User-supplied volume names must not be `workspace` or start with `kelos-`; Kelos reserves those names for controller-managed pod wiring.

If an existing manifest uses a user volume name such as `kelos-cache`, rename that volume and every matching `Task.spec.podOverrides.volumeMounts`, `Task.spec.podOverrides.extraContainers[].volumeMounts`, or `Task.spec.podOverrides.extraInitContainers[].volumeMounts` reference to a non-reserved name such as `cache`. Apply the same rename under `TaskSpawner.spec.taskTemplate.podOverrides` for spawned task templates.

### Task Pod Failure Policy

`spec.podFailurePolicy` accepts Kubernetes Job `podFailurePolicy` rules except `FailIndex`, which only applies to indexed Jobs and is rejected for Kelos Task Jobs. Kelos copies the field as a complete policy; it does not merge in default rules. Rule order matters because Kubernetes stops evaluating after the first match.

When the field is omitted, Kelos leaves `Job.spec.podFailurePolicy` unset. To ignore infrastructure disruptions while still failing the Job on non-zero container exits, set the policy explicitly:

```yaml
spec:
  podFailurePolicy:
    rules:
      - action: Ignore
        onPodConditions:
          - type: DisruptionTarget
            status: "True"
      - action: FailJob
        onExitCodes:
          operator: NotIn
          values: [0]
```

<a id="task-extra-containers"></a>

### Extra Containers

`spec.podOverrides.extraContainers` and `spec.podOverrides.extraInitContainers` let a Task run user-defined containers alongside the agent. Both lists accept a standard Kubernetes [Container](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.30/#container-v1-core) and are subject to these constraints (validated by the API server and the controller):

- Maximum 8 entries per list.
- Container names must not use the Kelos-reserved `kelos-` prefix, and must not collide with built-in init container names: `git-clone`, `remote-setup`, `branch-setup`, `workspace-files`, `plugin-setup`, `skills-install`.
- A name must not be duplicated within a list, and must not appear in both `extraContainers` and `extraInitContainers` (Kubernetes requires container names to be unique within a pod).
- `extraInitContainers` run after every Kelos built-in init container, so the cloned workspace and installed plugins are already in place. Write access to the `workspace` volume requires running as a UID in the pod's `fsGroup` (the agent UID `61100` by default).

Example — run a PostgreSQL sidecar for integration tests alongside the agent (reachable at `localhost:5432`):

```yaml
apiVersion: kelos.dev/v1alpha2
kind: Task
metadata:
  name: integration-test
spec:
  type: claude-code
  prompt: Run the integration test suite against the local PostgreSQL instance.
  credentials:
    type: api-key
    secretRef:
      name: claude-credentials
  podOverrides:
    extraContainers:
      - name: postgres
        image: postgres:16
        env:
          - name: POSTGRES_PASSWORD
            value: testpass
        ports:
          - containerPort: 5432
```

### Dependency Result Passing

When a Task has `dependsOn`, its `prompt` field supports Go `text/template` syntax for referencing upstream results. The template data has a single key `.Deps` containing a map keyed by dependency Task name:

| Variable | Type | Description |
|----------|------|-------------|
| `{{index .Deps "<name>" "Results" "<key>"}}` | string | A specific key-value result from the dependency (e.g., `branch`, `commit`, `pr`) |
| `{{index .Deps "<name>" "Outputs"}}` | []string | Raw output lines from the dependency |
| `{{index .Deps "<name>" "Name"}}` | string | The dependency Task name |

Example:

```yaml
prompt: |
  The scaffold task created code on branch {{index .Deps "scaffold" "Results" "branch"}}.
  Open a PR for these changes.
dependsOn: [scaffold]
```

If template rendering fails (e.g., missing key), the raw prompt string is used as-is.

### Task Credential Secret Format

The Secret referenced by `Task.spec.worker.credentials.secretRef.name` must contain
the key for `Task.spec.worker.type` and `Task.spec.worker.credentials.type` below.
The deprecated `Task.spec.credentials.secretRef.name` field uses the same key
format, selected by `Task.spec.type` and `Task.spec.credentials.type`.

| Agent type | Credential type | Secret key |
|------------|-----------------|------------|
| `claude-code` | `api-key` | `ANTHROPIC_API_KEY` |
| `claude-code` | `oauth` | `CLAUDE_CODE_OAUTH_TOKEN` |
| `codex` | `api-key` | `CODEX_API_KEY` |
| `codex` | `oauth` | `CODEX_AUTH_JSON` (full `~/.codex/auth.json` content) |
| `gemini` | `api-key` or `oauth` | `GEMINI_API_KEY` |
| `opencode` | `api-key` or `oauth` | `OPENCODE_API_KEY` |
| `cursor` | `api-key` or `oauth` | `CURSOR_API_KEY` |
| `copilot` | `api-key` or `oauth` | `COPILOT_GITHUB_TOKEN` |

Example for `claude-code` with an API key:

```bash
kubectl create secret generic claude-credentials \
  --from-literal=ANTHROPIC_API_KEY=<your-api-key>
```

Example for `gemini`:

```bash
kubectl create secret generic gemini-credentials \
  --from-literal=GEMINI_API_KEY=<your-api-key>
```

When `Task.spec.worker.credentials.type` is `none`, no Secret is required; supply
credentials via `Task.spec.worker.podOverrides.env` (e.g., for Bedrock, Vertex AI,
or Azure OpenAI). The deprecated `Task.spec.credentials.type` and
`Task.spec.podOverrides.env` fields support the same behavior. For details on how
these variables are consumed by agent containers, see
[Agent Image Interface](agent-image-interface.md).

### Claude Code permissions

Bundled Claude Code Tasks and Sessions request
[auto mode](https://code.claude.com/docs/en/permission-modes#eliminate-permission-prompts-with-auto-mode).
Claude Code can block force pushes, merging a pull request without human approval,
and production deployments by default. If you intend a sensitive action, specify
the action and target in the prompt. Ordinary edits and pushes to the working
repository can still run without approval. Limit Pod access and credentials to
what the work needs.

- Tasks run [without permission prompts](https://code.claude.com/docs/en/headless#turn-off-permission-prompts-in-unattended-runs).
  Claude Code denies calls that still need approval and omits `AskUserQuestion`.
- Sessions let you answer `AskUserQuestion` in the terminal or web console.
  Kelos denies other tool approval requests that reach the Session.

Auto mode supports Opus 4.6 or later, Sonnet 4.6 or later, Haiku 5.5, and
Fable models. Check your provider's [model aliases](https://code.claude.com/docs/en/model-config)
before upgrading. For example, `haiku` can select Haiku 4.5 on Bedrock, Google
Cloud, and Foundry. In some Bedrock regions `sonnet` can select Sonnet 4.5.
Pin a supported model with `Task.spec.worker.model` or `Session.spec.worker.model`
if needed.

If the model or organization settings prevent auto mode, Claude Code can fall back to Manual
(`default`). A Task attempt fails if the main Claude process reports a startup
mode other than `auto`, even if Claude finishes normally. Sessions stay open.
Check `kelos logs <task-name>` or the Session transcript for warnings when
Claude Code reports a different mode or blocked calls.
The warnings omit tool arguments. Treat raw logs and tool output as sensitive.

Claude can finish successfully after a denial. For workflows that require a
remote change, verify the outcome before reporting success. For example,
compare the pull request's head SHA with the commit you intended to push.

### GitHub Copilot CLI

Use `copilot` for Tasks, WorkerPools, and interactive Sessions. Kelos runs
Copilot with `--allow-all`, so tools can run without approval. Use it only
with trusted prompts and repositories.

Create a [fine-grained personal access token](https://docs.github.com/en/copilot/how-tos/copilot-cli/set-up-copilot-cli/authenticate-copilot-cli)
on your personal account with the **Copilot Requests** permission. The following
commands store the token in a Secret and run a Task in an existing Workspace.

```bash
kubectl create secret generic copilot-credentials \
  --from-literal=COPILOT_GITHUB_TOKEN="$COPILOT_GITHUB_TOKEN"
kelos run --type copilot --secret copilot-credentials --workspace my-workspace \
  -p "Review the latest commit and summarize the changes."
```

For an interactive [Session](../examples/16-session/), set
`Session.spec.worker.type` to `copilot` and
`Session.spec.worker.credentials.secretRef.name` to `copilot-credentials`.
Copilot Sessions support questions, attachments, steering, interruption, and
shell commands. They do not offer prompt suggestions, `/goal`, or `/loop`.

The bundled image requires `COPILOT_GITHUB_TOKEN` even when the Workspace
provides GitHub credentials for Git and `gh`. Give the Copilot token only
the permissions it needs. `Workspace.spec.agentGitHubToken: None` withholds
the Workspace token and leaves the Copilot credential available to the agent.

### Codex OAuth Token Refresh

A `codex` `oauth` credential (`CODEX_AUTH_JSON`) contains a short-lived access
token and a long-lived refresh token. To keep the credential usable between
agent runs, configure a refresh schedule and label each credentials Secret that
Kelos should refresh:

```yaml
# values.yaml
codexAuthRefresher:
  schedule: "0 */6 * * *"
```

```bash
kubectl label secret codex-credentials kelos.dev/codex-oauth-refresh=true
```

Kelos updates only the `CODEX_AUTH_JSON` key; it preserves other keys and does
not log the token. Removing the label stops refreshes. Secrets with a missing or
empty `CODEX_AUTH_JSON` value, or without a refresh token, are not refreshed.
Externally-managed Secrets (ExternalSecrets, Vault, sealed-secrets) overwrite
the refreshed value on their next sync and are not supported.

<a id="workerspec"></a>

### WorkerSpec

`spec.worker` on a Task (or `spec.taskTemplate.worker` on a TaskSpawner) is the preferred way to define execution environment. Mutually exclusive with `workerPoolRef`.

| Field | Description | Required |
|-------|-------------|----------|
| `worker.type` | Agent type (`claude-code`, `codex`, `gemini`, `opencode`, `cursor`, or `copilot`) | Yes for inline Task execution (CEL-enforced) |
| `worker.credentials.type` | `api-key`, `oauth`, or `none` | Yes for inline Task execution (CEL-enforced) |
| `worker.credentials.secretRef.name` | Secret name (not required when `type` is `none`) | Conditional |
| `worker.model` | Model override passed as `KELOS_MODEL` | No |
| `worker.effort` | Reasoning effort passed as `KELOS_EFFORT` | No |
| `worker.image` | Custom agent image override | No |
| `worker.workspaceRef.name` | Name of a Workspace resource | No |
| `worker.agentConfigRefs[].name` | Ordered AgentConfig resources. Configs are merged in order | No |
| `worker.podOverrides` | Pod customization (same fields as the legacy `spec.podOverrides`) | No |

## TaskPipeline

A TaskPipeline manages an ordered sequence of named stages. The first stage
starts immediately, and each later stage starts after the preceding stage has
succeeded. A stage can create one Task or fan out into parallel Tasks with a
matrix. The stage list is immutable after creation.

TaskPipeline is available only in `kelos.dev/v1alpha2`.

| Field | Description | Required |
|-------|-------------|----------|
| `spec.stages` | Ordered pipeline stages (1–64). Stage names must be unique | Yes |
| `spec.stages[].name` | DNS-label name that identifies the stage within the pipeline | Yes |
| `spec.stages[].taskTemplate.worker` | Inline execution environment; uses the same `WorkerSpec` as Task | One of worker or workerPoolRef |
| `spec.stages[].taskTemplate.workerPoolRef.name` | WorkerPool used for the stage's Tasks | One of worker or workerPoolRef |
| `spec.stages[].taskTemplate.prompt` | Go template rendered into each stage Task's prompt | Yes |
| `spec.stages[].taskTemplate.branch` | Optional Go template rendered into each stage Task's branch. Not supported with workerPoolRef | No |
| `spec.stages[].taskTemplate.concurrency.group` | Go template rendered into each stage Task's `Task.spec.concurrency.group`, using the same data as `branch`. A group that renders empty or longer than 256 characters fails the stage. Not supported with workerPoolRef | No |
| `spec.stages[].matrix.items` | Ordered value maps (1–256). Each item contains 1–16 string values, creates one Task, and defines the same keys as every other item | Yes when matrix is set |

Deleting a TaskPipeline deletes its owned child Tasks. A stage without a matrix
creates one Task. A matrix stage creates one Task for each item, up to 256 Tasks
per stage. Declaration order determines child Task indexes and the order exposed
to later stages through `.Stages`. Child Task names use `<pipeline>-<stage>` when
the stage creates one Task, including a matrix with one item. Matrix stages with
multiple items use `<pipeline>-<stage>-<index>`. A stable hash suffix is added
when truncation is required. If that name is already used by a different stage
or an unrelated Task, the pipeline fails instead of reusing the Task.

Child Tasks have these labels:

| Label | Description |
|-------|-------------|
| `kelos.dev/taskpipeline` | Stable identifier for the owning TaskPipeline. This is the pipeline name when it fits in a label value; longer names are shortened with a hash suffix |
| `kelos.dev/taskpipeline-stage` | Stage name |
| `kelos.dev/taskpipeline-index` | Zero-based index of the Task within the stage |

### Pipeline Templates and Results

`taskTemplate.prompt` and `taskTemplate.branch` receive these variables:

| Variable | Type | Description |
|----------|------|-------------|
| `.Matrix` | `map[string]string` | Values from the current matrix item; empty for a stage without a matrix |
| `.Stages` | `map[string][]object` | Results from completed earlier stages, keyed by stage name |
| `.Stages.<stage>[].Name` | string | Child Task name |
| `.Stages.<stage>[].Matrix` | `map[string]string` | Matrix values used by the stage Task |
| `.Stages.<stage>[].Results` | `map[string]string` | Structured Task results |
| `.Stages.<stage>[].Outputs` | `[]string` | Raw Task outputs |

Use `index` when a stage or result key contains characters that cannot be used in
Go template dot notation. TaskPipeline's `index` is strict: a missing map key or
an out-of-range list index fails the stage and records the rendering error in
pipeline status. The controller validates every template's syntax before
starting the pipeline. It renders a stage only after the preceding stage
succeeds, when its result keys are known.

Example — fan out a scan across two services, then aggregate the results:

```yaml
apiVersion: kelos.dev/v1alpha2
kind: TaskPipeline
metadata:
  name: security-scan
spec:
  stages:
    - name: scan
      matrix:
        items:
          - service: auth
          - service: billing
      taskTemplate:
        worker:
          type: codex
          credentials:
            type: oauth
            secretRef:
              name: codex-credentials
        prompt: |
          Scan {{index .Matrix "service"}} and return a concise severity assessment.
    - name: report
      taskTemplate:
        worker:
          type: codex
          credentials:
            type: oauth
            secretRef:
              name: codex-credentials
        prompt: |
          These scan responses are base64-encoded. Decode and summarize them:
          {{range index .Stages "scan" -}}
          - {{index .Matrix "service"}}: {{index .Results "response"}}
          {{end}}
```

Agent final responses are stored in `Task.status.results.response` as base64.
Downstream agents that consume this result should decode it before use.

`status.stageStatuses` reports expected, active, successful, and failed Task
counts for each stage. Child Task names, outputs, and structured results remain
on the owned Task resources and are not copied into TaskPipeline status. The
`Succeeded` condition reports pipeline progress and failure details. Any failed
child Task prevents later stages from starting. Child Tasks that are already
active finish before the TaskPipeline enters `Failed`.

## Session

A Session is one interactive Claude Code, Codex, GitHub Copilot, or OpenCode
conversation that web and terminal clients can share and reconnect to. The spec is immutable
except for `spec.worker.credentials`, `spec.worker.model`, `spec.worker.agentConfigRefs`,
`spec.agora`, `spec.suspend`, `spec.idlePolicy`, `spec.promptSuggestions`, and fields under `spec.worker.podOverrides`.
Conversation events and history are retained on the Session workspace rather
than in the Kubernetes API. If configured, `spec.initialPrompt` also remains in
the Session resource and is visible through the Kubernetes API.

| Field | Description | Required |
|-------|-------------|----------|
| `spec.worker.type` | Agent provider (`claude-code`, `codex`, `copilot`, or `opencode`) | Yes |
| `spec.worker.credentials` | Provider credentials (`api-key`, `oauth`, or `none`) | Yes |
| `spec.worker.model` | Provider model override | No |
| `spec.worker.effort` | Provider reasoning-effort override | No |
| `spec.worker.image` | Agent image override implementing the Session image contract | No |
| `spec.worker.workspaceRef.name` | Workspace cloned into the Session Pod | No |
| `spec.worker.agentConfigRefs[].name` | Ordered AgentConfig references in the Session's namespace. Remove the field to clear all references. An explicit empty list is invalid. | No |
| `spec.worker.podOverrides` | Pod resources, scheduling, environment, volumes, and sidecars | No |
| `spec.worker.podOverrides.serviceAccountName` | Service account for the Session Pod; omit or clear to use the Session's managed service account | No |
| `spec.worker.podOverrides.runtimeClassName` | RuntimeClass for the Session Pod, e.g. a gVisor or Kata Containers sandbox. The RuntimeClass must already exist in the cluster; otherwise Pod creation fails and the StatefulSet records `FailedCreate` events. The Session's own agent can change or clear it (see below) | No |
| `spec.suspend` | Stop the Session runtime without deleting the Session or its persistent workspace (defaults to `false`) | No |
| `spec.agora` | Set to `{}` to connect a native [Agora mailbox](#agora-mailboxes). Omit to disconnect and retain any provisioned mailbox | No |
| `spec.promptSuggestions` | Generate contextual follow-up prompts for Claude Code, Codex, and OpenCode, including subsessions (defaults to `false`). Enabling suggestions allows extra model requests. | No |
| `spec.initialBranch` | Git branch used to initialize the Session workspace. Checks out the branch from `origin` when it exists, or creates it from the Workspace ref. Requires `spec.worker.workspaceRef` | No |
| `spec.initialPrompt` | Prompt submitted when the Session starts without retained conversation history. An `emptyDir` workspace may submit it again after Pod replacement | No |
| `spec.volumeClaimTemplate` | PersistentVolumeClaimSpec for the Session workspace. Recommended for durable Sessions; omit to use an ephemeral `emptyDir` workspace | No |
| `spec.idlePolicy.suspendAfterSeconds` | Automatically stop the Session runtime once it has been continuously idle for this many seconds without changing `spec.suspend`. Persistent workspace storage is retained. Selecting the Session in the web interface or starting a terminal connection resumes it. Omit to never suspend; zero suspends as soon as it goes idle. When deletion is also configured, this value must be less than `deleteAfterSeconds` | No |
| `spec.idlePolicy.deleteAfterSeconds` | Automatically delete the Session once it has been continuously idle (no active turn, no reported activity) for this many seconds, measured from the later of `status.lastActivityTime` and the creation time. Renewed activity resets the idle period. Before deletion the runtime stops accepting new turns and any in-flight turn completes. Deleting the Session removes its workspace storage. Omit to never delete; zero deletes as soon as it goes idle. When suspension is also configured, this value must be greater than `suspendAfterSeconds` | No |
| `status.phase` | Infrastructure phase: `Pending`, `Ready`, `Suspended`, or `Failed` | Output |
| `status.podName` | Session Pod name | Output |
| `status.agoraHandle` | Mailbox handle reported after provisioning, cleared on disconnect | Output |
| `status.podUID` | Identity of the Pod running the live conversation | Output |
| `status.lastActivityTime` | When runtime activity was first reported or last changed. A resume acknowledgement or an expired resume's drain timeout also advances this timestamp. Pod replacement alone does not change it | Output |
| `status.lastNotification` | Latest input request or turn outcome needing attention, with an opaque non-empty `id`, `type` (`InputRequested`, `TurnCompleted`, or `TurnFailed`), and `eventTime`. Answered or cancelled requests are excluded without restoring older outcomes; if no pending request or later outcome remains, the field is cleared. An interrupted turn or removal from retained history also clears it | Output |
| `status.model` | Model reported by the live Session runtime; empty when the runtime does not report a model | Output |
| `status.usage.inputTokens` | Cumulative input tokens reported for the main conversation and all subsessions | Output |
| `status.usage.outputTokens` | Cumulative output tokens reported for the main conversation and all subsessions | Output |
| `status.usage.costUSD` | Cumulative reported cost in US dollars as a Kubernetes quantity. Omitted when unknown, including for Codex | Output |
| `status.conditions[type=Ready]` | Whether the Session infrastructure is ready for clients | Output |
| `status.conditions[type=Active]` | Whether the runtime has an unfinished turn or reported unfinished Claude Code background work; `reason: WaitingForInput` means the turn is waiting for a user response, and `Unknown` means activity has not been reported | Output |
| `status.branch` | Currently checked-out git branch in the Session workspace | Output |
| `status.pullRequest.url` | Web URL of the pull request associated with the current branch | Output |
| `status.pullRequest.state` | Pull request state: `Draft`, `Open`, `Queued`, `Merged`, or `Closed`. `Queued` means the pull request is in a merge queue | Output |
| `status.pullRequest.checks.state` | Aggregate GitHub check state: `Pending`, `Success`, or `Failure`. Queued pull requests use the merge queue commit's checks. Cancelled checks are failures | Output |
| `status.pullRequest.checks.completed` | Number of GitHub checks that have completed | Output |
| `status.pullRequest.checks.total` | Total number of GitHub checks reported for the pull request | Output |

Use `kelos get session NAME --detail` to see available token counts and cost in
decimal USD. For example, `125m` in the API appears as `0.125` in the CLI.
A reported zero appears as `0`. A missing cost means the provider has not
reported a USD amount. Kelos does not estimate prices from token counts.

In the Console API, `GET /api/sessions` returns an array of Session summaries.
Each summary can include a `usage` object with the totals recorded in
`Session.status.usage`. The optional `costUSD` field is an exact decimal USD
string (for example, `"0.125"` for `125m`). The optional `inputTokens` and
`outputTokens` fields are integers. Treat a missing `usage` object or any
missing field as unknown. Reported zeros appear as `"0"` for cost and `0`
for token counts.

During a Claude Code turn, connected clients can show live token counts.
`status.usage`, CLI detail, and the Prometheus gauges reflect the turn only
after Claude Code reports its result. An interrupted response without a result
may be absent from Session totals.

Claude Code and OpenCode input counts include cache reads and writes.
OpenCode output includes reasoning tokens. Codex reports thread token totals
only. Copilot reports turn tokens and can report cumulative cost in USD.
Kelos ignores credits and other currencies.

Totals include usage already recorded for deleted subsessions and survive
suspension and workspace reset. A fresh workspace starts from the last totals
published to the Session. Deleting the Session removes its totals.

Usage can be incomplete after an interruption or workspace loss, and Claude
Code totals can be inaccurate after a forced exit. Providers can omit usage
or report estimates, so the recorded cost can differ from a bill.

The Session runtime refreshes pull request and GitHub check status at startup,
after each turn, every 30 seconds while checks are pending or the pull request
is queued, and every five minutes otherwise. The Console Sessions view's
sidebar and selected Session header show the aggregate check state and pending
progress. `status.pullRequest.checks` is omitted when GitHub reports no checks
for the pull request. Failed GitHub refreshes use exponential retry delays from
one minute up to 15 minutes.

The web creation dialog can generate a new Session from an existing Session in
the active namespace. This copies the complete `Session.spec` into an editable
form or YAML manifest and leaves the new name blank. It does not copy the source
metadata, conversation, or persistent-volume data.

In the web console, the **+** action beside a Session starts a separate
conversation in its workspace. Select the Session name in the sidebar to open
its main conversation, or select a named subsession beneath it. Subsessions stay
visible once loaded, and each subsession row shows its activity state. The header
identifies the selected conversation and shared workspace.
Conversation details load when a Session is opened; activity updates stream for
the currently open Session. The **+** action is available when the Session is
`Ready`, is not resetting, and no subsession creation is pending. Each Session
supports up to eight subsessions. Each subsession starts with fresh context,
without the parent's messages or initial prompt, and retains its own history,
pending messages, and draft. It uses the Session's agent, model, and configuration.

All conversations share the same workspace files and Git branch. File edits,
commits, and branch switches are visible to every conversation, including while
other conversations are working. Switching conversations leaves their work
running. Attachments use the Session's shared storage and quota.

Subsessions follow the parent Session's lifecycle: suspension stops all its
conversations, and reset or deletion removes their histories and workspace data.
Activity in any conversation prevents automatic idle reclamation. Histories
survive Pod replacement only when `Session.spec.volumeClaimTemplate` is set.
The terminal chat client connects to the main conversation.

Use the **×** action beside a subsession to delete it after confirmation. Deletion
stops that subsession's work and permanently removes its retained Kelos history,
pending messages, and drafts. Shared workspace files, attachments, the main
conversation, and other subsessions are preserved. Deletion is available while
the parent Session is `Ready` and is not resetting, and frees a subsession slot.
Claude Code, Codex, and Copilot retain their own conversation history after deletion.
If cleanup fails, the stopped subsession is removed from the sidebar and pending
cleanup is retried when the Session runtime restarts.

Use `kelos session connect NAME` for terminal chat. In an interactive terminal,
press Enter to send a message, Ctrl+Enter or Ctrl+S to send immediately,
Ctrl+J to insert a newline, and Ctrl+C or Esc to interrupt an active turn.
Ctrl+C exits the terminal client when no turn is active. `/quit` and `/exit`
detach the terminal client without interrupting work that is still running.
The terminal initially loads a bounded page of recent
transcript items. Use `/history` or Page Up to load the previous page.
Press Up to recall earlier prompts from the Session, including earlier
connections, and Down to move forward and restore your unsent draft. In a
multiline draft, move to the first displayed line before pressing Up to start
browsing; recalled multiline prompts can be browsed with Up/Down directly.

In Claude Code, Codex, and OpenCode Sessions, the web console and interactive terminal can show a
suggested follow-up in the empty message input after a reply. Press Tab or Right
Arrow to copy it into your draft, or select **Use suggestion** in the console.
Edit and send it like any other message. A draft hides the suggestion. Clearing
the draft or reconnecting restores the same suggestion without another model
request. With a persistent workspace (`Session.spec.volumeClaimTemplate`), the
suggestion also survives Pod replacement. Starting a turn, disabling suggestions,
or resetting the workspace clears it.

Claude Code chooses when to generate a suggestion. When suggestions are enabled, Codex and OpenCode
Sessions request a short follow-up after a successful agent turn, even when no client is connected.
OpenCode suggestion requests cannot run tools and do not appear in the conversation history.
These background requests count toward provider usage.
When there is no suggestion, the empty Codex composer shows “Ask Codex to do anything”.

Set `Session.spec.promptSuggestions: true` to enable suggestions. Omitting the field
or setting it to `false` disables them. A SessionSpawner can set
`SessionSpawner.spec.sessionTemplate.promptSuggestions`.

Codex and OpenCode use the updated setting on the next completed turn. Claude Code applies
either change once the Session and its subsessions are idle, when its processes
restart in the same container and resume their conversations. If you disable
suggestions, Kelos stops forwarding new suggestions as soon as it observes the
change. Claude Code can still make billable suggestion requests until the restart.
The web console and terminal reconnect automatically after the restart.
The workspace, transcripts, and pending shell results are retained. A waiting
`/loop` schedule allows the restart to proceed. Claude Code's native persistence
settings determine whether the schedule resumes.

In the console’s **Sessions** sidebar, enter part of a name or message and select
**Search**. Search matches session names in the current namespace and checks
ready sessions for matching subsession names and retained user or assistant
messages. Matching is case-insensitive. Select a result to open its conversation.
The sidebar reports how many sessions had unavailable message history.

In a connected console Session, select **Prompt history** beside the attachment
button inside the composer to browse prompts newest first and load earlier pages.
**Jump to message** navigates to that prompt in the conversation, loading earlier
messages as needed. Pending prompts navigate to their queued message. Closing
Prompt history cancels navigation while messages are loading.
**Copy text** copies a prompt;
**Use text** adds it to your draft without sending it or attaching the original
files. Both interfaces include prompts from earlier connections, with the
latest accepted edits to pending messages, and omit removed messages. History
is limited to prompts in the retained Session journal (up to 4,096 events,
including agent and tool events); prompts that have already left that journal
cannot be retrieved.
Journal persistence follows the Session workspace lifecycle, and resetting a
Session clears its prompt history.

The Console shows [Agora deliveries](../examples/19-agora-mcp/) with a header
for the display name or sender handle. The header says **Unverified** because
anyone can paste the same XML. **Reply** marks a response. **Truncated** means
Agora shortened the body or the Session omitted part of it in history.

The conversation renders the body as Markdown. Pending messages, **Prompt
history**, and text after a gap in a delivery use plain text. If a history
gap cuts through a tag alongside intact deliveries, expand **Truncated
history fragment** to inspect the remaining text. In **Prompt history**,
**Copy XML** and **Use XML** act on the original prompt, including the
envelope. Messages mixed with other text or attachments keep their usual
rendering.

On phones, Prompt history keeps its text label and a 44-pixel touch target.

Scrolling up in the console conversation pauses automatic following, so you can
read earlier messages while a response streams. **Jump to latest** appears when
following is paused, even near the bottom, or when you are scrolled away from the
bottom. Scroll to the bottom or select **Jump to latest** to resume following.

Attach a local file with `/attach PATH`; the next message includes all staged
files. In the interactive terminal UI, dragging a file into a terminal that
supports bracketed paste stages the file directly. Use `/send` in the plain
terminal to send staged files without message text. The web composer accepts
files from its attachment button or by drag and drop. Each message supports up
to eight files of 100 MiB each. A Session retains up to 128 attachments and 1
GiB of attachment data. The console allows up to 15 minutes to receive each
uploaded file. Attachments share the Session workspace lifecycle, so they
survive Pod replacement only when `spec.volumeClaimTemplate` is configured
and are removed by Session reset or deletion. Retained messages show attachment
names, and the web client provides authenticated previews or downloads while
the Session is ready.

Both terminal and web chat recognize `!COMMAND`, `/goal`, `/loop`, and
`/now MESSAGE` before submitting ordinary messages.
The web and interactive terminal composers identify shell, goal, and loop
commands as you type and show the submit action.
The web composer highlights the command prefix and styles shell commands
separately from goals and loops. It labels the submit button; touch clients use
this button and reserve Return for a new line. Both composers explain incomplete
or unavailable commands and commands blocked by staged attachments or pending
work, and prevent their submission until the problem is resolved. Removing the command
prefix restores the ordinary message composer.

`!COMMAND` runs `/bin/sh -lc COMMAND` directly in the Session working directory
with the Session environment. It does not ask the
agent for approval or start a model turn. The command, exit code, duration, and
retained output are added to the agent conversation context for subsequent
turns. Claude Code and Copilot include pending command results with the next
ordinary prompt. Codex and OpenCode record them immediately. Live and retained command
output appears as tool activity, and interrupting the Session turn stops the
command.

`/goal` and `/loop` use the configured agent's native capabilities. The runtime
reports command availability to both composers:

| Agent | `/goal` | `/loop` |
|-------|---------|---------|
| Claude Code | Built-in goal command | Built-in loop skill |
| Codex | Built-in thread goal API | Enabled skill named `loop`, when installed |
| GitHub Copilot | Unavailable | Unavailable |
| OpenCode | Registered command named `goal`, when configured | Registered command named `loop`, when configured |

Commands absent from the reported capabilities are rejected before they enter
the turn queue. Agent policy can still reject an available command at execution.
Kelos does not install skills or commands, or supply a scheduling engine.

Codex supports these goal commands:

| Command | Behavior |
|---------|----------|
| `/goal` | Show the current goal |
| `/goal OBJECTIVE` | Start an objective when no unfinished goal exists |
| `/goal edit OBJECTIVE` | Replace the current objective while preserving its status |
| `/goal pause` | Finish the current Codex turn, then stop automatic continuation |
| `/goal resume` | Resume automatic continuation |
| `/goal clear` | Remove the current goal |

An active goal keeps starting Codex turns until Codex marks it complete,
blocked, usage-limited, or budget-limited, or until it is paused or cleared.
Interrupting active goal work pauses the goal before interrupting its current
turn; detaching with `/quit` or `/exit` leaves it running. The goal and its
accounting survive client reconnection and runtime container restart. They
survive Pod replacement only when the Session workspace is persistent.

Claude Code supports `/goal CONDITION` to set or replace a completion condition,
`/goal` to show its native status, and `/goal clear` to remove it. Claude Code
evaluates the condition after each model turn and continues until it is met,
judged impossible, or stopped by a native error or continuation limit. Its
native command output appears in the conversation. Goal commands submitted
while Claude is working are queued until that work ends; use `/interrupt` to
stop active work and let a queued command run sooner. Claude Code also accepts
`stop`, `off`, `reset`, `none`, and `cancel` as aliases for `clear`. Other arguments
are completion conditions, including words that Codex treats as controls such
as `edit`, `pause`, and `resume`.

Claude Code retains the goal with its conversation history. After runtime or
Pod replacement, send a prompt to continue the resumed conversation and its
retained goal; Pod replacement requires persistent workspace storage. Claude
Code's native policy and settings can disable goal commands.

In Claude Code, `/loop` invokes the native loop skill. Kelos passes its arguments
through, including `/loop 5m Check CI`, `/loop Check CI` for agent-chosen pacing,
and bare `/loop` for Claude's default maintenance prompt.

Claude owns scheduling, interval validation, task limits, and cancellation. Ask
Claude to list or cancel scheduled tasks. `/loop pause`, `/loop resume`, and
`/loop clear` are not Kelos controls. Commands submitted during active work are
queued; use `/interrupt` to let a queued command run sooner. Native scheduled
runs appear as ordinary agent turns in the conversation.

Native schedules run only while the agent process is running. Waiting schedules
do not keep the Kelos Session active between turns, so configure
`Session.spec.idlePolicy.suspendAfterSeconds` and
`Session.spec.idlePolicy.deleteAfterSeconds` accordingly. Schedule
restoration depends on Claude Code's native persistence and settings; Kelos does
not retain or replay schedules. See [Claude Code's scheduling documentation](https://code.claude.com/docs/en/scheduled-tasks)
for interval rounding, expiration, and resume limits.

Codex loop support invokes an enabled `loop` skill and passes its arguments
to that skill. The pinned Codex CLI does not ship
a built-in `/loop` scheduler. Skill discovery runs at startup and refreshes when
Codex reports changed skills; disabled skills are unavailable.

OpenCode loop and goal support uses the commands registered with its server,
including configured commands and skills. The pinned OpenCode version supplies
neither command by default. Kelos discovers commands at runtime startup and
forwards their arguments unchanged. Their syntax, controls, and scheduling
behavior come from the registered command;
Codex's goal controls do not apply. Restart the runtime after changing OpenCode's
registered commands to refresh their availability.

The terminal client shows live connecting, reconnecting, working,
waiting-for-input, and interrupting progress with elapsed time. After a
completed turn, both interactive and plain terminal output show a `Worked for
...` separator when the duration is known. A separate status bar beneath the
composer shows the Session name, agent type, model and effort when available,
working directory, git branch, and associated pull request number. Sessions
also show reported context use and cumulative input and output tokens once the
agent reports usage; Codex Sessions additionally show weekly limit remaining.
Less important status-bar items are omitted as the terminal narrows. The
model is the same runtime-reported value persisted in
`status.model`. The optional `kelos-console-server` includes a Sessions view
that shows the same live runtime details beneath its composer. The composer
accepts prompt drafts while a selected Session is still
Pending and enables sending after the runtime connects. It shows connection
status separately from working, waiting-for-input,
and interrupting progress, including elapsed time for active work, and adds the
duration to its separator after a completed turn. The console shows the turn's
finish time before its duration in the browser's local time zone. Retained history
shows finish times without durations. Turns from earlier days also include the
date, with the year shown when it differs from the current year. Hover over,
focus, or tap the finish time for the full date, seconds, and time zone. Press
Escape to dismiss the details.
Failed and interrupted turns are labeled accordingly. Finish times are omitted
when the event has no timestamp or the turn was interrupted by runtime recovery.
Duration labels are also omitted from turns
interrupted by runtime recovery. Both clients use the same event stream and
provider conversation. Both clients can stream agent and tool activity, answer
user-input requests, and interrupt active work without ending the provider
conversation.

For Codex, the Console shows a short excerpt of the request that started the
turn or the active goal above the composer when available. Queued messages
do not replace it. Beside the elapsed time, the Console shows the active plan
step, a running tool category, or the latest public commentary marked **Last
update**, in that order. With no activity detail it shows **Working**.
Excerpts are limited to the first line and 80 characters. The Console can
omit short or formatted text, commands, and potentially sensitive content.
These filters cannot identify every secret. Keep credentials out of prompts.

During an active agent turn, **Enter** (or the web send button) delivers a
follow-up through the agent's native input mechanism. Claude Code receives it
with `next` priority so running tools can finish. Codex can interrupt its
current model response. OpenCode receives the prompt in the same session
without an abort. Copilot adds it to the running turn. If the turn has ended
or the provider reports it cannot accept the follow-up, Kelos queues it.

Use **Ctrl+Enter** or `/now MESSAGE` to send a message immediately. Claude Code
receives it with `now` priority. For Codex, OpenCode, and Copilot, Kelos saves
the message, interrupts active work, then starts the pending turn. Use
`/now MESSAGE` if your terminal sends Ctrl+Enter as plain Enter.

Messages sent during a workspace shell command wait until the command
finishes, even with Ctrl+Enter.
Kelos combines queued messages into one pending message that runs next.
This includes immediate messages saved before an interruption.
In the web client, use **Edit** to revise its
text before it starts or **Remove** to discard it; existing attachments remain
on the message when it is edited. In the terminal UI, press **Alt+Up** on an empty
composer to edit the pending message. Submitting the edit with no text removes
the pending message. Kelos first
asks the provider to interrupt gracefully, including
while the runtime is draining. If the request fails or the turn does not finish
within 10 seconds, Kelos marks the turn interrupted and restarts the provider.
Clients reconnect to the retained conversation after a provider restart, and a
pending message accepted before the restart resumes automatically.

Completed tool output is retained with Session history up to 512 KiB per tool
result. Larger results keep their beginning and end around an
`… output truncated …` marker. The terminal client strips terminal control
sequences and displays at most five rendered output rows, retaining head and
tail context. The web client displays a five-line preview and provides a control
to expand retained results that exceed five lines.

Selecting a Session in the web chat opens a bounded page at the latest retained
message. Use **Load earlier messages** to prepend the previous page without
moving away from the current scroll position. Reconnecting preserves an
intentional upward scroll position and the loaded conversation view. When the
request for the visible response has scrolled out of view, a compact **Current
request** link follows it while browsing history and scrolls back to the full
request when clicked. The link stays hidden while viewing file changes.

The web client's **Changes** tab offers two review scopes for every supported
Session agent:

- **Uncommitted** (default) compares the Git workspace with the current `HEAD`
  commit. It includes staged and unstaged changes, plus untracked files that Git
  does not ignore. Existing uncommitted changes are included. Committed changes
  disappear on the next refresh, while remaining uncommitted edits stay visible.
  A repository without commits uses an empty comparison base.
- **Branch changes** compares the current `HEAD` commit with its merge base with
  the **Base branch** you select. It shows committed changes, so you can review
  an agent's work after it commits. Staged, unstaged, and untracked work appears
  under **Uncommitted**. Choose from local branches and remote-tracking branches
  already available in the workspace; the Console does not fetch remote refs.
  An unavailable base or branches without shared history produce an error.
  Before the current branch's first commit, this scope shows no committed changes.
  The base selector displays up to 1,000 branches and 128 KiB of encoded branch
  names, retaining the selected base when the list is truncated.

Automatic refreshes, commits, and reconnects preserve the selected scope and base
branch. Reloading the browser page resets the selection to **Uncommitted**.
Renames appear as a deletion and an addition.

Changes refresh after connecting and completing a turn, when opening the tab,
and every five seconds while the tab is visible. This includes edits made through
the terminal. Reverted changes disappear from the list, and browsing conversation
history does not change it. The tab displays its comparison base, reports Git
errors and non-Git workspaces, and displays up to 1,000 changed files and 1 MiB
of diff content. Very long paths can reduce the number of displayed files. The
tab reports when the file list or diff is truncated, or when files cannot be
included (for example, a nested repository without commits). Git inspection
errors do not prevent the Session from starting; subsequent refreshes retry the
comparison.

The Session sidebar shows compact relative activity times, and the selected
Session header shows whether it is active now, when it was last active, or when
it was created if runtime activity has not been reported. Hover over the
timestamp to see the exact time in the browser's locale and time zone; the
exact value is also available to assistive technology. A Session waiting for a
user response is labeled **Waiting for input** in the sidebar and header, with a
distinct red indicator in the sidebar.

Use **Rename** beside the selected Session's title or in a Session row's overflow
menu to set a display name for the web chat. The display name appears in the
sidebar, conversation header, and web runtime status without changing the
Session's Kubernetes resource name. An empty
display name restores the resource name. Display names are stored in the
`kelos.dev/session-display-name` annotation, so Session manifests can set the
same annotation directly. Values are trimmed and limited to 64 characters when
set through the web chat.

Sessions can be categorized into sections from the creation form or from the
selector beneath the selected Session's name. The selector applies an existing
section or **Unsectioned** immediately. Choosing **Create new section** reveals
an inline name field. Named sections are sorted alphabetically in the sidebar
until they are reordered. Drag a Session onto a section heading to move it, or
drag a heading to reorder sections. The arrow controls beside a heading provide
the same ordering action without drag and drop. **Unsectioned** can be reordered
like any named section and accepts dropped Sessions. Section order is stored in
the browser separately for each namespace, while Sessions retain their activity
order within a section. Assignments are stored in the
`kelos.dev/session-section` annotation, so Session manifests can set the same
annotation directly. New section names are trimmed and limited to 64 characters.

Web messages render safe Markdown: paragraphs and headings; emphasis,
strong text, strikethrough, and inline code; ordered, unordered, and task lists;
blockquotes and horizontal rules; HTTP(S) links; fenced or indented code blocks;
and pipe tables with optional column alignment. The renderer does not
interpret raw HTML or load external images. Fenced code may include a language
label, each code block has a copy control, and wide tables and long code lines
scroll horizontally. Tables that would render more than 10,000 cells remain
plain text.

Completed assistant messages preview workspace PNG and JPEG files inline. The
agent can use `![Plot](figures/plot.png)` or `[Plot](figures/plot.png)`. Paths
can be relative to the Session working directory or absolute paths inside it.
Click a preview to open the full image. Previews read the current file from a
ready Session and support files up to 100 MiB.

Fenced code blocks labeled `mermaid` render as diagrams after the closing fence
arrives or the response finishes. The copy control copies the Mermaid source.
If a diagram cannot be rendered, its source remains visible with an error message.

Assistant messages render Markdown as text arrives, with a small dot marking
the response while it is streaming. Copying a code block during streaming
copies the text received so far. The conversation follows incoming text when
the reader is near the bottom. Scrolling farther up pauses this automatic scrolling.

If the Session Pod is deleted or evicted, clients reconnect after its
replacement is ready. Work active at the time of failure is reported as
interrupted and is not submitted again automatically. The terminal client also
does not retry a request whose delivery cannot be confirmed; it reports that
uncertainty so the user can decide whether to submit it again.

Existing Session StatefulSets reconcile their controller-managed fields when
controller defaults or referenced `Workspace` and `AgentConfig` resources
change. This includes plugin content. Fields that cannot be updated across all
supported Kubernetes versions—the governing Service name, selector, Pod
management policy, volume claim templates, and revision history limit—remain as
originally created.

When the Pod template of a running Session changes, Kelos stops accepting new
turns and requests an interruption in each active conversation, including
subsessions. Interruption stops running shell commands and cancels unanswered
questions. When interrupting a Codex goal, Kelos asks Codex to pause it.
Kelos waits for interruption to finish before replacing the Pod. Background
tasks do not delay replacement and stop with the runtime.

With `spec.volumeClaimTemplate`, accepted messages and commands that have not
started run on the replacement Pod with the updated configuration. With
`emptyDir`, queued work runs on the current Pod first and can delay replacement.
Kelos does not replay interrupted turns or follow-ups delivered to them. Check
for partial results before resubmitting work. Submit rejected messages again
after the Session reconnects.

Suspended Sessions remain at zero replicas while their
StatefulSet is updated and use the updated template when resumed. Changes to
`spec.agora`, `spec.worker.credentials`, `spec.worker.model`, `spec.worker.agentConfigRefs`, and
fields under `spec.worker.podOverrides` follow this process. Session Pods that
use the default runtime image also follow it when a Kelos upgrade changes that
image. An explicitly tagged or digested runtime image remains pinned.

You can add, reorder, or remove AgentConfig references on an existing Session.
Kelos concatenates instructions and appends plugins and skills in list order.
When multiple AgentConfigs define the same MCP server name, the last one wins.
Updating the list keeps the Session identity. Pod replacement preserves the
workspace and conversation history only with `spec.volumeClaimTemplate`.
An `emptyDir` workspace is lost with the Pod.

The bundled agent images track the configuration they install in a persistent
workspace so they can remove it when a reference is dropped. When upgrading an
existing Session, start it once with the updated agent image and its current
references before removing any. Files installed by an image without tracking
may otherwise remain in the provider's configuration directory.

Anyone who can patch or update a Session, including its own agent through the
runtime service account, can select AgentConfigs in the same namespace. This
can give the agent access to tools and Secret values used by MCP servers even
if the caller cannot read those Secrets directly. Use an admission policy to
restrict which AgentConfigs a Session may reference.

Changing `spec.worker.podOverrides.serviceAccountName` follows the same process.
The running Pod keeps its Session runtime permissions while draining. Once the
replacement Pod is observed, Kelos removes the previous service account from
the Session's runtime RoleBinding. For suspended Sessions, the replacement
starts when the Session resumes.

The Session runtime and agent share the Pod's service-account token. The runtime
Role permits patching the Session resource, including its spec, so the agent can
change its own `spec.worker.podOverrides.serviceAccountName` to another existing
account in the same namespace. This can grant that account's Kubernetes
permissions and any configured workload identity. Kelos does not restrict this
change to operators: Session agents must be trusted to select service accounts
in their namespace. The same applies to `spec.worker.podOverrides.runtimeClassName`:
the agent can clear it or pick another RuntimeClass, and the replacement Pod
runs without the original sandbox. Deployments that require restrictions must
enforce them through an administrator-managed admission policy.

Some nested `spec.worker.podOverrides` field descriptions inherit Kubernetes
wording such as "Cannot be updated". Those restrictions apply to editing an
existing Pod, not to updating the Session, which replaces its Pod.

Sessions receive provider-initiated follow-up replies from Claude Code, Codex,
and OpenCode without another user message. Replies are retained in conversation
history even when no client is connected. Background work remains owned by the
agent runtime and does not survive stopping or replacing that runtime. Replies
that arrive during a local shell command appear after that command finishes.
Long-running Claude Code background tasks, such as development servers or file
watchers, keep the Session active and prevent idle suspension or deletion until
they stop. Ask the agent to stop them when they are no longer needed. Tasks
marked by Claude Code as internal housekeeping do not count as activity.

The Console and interactive terminal keep a progress indicator visible while
Claude Code reports unfinished background tasks, even after the parent turn
ends. It shows the number of background tasks running; during a turn, the count
appears alongside `Working`, `Waiting for input`, or `Interrupting`. Background
work alone leaves the composer available for another message. When the runtime
reports individual task details, the Console lists each running task with its
own elapsed time, including during a foreground turn. Task descriptions identify
the rows, with task IDs used when a description is unavailable. Each timer starts
when the runtime observes that task starting, survives reconnects and page
refreshes, and disappears when the task finishes. Runtimes that report only a
count show the count without individual timers. The Console clears
live activity while the Session is suspended, resetting, or not Ready and
refreshes it from the runtime after resuming. The count is
refreshed on reconnect and includes reported subagents and background commands,
not internal housekeeping. It does not indicate that the parent agent is blocked
on a specific subtask. Providers that do not report a background-task count keep
their usual turn progress indicator.

`Active=True` means the runtime has an unfinished turn or Claude Code has
reported unfinished background work. Its reason is `WaitingForInput` when the
turn needs a user response and `TurnActive` while the agent is working.
`Active=False` means it is idle. Activity becomes `Unknown` when
it cannot be reported, such as while the Session Pod is being replaced. Clients
can use the `WaitingForInput` reason to highlight turns that need a response;
other condition reasons and messages are informational unless documented as
machine-readable below. The Console Sessions view orders Sessions by recent activity,
newest first, using `status.lastActivityTime`. Creation counts as the initial
activity until the runtime first reports its activity state. Replacing a Session
Pod does not change the order. The web client shows activity,
`status.model`, `status.branch`, and the pull request with a colored,
text-labeled state in both the Session sidebar and conversation header.
The conversation header also shows the name of the Secret referenced by
`Session.spec.worker.credentials.secretRef`, labeled `Credential: <name>`.
This label is omitted when the Session has no credential Secret reference.

Choose **Graph** beside **Sessions** to see managers and workers without
opening a conversation. The graph uses the Sessions visible in the current
namespace and respects the Session search results. A line connects a worker
to a visible manager only when the worker's `kelos.dev/manager-uid` annotation
matches the manager's UID exactly. The Console exposes this annotation as
the optional `managerUID` field in Session summaries. Missing managers,
self-references and links within cycles are shown without those connections.

Set the annotation yourself or through your automation. For example, to
connect two existing Sessions in the current namespace, run

```sh
manager_uid=$(kubectl get session review-manager -o jsonpath='{.metadata.uid}')
kubectl annotate session review-worker kelos.dev/manager-uid="$manager_uid"
```

Select a **Team** to focus on a manager and its workers at all levels.
Managers appear to the left of their workers, with each level farther
to the right. A Session with a reported pull request shows a
link such as `acme/console #317` below its usage rate. Open it in a new
tab without selecting the node or opening the chat. Long names are
shortened to keep the PR number visible. The inspector also shows the
PR state and any reported checks. Suspended Sessions normally have no
reported pull request.

Drag to pan, scroll or pinch to zoom, and choose **Fit** to see the whole
graph. With the graph focused, use the arrow keys to pan, `+` or `-` to zoom,
and `0` to fit. Select a node to inspect its status, links and usage totals.
**Open chat** selects the Session and can resume an idle Session.

Circle area scales between a minimum and maximum size with the average
rate since Session creation, including idle time. The graph uses **USD/hour**
when every visible Session with a positive age has provider-reported cost.
Otherwise it uses **tokens/hour** for the entire view, adding input and output
only when both are available. Filtering can change the unit and scale.
The graph rounds token rates to at most three significant digits and
abbreviates large rates with K, M, B and T in every browser locale.
For example, 18,000,000 tokens per hour appears as `18M tokens/hour`.
The inspector and node tooltip show the exact input and output token counts.

A solid minimum-size circle can represent zero. A dashed circle means the
rate is unavailable, for example when the server omits usage or the creation
time is missing or in the future. A dash in the totals means unavailable.

When you open **Graph** or switch namespaces in it, the Console requests
one snapshot of [Agora message counts](#agora-message-counts). If you return
to the same namespace within ten seconds of a successful snapshot, the
Console waits out the remaining time to respect the server's rate limit.
The graph shows authorized flows automatically when counts are available.
Solid arrows show reporting lines even when counts are unavailable.
Dashed arrows show the number of retained Agora deliveries from sender
to recipient, including acknowledged deliveries. Each recipient counts
separately. The graph requests counts only, without message bodies.
Use **Refresh counts** to update the snapshot. The graph does not poll
for counts.

Each dashed arrow shows the total and the average retained deliveries per
hour in that direction. The average divides the total by the time from the
later Session's creation to receipt of the snapshot, including idle time.
For example, six retained deliveries over two hours display as `6` and
`3/h`. This average stays fixed until you refresh. Thicker arrows indicate
higher rates among visible pairs. If either creation time is missing or
the interval is zero or negative, the total remains visible with `—/h`.

Only visible Sessions covered by the snapshot contribute to the counts.
Between two covered Sessions, a missing arrow means zero deliveries in that
direction. Counts involving an uncovered Session are unknown. If the request
fails or fewer than two visible Sessions are covered, counts are unavailable.

Idle suspension and deletion use the same idle period, measured from the later
of Session creation and `status.lastActivityTime`. Before either action, the
runtime stops accepting new turns and waits for in-flight turns and reported
Claude Code background work to finish.
When `spec.idlePolicy.suspendAfterSeconds` is reached, Kelos scales the runtime
to zero and reports `status.phase: Suspended` with the `IdlePolicyTriggered`
Ready-condition reason. When a Session returns to idle suspension after a
resume request expires, `status.message` reports the expiry for the duration
of that suspension. `IdlePolicyTriggered` is stable and machine-readable so
clients can distinguish idle suspension from `spec.suspend: true`. Selecting the
Session in the web interface or starting a terminal connection resumes it; an
existing client's automatic reconnect does not. Kelos keeps the resume request
active until the client receives the runtime's conversation history. A resume
acknowledgement starts a fresh idle period and keeps the runtime protected for a
five-second connection grace.

An unacknowledged resume request expires after 10 minutes. If the current
Pod reports `Active=True`, Kelos clears the expired request and leaves the
runtime running. Otherwise Kelos asks the runtime to drain. A `Draining`
response for the current Pod and request also returns control to the normal
idle policy. These signals protect ongoing work on a non-terminating Pod.
They have no heartbeat, so a stalled runtime can still appear busy. A runtime
that confirms it has drained can suspend immediately.

Kelos waits up to one minute from the drain request for a response. For a Pod
already terminating, the minute starts at resume expiry. A controller restart
preserves the deadline. On timeout, Kelos emits a `SessionIdleResumeDrainTimeout`
warning, returns the Session to idle suspension, and requests zero replicas.
Scaling down can lose work the runtime could not report.

The timeout starts a fresh idle period by advancing `status.lastActivityTime`.
If you set `deleteAfterSeconds`, you have that full interval from the timeout
to request another resume, even if deletion was already overdue. The interval
runs while the Pod is terminating. Once it elapses, Kelos can delete the Session
and its persistent workspace as soon as the runtime drains or the Pod is gone.

You can request another resume. Kelos never force-deletes the Pod during this
recovery. If the Pod remains stuck terminating, the Session can stay `Pending`
with reason `PodTerminating` until Kubernetes finishes termination. A cluster
operator may need to recover the node before Kubernetes can replace the Pod.

When both idle actions are configured, `suspendAfterSeconds` must be less than
`deleteAfterSeconds`. The deletion deadline still applies while the Session is
suspended. Kelos waits for a surviving runtime to drain or its Pod to terminate
before deleting the Session.

When `spec.initialBranch` is set, workspace initialization fetches and checks
out that branch from `origin`, or creates it from `Workspace.spec.ref` when the
remote branch does not exist. This establishes the initial branch without
resetting a persistent workspace after the agent has started working.

When `spec.initialPrompt` is non-empty and the workspace has no conversation
history, the runtime records and submits the prompt before becoming ready.
This provides once-per-retained-conversation delivery, not once-per-Session
delivery. Retained history prevents the prompt from being submitted again after
a runtime restart. An `emptyDir` workspace loses that history when its Pod is
replaced, so the replacement starts a new conversation and submits the initial
prompt again.

When `spec.volumeClaimTemplate` is set, conversation history and workspace
changes survive Pod replacement. The claim remains until the Session is
deleted, after which PersistentVolume retention follows the StorageClass
reclaim policy. `Workspace.spec.setupCommand` runs again in each replacement
container. Persistent storage is recommended for durable Sessions. When the
field is omitted, the workspace uses `emptyDir`, which is primarily useful for
development because its history and changes do not survive Pod replacement.

Set `spec.suspend` to `true` or use the Suspend action in the shared web client
to suspend a Session without deleting it. Set the field back to `false` or use
the Resume action in the shared web client to resume.
A suspended Session rejects web connection attempts and the terminal client
waits for it to resume. Configured persistent workspace and conversation data
remain available across suspension. An `emptyDir` workspace is deleted with the
scaled-down Pod and starts empty after resuming.

Reset a Session with `kelos session reset NAME` or the reset action in the
shared web client's Session-row overflow menu. The same menu can rename or
delete that Session without selecting it first. Reset preserves the Session
resource and its immutable spec fields but permanently deletes retained
conversation history and workspace changes.
The controller stops the Session Pod before deleting its PersistentVolumeClaim,
then creates a fresh claim and replacement Pod. An `emptyDir` Session resets by
replacing only its Pod. Workspace initialization and
`Workspace.spec.setupCommand` run again, and a configured `spec.initialPrompt`
is submitted to the new conversation. The StorageClass reclaim policy controls
whether the old underlying PersistentVolume is deleted or retained.

The Console can inspect Kelos resources and create, list, reset, delete, and
connect to Sessions across namespaces while operating on one active namespace
at a time. Users can switch the active namespace live from the sidebar.
`consoleServer.defaultNamespace` sets its initial value, and resource inventory,
Session form options, and credential options are loaded only from the active namespace.
Sessions needing attention have a blue dot and bold title. Pending input requests
show an **Input requested** label while the Session is Ready and has not been
suspended by the user. Answering or cancelling the request clears its alert;
opening the conversation does not. Viewing the end of a turn in the focused
**Conversation** view clears its **Completed · Unread** or **Failed · Unread**
label. The **Sessions** navigation item
counts Sessions with input alerts or unread results in the active namespace.
These markers track the latest retained notification for each Session,
independently of browser notifications. Interrupted turns do not receive a marker.

Choose **Mark all completed as read** beside **Conversations** to clear
**Completed · Unread** across the active namespace, including suspended Sessions.
This applies only to successful results known when you click. Failed results,
pending input requests, and newer completions keep their markers. If some
acknowledgments cannot be confirmed, the Console reports how many succeeded
and refreshes the list. You can retry the remaining completions.

Completion read state is shared across browsers and devices for the same signed-in username.
With token authentication, all users share the read state. Other browsers pick up
acknowledgments on the next Session refresh, normally within five seconds. Clearing
browser storage does not restore unread markers. If saving an acknowledgment
fails, the marker stays unread. When you view a turn, the Console retries
temporary failures on a later Session refresh. Retries pause while the
Session graph is open. Rejected requests (invalid
request, access denied, or Session not found) stop automatic retries for that
result until the page is reloaded.

Open **Settings** using the gear icon in the sidebar footer, then enable
**Browser notifications** to opt in. The Settings popover also shows permission
or browser-support guidance when needed. Press Escape or click outside to close it.
Alerts cover input requests and completed or failed work across the active
namespace, including Sessions you have not selected. Without Web Push, each tab
suppresses alerts
for its own visible, focused conversation; another open tab can still alert for
that Session. Tabs coordinate delivery to avoid
repeating the same event. If browser storage is unavailable, this coordination
lasts only while the notification is displayed. The console checks for events when
the Session list refreshes, normally every five seconds, and can report the latest
retained event after a connection interruption. Opening the console or switching
namespaces establishes a baseline without notifying about existing history.
Interrupted work does not produce an alert.
Clicking an alert opens its Session, switching namespaces if necessary. When the Console is open, alerts
are dismissed when it detects that a Session was removed or replaced.
The setting is saved in this browser. Notifications require browser permission,
HTTPS or localhost, and service-worker notifications. Polling alerts also require
Web Locks support. On iPhone
and iPad, add the console to the Home Screen and open it there before enabling notifications.
Use **Send test notification** to check delivery. If it does not appear, check
browser and operating-system notification settings, including Focus or Do Not Disturb.
This test checks browser display; it does not test server-side Web Push delivery.
Without Web Push, keep the console open: notification delivery stops when the
page is closed or suspended by the browser.

In the Console, open the **…** menu on a Session row and choose
**Mute notifications** or **Unmute notifications**. This setting applies to
everyone for that Session. A crossed-out bell beside the timestamp marks
muted Sessions.

To mute a Session at creation, include this metadata in its manifest.
Only the exact string `"true"` mutes alerts.

```yaml
metadata:
  name: review-worker
  annotations:
    kelos.dev/mute-notifications: "true"
```

The Console adds the annotation to mute a Session and removes it to unmute it.
You can also use `kubectl`.

```sh
kubectl annotate session review-worker kelos.dev/mute-notifications=true --overwrite
kubectl annotate session review-worker kelos.dev/mute-notifications-
```

Muting suppresses browser alerts and Web Push for input requests, completed
turns, and failed turns. It leaves conversation history, status, unread
indicators, Agora routing, other Sessions, and browser preferences unchanged.
Each browser tab and Web Push subscription skips events it observes while
muted, even after unmuting. If the entire mute interval falls between checks,
the next check can still alert on the latest event.

To receive notifications while the Console is closed or suspended, enable
`consoleServer.webPush.enabled` and configure a dedicated storage namespace,
signing Secret name, and operator contact URL:

```yaml
consoleServer:
  webPush:
    enabled: true
    storageNamespace: console-notifications
    secretName: console-web-push
    subject: mailto:admin@example.com
```

With `kelos install -f values.yaml`, the installer creates the storage namespace
and generates a persistent VAPID P-256 key pair in the named Secret when they
are absent. The signing Secret resides in the release namespace. Existing keys
are validated and preserved across installs and upgrades; invalid or mismatched
keys fail installation. `--dry-run` does not create resources or generate keys.

For direct Helm installs, create the storage namespace and signing Secret
before installing the chart. Generate a VAPID P-256 key pair, for example with
`npx web-push generate-vapid-keys --json`, and store its URL-safe, unpadded base64
values under the Secret keys `public-key` and `private-key`. Keep the private
key out of Helm values and preserve this Secret across upgrades.

`subject` is the operator's contact URL (`mailto:` or `https:`). Invalid or
mismatched keys prevent the Console from starting. The Console needs outbound
HTTPS access to the browser's push service. Supported endpoint hosts are
`web.push.apple.com`, `fcm.googleapis.com`,
`updates.push.services.mozilla.com`, and subdomains of `notify.windows.com`.
`storageNamespace` must differ from the release namespace. Keep credentials and
unrelated Secrets out of this namespace. The chart
grants the Console full Secret access (get, list, create, update, delete) only
within that dedicated namespace, plus delivery Lease access there. It does not
grant Kubernetes API access to authentication, VAPID, or other Secrets in the
release namespace.
Subscription endpoints, encryption keys, authenticated identities, and delivery
cursors are stored in the dedicated namespace; restrict access to these Secrets
and back them up with the VAPID key pair. Each subscription's state is limited to
256 KiB; registration rejects larger state with a storage-limit error.
`kelos uninstall` removes the storage Role and RoleBinding. The storage namespace
and subscription data are retained; remove them separately
if they are no longer needed.

After Web Push is enabled, open the Console with **Browser notifications**
enabled to register that browser or Home Screen app. On iPhone and iPad, open
it from the Home Screen. Push delivery continues while the page is suspended or
closed, subject to browser permission, network availability, and operating-system
notification settings. Adding the app to the Home Screen alone does not enable
server delivery.

Each browser subscription covers one namespace. Switching namespaces updates that
subscription; when several tabs share a subscription, the most recent namespace selection
determines the namespace. Older tabs do not overwrite that choice during
periodic refreshes. If browser storage is unavailable, the most recent
registration determines the namespace. Existing history is not sent when subscribing or
switching namespaces. Push alerts also appear while viewing the conversation;
the page suppresses polling alerts after its push subscription is registered.
Until registration succeeds, an enabled page can still produce polling alerts.
Disabling **Browser notifications** or signing out unregisters that device.

The server checks the latest retained notification, normally every five seconds, and
rechecks Kubernetes namespace and Session access before sending. Subscriptions
refresh while the Console is open and expire after seven days without a refresh
with token authentication, or eight hours with proxy authentication. Proxy
usernames and groups come from the most recent authenticated refresh; identity
provider membership changes take effect on that refresh or subscription expiry.
Expired or unauthorized push endpoints (HTTP 401, 403, 404, or 410) are removed;
reopen the Console to register again after correcting signing configuration.
Network failures, HTTP 408/429, and server errors retry. Other rejected messages
are logged and skipped. Other Sessions continue receiving alerts. Delivery progress survives
Console restarts. Losing the delivery Lease exits the Console with a failure
status for Kubernetes to restart it. A crash after a push service accepts a
message but before progress is saved can cause a duplicate.
Only the latest retained event can be delivered if several events occur between
checks. Queued messages collapse per Session and expire at the push service
after one hour.

To link directly to a Session conversation, use
`/namespaces/<namespace>/sessions/<resource-name>` on your Console's origin.
Use the Kubernetes resource name, even when the Session has a display name.
The Sessions tab without a selected conversation is at
`/namespaces/<namespace>/sessions`. To open the graph directly, use
`/namespaces/<namespace>/sessions?sessionView=graph`. Links using
`/?namespace=<namespace>&session=<resource-name>` also open the conversation.
Notification links may include `uid` to reject a deleted or replaced Session.
After a link opens successfully, the address bar uses the Session's path.
Selecting a Session updates the address bar so you can copy or bookmark its URL.
Reloading the page or using browser Back and Forward restores the linked Session. The link's namespace takes priority over the remembered
namespace, and token sign-in preserves the destination. Missing or inaccessible
targets show an error instead of opening a different Session.

Sessions open in the **Conversation** view. Select the **Terminal** tab alongside
**Conversation** and **Changes** on a Ready Session to start an interactive shell
in its agent container. The shell uses the agent container's workspace and
permissions. On mobile, use the view picker beside the Session title to choose
**Conversation**, **Changes**, or **Terminal**. The shell uses `/bin/bash` when
available, providing command and filename completion with Tab, and falls back
to `/bin/sh` for images without Bash.
The terminal supports resizing and keyboard input, including Ctrl+C. Switching
between the Session's views preserves the shell and its output. Selecting another
Session or namespace, leaving the page, or the Session becoming unavailable
disconnects the shell stream; the Session conversation continues independently.
Suspended, resetting, and unready Sessions cannot open a terminal. After a
disconnect or shell exit, click **Reconnect** in the Terminal tab to start
another shell.
The **Resources** page opens on **Inventory**, where you can search by name,
kind, or status, filter by status, and sort by name, status, or creation time.
Selecting a resource opens an inspector with **Summary**, **Relationships**, and
**YAML** tabs, plus **Logs** for Tasks. On wide screens, the inspector appears
beside the inventory. On smaller screens, it fills the content area.

On the **Resources** page, the **Relationships** tab opens on **Entire namespace**,
a graph of connected resources. Expand **Resource types** to choose which kinds
appear in the graph and its scope picker. TaskRecords are hidden by default.
Hiding a kind also hides connections to and from that kind. If you hide the
focused kind, the scope returns to **Entire namespace**. Choosing **View on
relationship diagram** in the inspector turns the resource’s type back on and
focuses the graph on that resource.

Follow labeled arrows from source to target.
A shared resource appears once, even when several resources reference it.
Dashed arrows indicate selector or label matches. Separate workflows appear
in separate diagrams, with standalone resources listed below. Graphs flow
left to right on desktop and top to bottom on mobile. For wide workflows,
use **Fit graph** to see the whole graph or **Actual size** to read it at full size. Hover over a node or focus it to highlight
its connections. Select it to open the inspector, or choose one resource in
**Scope** to explore its immediate connections.
Following related resources or switching to the map preserves inventory filters.

The selected resource has a dedicated URL at
`/namespaces/<namespace>/resources/<resource-type>/<resource-name>`, for example
`/namespaces/default/resources/tasks/my-task`. Copy or bookmark the URL to reopen
the inspector; reload, browser Back and Forward, and token sign-in preserve the
destination. The namespace resource browser is at
`/namespaces/<namespace>/resources`. Session resource manifests use
`/namespaces/<namespace>/resources/sessions/<resource-name>`, independently of
the Session conversation path.

A Task's **Logs** tab shows up to the latest 2,000 lines with a 2 MiB maximum
and can be refreshed while the Task is running. WorkerPool-backed Task views
include only the selected Task's segment from the recent shared worker Pod log.
The Console reports that the segment is unavailable when its markers are
outside the bounded log window.

Select a TaskSpawner from either resource view and choose **Run task** in its
**Summary** tab to create one standalone Task from its template. Supply optional
template values as a YAML or JSON object when the template needs event fields.
The Console opens the created Task's **Summary**; use its **Logs** or **YAML** tab
to inspect execution output or the manifest. Manual runs bypass the schedule,
source filters, suspension, and spawner task limits; see
[Manual Task Creation](#manual-task-creation). The TaskSpawner's **Summary** tab
also provides **Suspend** and **Resume** controls for automatic task creation.
Suspending a TaskSpawner leaves existing Tasks running.

On the **Sessions** tab, choose **New session**, then **From spawner**. Select
a SessionSpawner, optionally enter a **Name**, and supply any event fields needed
by `initialPrompt` or `initialBranch` as a YAML or JSON object in **Template values**.
Choose **Create session** to use the spawner's template and credentials and open
the created Session's chat. Manual creation bypasses webhook filters and does
not require a webhook delivery.

The **Admin** page manages namespace members and lists Workspaces, AgentConfigs, and
WorkerPools in the active namespace. Use **Create** or **Edit YAML** to save one `kelos.dev/v1alpha2` manifest,
or **Delete** to remove a resource after confirmation. The editor supports the
spec, labels, and annotations. Updates must preserve the name and resource version;
if the resource changes while you edit, reopen it and reapply your changes.
Actions follow Kubernetes permissions in OIDC and GitHub modes, with **View YAML** for resources
you can read but cannot update. The `kelos-console-user` role grants read access
to these resources; administrators need additional `create`, `update`, and `delete`
permissions. Changing or deleting configuration can affect workloads that use it.

The **Namespace** dropdown lists watched namespaces where you can list at least one
Console resource type, including access granted through groups or custom roles.
The Console remembers your selection in this browser. At sign-in, it first checks
the namespace from the URL when provided, otherwise your remembered namespace
(or the configured default). If accessible, you can start working while the
remaining namespace options load in the background.
Otherwise, the Console loads the full list and selects the configured default
when accessible, or the first accessible namespace. Opening or focusing the
dropdown refreshes the namespace choices and keeps your current selection when
it is still accessible. If you have no accessible namespaces, ask an administrator
to add you as a member, then reopen the dropdown.

With OIDC or GitHub sign-in, **Admin → Members** shows each direct member once in
the active namespace. Select the namespace from the sidebar, then use **Add member**
to enter an OIDC subject ID or GitHub login name (without `@`) and choose **User**
(the default) or **Admin**. User members can use Sessions and inspect resources;
Admin members can also manage configuration and membership in that namespace.
For GitHub, enter the login exactly as shown on the user’s GitHub profile;
namespace grants are case-sensitive. The configured username prefix is added
automatically. The Console does not query
an identity provider's directory, so name and email lookup are unavailable.

**Change role** promotes or demotes a direct member in one action. **Remove
member** removes their Console-managed membership. With external user assignments,
this action is labeled **Remove direct access**. Both operations reject stale
membership details; refresh Members after a conflict.
A failed role change can leave multiple direct grants, shown as one member with
Admin taking precedence. Refresh Members to see the current role before retrying.
Changing or removing your own membership can remove your administrative access.

External User assignments are labeled with their source and cannot be changed
here. Namespace group grants to the Console roles appear under **Access through
groups**; individual group members are not listed. Removing direct membership
preserves external assignments and group access. Other roles and
ClusterRoleBindings must be managed separately. Membership management requires
OIDC or GitHub sign-in. Granting namespace access does not bypass the configured
GitHub organization or team sign-in restrictions. An operator with binding permissions must
bind the first Console administrator; see the
[OIDC setup guide](../internal/manifests/charts/kelos/README.md#console-oidc-authentication)
or [GitHub/GHES setup guide](../internal/manifests/charts/kelos/README.md#console-github-and-ghes-authentication).

Selecting an existing Session as a source populates both the form fields and the
editable YAML manifest. Settings that the form cannot represent remain editable
in YAML mode.
The creation form accepts provider, credentials, model, Workspace, AgentConfig
references, initial branch, initial prompt, and an optional persistent volume
claim. YAML mode server-side
applies one `kelos.dev/v1alpha2` Session manifest in the active namespace. The
manifest may include labels, annotations, `initialBranch`, `initialPrompt`, the complete
`WorkerSpec`, and an optional persistent volume claim.

### Sending messages between agents

Agent-to-agent messaging and `kelos session send` require a Console configured
with `consoleServer.auth.mode: staticToken`. The command sends text to the main
conversation of a ready Session. For example, an agent with a sender token for
`team-a/reviewer` can run

```bash
kelos session send reviewer "Ready for review" -n team-a \
  --console-url https://console.example.com --token-file /run/secrets/reviewer-token
```

The default follows **Enter**. Add `--immediate` for **Ctrl+Enter** behavior.
The equivalent HTTP request is

```http
POST /api/sessions/team-a/reviewer/messages HTTP/1.1
Host: console.example.com
Authorization: Bearer <sender-token>
Content-Type: application/json

{"text":"Ready for review","immediate":false}
```

`text` is required. `immediate` defaults to `false`. The Console prefixes the
text with the authenticated sender, for example `[Message from agent:builder]`.
Kelos treats shell and slash commands in the message as literal prompt text.
Grant access only to trusted senders. Their prompts can influence the receiving
agent's tool use and immediate messages can interrupt its work.

A `202 Accepted` response such as `{"requestId":"…","status":"accepted"}` confirms
the runtime accepted the message. The agent may still be working. The endpoint
returns no history or agent output. It does not wake a suspended Session.
A timeout or lost acknowledgement can leave delivery uncertain. Retrying can
submit the message twice.

In static-token mode, set `consoleServer.messageSendersSecret` to the name of
a Secret in the Helm release namespace. Store a nonempty JSON array under
the key `senders.json`, with one entry per token.

```json
[{"name":"builder","token":"<unique-random-token>","namespace":"team-a","session":"reviewer"}]
```

Use a distinct long random token for each destination grant. Mount only the
corresponding token value in the sending agent. Keep the full list and the
shared Console token private. Each sender token can only post messages to the
specified namespace and Session name, including a Session recreated under that
name. Restart the Console server after rotating the Secret. Use HTTPS when
sending credentials over the network.

In OIDC and GitHub modes, the endpoint requires a signed-in browser session
and an `Origin` header matching the configured Console origin. The signed-in
user needs `create` on `sessions/messages`. A Role can limit this permission
to specific Session names with `resourceNames`. The endpoint requires no
`get sessions` or `sessions/connect` permission. These modes reject sender tokens.

### Agora mailboxes

Enable [Agora](https://github.com/kelos-dev/agora) to give selected Sessions
MCP tools and deliver incoming messages to their main conversation. This is
off by default. A Session with `spec.agora: {}` requires a configured controller
and successful provisioning before the first native runtime can start.

Choose [bundled Agora](#bundled-agora) to install the service with Kelos.
For an external server, follow these steps.

1. Use a server with [native Session provisioning](https://github.com/kelos-dev/agora/blob/e6af4b11c156eb2ca559b8d063f317f460d75e75/README.md#native-session-provisioning)
   as in Agora `e6af4b11`. The server must support `PUT` and `DELETE` on
   `/v1/kelos/sessions/{uid}`, the mailbox API and `/mcp`.
   Use persistent Agora storage and a stable HTTPS base URL. The server
   certificate must cover the URL's hostname. Redirects are rejected.
   Use one Kelos cluster per provisioning authority.
2. Set the server's `AGORA_KELOS_PROVISIONING_TOKEN` to a dedicated random bearer
   token. Store the same value without a trailing newline in key `token` of a
   Secret in the Kelos controller namespace. Keep this namespace separate from
   workers. This credential grants provisioning and retirement only. Enrollment
   can stay disabled.

   For a private CA, include `ca.crt` in the same Secret. Supply only public
   PEM CA certificates. An empty or malformed bundle prevents controller
   startup. For Agora HTTPS requests, the controller, Session listener and
   MCP tools trust only this bundle. Omit the key to use each image's system
   trust store. Other clients keep their own trust settings.
3. Apply these Helm values with `kelos install -f values.yaml` or the Kelos chart.
   Include your other installation settings.

   ```yaml
   agora:
     enabled: true
     url: https://agora.example.org
     provisioningSecretName: agora-provisioning
   ```

   For a standalone controller use `--agora-url` and supply
   `KELOS_AGORA_PROVISIONING_TOKEN` and optional `KELOS_AGORA_CA_CRT` from
   the Secret. Restart the controller after updating the Secret.
4. Create a [Session](../examples/20-agora-session/) with `Session.spec.agora: {}`,
   or set `SessionSpawner.spec.sessionTemplate.agora: {}` for future Sessions.
   You can also add or remove `spec.agora` on an existing Session. Changing
   the spawner template leaves existing Sessions alone.

**Connecting and disconnecting.** Set `Session.spec.agora: {}` to connect.
Remove the field to disconnect (use `null` in a JSON merge patch). The usual
runtime update interrupts active turns and replaces the Pod. The Session UID
stays the same. A persistent workspace preserves files and chat history.
An `emptyDir` workspace is lost on replacement. Suspended Sessions stay
stopped until resumed. Anyone who can patch the Session, including its own
agent with the managed runtime role, can change this setting. On an enabled
installation that agent can opt itself in or reconnect after an operator
disconnects it. Use an admission policy to restrict who may enable Agora.

On disconnect Kelos clears `status.agoraHandle`. The replacement Pod has no
native Agora tools, listener, instructions or credential mount. The handle
can clear before the outgoing Pod stops. For a running Session, record
`status.podUID` before editing, then wait for a different Pod UID and
`status.phase: Ready`. The outgoing Pod can still have access, and messages
already accepted into the chat queue may run after disconnect.

Disconnecting **does not revoke credentials**. The Session keeps its immutable
Secret, endpoint, cleanup finalizer and mailbox binding. Copies of the token
remain usable. The mailbox can still appear in the directory, receive mail
and contribute to [message counts](#agora-message-counts). Reconnecting uses
the same handle. Pending deliveries can start turns when the listener runs
again, even if they arrived while disconnected.

**Switching from manual Agora.** In the same edit that enables native Agora,
remove the manual AgentConfig reference (such as `agora-session`), any manual
listener and its enrollment volume and mount from `Session.spec.worker`.
Keep unrelated references and mounts. A configured MCP server named `agora`
conflicts with native Agora. OpenCode requires `OPENCODE_CONFIG_CONTENT`
to be unset. Check for independent listeners or provider configuration
installed by setup commands. Kelos does not rewrite manual configuration,
remove stored manual credentials or transfer a manual mailbox or its message
history. Manage that mailbox separately.

The agent container receives its own immutable mailbox Secret with the URL,
a Session token and the optional public `ca.crt`. Only the controller and
Agora need the provisioning token. Updating its Secret leaves existing mailbox
Secrets unchanged, even across Pod restarts. Before rotating the server CA, ensure
existing mailboxes can still verify the certificate chain.

Anyone who can read or mount Secrets in that namespace may be
able to use the mailbox. Isolate workloads by trust level and restrict who
can modify Sessions, their finalizers and Secrets. Directory users can see
the Session namespace, name and UID. To verify `Session.status.agoraHandle`,
match the authenticated `list_agents` entry's `kelos_session` to the Session's
namespace, name and UID. Status alone is insufficient because the runtime
can patch it.

Each Agora message reaches the agent as one `<agora-message>` element in
the prompt, with the sender, participants and up to 32 KiB of the body.
Queued messages can share a prompt. When Kelos shortens the body, it
marks the element with `truncated="true"`. The `read_message` tool returns
the full message.

The XML does not prove who sent a message. Anyone with chat access can
type the same text. A GitHub comment can also supply that text if
`SessionSpawner.spec.sessionTemplate.initialPrompt` includes the comment
body. Treat labels, descriptions and bodies as untrusted.

Messages from other Agora users can start new turns and consume provider
quota without a connected client. During an outage, a new Session waits
with `AgoraProvisioningPending`. When enabling Agora on an existing Session,
Kelos waits for provisioning before applying the updated template. A healthy
Pod stays accessible with its current configuration. Check `status.message`
for delays or a disabled controller. Suspended Sessions stay stopped.
If a recheck fails because Agora is unreachable or rejects the controller
credential, Kelos emits an
`AgoraRecheckFailed` warning and keeps a healthy Pod accessible. Mailbox
tools remain discoverable during an outage. Retry failed calls after recovery.
Messages wait in Agora during suspension. Mail never wakes a Session.
A receipt means the Session accepted the input, with no guarantee that a turn
finished. Rejected submissions are retried. A crash between acceptance and
acknowledgement can deliver a duplicate. Workspace reset, Pod replacement
and suspension preserve the handle and Secret. If the Secret is lost, restore
the original immutable `kelos-agora-<Session UID>` Secret with its owner
reference or delete and recreate the Session. A new UID gets a new mailbox.

Before disabling provisioning, changing the endpoint, downgrading to a version
without Agora support or uninstalling Kelos, stop creating opted-in Sessions.
While the original endpoint and credential still work, delete the opted-in
Sessions and any disconnected Sessions with the `kelos.dev/agora-finalizer`
finalizer.
Only Session deletion retires the mailbox. Retirement permanently prevents
reuse of that UID. If Agora is unavailable or provisioning is
disabled, Kelos scales the workload to zero,
reports `AgoraRetirementFailed` and retries. The controller records the original
URL in `kelos.dev/agora-endpoint`. Preserve this annotation for cleanup.
Restore the original configuration and connectivity to finish.
Disabling provisioning alone does not revoke running mailboxes. Removing
the finalizer manually can leave a usable mailbox and block name reuse.

#### Bundled Agora

The chart can run Agora at `https://kelos-agora.<release-namespace>.svc`
on one Linux amd64 Pod. It exposes only HTTPS and disables registration.
Kelos does not migrate existing mailboxes.

Prepare these resources in the release namespace, separate from workers.
For a fresh installation, install Kelos with Agora off first to create the
namespace.

| Resource | Requirements |
|---|---|
| `agora-data` PVC | Dedicated storage with SQLite file locking and write access for UID/GID 65532. Allow only one writer. |
| `agora-tls` Secret | Serving certificate for the Service DNS name in `tls.crt` and its private key in `tls.key` |
| `agora-provisioning` Secret | Dedicated random bearer token in `token` without a trailing newline. For a private CA, include its public PEM bundle in `ca.crt`. |

Add the following to your installation values and apply them with
`kelos install -f values.yaml` or Helm. Omit `agora.url`.

```yaml
agora:
  enabled: true
  provisioningSecretName: agora-provisioning
  bundled:
    enabled: true
    claimName: agora-data
    tlsSecretName: agora-tls
```

For [Console message counts](#agora-message-counts), omit
`consoleServer.agoraMessageCounts.url` too. The chart configures both services
with the same counts Secret and namespace. Use a separate counts token.

Wait for the `kelos-agora` and controller rollouts, then [create a Session](../examples/20-agora-session/)
with `spec.agora: {}` and check `status.agoraHandle`.

Back up the database before upgrades. Replacing the single Pod briefly
interrupts service. Renew the serving certificate under the same CA so
existing mailboxes still trust it. After rotating a token, restart Agora
and the controller for provisioning or Agora and the Console for counts.

Before switching endpoints, disabling Agora or uninstalling Kelos,
[retire all mailboxes](#agora-mailboxes) while the server is reachable,
including those of disconnected Sessions. Disable counts too. Helm removes
the Deployment and Service when Agora is disabled. With `kelos install`,
delete both `kelos-agora` resources manually after the controller and Console
rollouts.

**Back up the database before uninstalling.** For a cluster-wide install in
`kelos-system`, both `kelos uninstall` and `helm uninstall kelos -n kelos-system`
delete the namespace, including the Agora PVC and Secrets.

### Private Session artifacts

[Configure artifacts](../internal/manifests/charts/kelos/README.md#private-session-artifacts)
once to allow every Session in the selected namespace to publish up to
**eight self-contained HTML pages**. Publishing is off by default. When
enabled, processes in each Session can create or replace that Session's
pages. Each page starts private. Its `/artifacts/{id}/` link always requires
Console sign-in and chat access to the owning Session.

With a **shared Console token**, everyone who signs in has the same
permissions. All token holders can view, share and remove pages across
the configured namespace. Keep the token out of links. With **GitHub or
OIDC**, sharing, stopping sharing and removing pages require permission
to patch the owning Session in addition to chat access.

Choose **Artifacts** in the chat header or the Session's **…** menu.
The badge shows the number of pages when there are any. In **Graph**,
select a Session and choose **Artifacts** to see the same list without
opening chat or resuming the Session. Choose **Refresh** to check for
new pages. Anyone with chat access can **Open** a page or **Copy private link**.

1. Ask the agent to publish a specific file, or run these commands in the
   Session terminal after preparing the files.

   ```sh
   /kelos/bin/kelos-session-runtime artifact publish --name design index.html
   /kelos/bin/kelos-session-runtime artifact publish --name status status.html
   ```

   The name selects a page within this Session. Use 1–32 lowercase letters,
   digits or internal hyphens. Omitting `--name` selects `default`. Each file
   must be a nonempty regular UTF-8 file up to 1 MiB. Inline CSS, JavaScript
   and embedded data images work in the sandbox. Each page gets a fresh
   opaque origin. Separate asset files, external scripts, network fetches,
   forms, popups and service workers are unsupported. Keep credentials and
   personal information out of published pages.
2. The command prints the page's private Console path. Publishing the same name
   atomically replaces just that page and preserves its ID. A different
   name creates a separate page even for the same file. At the eight-page
   limit, updates still work. Remove a page before adding another name.

Concurrent commands in the same Pod wait their turn. A timeout can leave
the outcome unknown. Check the list and reload the page before retrying.
Links survive suspension, workspace reset and Pod replacement. Viewing a
page does not start the Pod.

**Remove** retires a page and both of its links. It leaves the other pages
available and invalidates pending publishes from before removal. A fresh
command can publish the same name again with a new private ID. Deleting
the Session invalidates all links, even if a new Session takes its name.
See [Console authentication and authorization](#console-authentication-and-authorization)
for the effect of RBAC and identity provider changes on existing logins.

#### Share one revision with anyone who has the link

Open the page and review its contents. In **Artifacts**, choose **Share…**
next to that page, confirm **Anyone with the link**, then choose **Copy
shared link**. Anyone who receives or forwards that separate URL can view
this version without signing in. They need network access to the Console.
The link opens only that sandboxed page. The Session runtime receives only
the private link.

**Stop sharing** invalidates the shared URL and leaves the private page
available. Sharing again creates a fresh URL. Publishing different content
under the same name also stops sharing, even if you later restore the
original content. Publishing identical bytes keeps the shared link active.
If a page or its sharing state changes while the dialog is open, refresh
and review it again. Stopping access cannot recall copies already delivered.

#### Links in a Session artifact

Use an HTML anchor with an absolute HTTP or HTTPS address. Clicking the
link or pressing Enter on it opens a new tab and keeps the artifact in
place, subject to your browser's popup settings. No JavaScript or special
target is required.

```html
<a href="https://github.com/kelos-dev/kelos/pull/2023">PR #2023</a>
<a href="https://example.org/guide" target="_blank">Guide</a>
<a href="#details">Jump to details</a>
```

Fragment links stay on the page. Use URL encoding for spaces and omit
credentials. The viewer ignores other protocols and synthetic clicks.
Set the destination before the click. A page can handle a click itself
by calling `preventDefault()` in the link's handler. Avoid
`stopImmediatePropagation()`, which can prevent the viewer from handling
the link. If the artifact reloads itself, refresh the whole viewer to
restore external links.

Only follow links in artifacts you trust. The page controls link labels
and destinations. The new tab gets no opener or referrer from the viewer.

### Console authentication and authorization

The Console chart supports `consoleServer.auth.mode: staticToken` (default),
`oidc`, and `github`. Static-token mode represents one shared user with the Console
ServiceAccount's permissions. OIDC and GitHub modes authenticate individuals through an
OAuth2 Proxy sidecar and check Kubernetes authorization for each API operation
and each new chat or terminal connection. See the
[OIDC setup guide](../internal/manifests/charts/kelos/README.md#console-oidc-authentication)
and [GitHub/GHES setup guide](../internal/manifests/charts/kelos/README.md#console-github-and-ghes-authentication)
for HTTPS, client registration, secrets, identity prefixes, and RoleBindings.

OIDC usernames are the configured prefix followed by the verified OIDC subject.
GitHub usernames are the prefix followed by the GitHub login name, which can
change and be reused by another account. Update User RoleBindings when accounts
are renamed or removed; use OIDC with stable subjects if immutable per-user
identity is required. GitHub groups contain organization names and `org:team-slug`
values. Choose distinct identity prefixes for each provider and GHES instance.
Groups receive their own prefix. The IdP must supply comma-free group identifiers.
Kelos accepts at most 1024 groups, 256 bytes per group, and 65536 bytes (64 KiB)
in the comma-separated group header before prefixing; exceeding these limits
returns 401 without truncating groups. In GitHub mode,
`consoleServer.auth.github.org` restricts sign-in to an organization. Adding
`consoleServer.auth.github.team` restricts sign-in to a single team slug within
that organization; `team` requires `org`. These sign-in restrictions do not
filter RBAC groups or grant permissions.
Only the managed loopback proxy may provide identities. Static tokens and static
cookies cannot authenticate requests in OIDC or GitHub mode.

All permissions below are in the `kelos.dev` API group and the requested
namespace. Named reads and actions are checked against the exact resource name.

| Console operation | Required permissions |
| --- | --- |
| Inventory and relationship graph | `list` each displayed resource kind |
| Admin inventory | `list` each displayed resource kind |
| Admin manifest | `get` the named Workspace, AgentConfig, or WorkerPool |
| Admin create | `create` the resource kind |
| Admin update | `get` and `update` the named resource |
| Admin delete | `delete` the named resource |
| Resource YAML | `get` the resource |
| Task logs | `get tasks` and `get tasks/logs` |
| Run a TaskSpawner manually | `get` the named TaskSpawner and `create tasks` |
| Create a Session from a SessionSpawner | `get` the named SessionSpawner and `create sessions` |
| SessionSpawner creation picker | `list sessionspawners` |
| Suspend a TaskSpawner | `get taskspawners` and `create taskspawners/suspend` |
| Resume a TaskSpawner | `get taskspawners` and `create taskspawners/resume` |
| Session list | `list sessions` |
| [Agora message counts](#agora-message-counts) | `list sessions`, plus `get sessions` and `create sessions/connect` on each named endpoint |
| Session creation options | `list sessions`, `list workspaces`, and `list agentconfigs` |
| Read or clone a Session source | `get sessions` |
| Create a Session | `create sessions` |
| Apply Session YAML | `get sessions`, `patch sessions`, and `create sessions` |
| Mark a result read | `get sessions` and `patch sessions` |
| Set section or display name | `get sessions` and `patch sessions` |
| Mute or unmute Session notifications | `get sessions` and `patch sessions` |
| Delete a Session | `delete sessions` |
| Reset a Session | `get sessions` and `create sessions/reset` |
| Suspend a Session | `get sessions` and `create sessions/suspend` |
| Resume a Session | `get sessions` and `create sessions/resume` |
| Send a message | `create sessions/messages` |
| Chat, terminal connection, or workspace image preview | `get sessions` and `create sessions/connect` |
| Open a private Session artifact link or read its settings | `get sessions` and `create sessions/connect` |
| Share a page, stop sharing or remove a page | `get sessions`, `create sessions/connect` and `patch sessions` |
| Upload an attachment | `get sessions` and `create sessions/attachments` |
| Download an attachment | `get sessions` and `get sessions/attachments` |

Membership administration uses the `rbac.authorization.k8s.io` API group in the
active namespace:

| Console operation | Required permissions |
| --- | --- |
| List members and namespace group grants | `list rolebindings` |
| Add a member | `list` and `create rolebindings`, plus `bind clusterroles` (or `bind roles` with a namespace list) for the selected `kelos-console-user` or `kelos-console-admin` role |
| Change a member's role | Add-member permissions plus `delete` each Console-managed RoleBinding for that member |
| Remove direct membership | `list rolebindings`, plus `delete` each Console-managed RoleBinding for that member |

Only the two Console roles can be assigned. By default the Console ServiceAccount
needs `list namespaces` for the namespace picker. With a nonempty `watchNamespaces`
list, the picker uses only those names and authorization uses LocalSubjectAccessReview
in each namespace. Both modes filter the results by the user's resource permissions.

The slash-separated permissions are authorization subresources; they are not
served CRD endpoints. TaskSpawner suspend/resume permissions do not grant general
TaskSpawner editing. Human users do not need `pods/log` or `pods/exec`.
`sessions/connect` grants full interactive access: retained conversations,
prompts, tool activity, input responses, pending messages, goals, direct shell
commands, attachment metadata, workspace changes, and terminal access. It does
not provide read-only chat or command-level restrictions. Shell access also
permits reading files and mounted credentials in the Session container.

Inventory omits resource kinds the caller cannot list and relationships to or
from those kinds. If no kind is allowed, the request returns 403. Reading an
allowed resource's YAML can still expose references stored in that resource;
RBAC does not redact individual fields. Creation options require all three
list permissions in the table.

YAML apply requires all three permissions even when updating an existing
Session, because apply can also create a missing resource. General Session
patch permission permits editing spec and metadata, including suspend/reset
requests and `Session.spec.worker.podOverrides.serviceAccountName`. Dedicated
lifecycle permissions do not constrain a caller who also has general Session
patch/update permissions. Session creation/editing remains subject to the
cluster's workload admission policies; Console RBAC is not workload sandboxing.

Invalid authentication returns 401; an authorization denial returns 403.
Authorization transport or evaluation errors return 503 and prevent the
operation. Kelos does not cache authorization decisions. RoleBinding changes
affect subsequent requests once observed by Kubernetes authorization. An
established WebSocket retains access for its connection lifetime; reconnects
are checked again. IdP disablement and group changes also depend on the proxy
session's refresh/expiry behavior. Proxy cookies expire after eight hours and
are refreshed after five minutes; refresh can renew their lifetime. The GitHub
provider validates its access token during refresh but does not reload group
membership. Removing a user from a GitHub organization or team does not end
their Console login or update its group identities; activity can keep renewing
the cookie beyond eight hours. A fresh login is required to update groups.
Revoking the user's OAuth grant or access token for the app invalidates that
session on its next request after the five-minute validation interval elapses.
To invalidate all Console logins, rotate the configured cookie secret and
restart all Console server Pods; the proxy reads the cookie secret only at
startup. Token revocation and RBAC changes do not terminate established
WebSockets; restart the Console server Pods to disconnect them. Signing out
clears the proxy session, not necessarily the IdP's SSO session.

State-changing requests and WebSocket upgrades require an `Origin` matching
the configured HTTPS Console origin. Authorization audit events record the
prefixed username, groups, action, decision, namespace, resource, subresource,
and name. They do not include prompts, transcripts, commands, logs, file data,
cookies, or provider credentials. Kubernetes resource operations run as the
Console ServiceAccount, so Kubernetes resource audit entries identify that
ServiceAccount; use Console audit events for the human identity.

### Agora message counts

The optional Console endpoint `GET /api/session-message-counts/{namespace}`
returns a private snapshot of retained Agora deliveries. It accepts no query
parameters or request body. Counts are off by default, even when the Console
and mailbox provisioning are enabled.

Counts use the [existing Console login](#console-authentication-and-authorization).
With `staticToken`, everyone who signs in with the shared token can see the
same counts for the configured namespace. Send-only credentials grant no
access to counts. With OIDC or GitHub, each viewer needs permission to list
Sessions and the same chat access to both sender and recipient (`get sessions`
and `create sessions/connect`). No separate counts role is required.

For example, a response for `team` might contain

```json
{"uids":["uid-a","uid-b"],"pairs":[{"sender":"uid-a","recipient":"uid-b","count":3}]}
```

Here A sent three messages to B and B sent zero to A. **A missing pair means
zero only between two listed UIDs.** Counts involving any other UID are
unknown. Agora matches enabled, controller-provisioned [mailboxes](#agora-mailboxes)
by namespace and Session UID, including idle mailboxes and those retained after
removing `Session.spec.agora`. Deleting Sessions,
manually enrolled mailboxes and unverified handles do not establish coverage.
Each retained message counts once per recipient, including group messages,
replies and acknowledged deliveries. The response contains no message text,
timestamps or receipts.

For an external server, use a version supporting
[`POST /v1/kelos/message-counts`](https://github.com/kelos-dev/agora/blob/363171b7209698c1a69ca132bb8fd812b5eb8f12/README.md#session-message-counts)
as in Agora `363171b7`.
Set `AGORA_MESSAGE_COUNTS_NAMESPACE` to the watched namespace and
`AGORA_MESSAGE_COUNTS_TOKEN` to the counts token. For [bundled Agora](#bundled-agora),
the chart sets both variables. Omit `url` from the values below.

Store a dedicated high-entropy bearer token of printable ASCII characters
without spaces in key `token` of a separate Secret in the Helm release namespace. Anyone with this
token can query private traffic volumes for known UIDs in that namespace.
Keep the release namespace separate from workers and restrict who can read
or mount its Secrets. Never reuse provisioning, mailbox or login credentials.

Add these Helm values to your existing Console configuration.

```yaml
consoleServer:
  agoraMessageCounts:
    enabled: true
    namespace: team
    url: https://agora.example.org
    secretName: agora-counts
```

For external Agora, use the HTTPS base URL of the server that provisions these Sessions.
The Console sends only the namespace and authorized Session UIDs, including
those that Agora may not match. It makes at most one counts request per
snapshot and rejects redirects. For a private CA, set
`consoleServer.agoraMessageCounts.caSecretName` to a Secret with a PEM bundle
in `ca.crt`. You can store `ca.crt` alongside `token` in the dedicated counts
Secret and use its name for both fields. The bundle replaces system roots
for this connection only.
Restart the Console after replacing the token or CA file.

For a standalone Console use `--agora-counts-namespace`, `--agora-counts-url`,
`--agora-counts-token-file` and optionally `--agora-counts-ca-file`.
Only standalone configuration also accepts HTTP on a literal loopback IP.

Request snapshots on demand. Each Console replica allows one snapshot at a
time and at most one start every ten seconds across users (429 when busy).
The request budget is 20 seconds, including up to seven seconds for Agora.
Counts are unavailable for namespaces with more than 200 Sessions (503),
when disabled or outside the configured namespace (404), or if the Agora
request fails (502). Check Console logs for authorization or transport
failures and the upstream HTTP status of rejected requests. Treat errors as
unknown and avoid polling.


## SessionSpawner

A SessionSpawner turns matching GitHub webhooks into durable Session
conversations. Each matching webhook delivery attempts to create one Session from
`spec.sessionTemplate`, using the same event and filter mechanism as a
webhook-driven TaskSpawner.

| Field | Description | Required |
|-------|-------------|----------|
| `spec.when.githubWebhook.events` | GitHub event types to listen for, using the same values as TaskSpawner | Yes |
| `spec.when.githubWebhook.repository` | Repository filter in `owner/repo` format; omit to accept any repository | No |
| `spec.when.githubWebhook.gatewayRef.name` | Bind this source to a [WebhookGateway](#webhookgateway) in the same namespace whose `spec.github` field is set. The per-source webhook server ignores this spawner when the reference is present | No |
| `spec.when.githubWebhook.excludeAuthors` | GitHub senders ignored before filter evaluation | No |
| `spec.when.githubWebhook.excludeFilters` | Reject an event when **any** entry matches (OR across entries; the criteria within one entry are ANDed). Evaluated outside `filters`, so a matching exclusion rejects the event regardless of which `filters` entry would have accepted it. Entries use the same fields as `filters[]`, except that `event` may be omitted and that `filePatterns`, the deprecated `bodyContains`, and `excludeAuthors` / `excludeLabels` / `excludeBodyPatterns` are rejected — a negative criterion inverts inside an exclusion rule, so a rule built from one rejects every event that does *not* match it. Only `action`, `author`, `pullRequestAuthor`, `requestedReviewer`, `requestedTeam`, `branch`, and `tag` are safe in a rule that omits `event`: for those, a value the event does not carry never matches. Every other criterion is evaluated only for the event types that carry it and is otherwise skipped and treated as satisfied, so a rule using one must set `event` (enforced by CEL validation). Scoping to an event type that still does not carry the criterion leaves it satisfied — `draft` under `event: issue_comment` rejects every comment. An entry must set at least one non-empty criterion besides `event`. Max 20 entries | No |
| `spec.when.githubWebhook.filters` | GitHub webhook filters using the same fields and OR semantics as TaskSpawner. Max 50 entries | No |
| `spec.credentials[].name` | Unique name for a credential distributed by this SessionSpawner. The name is recorded in the `kelos.dev/spawner-credential` label on generated Sessions | Yes when `spec.credentials` is set |
| `spec.credentials[].type` | Credential type (`api-key` or `oauth`) | Yes when `spec.credentials` is set |
| `spec.credentials[].secretRef.name` | Secret containing the agent credential | Yes when `spec.credentials` is set |
| `spec.sessionTemplate.worker` | Worker configuration copied to each Session | Yes |
| `spec.sessionTemplate.worker.workspaceRef.name` | Workspace cloned into each Session | Yes |
| `spec.sessionTemplate.agora` | Set to `{}` to provision a separate [Agora mailbox](#agora-mailboxes) for each new Session | No |
| `spec.sessionTemplate.initialBranch` | Go text/template rendered for the Session's initial branch | No |
| `spec.sessionTemplate.initialPrompt` | Go text/template submitted when the created Session starts. Omit to wait for the first user message | No |
| `spec.sessionTemplate.suspend` | Whether each created Session starts suspended (defaults to `false`) | No |
| `spec.sessionTemplate.volumeClaimTemplate` | Persistent workspace for each Session; recommended so conversation history survives Pod replacement | No |
| `spec.sessionTemplate.idlePolicy.suspendAfterSeconds` | Applied to each created Session as `Session.spec.idlePolicy.suspendAfterSeconds`: automatically stop its runtime after this much continuous idleness without changing `Session.spec.suspend`. When deletion is also configured, this value must be less than `deleteAfterSeconds` | No |
| `spec.sessionTemplate.idlePolicy.deleteAfterSeconds` | Applied to each created Session as `Session.spec.idlePolicy.deleteAfterSeconds`: automatically delete the Session once it has been continuously idle for this many seconds, which removes its workspace storage. Omit to never delete; zero deletes as soon as it goes idle. When suspension is also configured, this value must be greater than `suspendAfterSeconds` | No |
| `status.observedGeneration` | Most recent generation observed by the controller | Output |
| `status.totalSessions` | Current number of Sessions associated with this spawner | Output |
| `status.lastSessionName` | Session most recently created or confirmed to exist | Output |
| `status.lastDeliveryTime` | Time of the most recently attempted matching delivery | Output |
| `status.conditions[type=LastDeliverySucceeded]` | Result of the most recent attempted matching delivery; absent until one is attempted | Output |

`initialPrompt` and `initialBranch` support the same GitHub webhook template
values as TaskSpawner `promptTemplate` and `branch`. Templates use strict
missing-key handling; use `{{with index . "Branch"}}{{.}}{{else}}main{{end}}`
when an event may not provide `Branch`.

Webhook-created Session names use the same deterministic naming behavior as webhook-driven
TaskSpawners: the SessionSpawner name, event type, and delivery-ID hash are
combined and then truncated to the Kubernetes 63-character limit. A redelivery
therefore attempts to create the same Session and is treated as already
processed. If a long SessionSpawner name causes the delivery hash to be
truncated, distinct deliveries can resolve to the same name and the later
delivery is also treated as already processed. Use a shorter SessionSpawner
name until [collision-safe truncation](https://github.com/kelos-dev/kelos/issues/1527)
is implemented.
Created Sessions have a `kelos.dev/sessionspawner` label whose value is the
SessionSpawner UID, a `kelos.dev/sessionspawner-name` annotation for the
human-readable name, and a controller owner reference to the SessionSpawner.

The Console supports manual creation from **Sessions → New session → From
spawner**. Select the spawner, optionally enter a **Name**, enter any required
**Template values**, and choose **Create session**. Values must be a YAML or JSON
object. Manual creation provides `ID` (`manual-<random suffix>`), `Title` (`Manual run of
SessionSpawner <name>`), `Kind` (`Manual`), `TriggerType` (`manual`), and
`TriggerTime` (current UTC time in RFC 3339 format); supplied values override
these defaults. Missing values referenced by the template cause an error.
A supplied name is used exactly after trimming surrounding whitespace and must
be a valid Kubernetes resource name: at most 253 characters, using lowercase
letters, numbers, or hyphens, starting and ending with a letter or number.
An existing Session with that name in the namespace causes a conflict; it is not
modified. Leave **Name** blank to use a generated
`<spawner-name>-manual-<random suffix>` name, shortening the spawner prefix when
needed to stay within 63 characters.
These Sessions have the same ownership and credential selection as webhook-created
Sessions and contribute to `status.totalSessions`. They record
`kelos.dev/trigger-type: manual` and `kelos.dev/trigger-time` annotations. Manual
creation leaves `status.lastSessionName`, `status.lastDeliveryTime`, and the
webhook delivery condition unchanged.

When `spec.credentials` is configured, omit
`spec.sessionTemplate.worker.credentials`. Before creating each Session, the
SessionSpawner selects a credential uniformly at random. It copies the selected
credential into the generated Session and records the selection in the
`kelos.dev/spawner-credential` label. The Session keeps that credential for its
lifetime, including after suspension and resume. Assignments are independent,
so a small number of Sessions may not be distributed evenly.

```yaml
spec:
  credentials:
    - name: account-a
      type: oauth
      secretRef:
        name: claude-account-a
    - name: account-b
      type: oauth
      secretRef:
        name: claude-account-b
  sessionTemplate:
    worker:
      type: claude-code
      workspaceRef:
        name: my-workspace
    initialPrompt: "Handle issue #{{.Number}}: {{.Title}}"
```

`spec.credentials` is mutually exclusive with
`spec.sessionTemplate.worker.credentials`.

Before the first matching delivery, the SessionSpawner
`LastDeliverySucceeded` condition is absent. A creation failure returns an
error to the webhook sender so it can retry and sets the condition to `False`
with an actionable reason and message. Successful creation sets it to `True`;
an individual Session's runtime health is reported on that Session.

An `emptyDir` Session remains supported for development, but its conversation
history is lost on Pod replacement. Use
`spec.sessionTemplate.volumeClaimTemplate` for SessionSpawner workflows that
must retain a conversation across Pod recovery.

## WorkerPool

A WorkerPool manages a fleet of persistent worker pods backed by a StatefulSet. Tasks reference a WorkerPool via `spec.workerPoolRef` to execute on pre-warmed infrastructure instead of creating per-task Jobs.

When a pooled Task is cancelled, the worker kills the Task's agent process
tree and repeatedly sweeps for survivors before accepting another Task, so a
cancelled Task's processes do not keep consuming the worker's resources. The
sweep is bounded: if processes still remain after 10 seconds, the worker logs
the remaining count and accepts the next Task anyway, so cleanup is
best-effort rather than guaranteed.

A WorkerPool's Workspace may use either a PAT-style or a GitHub App secret.
WorkerPools do not support the Workspace [restricted checkout](#workspace-restricted-checkout)
fields.
GitHub App credentials are refreshed before they expire, so long-lived workers
keep repository access without restarting (see [Workspace authentication](#workspace-authentication)).

| Field | Description | Required |
|-------|-------------|----------|
| `spec.worker.type` | Agent type | Yes |
| `spec.worker.credentials` | Credentials for the workers | Yes |
| `spec.worker.workspaceRef.name` | Workspace reference | Yes |
| `spec.worker.model` | Default model for workers | No |
| `spec.worker.effort` | Default effort for workers | No |
| `spec.worker.image` | Custom agent image | No |
| `spec.worker.agentConfigRefs[].name` | AgentConfig references | No |
| `spec.worker.podOverrides` | Pod customization for worker pods | No |
| `spec.replicas` | Number of persistent worker pods (defaults to 1) | No |
| `spec.volumeClaimTemplate` | PersistentVolumeClaimSpec for each worker pod's storage | Yes |
| `spec.persistentVolumeClaimRetentionPolicy.whenDeleted` | `Retain` or `Delete`. Whether worker PVCs are deleted when the WorkerPool is deleted (defaults to `Retain`) | No |
| `spec.persistentVolumeClaimRetentionPolicy.whenScaled` | `Retain` or `Delete`. Whether the PVCs of removed worker pods are deleted when `spec.replicas` is reduced (defaults to `Retain`) | No |

## Workspace

| Field | Description | Required |
|-------|-------------|----------|
| `spec.repo` | Git repository URL to clone (HTTPS, git://, or SSH) | Yes |
| `spec.ref` | Branch, tag, or commit SHA to checkout (defaults to repo's default branch) | No |
| `spec.clone.paths` | Repository paths (directories or files, relative to the repository root) to check out. Only these paths are written to disk, and blobs outside them are not downloaded. Entries are matched from the root exactly; root files are not included unless listed. Entries must not start with `/`, end with a space (ignoring a trailing slash), or contain empty, `.` or `..` segments, control characters, or any of `*`, `?`, `[`, `\`. Up to 64 entries of at most 256 characters each (see [Restricted Checkout](#workspace-restricted-checkout) below) | No |
| `spec.clone.gitDir` | `Keep` (default) or `Remove`. `Remove` deletes `.git` after the clone, leaving only the checked-out files, so git commands no longer work in the checkout (it does not keep the token from the agent; see `spec.agentGitHubToken`). `Remove` cannot be combined with `spec.remotes`; a Task with `Task.spec.branch` or a Session with `Session.spec.initialBranch` that uses this Workspace fails | No |
| `spec.clone.branchPolicy` | Which branches the clone fetches. `All` (default) fetches the tip of every branch. `Ref` fetches only `spec.ref`, or the remote's default branch when `spec.ref` is empty. `RefAndDefault` fetches `spec.ref` and the remote's default branch, which is read from the remote rather than assumed; the clone fails if the remote does not report one. With `Ref` and `RefAndDefault`, `origin` is set up to track only the fetched branches, so a plain `git fetch origin` does not pick up others. `Task.spec.branch` and `Session.spec.initialBranch` are still checked out. When the branch exists on `origin`, it is fetched and added to the branches `origin` tracks. Otherwise it is created from the cloned ref and not tracked, because `git fetch` fails on a tracked branch that `origin` does not have. Pushing a branch that was not on `origin` at clone time, including one the agent creates, does not create `origin/<branch>`, so tools that look for it, such as `gh pr create` without `--head`, treat the branch as not pushed. After the first push, run `git remote set-branches --add origin <branch>` and then `git fetch origin <branch>` to track it, or pass `gh pr create --head <branch>`. Omit `--depth` from that fetch: the commits are already local, and `--depth 1` would cut the local branch's history at its tip. To use another branch, run `git remote set-branches --add origin <branch>`, then `git fetch --depth 1 origin <branch>`; without `--depth 1` the fetch can download most of the branch's history. No effect when `spec.ref` is a commit SHA | No |
| `spec.secretRef.name` | Secret containing credentials for git auth and `gh` CLI (see [authentication methods](#workspace-authentication) below) | No |
| `spec.agentGitHubToken` | `Token` (default) gives the agent the Workspace token with its existing permissions. [`ReadOnly`](#read-only-github-app-tokens) requests read access to contents and pull requests. `None` uses the token only to clone and set up the Task or Session branch. The agent receives no token environment variables, token file, or git credential helper from this Workspace. Both `ReadOnly` and `None` are incompatible with `spec.ghproxy` and WorkerPools | No |
| `spec.ghproxy` | Enables the workspace-scoped ghproxy when set to `{}`; omitted or `null` disables it | No |
| `spec.remotes[].name` | Git remote name to add after cloning (must not be `"origin"`) | Yes (per remote) |
| `spec.remotes[].url` | Git remote URL | Yes (per remote) |
| `spec.files[].path` | Relative file path inside the repository (e.g., `CLAUDE.md`) | Yes (per file) |
| `spec.files[].content` | File content to write | Yes (per file) |
| `spec.setupCommand` | Exec-form command run in `/workspace/repo` after the repo is cloned, the ref is checked out, remotes are configured, and files are written, but before the agent process starts. Runs as the agent UID with all injected env vars; a non-zero exit fails the Task. Use `["sh", "-c", "<script>"]` for shell pipelines (see [Setup Command](#workspace-setup-command) below) | No |

Changes to `spec.ref` and `spec.clone.branchPolicy` take effect the next time the repository is cloned: Task Jobs and Sessions without `Session.spec.volumeClaimTemplate` clone on every Pod start, but WorkerPool workers and Sessions with `Session.spec.volumeClaimTemplate` keep the clone already on their volume until that volume is recreated.

Set `spec.ghproxy: {}` only for Workspaces that should run a workspace-scoped ghproxy. Existing Workspaces that need to keep ghproxy after upgrading must add that field; omitting it removes workspace ghproxy resources.

### Workspace Setup Command

Use `spec.setupCommand` to install language dependencies, prime build caches, or run any other prerequisite step that must complete before the agent inspects the codebase. The command follows the same exec-form convention as Kubernetes `container.command` and `lifecycle.postStart.exec.command` — the array is passed directly to `exec` with no shell interpretation.

```yaml
apiVersion: kelos.dev/v1alpha2
kind: Workspace
metadata:
  name: node-app-workspace
spec:
  repo: https://github.com/your-org/your-repo.git
  ref: main
  setupCommand: ["sh", "-c", "npm install && npm run build"]
```

Notes:

- Runs after the repo has been cloned and checked out, additional remotes have been added, and any `spec.files` entries have been written.
- Runs before the agent process starts; if it exits non-zero, the agent never runs and the Task fails.
- Executes in `/workspace/repo` as the agent UID (61100), with access to all built-in Kelos env vars and any `Task.spec.podOverrides.env` entries from the Task that references this Workspace.
- Bundled agent images include [passwordless sudo](agent-image-interface.md#passwordless-sudo) for installing system packages. Use `sudo -n apt-get update && sudo -n apt-get install -y <package>` with compatible Pod security settings and a writable root filesystem.
- The default form is exec-style; for shell pipelines, environment expansion, or multi-step scripts, wrap the command with `["sh", "-c", "<script>"]`.

Agent configuration can use the same conventional paths in Tasks and Sessions:
`~/.claude` and `~/.claude.json` for Claude Code, `~/.codex` for Codex,
`~/.copilot` for GitHub Copilot, and
`~/.config/opencode` and `~/.local/share/opencode` for OpenCode. In Sessions,
these paths link to the Session workspace before setup runs. Configuration and
conversation state survive Pod replacement when the Session uses a persistent
volume. Setup commands should edit files within these directories rather than
replace the directory links themselves.
`Session.spec.worker.podOverrides.volumeMounts` must not target these paths or
their children; setup fails before modifying the paths if it finds such a
mount. Mount configuration elsewhere and copy it into these paths from the
setup command instead. The bundled Codex Session entrypoint regenerates
`config.toml` before setup, so apply custom Codex settings in the setup command.
Sessions require a writable `HOME` for these links. When using a read-only root
filesystem, provide a writable volume at `HOME` or one of its ancestors.

### Workspace Restricted Checkout

Use `spec.clone.paths`, `spec.clone.gitDir: Remove`, and `spec.agentGitHubToken: None` together to give an agent part of a private repository that it cannot widen to the rest:

```yaml
apiVersion: kelos.dev/v1alpha2
kind: Workspace
metadata:
  name: docs-only
spec:
  repo: https://github.com/your-org/your-repo.git
  ref: main
  secretRef:
    name: github-app-creds
  clone:
    paths:
      - docs
      - api/openapi.yaml
    gitDir: Remove
  agentGitHubToken: None
```

Notes:

- `spec.clone.paths` alone limits what is written to disk, but `.git` still records every path in the commit, so git in the agent container can fetch the rest (for example with `git sparse-checkout disable`) when it has credentials or the repository is public. Set `spec.clone.gitDir: Remove` to remove that route.
- With `spec.clone.gitDir: Remove`, git commands no longer work in the checkout. This does not keep the token from the agent: with `spec.agentGitHubToken` set to `Token` or `ReadOnly`, the agent can still clone the full repository elsewhere, so set `spec.agentGitHubToken: None` as well. `spec.remotes`, `Task.spec.branch`, and `Session.spec.initialBranch` need `.git` and are rejected: the Workspace is not admitted with `remotes`, and a Task or Session with a branch fails with a message naming the conflict.
- `spec.agentGitHubToken: None` keeps the `spec.secretRef` token out of the agent container. Kelos still uses the token to clone and to set up the Task or Session branch. The Workspace is not admitted with `spec.ghproxy`, because the workspace ghproxy is reachable from agent pods and forwards their requests with the token. Apart from that, `None` does not restrict the agent's network access, and it does not cover what you add yourself: an environment variable or volume mount in `Task.spec.podOverrides` that references the token Secret still reaches the agent.
- `spec.files` are still written after the checkout, so they can add files outside `spec.clone.paths`.
- Sessions with `Session.spec.volumeClaimTemplate` do not support `spec.clone.paths` or `spec.clone.gitDir: Remove`: a persistent workspace keeps the checkout it was created with, so a restriction added later could not take effect. Such a Session fails with a message naming the conflict, and if its Pod is already running, Kelos scales it down and keeps the volume. The Session starts again once the Workspace no longer sets these fields. Sessions without persistent storage clone again whenever their Pod starts and support both. `spec.agentGitHubToken: None` works with either.
- WorkerPools do not support `spec.clone.paths`, `spec.clone.gitDir: Remove`, or `spec.agentGitHubToken` set to `None` or `ReadOnly`. A WorkerPool that references such a Workspace is not reconciled. Kelos sets `WorkerPool.status.phase` to `Failed`, names the conflict in `WorkerPool.status.message`, and records an `UnsupportedWorkspace` Warning event. Existing worker pods are left in place, but Tasks sent to the pool fail without being assigned to a worker.

### Workspace Authentication

The workspace secret referenced by `spec.secretRef.name` supports two authentication methods:

**Personal Access Token (PAT):**

The secret contains a single key:

| Key | Description |
|-----|-------------|
| `GITHUB_TOKEN` | Personal access token for HTTPS git authentication and the GitHub `gh` CLI |

```bash
kubectl create secret generic github-token \
  --from-literal=GITHUB_TOKEN=<your-pat>
```

For repositories that require a username with PAT authentication, include the
username in `spec.repo` and store the PAT in the Secret's `GITHUB_TOKEN` key:

```yaml
spec:
  repo: https://username@bitbucket.example/scm/team/repo.git
  secretRef:
    name: github-token
```

Kelos preserves a username included in the repository URL. When the URL omits
the username, Kelos uses `x-access-token`, which is compatible with GitHub PATs
and GitHub App installation tokens.

**GitHub App (recommended for production/org use):**

The secret contains three keys. Kelos exchanges them for a short-lived
installation token:

| Key | Description |
|-----|-------------|
| `appID` | GitHub App ID |
| `installationID` | GitHub App installation ID for the target organization |
| `privateKey` | PEM-encoded RSA private key (PKCS1 or PKCS8) |

```bash
kubectl create secret generic github-app-creds \
  --from-literal=appID=12345 \
  --from-literal=installationID=67890 \
  --from-file=privateKey=my-app.private-key.pem
```

GitHub Apps are preferred over PATs for production use because they offer fine-grained permissions, higher rate limits, no dependency on a specific user account, and automatically expiring tokens.

Kelos refreshes the installation token before it expires. Tasks and WorkerPools
use the refreshed token without a Pod restart. Custom agent images must follow
the token-handling requirements in the [Agent Image Interface](agent-image-interface.md#github-token-freshness)
to receive refreshed credentials during long-running work.

#### Read-only GitHub App tokens

Set `Workspace.spec.agentGitHubToken: ReadOnly` to let Tasks and Sessions
clone repositories and read pull requests without granting write access.

```yaml
apiVersion: kelos.dev/v1alpha2
kind: Workspace
metadata:
  name: read-only-workspace
spec:
  repo: https://github.com/example/repo.git
  secretRef:
    name: github-app-creds
  agentGitHubToken: ReadOnly
```

The GitHub App installation must grant at least read access to both
`contents` and `pull_requests`. Kelos requests only those two read permissions.
A PAT cannot be used with this mode. The token can still read other repositories
available to the installation. This setting leaves TaskSpawner reporting and
credentials supplied separately to the agent unchanged.

When you switch to `ReadOnly`, Kelos replaces the GitHub App token on
reconciliation. Running Tasks continue and Sessions drain before replacing
their Pods. Previously issued tokens, including copies in environment
variables, can remain valid until they expire (up to one hour). Restart
Tasks that already use a PAT to pick up GitHub App credentials.

Switching from `ReadOnly` to `Token` restores the GitHub App installation's
full permissions on reconciliation. Running Tasks can gain write access
without restarting, and Sessions can gain it before their Pods finish draining.

## AgentConfig

| Field | Description | Required |
|-------|-------------|----------|
| `spec.agentsMD` | Agent instructions written to the agent's user-level instructions file, additive with repo files. The destination depends on the agent type: `~/.claude/CLAUDE.md` (Claude Code), `~/.gemini/GEMINI.md` (Gemini), `~/.codex/AGENTS.md` (Codex), `~/.config/opencode/AGENTS.md` (OpenCode), `~/.cursor/AGENTS.md` (Cursor), `~/.copilot/copilot-instructions.md` (GitHub Copilot) | No |
| `spec.plugins[].name` | Plugin name (used as directory name and namespace) | Yes (per plugin) |
| `spec.plugins[].skills[].name` | Skill name (becomes `skills/<name>/SKILL.md`) | Yes (per skill) |
| `spec.plugins[].skills[].content` | Skill content (markdown with frontmatter) | Yes (per skill) |
| `spec.plugins[].skills[].files` | Supporting text files written alongside the skill's `SKILL.md` | No |
| `spec.plugins[].skills[].files[].path` | Relative path inside the skill directory, using forward slashes (e.g., `references/checklist.md`), 1–4096 characters. Absolute paths, backslashes, empty segments, `.` or `..` segments, and duplicate paths within a skill are rejected on create/update. When consumed, each component is limited to 255 bytes and the full projected path `<plugin>/skills/<skill>/<path>` to 4096 bytes. Conflicts with `SKILL.md`, file/directory conflicts, and duplicate destinations across combined configs are also rejected when consumed | Yes (per file) |
| `spec.plugins[].skills[].files[].content` | UTF-8 file content, preserved verbatim | Yes (per file) |
| `spec.plugins[].skills[].files[].executable` | Write the file with mode `0755` instead of `0644`. Defaults to `false` | No |
| `spec.plugins[].agents[].name` | Agent name (becomes `agents/<name>.md`) | Yes (per agent) |
| `spec.plugins[].agents[].content` | Agent content (markdown with frontmatter) | Yes (per agent) |
| `spec.skills[].source` | skills.sh package in `owner/repo` format for github.com (e.g., `vercel-labs/agent-skills`) or a full HTTPS git URL for private/GitHub Enterprise Server repositories (e.g., `https://ghe.example.com/org/private-skills.git`). Installed skills are exposed to the agent as a plugin named `skills-sh`; when `AgentConfig.spec.skills` is set, that name is reserved and must not be used in `AgentConfig.spec.plugins[].name` | Yes (per skill) |
| `spec.skills[].skill` | Specific skill name from the package (installs all if omitted) | No |
| `spec.skills[].secretRef.name` | Secret in the Task namespace containing a `GITHUB_TOKEN` key for HTTPS token auth when installing private skills.sh packages. Missing Secrets, missing `GITHUB_TOKEN`, or empty tokens fail the Task before Job creation. SSH deploy keys are not supported by this field | No |
| `spec.skills[].optional` | Log an installation failure for this package and continue installing the remaining packages instead of failing the Task. The init-container log names the failed package. Defaults to `false`, which keeps installation fail-fast. `AgentConfig.spec.skills[].secretRef` validation is not affected: a missing Secret, missing `GITHUB_TOKEN`, or empty token still fails the Task before Job creation | No |
| `spec.mcpServers[].name` | MCP server name (used as key in agent config) | Yes (per server) |
| `spec.mcpServers[].type` | Transport type: `stdio`, `http`, or `sse` | Yes (per server) |
| `spec.mcpServers[].command` | Executable to run (stdio only) | No |
| `spec.mcpServers[].args` | Command-line arguments (stdio only) | No |
| `spec.mcpServers[].url` | Server endpoint (http/sse only) | No |
| `spec.mcpServers[].headers` | HTTP headers (http/sse only) | No |
| `spec.mcpServers[].headersFrom.secretRef.name` | Secret whose data keys become HTTP header names and values (http/sse only). Values from `headersFrom` override `headers` on key conflicts | No |
| `spec.mcpServers[].env` | Environment variables for the server process (stdio only), as an array of Kubernetes `EnvVar` objects. Literal entries use `name` and `value` | No |
| `spec.mcpServers[].env[].valueFrom.secretKeyRef` | Secret key reference for an MCP env value. Set `name` and `key`; when `optional: true`, a missing Secret or key omits the variable instead of failing the Task | No |
| `spec.mcpServers[].env[].valueFrom.configMapKeyRef` | ConfigMap key reference for an MCP env value. Set `name` and `key`; when `optional: true`, a missing ConfigMap or key omits the variable instead of failing the Task | No |
| `spec.mcpServers[].env[].valueFrom` | Only `secretKeyRef` and `configMapKeyRef` are supported for MCP server env. Other Kubernetes `EnvVarSource` variants are rejected when a Task consumes the AgentConfig | No |
| `spec.mcpServers[].envFrom.secretRef.name` | Secret whose data keys become stdio MCP environment variable names and values. Values from `envFrom` override inline `env` on key conflicts | No |
| `spec.mcpServers[].alwaysLoad` | When `true`, Claude Code loads this server's tools at session start instead of deferring them behind tool search. Only Claude Code acts on it | No |

### Authenticated HTTP MCP servers

Use `headersFrom.secretRef.name` to pass the contents of a dedicated Secret as
HTTP headers. For bearer authentication, store `Bearer TOKEN` under the
`Authorization` key. Reference that Secret when creating the AgentConfig.

```bash
kelos create agentconfig remote \
  --mcp 'remote={"type":"http","url":"https://example.com/mcp","headersFrom":{"secretRef":{"name":"remote-headers"}}}'
```

Reference the AgentConfig in `Task.spec.worker.agentConfigRefs` or
`Session.spec.worker.agentConfigRefs`. Keep the Secret in the worker's namespace.

For a stdio server that registers a separate mailbox for each Session, see
the [Agora MCP example](../examples/19-agora-mcp/).

### Bundling a skill directory

Inline skills can include reference documents, scripts, and templates using
`spec.plugins[].skills[].files`. Paths are relative to that skill's directory,
so `SKILL.md` can refer to `references/checklist.md` or `scripts/check.sh`.

To bundle a local directory into an AgentConfig manifest:

```bash
kelos create agentconfig reviewer \
  --skill review=@./skills/review \
  --dry-run > reviewer.yaml
kubectl apply --server-side -f reviewer.yaml
```

The directory must contain a root `SKILL.md`. Kelos recursively includes all
regular UTF-8 text files, including hidden files, preserves their content and
relative paths, and sets `executable: true` for supporting files with any execute
bit set. The directory argument may be a symbolic link. Symbolic links within
the directory and non-UTF-8 files are rejected. The generated manifest contains
the files; the directory is not needed when a Task consumes the config.
The existing `name=content` and `name=@file` forms still define only `SKILL.md`.

All inline plugin content combined, including supporting files and agents, must
fit within a 900 KiB budget per consumer. For larger bundles or binary assets,
use Git-backed packages through `AgentConfig.spec.skills`.

Use server-side apply or `kubectl create` for large bundles. Client-side
`kubectl apply` copies the manifest into a last-applied annotation, which is
subject to Kubernetes' 256 KiB total annotation limit.

Supporting files are available through `kelos.dev/v1alpha2`.

## TaskSpawner

| Field | Description | Required |
|-------|-------------|----------|
| `spec.taskTemplate.workspaceRef.name` | Workspace resource (repo URL, auth, and clone target for spawned Tasks) | Yes (when using `githubIssues`, `githubPullRequests`, `githubWebhook`, `linearWebhook`, or `webhook`) |
| `spec.when.githubIssues.repo` | Override repository to poll for issues (in `owner/repo` format or full URL); defaults to workspace repo URL | No |
| `spec.when.githubIssues.labels` | Filter issues by labels | No |
| `spec.when.githubIssues.excludeLabels` | Exclude issues with these labels | No |
| `spec.when.githubIssues.state` | Filter by state: `open`, `closed`, `all` (default: `open`) | No |
| `spec.when.githubIssues.types` | Filter by type: `issues`, `pulls` (default: `issues`) | No |
| `spec.when.githubIssues.commentPolicy.triggerComment` | Requires a matching command in the issue body or comments to include the issue | No |
| `spec.when.githubIssues.commentPolicy.excludeComments` | Blocks items whose most recent matching command is an exclude comment | No |
| `spec.when.githubIssues.commentPolicy.allowedUsers` | Restrict comment control to specific GitHub usernames | No |
| `spec.when.githubIssues.commentPolicy.allowedTeams` | Restrict comment control to specific GitHub teams in `org/team-slug` format | No |
| `spec.when.githubIssues.commentPolicy.minimumPermission` | Minimum repo permission required for comment control: `read`, `triage`, `write`, `maintain`, or `admin` | No |
| `spec.when.githubIssues.assignee` | Filter by assignee username; use `"*"` for any assignee or `"none"` for unassigned | No |
| `spec.when.githubIssues.author` | Filter by issue author username | No |
| `spec.when.githubIssues.excludeAuthors` | Exclude issues created by any of these usernames (client-side) | No |
| `spec.when.githubIssues.priorityLabels` | Priority-order labels for task selection when `maxConcurrency` is set; index 0 is highest priority | No |
| `spec.when.githubIssues.reporting.enabled` | **Deprecated:** use `reporting.comments`. Posts status comments back to the GitHub issue using `PerTask` mode | No |
| `spec.when.githubIssues.reporting.comments.mode` | Enables status comments back to the GitHub issue. `PerTask` (default) creates one comment for each Task; `Sticky` maintains one comment per TaskSpawner and issue across Tasks | No |
| `spec.when.githubIssues.pollInterval` | Per-source poll interval (e.g., `"30s"`, `"5m"`). Defaults to `5m` when omitted | No |
| `spec.when.githubPullRequests.repo` | Override repository to poll for PRs (in `owner/repo` format or full URL); defaults to workspace repo URL | No |
| `spec.when.githubPullRequests.labels` | Filter pull requests by labels | No |
| `spec.when.githubPullRequests.excludeLabels` | Exclude pull requests with these labels | No |
| `spec.when.githubPullRequests.state` | Filter by state: `open`, `closed`, `all` (default: `open`) | No |
| `spec.when.githubPullRequests.reviewState` | Filter by aggregated review state: `approved`, `changes_requested`, `any` (default: `any`) | No |
| `spec.when.githubPullRequests.commentPolicy.triggerComment` | Requires a matching command in the PR body or comments to include the PR | No |
| `spec.when.githubPullRequests.commentPolicy.excludeComments` | Blocks PRs whose most recent matching command is an exclude comment | No |
| `spec.when.githubPullRequests.commentPolicy.allowedUsers` | Restrict comment control to specific GitHub usernames | No |
| `spec.when.githubPullRequests.commentPolicy.allowedTeams` | Restrict comment control to specific GitHub teams in `org/team-slug` format | No |
| `spec.when.githubPullRequests.commentPolicy.minimumPermission` | Minimum repo permission required for comment control: `read`, `triage`, `write`, `maintain`, or `admin` | No |
| `spec.when.githubPullRequests.author` | Filter by PR author username | No |
| `spec.when.githubPullRequests.excludeAuthors` | Exclude PRs **opened by** any of these usernames (client-side). Note this matches the PR author, whereas `githubWebhook.excludeAuthors` matches the event sender | No |
| `spec.when.githubPullRequests.draft` | Filter by draft state | No |
| `spec.when.githubPullRequests.priorityLabels` | Priority-order labels for task selection when `maxConcurrency` is set; index 0 is highest priority | No |
| `spec.when.githubPullRequests.reporting.enabled` | **Deprecated:** use `reporting.comments`. Posts status comments back to the GitHub pull request using `PerTask` mode | No |
| `spec.when.githubPullRequests.reporting.comments.mode` | Enables status comments back to the GitHub pull request. `PerTask` (default) creates one comment for each Task; `Sticky` maintains one comment per TaskSpawner and pull request across Tasks | No |
| `spec.when.githubPullRequests.reporting.checks.name` | Creates a GitHub Check Run for each PR task, enabling branch protection and merge queue integration. Sets the Check Run name (defaults to `"Kelos: <taskspawner-name>"`, max 100 chars). The token used by the workspace must have `checks:write` permission. Not supported on `githubIssues` (rejected by CEL validation). | No |
| `spec.when.githubPullRequests.filePatterns.include` | Doublestar globs for changed files to include after `exclude` patterns are removed. When omitted, any remaining changed file passes | No |
| `spec.when.githubPullRequests.filePatterns.exclude` | Doublestar globs for changed files to remove before include matching. A PR with no remaining changed files is skipped | No |
| `spec.when.githubPullRequests.pollInterval` | Per-source poll interval (e.g., `"30s"`, `"5m"`). Defaults to `5m` when omitted | No |
| `spec.when.githubWebhook.events` | GitHub event types to listen for (e.g., `"issues"`, `"pull_request"`, `"push"`, `"issue_comment"`) | Yes (when using githubWebhook) |
| `spec.when.githubWebhook.repository` | Restrict webhooks to a specific repository (`owner/repo` format); if empty, webhooks from any repository are accepted | No |
| `spec.when.githubWebhook.excludeAuthors` | Exclude webhook events **sent by** any of these usernames; applied before filter evaluation. Matches the event sender, not the pull request author — unlike the same-named field on `githubIssues` and `githubPullRequests`. Use an `excludeFilters` rule with `pullRequestAuthor` for the latter | No |
| `spec.when.githubWebhook.excludeFilters` | Reject an event when **any** entry matches (OR across entries; the criteria within one entry are ANDed). Evaluated outside `filters`, so a matching exclusion rejects the event regardless of which `filters` entry would have accepted it. Entries use the same fields as `filters[]`, except that `event` may be omitted and that `filePatterns`, the deprecated `bodyContains`, and `excludeAuthors` / `excludeLabels` / `excludeBodyPatterns` are rejected — a negative criterion inverts inside an exclusion rule, so a rule built from one rejects every event that does *not* match it. Only `action`, `author`, `pullRequestAuthor`, `requestedReviewer`, `requestedTeam`, `branch`, and `tag` are safe in a rule that omits `event`: for those, a value the event does not carry never matches. Every other criterion is evaluated only for the event types that carry it and is otherwise skipped and treated as satisfied, so a rule using one must set `event` (enforced by CEL validation). Scoping to an event type that still does not carry the criterion leaves it satisfied — `draft` under `event: issue_comment` rejects every comment. An entry must set at least one non-empty criterion besides `event`. Max 20 entries | No |
| `spec.when.githubWebhook.excludeFilters[].pullRequestAuthor` | Match the username that **opened the pull request** the event is about, rather than the sender. Available on pull-request-bearing events, including `pull_request`, `pull_request_target`, `pull_request_review`, `pull_request_review_comment`, `pull_request_review_thread`, and `issue_comment` on a pull request; events carrying no pull-request author (`push`, `issues`, `create`, `release`, `check_run`) never match it. Matching is exact and case-sensitive. Max 64 characters | No |
| `spec.when.githubWebhook.filters` | Accepting filters; an event matches when **any** entry for its event type matches (OR semantics). Every entry must set `event`. Max 50 entries | No |
| `spec.when.githubWebhook.filters[].event` | GitHub event type this filter applies to | Yes (per filter) |
| `spec.when.githubWebhook.filters[].action` | Filter by webhook action (e.g., `"opened"`, `"created"`, `"submitted"`) | No |
| `spec.when.githubWebhook.filters[].labels` | Require the issue/PR to have all of these labels | No |
| `spec.when.githubWebhook.filters[].excludeLabels` | Exclude issues/PRs with any of these labels | No |
| `spec.when.githubWebhook.filters[].state` | Filter by issue/PR state (`"open"`, `"closed"`) | No |
| `spec.when.githubWebhook.filters[].branch` | Filter push and create (ref_type=branch) events by branch name (exact match or glob) | No |
| `spec.when.githubWebhook.filters[].tag` | Filter create (ref_type=tag) and release events by tag name (exact match or glob) | No |
| `spec.when.githubWebhook.filters[].conclusion` | Filter `check_run` events by the check run's conclusion. One of `success`, `failure`, `cancelled`, `timed_out`, `action_required`, `neutral`, `skipped`, `stale`. Ignored for other events | No |
| `spec.when.githubWebhook.filters[].checkName` | Filter `check_run` events by the check run's name (exact match or glob, e.g. `"lint"`, `"build-*"`). Ignored for other events | No |
| `spec.when.githubWebhook.filters[].draft` | Filter PRs by draft status | No |
| `spec.when.githubWebhook.filters[].author` | Filter by the event sender's username | No |
| `spec.when.githubWebhook.filters[].pullRequestAuthor` | Filter by the username that opened the pull request the event is about, using the same semantics and event coverage as `excludeFilters[].pullRequestAuthor` | No |
| `spec.when.githubWebhook.filters[].requestedReviewer` | Filter by `requested_reviewer.login` in the webhook payload. Matching is exact and case-sensitive; events without a requested reviewer, including team review requests, never match. Available on `pull_request` and `pull_request_target` events with action `review_requested` or `review_request_removed`. Set `action: review_requested` to match only new review requests. Max 64 characters. Also supported in `excludeFilters[]` without `event` | No |
| `spec.when.githubWebhook.filters[].requestedTeam` | Exact, case-sensitive match against the top-level `requested_team.slug` on `pull_request` and `pull_request_target` events. Set `action: review_requested` for new requests or `action: review_request_removed` for removals. Max 255 characters. Also supported in `excludeFilters[]` without `event` | No |
| `spec.when.githubWebhook.filters[].excludeAuthors` | Exclude events sent by any of these usernames | No |
| `spec.when.githubWebhook.filters[].filePatterns.include` | Doublestar globs for changed files to include after `exclude` patterns are removed. Applies to `push` and `pull_request` webhook filters | No |
| `spec.when.githubWebhook.filters[].filePatterns.exclude` | Doublestar globs for changed files to remove before include matching. Events with no remaining changed files are skipped | No |
| `spec.when.githubWebhook.filters[].bodyContains` | **Deprecated.** Filter by case-sensitive substring match on the comment/review body. Use `bodyPattern` instead | No |
| `spec.when.githubWebhook.filters[].bodyPattern` | Require the comment/review body to match a Go re2 regular expression. When combined with `excludeBodyPatterns`, the body must match this pattern AND not match any exclude entry | No |
| `spec.when.githubWebhook.filters[].excludeBodyPatterns` | Exclude events whose comment/review body matches any of these Go re2 regular expressions (OR semantics) | No |
| `spec.when.githubWebhook.filters[].commentOn` | Scope `issue_comment` events to comments posted on a specific subject: `"Issue"` matches plain issues, `"PullRequest"` matches pull requests. Empty matches both. Ignored for other events | No |
| `spec.when.githubWebhook.reporting.enabled` | **Deprecated:** use `reporting.comments`. Posts status comments back to the originating issue or PR using `PerTask` mode | No |
| `spec.when.githubWebhook.reporting.comments.mode` | Enables status comments back to the originating issue or PR. `PerTask` (default) creates one comment for each Task; `Sticky` maintains one comment per TaskSpawner and originating issue or PR across Tasks | No |
| `spec.when.githubWebhook.reporting.checks.name` | Creates a GitHub Check Run for tasks spawned by PR-related webhook events, enabling branch protection and merge queue integration. Sets the Check Run name (defaults to `"Kelos: <taskspawner-name>"`, max 100 chars). The token used by the workspace must have `checks:write` permission. Requires `events` to include at least one of `pull_request`, `pull_request_review`, `pull_request_review_comment`, or `pull_request_target`; alternatively, `events` may include `issue_comment` when at least one filter applies to that event and every `issue_comment` filter sets `commentOn: PullRequest` (enforced by CEL validation). | No |
| `spec.when.githubWebhook.gatewayRef.name` | Bind this source to a [WebhookGateway](#webhookgateway) in the same namespace whose `spec.github` field is set. The per-source webhook server ignores this spawner when the reference is present | No |
| `spec.when.linearWebhook.types` | Linear resource types to listen for (e.g., `"Issue"`, `"Comment"`) | Yes (when using linearWebhook) |
| `spec.when.linearWebhook.filters[].type` | Scope filter to a specific resource type | No |
| `spec.when.linearWebhook.filters[].action` | Filter by webhook action: `create`, `update`, or `remove` | No |
| `spec.when.linearWebhook.filters[].states` | Filter by workflow state names (e.g., `"Todo"`, `"In Progress"`) | No |
| `spec.when.linearWebhook.filters[].labels` | Require the issue to have all of these labels | No |
| `spec.when.linearWebhook.filters[].excludeLabels` | Exclude issues with any of these labels | No |
| `spec.when.linearWebhook.gatewayRef.name` | Bind this source to a [WebhookGateway](#webhookgateway) in the same namespace whose `spec.linear` field is set. The per-source webhook server ignores this spawner when the reference is present | No |
| `spec.when.slack.channels` | Restrict which Slack channels the bot listens in (channel IDs like `"C0123456789"`); when empty, listens in all invited channels | No |
| `spec.when.slack.excludeFilters` | Exclusion rules; a Slack event is rejected when **any** entry matches (OR across entries; the criteria within one entry are ANDed). Evaluated before `channels`, `triggers`, and `excludePatterns`, so a matching trigger cannot override an exclusion, and — unlike `excludePatterns` — it also applies to slash commands. A criterion the event does not carry never matches. Each entry must set at least one non-empty criterion. Filters after delivery, like `channels` — the bot stays in the channel. Max 20 entries | No |
| `spec.when.slack.excludeFilters[].channels` | Match events posted in any of the given channel IDs. Exclusion wins over the `channels` allowlist, so a channel listed here is rejected even when `channels` is empty (all channels) or names the same channel. Direct-message IDs (`"D0123456789"`) are accepted here even though `channels` does not accept them, so a catch-all spawner can be kept out of DMs. Max 64 entries, no duplicates | No |
| `spec.when.slack.botMessagePolicy` | Controls whether bot-originated messages can trigger this spawner: `None` (default) rejects all bot messages, `All` allows all including self, `OthersOnly` allows other bots but rejects the bot's own output to prevent self-trigger loops | No |
| `spec.when.slack.triggers` | What fires the spawner: each entry is a pattern trigger (`pattern`, optionally `mentionOptional`) or a reaction trigger (`reaction`). Multiple triggers use OR semantics. When `triggers` is empty, every bot mention fires. When every trigger is a reaction trigger, bot mentions and slash commands do not fire the spawner, so adding any non-reaction trigger also makes the spawner fire on slash commands again. To fire on reactions and on every bot mention, add an empty trigger `{}` beside the reaction triggers. Max 8 entries | No |
| `spec.when.slack.triggers[].pattern` | RE2 regex matched against message text (unanchored); leading `<@USER_ID>` mentions are stripped before matching; bot mention required unless `mentionOptional` is set | No |
| `spec.when.slack.triggers[].mentionOptional` | When `true`, fire on pattern match alone without requiring a bot @-mention | No |
| `spec.when.slack.triggers[].reaction` | Fire when someone adds an emoji reaction to a message, instead of on a posted message. Cannot be combined with `pattern` or `mentionOptional`; use `reaction.messagePattern` to match the reacted-to message. `channels` and `excludeFilters` apply as they do to messages, and `reaction.messagePattern` and `excludePatterns` are matched against the reacted-to message's text. For a bot message with Block Kit blocks, they are matched against the blocks' text instead: headings, paragraphs, context text, quotes, code, list items (as `- item` or `1. item`) and table rows (cells joined by ` | `), one per line. A bot message with a block type Kelos does not read, such as buttons, is matched against its text field. `botMessagePolicy` does not apply: reactions added by other bots fire the trigger, and only reactions the bot adds itself are ignored. Reactions on anything other than a message are ignored. Each message and emoji creates at most one Task per spawner while that Task exists, so the same emoji added by a second person does not create another (with `taskTemplate.nameTemplate` set, the rendered name decides instead). Requires the Slack app setup described under [Slack reactions](#slack-reactions) | No |
| `spec.when.slack.triggers[].reaction.name` | The emoji's canonical Slack name, lowercase and without colons (e.g. `gear`, or `+1` rather than its alias `thumbsup`). Slack reports reactions by canonical name, so an alias passes validation but never fires. A skin-tone variant matches its base name. Max 100 characters | Yes (when using `reaction`) |
| `spec.when.slack.triggers[].reaction.messagePattern` | RE2 regex (unanchored) the reacted-to message's text must match for the reaction to fire the trigger; leading `<@USER_ID>` mentions are stripped before matching, and a bot message with blocks is matched on the blocks' text (see `triggers[].reaction`). When omitted, the emoji fires the trigger on any message. Several reaction triggers for the same emoji use OR semantics, so the reaction fires when any of their patterns matches. A pattern that fails to compile never matches. `excludePatterns` still apply after a match. Max 256 characters | No |
| `spec.when.slack.excludePatterns` | RE2 regex patterns that reject messages when any pattern matches (OR semantics); leading `<@USER_ID>` mentions are stripped before matching; for a reaction trigger, matched against the reacted-to message's text, or the text of a bot message's blocks (see `triggers[].reaction`); does not apply to slash commands | No |
| `spec.when.webhook.source` | Short identifier for the generic webhook source (lowercase alphanumeric with optional hyphens). On the per-source server it determines the URL path (`/webhook/<source>`); that endpoint is unauthenticated (see [#1040](https://github.com/kelos-dev/kelos/issues/1040)). Set `gatewayRef` to route through a [WebhookGateway](#webhookgateway) | Yes (when using webhook) |
| `spec.when.webhook.fieldMapping` | Map of template variable name → JSONPath expression evaluated against the request body. Each key becomes a top-level template variable. Lowercase `id`, `title`, `body`, `url` are also exposed as `{{.ID}}`, `{{.Title}}`, `{{.Body}}`, `{{.URL}}`. The `id` key is required (used for delivery deduplication and Task naming) | Yes (when using webhook) |
| `spec.when.webhook.filters[].field` | JSONPath expression selecting the payload field to match. A field missing from the payload fails the filter (the delivery is skipped); a malformed JSONPath expression skips the spawner for that delivery and logs an error | Yes (per filter) |
| `spec.when.webhook.filters[].value` | Require an exact string match against the extracted field value (mutually exclusive with `pattern`) | Conditional |
| `spec.when.webhook.filters[].pattern` | Require a regex match against the extracted field value (mutually exclusive with `value`) | Conditional |
| `spec.when.webhook.excludeFilters[].field` | JSONPath expression selecting the payload field to match. A delivery matching any exclude filter is skipped (OR semantics), even when every entry in `filters` matched. Unlike `filters[].field`, a field missing from the payload does not match and so does not exclude the delivery; a malformed JSONPath expression skips the spawner for that delivery and logs an error | Yes (per exclude filter) |
| `spec.when.webhook.excludeFilters[].value` | Exclude the delivery on an exact string match against the extracted field value (mutually exclusive with `pattern`) | Conditional |
| `spec.when.webhook.excludeFilters[].pattern` | Exclude the delivery on a regex match against the extracted field value (mutually exclusive with `value`) | Conditional |
| `spec.when.webhook.gatewayRef.name` | Bind this source to a [WebhookGateway](#webhookgateway) in the same namespace whose `spec.generic` field is set. Generic gateway deliveries remain unauthenticated, and the per-source server ignores this spawner when the reference is present | No |
| `spec.when.jira.pollInterval` | Per-source poll interval (e.g., `"30s"`, `"5m"`). Defaults to `5m` when omitted | No |
| `spec.when.cron.schedule` | Cron schedule expression (e.g., `"0 * * * *"`) | Yes (when using cron) |
| `spec.credentials[].name` | Unique name for a credential distributed by this TaskSpawner. The name is recorded in the `kelos.dev/spawner-credential` label on generated Tasks | Yes when `spec.credentials` is set |
| `spec.credentials[].type` | Credential type (`api-key` or `oauth`) | Yes when `spec.credentials` is set |
| `spec.credentials[].secretRef.name` | Secret containing the agent credential. The required Secret key depends on the agent and credential type (see [Task Credential Secret Format](#task-credential-secret-format)) | Yes when `spec.credentials` is set |
| `spec.taskTemplate.worker` | Execution environment for spawned Tasks (see [WorkerSpec](#workerspec)). When used alone, spawned Tasks create Jobs. Mutually exclusive with `workerPoolRef` | One of worker, workerPoolRef, or type |
| `spec.taskTemplate.workerPoolRef.name` | WorkerPool for persistent execution | One of worker, workerPoolRef, or type |
| `spec.taskTemplate.type` | **(Deprecated)** Agent type — use `taskTemplate.worker.type` instead | One of worker, workerPoolRef, or type |
| `spec.taskTemplate.credentials` | **(Deprecated)** Credentials — use `taskTemplate.worker.credentials` instead | Required with type unless `spec.credentials` is set |
| `spec.taskTemplate.model` | **(Deprecated)** Model override — use `taskTemplate.worker.model` instead | Legacy |
| `spec.taskTemplate.effort` | **(Deprecated)** Reasoning effort — use `taskTemplate.worker.effort` instead | Legacy |
| `spec.taskTemplate.image` | **(Deprecated)** Custom agent image — use `taskTemplate.worker.image` instead | Legacy |
| `spec.taskTemplate.workspaceRef.name` | **(Deprecated)** Workspace reference — use `taskTemplate.worker.workspaceRef` instead | Legacy |
| `spec.taskTemplate.agentConfigRefs[].name` | **(Deprecated)** AgentConfig references — use `taskTemplate.worker.agentConfigRefs` instead | Legacy |
| `spec.taskTemplate.promptTemplate` | Go text/template for prompt (see [template variables](#prompttemplate-variables) below) | No |
| `spec.taskTemplate.dependsOn` | Task names that spawned Tasks depend on. Not supported with `workerPoolRef` | No |
| `spec.taskTemplate.branch` | Git branch template for spawned Tasks (supports Go template variables, e.g., `kelos-task-{{.Number}}`). Not supported with `workerPoolRef` | No |
| `spec.taskTemplate.concurrency.group` | Go template rendered into spawned Tasks' `Task.spec.concurrency.group` (same variables as `branch`, e.g., `pr-{{.Number}}-review`). Give spawners whose Tasks only read the branch (for example PR reviewers) a group of their own so they neither wait for nor block Tasks that push to it. A group that renders empty or longer than 256 characters fails Task creation. Not supported with `workerPoolRef` | No |
| `spec.taskTemplate.nameTemplate` | Go text/template for the spawned Task's name (overrides the default naming below). The rendered value is lowercased, sanitized to a valid resource name, and truncated to 63 characters. Use a deterministic template (e.g. `{{.Number}}`) to deduplicate Tasks: work items that render to the same name reuse the existing Task instead of creating a duplicate — the recommended way to avoid duplicate Tasks from multiple GitHub webhook deliveries for the same pull request. Names must be unique across the whole namespace; a collision with a Task owned by a different TaskSpawner (or any unrelated Task) is an error, not deduplication (see [Generated Task Names](#generated-task-names)). Keep the identifying part within the first 63 characters. `.Context.NAME` is not available to `nameTemplate` on any source — a Task's identity must not depend on mutable external data | No |
| `spec.taskTemplate.ttlSecondsAfterFinished` | Auto-delete spawned tasks after N seconds | No |
| `spec.taskTemplate.podFailurePolicy` | Kubernetes Job pod failure policy copied to spawned Tasks as `Task.spec.podFailurePolicy` | No |
| `spec.taskTemplate.podOverrides` | **(Deprecated)** Pod customization — use `taskTemplate.worker.podOverrides` instead | Legacy |
| `spec.taskTemplate.metadata.labels` | Labels merged into spawned Tasks; values support the same Go template variables as `branch`/`promptTemplate`; `kelos.dev/taskspawner` and, when `spec.credentials` is configured, `kelos.dev/spawner-credential` are reserved and override conflicting user values | No |
| `spec.taskTemplate.metadata.annotations` | Annotations merged into spawned Tasks; values support the same Go template variables as `branch`/`promptTemplate`; source annotations (e.g. `kelos.dev/source-kind`) are applied after rendering and override conflicting user values | No |
| `spec.taskTemplate.contextSources` | External data sources fetched in parallel before task creation; each source's value is exposed as `{{.Context.NAME}}` in `branch`, `promptTemplate`, and `metadata` templates — but not in `nameTemplate` (see [Context Sources](#context-sources) below). Maximum 8 entries; names must be unique | No |
| `spec.taskTemplate.upstreamRepo` | Upstream repository in `owner/repo` format; injected as `KELOS_UPSTREAM_REPO` into the agent container. Typically auto-derived from `githubIssues.repo`/`githubPullRequests.repo`, but can be set explicitly for fork workflows | No |
| `spec.maxConcurrency` | Limit max concurrent running tasks (important for cost control) | No |
| `spec.maxTotalTasks` | Lifetime limit on total tasks created by this spawner | No |
| `spec.suspend` | Pause the spawner without deleting it; resume with `spec.suspend: false` (default: `false`) | No |

When `spec.credentials` is configured, omit credentials from
`spec.taskTemplate`. Before creating each Task, the TaskSpawner selects the
credential uniformly at random. It copies the selected credential into the
generated Task and records the selection in the
`kelos.dev/spawner-credential` label. The Task keeps that credential for its
lifetime, including Job retries. Assignments are independent, so a small number
of Tasks may not be distributed evenly.

Choose exactly one execution source: `spec.taskTemplate.worker`,
`spec.taskTemplate.workerPoolRef`, or the legacy `spec.taskTemplate.type`.
Inline `worker` and legacy `type` sources require credentials from their
corresponding template field or from `spec.credentials`.

```yaml
spec:
  credentials:
    - name: account-a
      type: oauth
      secretRef:
        name: claude-account-a
    - name: account-b
      type: oauth
      secretRef:
        name: claude-account-b
  taskTemplate:
    worker:
      type: claude-code
      workspaceRef:
        name: my-workspace
    promptTemplate: "Fix issue #{{.Number}}: {{.Title}}"
```

`spec.credentials` is mutually exclusive with
`spec.taskTemplate.worker.credentials`, deprecated
`spec.taskTemplate.credentials`, and `spec.taskTemplate.workerPoolRef`.

### Generated Task Names

For `githubIssues`, `githubPullRequests`, `jira`, and `cron` sources, Kelos first
lowercases the work item ID when forming the Task name:
`<TaskSpawner name>-<lowercase work item ID>`.

Lowercasing the Task name does not change the source data exposed to templates
and logs. In particular, `{{.ID}}` remains the raw work item ID (for example,
`ENG-42`). Webhook-backed TaskSpawners use delivery-based Task names instead.

When `spec.taskTemplate.nameTemplate` is set, it overrides these default schemes
for all sources: the Task name is the rendered template (lowercased, sanitized,
and truncated to 63 characters). A deterministic template deduplicates Tasks —
work items or webhook deliveries that render to the same name reuse the existing
Task instead of creating a duplicate.

Deduplication is **ownership-scoped**, not per spawner name. A Task name is unique
across the entire namespace, so a rendered name is reused only when the existing
Task belongs to the same TaskSpawner (matched by controller owner-reference UID,
or the `kelos.dev/taskspawner` label for ownerless legacy Tasks). If a rendered
name collides with a Task owned by a different TaskSpawner — or any unrelated Task
using that name — Kelos does **not** silently reuse it: the webhook path returns
an error (HTTP 500, so the delivery is retried), the polling path records a
`DiscoveryError` condition and failure on the TaskSpawner, and the Slack path
surfaces the error in the server logs. Ensure each TaskSpawner's
`nameTemplate` renders names that are unique across the namespace (for example by
including the TaskSpawner-specific prefix, and a repository qualifier when one
endpoint serves multiple repositories).

### Manual Task Creation

Run a standalone Task from any TaskSpawner's `taskTemplate`:

```bash
kelos run --from taskspawner/daily-audit
kelos run --from taskspawner/issue-worker -f values.yaml
```

In the Console, select a TaskSpawner on the **Resources** page and choose
**Suspend** or **Resume** to set `TaskSpawner.spec.suspend`. The action and
automatic task creation state reflect the requested suspension setting while
the controller applies it. Existing Tasks keep running. The `kelos-console-user`
role and the `kelos-console-admin` role include the required
TaskSpawner suspend/resume permissions.

To run a Task manually, select a TaskSpawner on the **Resources** page, enter any
required template values, and choose **Run task**. Console runs use the same
defaults and standalone Task behavior as the CLI, with an automatically generated
Task name. The `kelos-console-user` and `kelos-console-admin` roles
include Task creation permission. The chart does not grant the Console
ServiceAccount access to Secrets. Context sources that use Secrets require an
explicit namespaced grant of `get` on each referenced Secret to that
ServiceAccount; see the [chart setup example](../internal/manifests/charts/kelos/README.md#console-context-source-secrets).

The values file is a YAML or JSON object whose top-level keys are exposed
directly to the Go template. Use `-f -` to read it from stdin. For example:

```yaml
ID: "42"
Number: 42
Title: Fix the login timeout
Body: Reproduce and fix the timeout under load.
Kind: Issue
```

Kelos supplies `TriggerType: manual` and the current UTC time as
`TriggerTime`. Cron TaskSpawners also receive the current UTC time as `Time`
and their configured expression as `Schedule`; these cron values cannot be
overridden by `-f`. A static template or a cron template that only uses the
supplied defaults does not require a values file. Rendering fails if a template
uses a key that is not supplied.

Manual creation bypasses source filters and creates a standalone Task. It does
not apply `spec.suspend`, `spec.maxConcurrency`, or `spec.maxTotalTasks`, does
not enable source reporting, and does not update TaskSpawner status. The Task
has no TaskSpawner owner reference or `kelos.dev/taskspawner` label. Instead,
Kelos records its origin with `kelos.dev/created-from-taskspawner`,
`kelos.dev/trigger-type`, and `kelos.dev/trigger-time` annotations. Manual runs
also ignore `spec.taskTemplate.nameTemplate`: the Task is named from `--name`
when provided, otherwise `<taskspawner>-manual-<suffix>`.

Configured `contextSources` are fetched after the values are resolved, matching
automatic Task creation. `--dry-run` still connects to the cluster to read the
TaskSpawner and any Secrets referenced by context sources.

### Slack reactions

A Slack trigger with `reaction` creates a Task when someone adds that emoji to a
message:

```yaml
apiVersion: kelos.dev/v1alpha2
kind: TaskSpawner
metadata:
  name: ledger-events
spec:
  when:
    slack:
      channels: ["C0123456789"]
      triggers:
        - reaction:
            name: gear
  taskTemplate:
    # worker, credentials, and so on
    promptTemplate: |
      <@{{.ReactionUserID}}> reacted :{{.Reaction}}: to {{.URL}}
      (channel {{.ChannelID}}, ts {{.MessageTS}}, thread {{.ThreadTS}}):

      {{.Body}}
```

Because every trigger in this example is a reaction trigger, bot mentions and
slash commands do not fire the spawner. Add pattern triggers, or an empty
trigger (`{}`) for every bot mention, to fire on messages as well.

To fire only when the emoji is added to certain messages, set
`reaction.messagePattern`. The reaction is ignored, with no Task and no reply,
unless the reacted-to message's text matches. This trigger fires on a ✅ only
when the message carries a `deploy-request <id>` marker:

```yaml
      triggers:
        - reaction:
            name: white_check_mark
            messagePattern: '(?:^|\s)deploy-request \S+'
```

The reaction event does not carry the message, so the Slack server reads it from
the channel history, or from the thread when the message is a thread reply. If
it cannot read the message, it creates no Task and logs the error. The Task
reports into the thread of the reacted-to message, and its
`kelos.dev/slack-user-id` annotation names the person who reacted.

The Slack app needs two changes before reactions arrive: subscribe to the
`reaction_added` bot event, and grant the `reactions:read` bot scope. Reading the
message uses the same history scopes as thread context (`channels:history`,
plus `groups:history` for private channels). Reinstall the app after changing
scopes.

Releases before reaction triggers read a reaction trigger as an empty trigger,
which fires on every bot mention. The same applies to any client built against
the older API types, such as an older `kelos` CLI or a GitOps controller: if it
reads and writes back a TaskSpawner, it saves each reaction trigger as an empty
trigger. Before downgrading Kelos, or managing these TaskSpawners with such a
client, remove their reaction triggers.

Likewise, a Kelos release or client that predates `reaction.messagePattern` drops or
ignores the field, so the trigger fires on its emoji on any message. Upgrade both
the TaskSpawner CRD and the Slack server before relying on it.

<a id="prompttemplate-variables"></a>

### promptTemplate Variables

The `promptTemplate` field uses Go `text/template` syntax. Available variables depend on the source type:

| Variable | Description | GitHub Issues | GitHub Pull Requests | GitHub Webhook | Jira | Linear Webhook | Generic Webhook | Cron |
|----------|-------------|---------------|----------------------|----------------|------|----------------|-----------------|------|
| `{{.ID}}` | Unique identifier | Issue/PR number as string (e.g., `"42"`) | Pull request number as string | Issue/PR number or commit ID | Jira issue key (e.g., `"ENG-42"`) | Linear resource ID | Mapped `id` field (required) | Date-time string (e.g., `"20260207-0900"`) |
| `{{.Number}}` | Issue or PR number | Issue/PR number (e.g., `42`) | Pull request number | Issue/PR number (when available) | Numeric suffix of the Jira key (e.g., `42` for `ENG-42`); `0` if the key has no `-N` suffix | Empty | Empty | `0` |
| `{{.Title}}` | Title of the work item | Issue/PR title | Pull request title | Issue/PR title or "Push to &lt;branch&gt;" | Issue summary | Resource title | Mapped `title` field (if present) | Trigger time (RFC3339) |
| `{{.Body}}` | Body text | Issue/PR body | Pull request body | Issue/PR body | Issue description | Empty | Mapped `body` field (if present) | Empty |
| `{{.URL}}` | URL to the source item | GitHub HTML URL | GitHub PR URL | Issue/PR HTML URL | Jira browse URL (e.g., `https://your-org.atlassian.net/browse/ENG-42`) | Empty | Mapped `url` field (if present) | Empty |
| `{{.Labels}}` | Comma-separated labels | Issue/PR labels | Pull request labels | Empty | Issue labels | Issue labels | Empty | Empty |
| `{{.Comments}}` | Concatenated comments | Issue/PR comments | PR conversation comments | Empty | Issue comments | Empty | Empty | Empty |
| `{{.Kind}}` | Type of work item | `"Issue"` or `"PR"` | `"PR"` | `"webhook"` | Jira issue type name (e.g., `"Bug"`, `"Story"`), or `"Issue"` if empty | `"LinearWebhook"` | `"GenericWebhook"` | `"Issue"` |
| `{{.Event}}` | GitHub event type | Empty | Empty | Event type (e.g., `"issues"`, `"pull_request"`, `"push"`) | Empty | Empty | Empty | Empty |
| `{{.Action}}` | Webhook action | Empty | Empty | Action (e.g., `"opened"`, `"created"`, `"submitted"`) | Empty | Action (e.g., `"create"`, `"update"`, `"remove"`) | Empty | Empty |
| `{{.Sender}}` | Event sender username | Empty | Empty | Username of person who triggered the event | Empty | Empty | Empty | Empty |
| `{{.Branch}}` | Git branch to update | Empty | PR head branch (e.g., `"kelos-task-42"`) | PR source branch or push branch | Empty | Empty | Empty | Empty |
| `{{.Ref}}` | Git ref | Empty | Empty | Git ref for push events (e.g., `"refs/heads/main"`) or create events (ref name) | Empty | Empty | Empty | Empty |
| `{{.Tag}}` | Tag name | Empty | Empty | Tag name for `create` (ref_type=tag) and `release` events | Empty | Empty | Empty | Empty |
| `{{.RefType}}` | Ref type for create events | Empty | Empty | `"branch"`, `"tag"`, or `"repository"` (create events only) | Empty | Empty | Empty | Empty |
| `{{.Repository}}` | Full repository name | Empty | Empty | Repository in `owner/repo` format | Empty | Empty | Empty | Empty |
| `{{.RepositoryOwner}}` | Repository owner | Empty | Empty | Repository owner login | Empty | Empty | Empty | Empty |
| `{{.RepositoryName}}` | Repository name | Empty | Empty | Repository name only | Empty | Empty | Empty | Empty |
| `{{.Payload}}` | Raw event payload | Empty | Empty | Full parsed GitHub webhook payload | Empty | Full parsed Linear webhook payload | Full parsed JSON body | Empty |
| `{{.ReviewState}}` | Aggregated review state | Empty | `approved`, `changes_requested`, or empty | Empty | Empty | Empty | Empty | Empty |
| `{{.ReviewComments}}` | Formatted inline review comments | Empty | Inline PR review comments | Empty | Empty | Empty | Empty | Empty |
| `{{.Type}}` | Resource type | Empty | Empty | Empty | Empty | Resource type (e.g., `"Issue"`, `"Comment"`) | Empty | Empty |
| `{{.State}}` | Workflow state | Empty | Empty | Empty | Empty | Current state name (e.g., `"Todo"`, `"In Progress"`) | Empty | Empty |
| `{{.IssueID}}` | Parent issue ID | Empty | Empty | Empty | Empty | Parent issue ID (Comment events only) | Empty | Empty |
| `{{.CommentBody}}` | Comment or review body | Empty | Empty | Comment/review body (`issue_comment`, `pull_request_review`, `pull_request_review_comment` events) | Empty | Empty | Empty | Empty |
| `{{.CommentURL}}` | Comment or review URL | Empty | Empty | Comment/review HTML URL (`issue_comment`, `pull_request_review`, `pull_request_review_comment` events) | Empty | Empty | Empty | Empty |
| `{{.ChangedFiles}}` | Changed file paths (list) | Empty | Empty | Push: files from the payload. PR: changed files, but **only** when a matching filter's `filePatterns` forced a fetch (otherwise empty; see note below). Iterate with `{{range .ChangedFiles}}` | Empty | Empty | Empty | Empty |
| `{{.CheckName}}` | Check run name | Empty | Empty | Check run name (`check_run` events, e.g. `"lint"`) | Empty | Empty | Empty | Empty |
| `{{.Conclusion}}` | Check run conclusion | Empty | Empty | Check run conclusion (`check_run` events, e.g. `"failure"`) | Empty | Empty | Empty | Empty |
| `{{.CheckRunURL}}` | Check run URL | Empty | Empty | Link to the check run / CI logs (`check_run` events) | Empty | Empty | Empty | Empty |
| `{{.HeadSHA}}` | Head commit SHA | Empty | Empty | Commit SHA under test (`check_run` events) | Empty | Empty | Empty | Empty |
| `{{.CheckApp}}` | Check app name | Empty | Empty | App that produced the check (`check_run` events, e.g. `"GitHub Actions"`) | Empty | Empty | Empty | Empty |
| `{{.Time}}` | Trigger time (RFC3339) | Empty | Empty | Empty | Empty | Empty | Empty | Cron tick time (e.g., `"2026-02-07T09:00:00Z"`) |
| `{{.Schedule}}` | Cron schedule expression | Empty | Empty | Empty | Empty | Empty | Empty | Schedule string (e.g., `"0 * * * *"`) |

> **Slack:** `{{.ID}}` is the message timestamp (the composite command ID for a slash command), `{{.Title}}` its first line, `{{.Body}}` the message text with attachments (or the thread context when the message is a thread reply), `{{.URL}}` its permalink, and `{{.Kind}}` is `"SlackMessage"`, or `"SlackReaction"` for a Task created by a reaction trigger. `{{.ChannelID}}` is the channel ID, `{{.MessageTS}}` the message timestamp, and `{{.ThreadTS}}` the parent message timestamp when the message is a thread reply (empty otherwise). `{{.MessageTS}}` equals `{{.ID}}` except for a slash command, where it is empty: `{{.ID}}` identifies the work item, while `{{.MessageTS}}` is always a Slack message timestamp to pass to Slack APIs alongside `{{.ChannelID}}` and `{{.ThreadTS}}`. For a reaction, these describe the reacted-to message, `{{.Body}}` is that message's own text (not the thread; for a bot message with blocks, the blocks' text, as described under `spec.when.slack.triggers[].reaction`), `{{.Reaction}}` is the emoji name without colons or skin tone, and `{{.ReactionUserID}}` is the Slack user ID of the person who added it. Both reaction variables are empty for messages and slash commands.

> **Generic Webhook only:** any additional keys declared in `spec.when.webhook.fieldMapping` are also exposed as top-level template variables (e.g., `fieldMapping: {severity: "$.level"}` makes `{{.severity}}` available).

> **`{{.ChangedFiles}}` and `filePatterns`:** For pull request webhook events, the changed-file list is fetched lazily and only when a filter's `filePatterns` needs it to decide a match. As a result, `{{.ChangedFiles}}` is populated for PR events **only when the matching filter declares `filePatterns`**; without it, `{{.ChangedFiles}}` renders as an empty list. Push events populate `{{.ChangedFiles}}` from the payload regardless.

> **Context sources:** when `spec.taskTemplate.contextSources` is configured, each entry's fetched value is exposed as `{{.Context.NAME}}` (e.g., a source named `jira` is available as `{{.Context.jira}}`). The same `.Context` map is also available in `spec.taskTemplate.branch` and `spec.taskTemplate.metadata` templates. See [Context Sources](#context-sources) for details.

<a id="context-sources"></a>

### Context Sources

`spec.taskTemplate.contextSources` lets a TaskSpawner fetch external data at task-creation time and inject the result as template variables. For each work item, all of its sources are fetched in parallel during the spawning cycle, and the fetched value becomes available as `{{.Context.NAME}}` in `promptTemplate`, `branch`, and `metadata` templates. A TaskSpawner may declare up to 8 sources; names must be unique and match `^[a-zA-Z][a-zA-Z0-9_]*$`.

| Field | Description | Required |
|-------|-------------|----------|
| `spec.taskTemplate.contextSources[].name` | Identifier used as the template key (`{{.Context.<name>}}`). Must match `^[a-zA-Z][a-zA-Z0-9_]*$`, 1–64 characters | Yes |
| `spec.taskTemplate.contextSources[].http` | HTTP(S) source configuration. Currently the only supported source kind; exactly one source kind must be set | Yes |
| `spec.taskTemplate.contextSources[].http.url` | Endpoint to fetch. Supports Go `text/template` variables from the work item (e.g., `https://api.example.com/items/{{.Number}}`). HTTPS is required unless `allowInsecure` is set | Yes (per source) |
| `spec.taskTemplate.contextSources[].http.method` | HTTP method: `GET` or `POST` (default: `GET`) | No |
| `spec.taskTemplate.contextSources[].http.headers` | Static HTTP headers. Values support Go `text/template` variables from the work item | No |
| `spec.taskTemplate.contextSources[].http.headersFrom` | HTTP header values sourced from Kubernetes Secrets in the same namespace as the TaskSpawner. Each entry sets `header` to the HTTP header name, `secretName` to the Secret name, and `secretKey` to the key within the Secret. Merged with `headers`; `headersFrom` wins on conflict. Maximum 16 entries | No |
| `spec.taskTemplate.contextSources[].http.githubAppAuth.secretRef.name` | Name of a Secret in the same namespace as the TaskSpawner holding GitHub App credentials (`appID`, `installationID`, `privateKey` keys). When set, an `Authorization: token <installation-token>` header is minted and added to the request. An explicit `Authorization` header from `headers`/`headersFrom` takes precedence and disables this. The token is reused across work items until it nears expiry | No |
| `spec.taskTemplate.contextSources[].http.githubAppAuth.apiBaseURL` | GitHub API base URL used to mint installation tokens (default: `https://api.github.com`). Must be an HTTPS URL, at most 2048 characters. Set for GitHub Enterprise Server, e.g. `https://github.example.com/api/v3` | No |
| `spec.taskTemplate.contextSources[].http.body` | Request body template (Go `text/template`); used with `POST` | No |
| `spec.taskTemplate.contextSources[].http.responseFilter.type` | Filter language for extracting a subset of the response. Currently only `JSONPath` is supported | No |
| `spec.taskTemplate.contextSources[].http.responseFilter.expression` | Filter expression (e.g., `$.data.value` for JSONPath). When set, only the extracted value is stored; otherwise the entire response body is used | Conditional |
| `spec.taskTemplate.contextSources[].http.allowInsecure` | Permit plain HTTP (non-TLS) URLs (default: `false`) | No |
| `spec.taskTemplate.contextSources[].http.timeoutSeconds` | Per-request timeout in seconds, 1–60 (default: `10`) | No |
| `spec.taskTemplate.contextSources[].http.maxResponseBytes` | Maximum response body size in bytes, 1–131072 (default: `32768`, i.e. 32 KiB). Caps the amount injected into the prompt | No |
| `spec.taskTemplate.contextSources[].failurePolicy` | Behavior when the source fails to fetch: `Fail` skips task creation for the work item; `Ignore` substitutes an empty string and logs a warning (default: `Fail`) | No |

Example — fetch a Jira issue description over HTTP and inject it into a prompt triggered by a GitHub issue:

```yaml
apiVersion: kelos.dev/v1alpha2
kind: TaskSpawner
metadata:
  name: enrich-from-jira
spec:
  when:
    githubIssues:
      labels: ["needs-jira-context"]
  taskTemplate:
    type: claude-code
    workspaceRef:
      name: my-workspace
    credentials:
      type: api-key
      secretRef:
        name: claude-credentials
    contextSources:
      - name: jira
        failurePolicy: Ignore
        http:
          # This example assumes the GitHub issue title is the Jira issue key
          # (e.g. "PROJ-123"). Adjust the URL/template to however your issues
          # reference Jira.
          url: "https://your-org.atlassian.net/rest/api/3/issue/{{.Title}}"
          headersFrom:
            - header: Authorization
              secretName: jira-credentials
              secretKey: authorization
          responseFilter:
            type: JSONPath
            expression: "$.fields.description"
          timeoutSeconds: 15
    promptTemplate: |
      Address GitHub issue #{{.Number}}: {{.Title}}

      Linked Jira description:
      {{.Context.jira}}
```

Example — fetch a GitHub API resource authenticated with a GitHub App installation token, reusing an existing GitHub App Secret:

```yaml
    contextSources:
      - name: pr
        http:
          url: "https://api.github.com/repos/my-org/my-repo/pulls/{{.Number}}"
          githubAppAuth:
            secretRef:
              name: my-github-app
          responseFilter:
            type: JSONPath
            expression: "$.body"
```

## WebhookGateway

A `WebhookGateway` is a per-channel authentication and routing boundary for
webhook-driven TaskSpawners and SessionSpawners. It owns one inbound path,
`/webhook/<namespace>/<name>` (surfaced in `status.path`), verifies inbound
deliveries against its own secret (github/linear), and fans out only to
spawners in its own namespace that reference it via `gatewayRef`. This
enables per-tenant secrets and multiple GitHub instances (github.com plus GitHub
Enterprise) without a per-instance Deployment. Enable the gateway server with
`webhookServer.gatewayServer.enabled` in the Helm chart. See
[example 18](../examples/18-webhookgateway).

Exactly one provider sub-struct (`spec.github`, `spec.linear`, or `spec.generic`)
must be set; the one that is present selects the source.

| Field | Description | Required |
| --- | --- | --- |
| `spec.github` | GitHub gateway configuration (see below). Set exactly one of `github`/`linear`/`generic` | Conditional |
| `spec.github.secretRef.name` | Secret holding the inbound HMAC secret (under a `webhook-secret` key) | Yes (for github) |
| `spec.github.apiBaseURL` | GitHub API base URL for outbound calls (PR-file enrichment, status reporting, and GitHub App token minting), e.g. `https://ghe.example.com/api/v3`. Defaults to `https://api.github.com` | No |
| `spec.github.credentialsRef.name` | Secret holding outbound GitHub API credentials — a `GITHUB_TOKEN` key (PAT) or GitHub App keys (`appID`, `installationID`, `privateKey`) | No |
| `spec.linear.secretRef.name` | Secret holding the inbound HMAC secret (under a `webhook-secret` key) | Yes (for linear) |
| `spec.generic` | Generic gateway configuration (no fields yet; deliveries are accepted without verification) | Conditional |
| `status.path` | Derived inbound path, `/webhook/<namespace>/<name>`, relative to the configured webhook host | — |
| `status.phase` | `Authenticated`, `SecretMissing`, or `Unauthenticated` (generic gateways are `Unauthenticated`) | — |

> `generic` gateways are accepted but **not** signature-verified;
> restrict access at the network layer. Task execution (clone/push) credentials
> come from the Workspace's `secretRef`, separate from a gateway's
> `github.credentialsRef`.

### "Gateway" terminology

Several distinct "gateway" concepts coexist:

| Term | What it is |
| --- | --- |
| `WebhookGateway` (CRD) | The per-channel auth/routing resource described above. |
| `gatewayRef` | The field on a TaskSpawner or SessionSpawner webhook source that binds it to a `WebhookGateway`. |
| `Gateway` (gateway.networking.k8s.io) | The Gateway-API ingress object that fronts the webhook server; created by the chart as `kelos-webhook-gateway` when `webhookServer.gateway.enabled`. |
| `webhookServer.gateway*` (Helm values) | `webhookServer.gateway` configures the Gateway-API `Gateway`/`HTTPRoute`; `webhookServer.gatewayServer` enables the gateway-mode webhook server that serves `WebhookGateway` paths. |

## Task Status

| Field | Description |
|-------|-------------|
| `status.phase` | Current phase: `Pending`, `Waiting`, `Running`, `Succeeded`, or `Failed` |
| `status.jobName` | Name of the Job created for this Task |
| `status.podName` | Name of the Pod running the Task |
| `status.startTime` | When the Task started running |
| `status.completionTime` | When the Task completed |
| `status.message` | Additional information about the current status |
| `status.outputs` | Automatically captured outputs: `branch`, `commit`, `base-branch`, `pr`, `cost-usd`, `input-tokens`, `output-tokens` |
| `status.results` | Parsed key-value map from outputs (e.g., `results.branch`, `results.commit`, `results.pr`, `results.input-tokens`) |
| `status.usage.costUSD` | Reported agent cost in USD (non-negative `resource.Quantity`). Parsed from `results["cost-usd"]` |
| `status.usage.inputTokens` | Number of input tokens consumed (non-negative integer). Parsed from `results["input-tokens"]` |
| `status.usage.outputTokens` | Number of output tokens produced (non-negative integer). Parsed from `results["output-tokens"]` |
| `status.conditions` | Standard Kubernetes conditions. Includes `BudgetBlocked` when a matching TaskBudget has been exceeded |

## TaskBudget

TaskBudget defines observed-spend admission limits for Tasks. When a Task's labels match a TaskBudget's `taskSelector` and the accumulated spend in the current period meets or exceeds a limit, the Task stays in `Waiting` phase with a `BudgetBlocked` condition until the period resets.

| Field | Description | Required |
|-------|-------------|----------|
| `spec.taskSelector` | Label selector matching Tasks and TaskRecords in the same namespace. An empty selector (`{}`) selects all Tasks | Yes |
| `spec.period.type` | Period boundary for budget accounting. Currently only `Daily` is supported | Yes |
| `spec.period.timezone` | IANA timezone for period boundaries (default: `UTC`). Rejected at create/update if not a loadable IANA zone | No |
| `spec.maxCostUSD` | Maximum observed cost in USD admitted per period (non-negative `resource.Quantity`) | At least one limit required |
| `spec.maxInputTokens` | Maximum input tokens admitted per period (non-negative integer) | At least one limit required |
| `spec.maxOutputTokens` | Maximum output tokens admitted per period (non-negative integer) | At least one limit required |

### TaskBudget Status

| Field | Description |
|-------|-------------|
| `status.observedGeneration` | Most recent generation observed by the controller |
| `status.currentPeriodStart` | Inclusive start of the current accounting period |
| `status.currentPeriodEnd` | Exclusive end of the current accounting period |
| `status.used.costUSD` | Summed cost from matching TaskRecords in the current period |
| `status.used.inputTokens` | Summed input tokens from matching TaskRecords in the current period |
| `status.used.outputTokens` | Summed output tokens from matching TaskRecords in the current period |
| `status.conditions` | Includes `Degraded` when the budget hits an operational error (e.g. a list error while summing usage) |

### Budget Admission Behavior

- A Task is checked against all TaskBudgets in its namespace before it starts — before Job creation for Job-backed Tasks, and before worker-pod assignment for Tasks using `spec.workerPoolRef`.
- A budget matches if its `taskSelector` selects the Task's labels.
- If any matching budget's limit is met or exceeded (using `>=` comparison), the Task is blocked.
- The admission webhook rejects selectors it cannot compile. The full schema rejects invalid timezones. If an invalid selector is stored, it blocks Tasks in the namespace. An invalid period or missing or negative limits block matching Tasks. Check the budget's `Degraded` condition and correct its spec.
- List errors when summing usage block admission (fail closed) and set a `Degraded` condition on the budget.
- The `Degraded` condition is cleared automatically after a successful evaluation.
- A zero limit (e.g., `maxOutputTokens: 0`) blocks all matching Tasks immediately.
- `status.used` reflects matching TaskRecords and resets when the accounting period rolls over.

## TaskRecord

TaskRecord is an immutable terminal record for a completed Task that reported
usage data. It preserves accounting data after the Task itself is deleted by
TTL. Tasks that complete without usage do not generate a TaskRecord.

| Field | Description | Required |
|-------|-------------|----------|
| `spec.taskRef.name` | Name of the source Task | Yes |
| `spec.taskRef.uid` | UID of the source Task | Yes |
| `spec.type` | Effective agent type of the Task (`Task.spec.worker.type`, falling back to `Task.spec.type`) | No |
| `spec.model` | Effective model of the Task (`Task.spec.worker.model`, falling back to `Task.spec.model`) | No |
| `spec.phase` | Terminal Task phase (`Succeeded` or `Failed`) | Yes |
| `spec.startTime` | When the Task started running | No |
| `spec.completionTime` | When the Task completed | Yes |
| `spec.usage.costUSD` | Reported cost in USD | No |
| `spec.usage.inputTokens` | Input tokens consumed | No |
| `spec.usage.outputTokens` | Output tokens produced | No |
| `spec.ttlSecondsAfterCompletion` | Seconds after `completionTime` before automatic deletion. If unset, the record is retained indefinitely. Controller-created records set this to 30 days | No |

## TaskSpawner Status

| Field | Description |
|-------|-------------|
| `status.phase` | Current phase: `Pending`, `Running`, `Suspended`, or `Failed` |
| `status.deploymentName` | Name of the Deployment running the spawner (polling-based sources) |
| `status.cronJobName` | Name of the CronJob running the spawner (cron-based sources) |
| `status.totalDiscovered` | Total number of items discovered from the source |
| `status.totalTasksCreated` | Total number of Tasks created by this spawner |
| `status.activeTasks` | Number of currently active (non-terminal) Tasks |
| `status.lastDiscoveryTime` | Last time the source was polled |
| `status.message` | Additional information about the current status |
| `status.conditions` | Standard Kubernetes conditions for detailed status |

## Configuration

Kelos reads defaults from `~/.kelos/config.yaml` (override with `--config`). CLI flags always take precedence over config file values.

```yaml
# ~/.kelos/config.yaml
oauthToken: <your-oauth-token>
# or: apiKey: <your-api-key>
model: sonnet  # or a versioned ID like 'claude-sonnet-4-6' — see spec.model under Task
effort: high
namespace: my-namespace
```

### Credentials

| Field | Description |
|-------|-------------|
| `oauthToken` | OAuth token — Kelos auto-creates the Kubernetes secret. Use `none` for an empty credential |
| `apiKey` | API key — Kelos auto-creates the Kubernetes secret. Use `none` for an empty credential (e.g., free-tier OpenCode models) |
| `secret` | (Advanced) Use a pre-created Kubernetes secret |
| `credentialType` | Credential type when using `secret` (`api-key` or `oauth`) |

**Precedence:** `--secret` flag > `secret` in config > `oauthToken`/`apiKey` in config.

### Workspace

The `workspace` field supports two forms:

**Reference an existing Workspace resource by name:**

```yaml
workspace:
  name: my-workspace
```

**Specify inline with a PAT — Kelos auto-creates the Workspace resource and secret:**

```yaml
workspace:
  repo: https://github.com/your-org/repo.git
  ref: main
  token: <your-github-token>  # optional, for private repos and gh CLI
```

**Specify inline with a GitHub App (recommended for production/org use):**

```yaml
workspace:
  repo: https://github.com/your-org/repo.git
  ref: main
  githubApp:
    appID: "12345"
    installationID: "67890"
    privateKeyPath: ~/.config/my-app.private-key.pem
```

| Field | Description |
|-------|-------------|
| `workspace.name` | Name of an existing Workspace resource |
| `workspace.repo` | Git repository URL — Kelos auto-creates a Workspace resource |
| `workspace.ref` | Git reference (branch, tag, or commit SHA) |
| `workspace.token` | GitHub PAT — Kelos auto-creates the secret and injects `GITHUB_TOKEN` |
| `workspace.githubApp.appID` | GitHub App ID |
| `workspace.githubApp.installationID` | GitHub App installation ID |
| `workspace.githubApp.privateKeyPath` | Path to PEM-encoded RSA private key file |

The `token` and `githubApp` fields are mutually exclusive. If both `name` and `repo` are set, `name` takes precedence. The `--workspace` CLI flag overrides all config values.

### Other Settings

| Field | Description |
|-------|-------------|
| `type` | Default agent type (`claude-code`, `codex`, `gemini`, `opencode`, `cursor`, or `copilot`) |
| `model` | Default model override |
| `effort` | Default agent reasoning effort |
| `namespace` | Default Kubernetes namespace |
| `agentConfig` | Default AgentConfig resource name |

### Environment Variables

The `env` field defines additional environment variables injected into task pods via `Task.spec.podOverrides.env`. CLI `--env` flags take precedence over config values on name collision.

| Field | Description |
|-------|-------------|
| `env[].name` | Variable name (must match `[A-Za-z_][A-Za-z0-9_]*`) |
| `env[].value` | Plain-text value (mutually exclusive with `valueFrom`) |
| `env[].valueFrom.secretKeyRef` | Reference a Kubernetes Secret (`name` and `key` required). Resolves in the Task pod's namespace. |
| `env[].valueFrom.configMapKeyRef` | Reference a Kubernetes ConfigMap (`name` and `key` required). Resolves in the Task pod's namespace. |

```yaml
env:
  - name: CLAUDE_CODE_USE_BEDROCK
    value: "1"
  - name: AWS_REGION
    value: us-west-2
  - name: MY_SECRET
    valueFrom:
      secretKeyRef:
        name: my-k8s-secret
        key: token
  - name: APP_CONFIG
    valueFrom:
      configMapKeyRef:
        name: my-configmap
        key: app.conf
```

## CLI Reference

The `kelos` CLI lets you manage the full lifecycle without writing YAML.

### Core Commands

| Command | Description |
|---------|-------------|
| `kelos install` | Install Kelos CRDs and controller into the cluster |
| `kelos migrate-storage` | Rewrite stored Kelos resources at the target API version and update each CRD's `status.storedVersions` |
| `kelos uninstall` | Uninstall Kelos from the cluster |
| `kelos init` | Initialize `~/.kelos/config.yaml` |
| `kelos version` | Print version information |
| `kelos completion <shell>` | Generate a shell completion script for `bash`, `zsh`, `fish`, or `powershell` |

### Resource Management

| Command | Description |
|---------|-------------|
| `kelos run` | Create and run a new Task |
| `kelos run --from taskspawner/<name>` | Run a standalone Task from a TaskSpawner template |
| `kelos session send NAME MESSAGE --console-url URL --token-file PATH [--immediate]` | [Send a message to a ready Session in static-token mode](#sending-messages-between-agents) |
| `kelos session connect NAME` | Continue a ready Session through terminal chat, resuming it first when it was suspended by its idle policy |
| `kelos session reset NAME` | Permanently clear a Session workspace and start a fresh conversation |
| `kelos create workspace` | Create a Workspace resource |
| `kelos create agentconfig` | Create an AgentConfig resource |
| `kelos get <resource> [name]` | List resources or view a specific resource (`tasks`, `sessions`, `taskspawners`, `workspaces`, `agentconfigs`, `workerpools`) |
| `kelos delete <resource> [name]` | Delete a resource (`tasks`, `sessions`, `taskspawners`, `workspaces`, `agentconfigs`, `workerpools`) |
| `kelos logs <task-name> [-f]` | View or stream logs from a task |
| `kelos suspend taskspawner <name>` | Pause a TaskSpawner (stops polling, running tasks continue) |
| `kelos resume taskspawner <name>` | Resume a paused TaskSpawner |

`kelos logs <task-name> -f` waits while the task Pod is unscheduled, Pending, or initializing its target container, then streams logs once the container is available. If Kubernetes closes an empty agent log stream while the Task is still active, the command reconnects instead of reporting completion. Failed Tasks and non-transient container startup failures return an error instead of retrying indefinitely.

### `kelos install` Flags

- `--values, -f`: Load Helm values from a YAML file; repeat to merge multiple files, or use `-` to read from stdin
- `--set`: Set chart values with Helm `key=value` syntax
- `--set-string`: Set string chart values with Helm `key=value` syntax
- `--set-file`: Set chart values from file contents with Helm `key=path` syntax
- `--version`: Override the image tag used for controller and bundled agent images; shorthand for `image.tag`
- `--image-pull-policy`: Set `imagePullPolicy` on controller-managed images
- `--disable-heartbeat`: Do not install the telemetry heartbeat CronJob
- `--spawner-resource-requests`: Resource requests for spawner containers as comma-separated `name=value` pairs
- `--spawner-resource-limits`: Resource limits for spawner containers as comma-separated `name=value` pairs
- `--ghproxy-resource-requests`: Resource requests for workspace ghproxy containers as comma-separated `name=value` pairs
- `--ghproxy-resource-limits`: Resource limits for workspace ghproxy containers as comma-separated `name=value` pairs
- `--ghproxy-allowed-upstreams`: Comma-separated list of allowed upstream base URLs for ghproxy
- `--ghproxy-cache-ttl`: Cache TTL for workspace ghproxy instances
- `--controller-resource-requests`: Resource requests for the controller container as comma-separated `name=value` pairs, for example `cpu=10m,memory=64Mi`
- `--controller-resource-limits`: Resource limits for the controller container as comma-separated `name=value` pairs, for example `cpu=500m,memory=128Mi`

`kelos install` renders the embedded Helm chart but still manages CRDs separately, so `crds.install` must be omitted or set to `false`.
When Console Web Push is enabled, it creates the configured storage namespace
and signing Secret if absent, and validates and preserves existing signing keys.
`kelos install --dry-run` prints the chart manifests and omits CRDs without
accessing the cluster or generating Web Push keys.
When the same key is set multiple ways, precedence is: chart defaults, then `--values` files, then compatibility install flags, then explicit `--set`, `--set-string`, and `--set-file` overrides.

### Upgrading clusters that serve multiple API versions

Before retiring an API version, check `metadata.ownerReferences` on existing
dependents. Kubernetes may leave them running after their owner is deleted
if the reference names a version the cluster no longer serves. Storage
migration does not rewrite owner references.

Check TaskSpawner Deployments, CronJobs and spawned Tasks, Task Jobs and
GitHub token Secrets, and Workspace proxy Deployments and Services. For
example, to inspect a Deployment's owners:

```bash
kubectl get deployment <name> -n <namespace> -o jsonpath='{.metadata.ownerReferences}'
```

For each reference to a retiring Kelos version, verify that the owner's kind,
name and UID match the live object in the same namespace. Use
`kubectl edit <resource> <name> -n <namespace>` on the dependent to change
only that reference's `apiVersion` to `kelos.dev/v1alpha2` while both versions
are served. Preserve the UID and all other fields. Repeat the check before
upgrading if controllers are still creating dependents.

Before removing a CRD version, `kelos install` runs storage migration automatically.
If you manage CRDs with Helm or kubectl, run `kelos migrate-storage` with the
target release's CLI before upgrading the CRDs or the controller. Keep the
installed controller running so it can convert existing resources. Each live
CRD must already serve the target version and use it for storage. If it does
not, install an intermediate release first.

### `kelos run` Flags

- `--prompt, -p`: Task prompt (required unless `--prompt-file` or `--from` is set)
- `--prompt-file`: Read task prompt from a file path; use `-` to read from stdin (mutually exclusive with `--prompt`)
- `--from`: Run the Task template from a `taskspawner/<name>` reference
- `--values, -f`: Read top-level template values from a YAML or JSON file; use `-` to read from stdin (requires `--from`)
- `--type, -t`: Agent type (default: `claude-code`)
- `--model`: Model override
- `--effort`: Agent reasoning effort
- `--image`: Custom agent image
- `--name`: Task name (auto-generated if omitted)
- `--workspace`: Workspace resource name
- `--agent-config`: AgentConfig resource name
- `--depends-on`: Task names this task depends on (repeatable)
- `--branch`: Git branch to work on
- `--timeout`: Maximum execution time (e.g., `30m`, `1h`)
- `--env`: Additional env vars as `NAME=VALUE` (repeatable)
- `--watch, -w`: Watch task status after creation
- `--secret`: Pre-created secret name
- `--credential-type`: Credential type when using `--secret` (default: `api-key`)
- `--dry-run`: Render the Task without creating it; with `--from`, the TaskSpawner and any context-source Secrets are still read

### `kelos get` Flags

- `--output, -o`: Output format (`yaml` or `json`)
- `--detail, -d`: Show detailed information for a specific resource
- `--all-namespaces, -A`: List resources across all namespaces
- `--phase`: (`kelos get task` only) Filter tasks by phase; repeatable or comma-separated. Valid values: `Pending`, `Running`, `Waiting`, `Succeeded`, `Failed`

### `kelos delete` Flags

- `--all`: Delete every resource of the given type in the namespace; mutually exclusive with a resource name. Supported by `task`, `session`, `workspace`, `taskspawner`, `agentconfig`, and `workerpool` subcommands

### `kelos session reset` Flags

- `--yes, -y`: Skip confirmation that conversation history and workspace changes will be permanently deleted

### Common Flags

- `--config`: Path to config file (default `~/.kelos/config.yaml`)
- `--namespace, -n`: Kubernetes namespace
- `--kubeconfig`: Path to kubeconfig file
- `--dry-run`: Print resources without creating them. For `install`, this prints controller manifests only; CRDs are staged separately during real installs
- `--yes, -y`: Skip confirmation prompts

### Shell Completion

`kelos completion <shell>` prints a completion script for `bash`, `zsh`, `fish`, or `powershell`. Source it from your shell to enable `<TAB>` completion of subcommands, flags, and resource names.

Load the script for the current session:

```bash
# bash
source <(kelos completion bash)

# zsh
source <(kelos completion zsh)

# fish
kelos completion fish | source

# powershell
kelos completion powershell | Out-String | Invoke-Expression
```

To persist completion across sessions, add the matching `source` line to your shell's startup file (e.g., `~/.bashrc` or `~/.zshrc`), or write the script to your shell's completions directory. Run `kelos completion <shell> --help` for shell-specific installation paths.

In addition to subcommands and flags, the following arguments complete dynamically by querying the configured cluster — a reachable kubeconfig and the relevant list permission in the active namespace are required:

| Command | Completes |
|---------|-----------|
| `kelos logs <TAB>` | task names |
| `kelos get task <TAB>` | task names |
| `kelos get session <TAB>` | session names |
| `kelos get taskspawner <TAB>` | taskspawner names |
| `kelos get workspace <TAB>` | workspace names |
| `kelos get agentconfig <TAB>` | agentconfig names |
| `kelos get workerpool <TAB>` | workerpool names |
| `kelos delete task <TAB>` | task names |
| `kelos delete session <TAB>` | session names |
| `kelos delete taskspawner <TAB>` | taskspawner names |
| `kelos delete workspace <TAB>` | workspace names |
| `kelos delete agentconfig <TAB>` | agentconfig names |
| `kelos delete workerpool <TAB>` | workerpool names |
| `kelos suspend taskspawner <TAB>` | taskspawner names |
| `kelos resume taskspawner <TAB>` | taskspawner names |
| `kelos session connect <TAB>` | session names |
| `kelos session reset <TAB>` | session names |

Enum-valued flags — `kelos run --type`, `kelos run --credential-type`, `kelos get --output`, and `kelos get task --phase` — complete from their fixed value set without contacting the cluster.

## Prometheus Metrics

The Kelos controller and spawner pods expose Prometheus metrics on their `/metrics` endpoint.

### Controller Metrics

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `kelos_task_created_total` | Counter | namespace, type, spawner | Total Tasks for which a Job was created |
| `kelos_task_completed_total` | Counter | namespace, type, spawner, phase | Total Tasks that reached a terminal phase |
| `kelos_task_duration_seconds` | Histogram | namespace, type, spawner, phase | Duration of Task execution from start to completion |
| `kelos_task_cost_usd_total` | Counter | namespace, type, spawner, model | Cumulative cost in USD of completed Tasks |
| `kelos_task_input_tokens_total` | Counter | namespace, type, spawner, model | Cumulative input tokens consumed by completed Tasks |
| `kelos_task_output_tokens_total` | Counter | namespace, type, spawner, model | Cumulative output tokens consumed by completed Tasks |
| `kelos_session_cost_usd` | Gauge | namespace, type | Sum of reported USD costs for existing Sessions |
| `kelos_session_input_tokens` | Gauge | namespace, type | Sum of input tokens for existing Sessions |
| `kelos_session_output_tokens` | Gauge | namespace, type | Sum of output tokens for existing Sessions |
| `kelos_reconcile_errors_total` | Counter | controller | Reconciliation errors |

The Session gauges group usage by namespace and `Session.spec.worker.type`.
They include suspended Sessions. Each gauge sums only Sessions that report
that field, including explicit zeros. A series disappears when the last Session
reporting that field in the group is deleted. Deleting a Session can reduce
the gauges, so they cannot measure historical spend. Each controller replica watching
the same Sessions reports the same totals. Avoid summing across those replicas.

`kelos_task_created_total` counts only Tasks that run as a Job; Tasks executed by a WorkerPool are not counted. `kelos_task_completed_total` and `kelos_task_duration_seconds` cover both. Comparing created against completed for a given `spawner` is therefore only meaningful for spawners that do not route to a WorkerPool.

### Spawner Metrics

Each spawner pod emits metrics scoped to its own TaskSpawner:

| Metric | Type | Description |
|--------|------|-------------|
| `kelos_spawner_discovery_total` | Counter | Completed discovery cycles |
| `kelos_spawner_discovery_errors_total` | Counter | Failed discovery cycles |
| `kelos_spawner_items_discovered_total` | Counter | Work items discovered |
| `kelos_spawner_tasks_created_total` | Counter | Tasks created by this spawner |
| `kelos_spawner_discovery_duration_seconds` | Histogram | Duration of discovery cycles |

### Scraping with Prometheus Operator

The Helm chart can ship optional [Prometheus Operator](https://github.com/prometheus-operator/prometheus-operator)
`PodMonitor` resources (`monitoring.coreos.com/v1`). They are disabled by
default so the chart installs on clusters without the Prometheus Operator CRDs.
Enable them via the `podMonitor` values:

| Value | Default | Description |
|-------|---------|-------------|
| `podMonitor.enabled` | `false` | Ship a PodMonitor for the control-plane pods (controller manager, webhook servers, slack server). They all run in the release namespace and expose the `metrics` port (8080). The Console server is not scraped — its 8080 port serves the web app, not metrics. |
| `podMonitor.interval` | `30s` | Scrape interval. |
| `podMonitor.scrapeTimeout` | `10s` | Per-scrape timeout. |
| `podMonitor.honorLabels` | `false` | Keep target-exposed labels when they collide with labels Prometheus would add. |
| `podMonitor.labels` | `{}` | Extra labels on the PodMonitor object(s); commonly used to match a Prometheus instance's `podMonitorSelector`. |
| `podMonitor.annotations` | `{}` | Extra annotations on the PodMonitor object(s). |
| `podMonitor.spawners.enabled` | `false` | Additionally ship a PodMonitor for long-lived spawner pods (event- and poll-based TaskSpawners). This PodMonitor selects the namespaces in `watchNamespaces` (all by default). The Prometheus service account needs permission to scrape pods in those namespaces. Cron-based (one-shot) spawners expose no metrics port and are not scraped. |

## Telemetry

The Helm chart omits telemetry when `watchNamespaces` is nonempty. By default, Kelos collects anonymous, aggregate usage data to help improve the project. A `kelos-telemetry` CronJob runs daily at 06:00 UTC and reports the following:

| Data | Description |
|------|-------------|
| Installation ID | Random UUID, generated once per cluster |
| Kelos version | Installed controller version |
| Kubernetes version | Cluster K8s version |
| Task counts | Total Tasks, breakdown by effective agent type and phase |
| Session counts | Total Sessions, breakdown by agent type and phase |
| TaskSpawner sources | TaskSpawner counts by configured source type |
| WorkerPool scale | WorkerPool counts by phase and aggregate desired, current, and ready replicas |
| Resource adoption | Number of each resource in the latest Kelos API version and TaskSpawner source types in use |
| Scale | Number of namespaces with Kelos resources |
| Usage totals | Aggregate cost (USD), input tokens, and output tokens |

No personal data, resource or namespace names, repository names, prompts, or source code is collected. Reports are sent as profile-less PostHog events.

### Disabling Telemetry

Install (or reinstall) with the `--disable-heartbeat` flag:

```bash
kelos install --disable-heartbeat
```

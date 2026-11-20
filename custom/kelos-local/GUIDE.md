# Kelos Local Guide: run a GitHub issue with `/kelos go`

Goal: comment `/kelos go` on a GitHub issue -> Kelos starts an agent pod on local
minikube -> Claude (via AWS Bedrock) implements it -> PR is opened -> status comment
appears on the issue.

> Status: this flow is **untested end to end**. The first real run is the test.
> AWS/EKS deployment is intentionally out of scope for now.

## How it works

```
GitHub issue --"/kelos go"--> TaskSpawner (polls every 1m)
   -> Task issue-<N> -> Job + pod
        init container : git clone Workspace repo -> /workspace/repo
        agent container: /kelos_entrypoint.sh "<prompt>"
                         -> claude --dangerously-skip-permissions -p "<prompt>"
                         -> Claude uses git + gh (GITHUB_TOKEN) to push branch + open PR
   -> sticky status comment on the issue (started / succeeded / failed)
```

Kelos only starts the pod, injects config and reports status. Claude does the coding
and opens the PR itself.

| Piece | Where it is defined |
|---|---|
| Repo + git token | `manifests/workspace.yaml` + Secret `github-token` |
| Trigger, prompt, limits, Bedrock env | `manifests/taskspawner-issues.yaml` |
| Generic rules, workflow, skill, implementer + reviewer subagents | `agent-config/team/` -> `manifests/agentconfig.yaml` (`make agentconfig`) |
| Stack notes (.NET SDK path, no Docker) | `agent-config/dotnet/` -> `manifests/agentconfig-dotnet.yaml` |
| Repo-specific guidance | the target repo's own `CLAUDE.md` / `AGENTS.md` (not in this repo) |
| Bedrock credentials | Secret `bedrock-credentials` (`make bedrock-sso`) |
| Cluster, versions, all commands | `Makefile` |

## Prerequisites

- Docker running, `minikube`, `kubectl`, `kelos` CLI, `aws` CLI v2, `make`
- Old `minikube` profile stopped (`minikube stop`) to free RAM (Docker has ~5.8 GiB)
- AWS SSO profile with Bedrock access: `<your-sso-profile>` (us-east-1)
- A **test GitHub repo** you own, with branch protection on `main`

## Step 1 - Prepare GitHub

1. Create/choose a throwaway repo. Create a small issue, e.g. "Add a --version flag".
2. Create a **fine-grained PAT** at https://github.com/settings/personal-access-tokens/new
   - Repository access: only the test repo
   - Permissions: Contents RW, Pull requests RW, Issues RW, Metadata R
3. Do not reuse your `gh` CLI token (its `repo` scope covers every repo).

## Step 2 - Configure files

```bash
cd custom/kelos-local
cp secrets/kelos.env.example secrets/kelos.env      # git-ignored
```
- `secrets/kelos.env`: set `GITHUB_TOKEN=...`; leave AWS/Claude lines empty (SSO script handles AWS)
- `manifests/workspace.yaml`: set `repo: https://github.com/<you>/<repo>.git` and `ref:` (default branch)

## Step 3 - Create cluster and install Kelos

```bash
export AWS_PROFILE=<your-sso-profile>
aws sso login --profile $AWS_PROFILE

make cluster cert-manager     # skip if the "kelos" minikube profile already exists
make install                  # Kelos controller; wait for: kubectl --context kelos -n kelos-system get pods
make secrets                  # creates github-token Secret
make bedrock-sso              # creates bedrock-credentials Secret from SSO
make bedrock-check            # MUST print "OK: pod can invoke ... on Bedrock"
make agentconfig apply        # AgentConfig, Workspace, TaskSpawner
make status
```

In a **second terminal**, keep credentials fresh:
```bash
AWS_PROFILE=<your-sso-profile> make bedrock-watch
```

## Step 4 - Trigger

Comment exactly `/kelos go` on the issue (commenter needs write access).
Comment `/kelos stop` to block it.

## Step 5 - Watch

```bash
kubectl --context kelos get taskspawner,tasks -w     # Task issue-<N> appears within ~1 min
kelos logs issue-<N> -f                              # live agent output
kubectl --context kelos get pods
```
On GitHub expect: a sticky status comment, branch `kelos-issue-<N>`, and a PR with `Closes #<N>`.

Success checks: Bedrock call works, the `implement-issue` skill/`CLAUDE.md` rules are
loaded (look for them in the logs), PR opened, nothing merged.

## Bedrock and SSO credentials

- Pods snapshot `bedrock-credentials` at start; a refresh does not affect running pods.
- SSO role credentials expire (often ~1h). `make bedrock-watch` re-exports every 20 min
  while your SSO session is alive and your Mac is awake. If the SSO session ends you get a
  macOS notification: run `aws sso login --profile <your-sso-profile>`.
- Model: `us.anthropic.claude-sonnet-5-5`; background model: `us.anthropic.claude-haiku-5-5`.
- The profile is a work  account: confirm this use is allowed.
- Long-lived hands-off credentials (IAM user, or IRSA on EKS) are a later step.

## Troubleshooting

| Symptom | Check / fix |
|---|---|
| No Task after 2 min | `kubectl --context kelos describe taskspawner issue-agent`; comment must be exactly `/kelos go`; token permissions |
| Task fails immediately | `kelos logs issue-<N>`; usually expired SSO (`make bedrock-sso`) or missing token permission |
| `bedrock-check` fails | Read the AWS error: expired token, model access not enabled, wrong region |
| Pod `Pending` / OOMKilled | Old minikube still running or too little memory; `make cluster MEMORY=...` after raising Docker memory |
| `/kelos go` again does nothing | Task name is deduplicated (`issue-<N>`): `kubectl --context kelos delete task issue-<N>` first |
| Skill/agent not used | Check logs for plugin load; verify `manifests/agentconfig.yaml` was regenerated and applied |
| Haiku/small-model errors | `ANTHROPIC_DEFAULT_HAIKU_MODEL` is set from memory of Claude Code settings, not Kelos docs; adjust env in the TaskSpawner |

## Safety and cost

- Agent runs with `--dangerously-skip-permissions`: it can do anything your token allows.
  Use a repo-scoped PAT and branch protection on `main`; PRs are never auto-merged.
- Limits in the TaskSpawner: `maxConcurrency: 1`, `maxTotalTasks: 20`. There is no dollar cap.
- Only collaborators with write access can trigger (`minimumPermission: write`).

## Customizing the agent

Edit files in `agent-config/team/` (`agentsMD.md`, `skills/<name>/SKILL.md`, `agents/<name>.md`) or `agent-config/dotnet/`,
then `make agentconfig apply`. New Tasks pick it up; running pods do not. The repo's own
`CLAUDE.md`, `AGENTS.md`, `.claude/` are also read by the agent.

## Cleanup

```bash
make destroy           # Kelos resources + secrets
make destroy-cluster   # whole kelos minikube cluster
```

## Command reference

`make cluster | cert-manager | install | secrets | bedrock-sso | bedrock-check | bedrock-watch |
agentconfig | apply | task | logs | status | stop-cluster | destroy | destroy-cluster | up | down`

## Later

- AWS deployment: EKS + IRSA (no static keys), Terraform for the IAM role, External Secrets for the GitHub token, Kustomize overlays `local` / `aws`.

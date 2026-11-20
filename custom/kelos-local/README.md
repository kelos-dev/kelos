# kelos-local: run Kelos on local minikube (personal customization)

Infrastructure as code for running Kelos on a dedicated local minikube cluster with Claude via AWS Bedrock (SSO),
a `/kelos go` issue-driven TaskSpawner, generic agent rules/subagents, and an optional .NET agent image.
Lives in `custom/` of the fork so it stays out of the upstream source tree (easy to rebase on upstream).

Targets Kelos **v0.64.0** (the version of your installed CLI is used for `--version`).

## Quick start
```bash
cd custom/kelos-local
cp config.mk.example config.mk                 # set REPO_URL, GIT_USER_EMAIL (git-ignored)
cp secrets/kelos.env.example secrets/kelos.env # set GITHUB_TOKEN (git-ignored)
export AWS_PROFILE=<your-sso-profile>; aws sso login
make cluster cert-manager install secrets bedrock-sso bedrock-check agentconfig apply
make console-open                              # optional web UI, http://localhost:8080 (token: make console-token)
```
Then comment `/kelos go` on an issue in the target repo. Full walkthrough: [GUIDE.md](GUIDE.md).

## Layout
| Path | Purpose |
|---|---|
| `Makefile` | every operation (cluster, install, secrets, Bedrock refresh, usage/export, console) |
| `manifests/` | Kustomize: Workspace template, TaskSpawner, AgentConfigs |
| `agent-config/team`, `agent-config/dotnet` | generic rules/workflow/subagents; .NET pod notes |
| `image/Dockerfile` | optional: official `claude-code` image + ICU + .NET SDK (no Go needed) |
| `scripts/` | secrets, SSO to Secret, Bedrock check, run export |
| `config.mk.example` | personal values (copy to git-ignored `config.mk`) |

## Optional .NET image
`make agent-image` builds `image/Dockerfile` into minikube. It was probe-tested (dotnet build/test as UID 61100) but the
TaskSpawner still uses the official image plus the Workspace `setupCommand` install. To switch, set `worker.image` in
`manifests/taskspawner-issues.yaml`, then drop the .NET install from the Workspace template and the
`DOTNET_SYSTEM_GLOBALIZATION_INVARIANT` env. That switch is untested end to end.

## Security
Never commit `secrets/kelos.env`, `secrets/console.token`, `config.mk` or `runs/` (all git-ignored). The Console token grants
full control, including shells in Session pods: use it only via `port-forward`.

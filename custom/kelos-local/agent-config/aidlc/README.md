# AI-DLC for Kelos (our own definition)

A plain-markdown AI-DLC that runs as a Kelos `AgentConfig` (`aidlc-config`). Nothing is installed in the pod and **no workflow files
are committed**: the GitHub issue holds all workflow state as comments, and the repository receives only the product change.
Adapted from [awslabs/aidlc-workflows](https://github.com/awslabs/aidlc-workflows) v2.11.5 (MIT-0, Copyright Amazon.com, Inc. or
its affiliates); each skill names the AWS stage file it came from.

| Path | What it is |
|---|---|
| `agentsMD.md` | Conductor: storage in comments, routes, labels, the author and reviewer protocols, escalation |
| `skills/aidlc-<stage>/SKILL.md` | One condensed AWS stage each (14 AWS stages plus `aidlc-pr-review`) |
| `agents/aidlc-*.md` | Role subagents: product, architect, developer, quality, reviewer |

## How it runs
1. `board-sync` (CronJob) labels issues whose board Status is Ready with `ready` and one `aidlc:profile-<p>` label from the board Size
   (`XS` bugfix, `S` express, `M`/`L`/`XL`/unset classic), moves board Status, and releases escalations.
2. The `aidlc` spawner (author) starts a Task for an issue with `ready` and a `/kelos go` comment from a collaborator. Each Task runs one
   slice: it edits the state comment, posts or edits the stage's artifact comment, adds `aidlc:needs-review` and exits.
3. The `aidlc-review` spawner starts an independent reviewer Task for issues labelled `ready` + `aidlc:needs-review`. The reviewer picks an
   expert lens for the stage (product lead, architect, quality and security), verifies the claims against the repository, posts an
   `APPROVE`, `CHANGES` or `ESCALATE` verdict comment and removes `aidlc:needs-review`.
4. `CHANGES` sends the next author slice back to revise. Approval moves it to the next stage. After the third `CHANGES` for a stage, or when
   only a human can decide, the reviewer adds `aidlc:escalated` and an escalation comment; a collaborator's reply releases it.
5. After build-and-test is approved the `pr-review` stage runs two rounds on the draft pull request: the reviewer lists every finding with a
   priority (P0 to P3) and the expert who should fix it; the author delegates the fixes to those expert subagents, commits and pushes; round 2
   reviews the whole PR again and its findings are fixed too (round 2 is skipped if round 1 is clean).
6. Only then the author marks the pull request ready and adds `aidlc:complete`. **A human merges the PR.**

## Differences from AWS AI-DLC
- Stages: workspace-detection, reverse-engineering, requirements-analysis, user-stories, domain-design, units-generation, contract-design,
  delivery-planning, functional-design, nfr-requirements, nfr-design, infrastructure-design, code-generation, build-and-test, plus our
  own pr-review. Not included: Ideation, Operation, CI pipeline, practices-discovery, refined-mockups.
- Approval is by reviewer agents, not a person. This is weaker than AWS's design, which requires an observed human turn at every gate
  and enforces it in code. Here nothing in code prevents an author agent from skipping a review: it relies on the conductor's
  instructions and on the label flow (the author spawner excludes issues labelled `aidlc:needs-review`). The human checkpoints are
  escalations and the merge.
- No engine: no hooks, sensors, learnings diary, ensembles, traceability.json. Artifacts are comments (65,536-character limit each).
- Profiles are fixed at three routes (see `agentsMD.md`); AWS ships eleven plus an adaptive composer.
- Reverse-engineering and nfr/infrastructure design templates were rebuilt from the stage text where the AWS template files were
  not part of the stage source; compare with upstream before relying on exact section names.

## Large-scale and architecture work (Kelos additions)
- **Decision records:** every design stage records decisions as `D<n>: decision | context | options (>=2) | consequences | reversibility | needs human`.
- **Forced escalation:** a decision marked `needs human: yes` (irreversible or touching data stores, public contracts, auth or tenancy, destructive
  migrations, new vendors, security boundaries or costly infrastructure) is never answered by an agent; the reviewer escalates until a human answers.
- **Per-Unit pull requests (classic):** one stacked pull request per Unit, each with its own two review rounds; a human merges them in order.
- **Interactive design:** `make design-session` starts a Kelos Session where you talk with the drafting architect (MODE design); results can be posted to
  an issue as decision records for the author and reviewer agents to build on.
- Still untested end to end: the design stages, stacked Unit PRs and the design Session have not run on a real issue.

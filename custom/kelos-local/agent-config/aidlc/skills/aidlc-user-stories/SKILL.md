---
name: aidlc-user-stories
description: Produces personas and INVEST user stories with acceptance criteria and requirement traceability. Classic profile only, when user-facing or complex; ends in a gate.
---
# User Stories

> **Kelos edition:** files named below under `aidlc-docs/` are sections of this stage's artifact comment on the issue, never committed files; `aidlc-state.md` is the state comment and there is no audit file. A "gate" means ending the slice with the label `aidlc:needs-review`: an independent reviewer agent approves or requests changes (the conductor defines the author and reviewer protocols). Only product changes are committed.

## When it runs
- Phase: Inception. Only on the `classic` route, after requirements-analysis. `bugfix` and `express` do not include it.
- Execution: CONDITIONAL. Execute when user-facing features, multiple personas, complex business logic, or cross-team work is involved. Skip for pure refactoring, isolated bug fixes, infrastructure-only changes, or developer tooling.
- Whichever way the decision goes, write the assessment (Step 1). If skipping, record `skipped: <reason>` in the state file and `STAGE_SKIPPED` in the audit log, then continue to the next stage.

## Inputs
- `aidlc-docs/inception/requirements-analysis/requirements.md` (required), with its FR/NFR IDs.
- If brownfield: `business-overview.md` and `component-inventory.md` from `aidlc-docs/inception/reverse-engineering/`.
- Team practices documented in the repo (contributing guides, definition of done), if any.

## Steps
1. Validate that stories are needed. Weigh project type, user-facing scope and complexity signals, and write `user-stories-assessment.md` (see Artifacts). If the decision is Skip, stop here as described under "When it runs".
2. Load prior context: `requirements.md` and, for brownfield, the relevant reverse-engineering artifacts.

Part 1: Planning
3. Create the story plan with questions in `user-stories-questions.md`, covering:
   - persona development approach: who are the users, what are their goals
   - story format using INVEST (Independent, Negotiable, Valuable, Estimable, Small, Testable)
   - story prioritization: MoSCoW (Must / Should / Could / Won't Have) per story based on the requirements; the MVP boundary is decided later in Delivery Planning, story priorities inform it
   - breakdown approach options: by feature, persona, workflow, domain area, or epic
   - embedded questions with `[Answer]:` lines on personas and story granularity
4. Collect answers per the conductor's questions convention. If answers are needed to proceed, the gate is the questions: present them and stop.
5. Analyze answers (mandatory ambiguity analysis): scan every response for vague language ("mix of", "not sure", "depends"), check for contradictions, identify missing details, and write follow-up questions if any ambiguity is found.
6. Summarize the plan (persona count, story count, breakdown approach) at the top of `stories.md` or in the gate comment, then proceed straight to generation. The human reviews plan and generated stories together at the gate. If a human reply already asked for changes to the plan, apply it before generating.

Part 2: Generation
7. Draft `personas.md` and `stories.md` from the approved plan (see Artifacts).
8. Review the draft from each angle yourself, in turn, and revise: user experience and persona fidelity; implementability and story sizing; testability of every acceptance criterion. Where a judgment call remains between legitimate positions, add it to the questions file with a blank `[Answer]:` rather than deciding it.
9. Write element-level traceability: `traceability.md` listing every `FR` and `NFR` ID from `requirements.md` with a status and target. A requirement with sub-requirements is traced through its `FR{n}.{m}` IDs and needs no row of its own. Statuses: `OK` (target names one or more existing `US{x}.{y}` IDs in `stories.md`), `Deferred` (only with a named downstream stage), `N/A` (only with a justification), `GAP` (unresolved; fix before the gate or report it in the gate comment).
10. Quality check: every FR/NFR has a row; every `OK` target exists in `stories.md`; every story has acceptance criteria with IDs and a priority; stories pass INVEST; IDs are unique and stable.
11. Gate (below). Quote any maintained dissent or unresolved judgment call verbatim in the gate comment.

## Artifacts
Under `aidlc-docs/inception/user-stories/`:
- `user-stories-assessment.md`: Decision (Execute or Skip); Rationale; Factors considered (project type, user-facing scope, complexity signals); if executing, key areas where stories add the most value; if skipping, what alternative coverage exists (for example requirements alone are sufficient).
- `user-stories-questions.md`: plan and questions with answers.
- `personas.md`: persona definitions (name, role, goals, pain points, context); persona relationships and priority ranking.
- `stories.md`: stories in the form "As a [persona], I want [goal], so that [benefit]", each with a stable `US{group}.{seq}` ID (e.g. `US1.1`); acceptance criteria per story, each with a three-segment `AC{group}.{seq}.{n}` ID (e.g. `AC1.1.1`); priority (Must/Should/Could/Won't Have); dependencies and relationships; INVEST compliance notes.
- `traceability.md`: table `Requirement ID | Status | Target`, for example `FR1 | OK | US1.1, US1.2`, `NFR1 | Deferred | nfr-requirements`, `FR2 | GAP | -`.

## Depth
Standard only: the stage does not run on the minimal-depth profiles. Scale by size within `classic`: a few personas and a story per feature area for a modest change; more granular epics and stories with full acceptance criteria for large or cross-team work. Never invent personas or stories with no requirement behind them.

## Questions
File: `user-stories-questions.md` following the conductor's questions convention (lettered options, final `X. Other (please specify)`, blank `[Answer]:`, proposed default). Categories: persona development approach (who the users are, goals); story format and INVEST granularity; prioritization (MoSCoW); breakdown approach (feature, persona, workflow, domain area, epic); plus any judgment calls raised during the self-review.

## Gate
Yes. The reviewer approves the personas, stories, acceptance criteria and requirement coverage as the basis for Units generation. The review follows the conductor's reviewer protocol.

Adapted from awslabs/aidlc-workflows v2.11.5 core/aidlc-common/stages/inception/user-stories.md (MIT-0).

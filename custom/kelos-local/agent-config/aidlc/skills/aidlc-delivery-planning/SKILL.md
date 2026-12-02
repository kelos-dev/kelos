---
name: aidlc-delivery-planning
description: Plans the Bolt sequence through the Unit DAG, with rationale and external dependencies, and audits Inception completeness. Capstone Inception stage, classic profile, always runs.
---
# Delivery Planning

> **Kelos edition:** files named below under `aidlc-docs/` are sections of this stage's artifact comment on the issue, never committed files; `aidlc-state.md` is the state comment and there is no audit file. A "gate" means ending the slice with the label `aidlc:needs-review`: an independent reviewer agent approves or requests changes (the conductor defines the author and reviewer protocols). Only product changes are committed.

This stage chooses the path through the dependency DAG that Units Generation produced. Economic value cannot be derived from the DAG; it is a human judgement.

## When it runs
- Phase: Inception. Profile: `classic` only.
- Execution: ALWAYS for `classic`, after `aidlc-units-generation` (the two travel together).
- Ends in a gate. Approval moves the workflow into Construction.

## Inputs
- `aidlc-docs/inception/requirements-analysis/requirements.md`
- `aidlc-docs/inception/user-stories/stories.md` (if produced)
- `aidlc-docs/inception/units-generation/unit-of-work.md`, `unit-of-work-dependency.md`, `unit-of-work-story-map.md`
- Reverse-engineering notes under `aidlc-docs/inception/reverse-engineering/` (if produced)
- Any practices stated in the repo (contribution guide, CI config, branch and merge conventions) for base branch, walking-skeleton stance, parallel vs serial work.

## Definitions (for you; gloss each term in one clause at its first use in questions and artifacts, and make each file stand alone)
- **Bolt**: a planned Construction delivery slice: one or more Units with a Definition of Done, a confidence hypothesis and ownership. First user-facing mention: "a Bolt (one build pass over a piece of the work, ending in something that runs)", then just "Bolt".
- **Confidence hypothesis**: the observable behaviour that shipping the Bolt validates or falsifies (e.g. "latency stays under 200ms at 1k rps").
- **WSJF** (Reinertsen/SAFe): sequence score = (user-business value + time criticality + risk-reduction value) / job size; higher ships first.
- **Walking skeleton** (Cockburn): the first Unit in DAG order delivers the smallest working end-to-end slice through the relevant integration points; its design and code finish before later Units, and a real integrated check demonstrates it.
If a term cannot be defined in a clause, use plain words instead.

## Steps
1. Load all Inception artifacts above.
2. Write `delivery-planning-questions.md` (see Questions) with a proposed default for each.
3. Collect answers per the questions convention. Validate that the chosen Bolt sequence respects the dependency DAG; flag every deviation from topological order and justify it in the rationale artifact.
4. If a walking skeleton applies: confirm the first Unit in DAG order is the smallest working integrated slice, name its expected demo and the real project check that proves it end to end, and make its prerequisites explicit. If the decomposition cannot support that slice, go back to `aidlc-units-generation` before Construction. Reordering only `bolt-plan.md` does not change which Unit is built first, so never describe a design-stage review as a shipped skeleton.
5. Write the four artifacts below.
6. Construction settings: Units are built one at a time, in `unit-of-work-dependency.md` order (conductor, Construction rules). Record that in `bolt-plan.md`. Propose one real project check (from the repo, e.g. `make test`, `pytest`, `bun test`, `make check`) to verify each completed Unit and, with a walking skeleton, the integrated slice. It must run every test level the project requires plus the coverage check. When a required level cannot run in this pod (no Docker, no running service), say so next to the proposal, listing which tests it will not run and why. Never pick a narrower command to dodge a missing runtime without saying so, and never answer the gap with "CI runs them" when the repo has no CI. If no runnable check exists yet (greenfield), record it as undecided and say the first Code Generation plan will ask. Never invent a placeholder. The reviewer approves the command at this gate; never treat silence as approval.
7. Phase boundary verification: read the coverage table in `unit-of-work-story-map.md` and the stories/requirements it covers. Confirm no unresolved `GAP`, orphan Unit or story, invalid target, or missing upstream ID. Write `phase-check-inception.md` with a PASS/FAIL verdict at the top and the consolidated findings. If anything remains, do not present the gate as ready: revisit the owning stage.
8. Update `aidlc-docs/aidlc-state.md` and `aidlc-docs/audit.md`, then end the slice per the conductor's author protocol.

## Artifacts
Folder: `aidlc-docs/inception/delivery-planning/`
- `bolt-plan.md`: the ordered Bolt sequence. Per Bolt: included Unit(s), walking-skeleton marker if applicable, Definition of Done, confidence hypothesis ("what will shipping this Bolt prove?"), expected demo. Also records the Construction order, the proposed verification command (or "undecided") and the tests it will not run in this pod.
- `team-allocation.md`: Bolt-to-builder assignment. There is no team-formation stage: plan the AI agent pod for every Bolt, with human reviewers at the gates. Multiple teams would make this the Program Board analog; note it only if the issue says so.
- `risk-and-sequencing-rationale.md`: why the order. WSJF-style scoring, or the risk-first, walking-skeleton-first or value-first argument, citing the heuristic used (Cohn, Reinertsen CD3 or SAFe WSJF). Lists any deviation from topological order with justification.
- `external-dependency-map.md`: gated items (external APIs, data availability windows, approval lead times, other teams' hand-offs) mapped to the Bolts that consume them, with owner, lead time, blocked Bolt and fallback. Lightweight or empty when fully self-contained.
- `phase-check-inception.md`: the audit from step 7.
- `delivery-planning-questions.md`: the answered questions.

## Depth
- Standard (classic): all files in full; per-Bolt entries complete.
- Minimal (a single Unit or trivial plan): one Bolt entry, a short rationale, `external-dependency-map.md` stating "none", and the audit still performed.

## Questions
File: `aidlc-docs/inception/delivery-planning/delivery-planning-questions.md`, conductor convention. Strategic (one answer per project):
- Build first: riskiest parts, most valuable parts, a thin end-to-end slice proving it all hangs together, or a mix (say where each applies)?
- Score and rank with a formal model (WSJF-style: value and urgency against size)? How much weight on risk, value, size?
- Bolt size: a single Unit, several related Units bundled, or thin slices cutting across Units?
- Can Bolts be built at the same time, or one after another?
- Anything outside the team that can hold us up (APIs, data, approvals, hand-offs)? Per item: owner, duration, Bolt blocked, plan if it slips.
- What worries you most, so we tackle it early?
Per Bolt (one set per Bolt in the plan):
- Which Units does it bundle?
- Is it the walking skeleton? If yes, which parts of the architecture does it prove out?
- What must be true for it to count as done?
- What will shipping it tell us that we do not know yet?
Plus the verification command proposal from step 6.

## Gate
Yes. The reviewer approves the Bolt plan, rationale, external dependencies, the verification command and the passing Inception-to-Construction audit. End the slice per the conductor's author protocol.

Adapted from awslabs/aidlc-workflows v2.11.5 core/aidlc-common/stages/inception/delivery-planning.md (MIT-0).

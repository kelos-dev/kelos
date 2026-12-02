---
name: aidlc-units-generation
description: Decomposes the work into Units of Work with a cycle-free dependency DAG and a requirement/story-to-Unit map. Inception stage, classic profile, always runs.
---
# Units Generation

> **Kelos edition:** files named below under `aidlc-docs/` are sections of this stage's artifact comment on the issue, never committed files; `aidlc-state.md` is the state comment and there is no audit file. A "gate" means ending the slice with the label `aidlc:needs-review`: an independent reviewer agent approves or requests changes (the conductor defines the author and reviewer protocols). Only product changes are committed.

This stage produces the dependency DAG (topology). It describes what can depend on what. It MUST NOT recommend a build order or name a critical path: the Delivery Planning stage chooses the economic sequence.

## When it runs
- Phase: Inception. Profile: `classic` only (not in `bugfix` or `express`).
- Execution: ALWAYS for `classic`. It travels with `aidlc-delivery-planning` (both run).
- Ends in a gate.

## Inputs
- `aidlc-docs/inception/requirements-analysis/requirements.md` (required)
- `aidlc-docs/inception/user-stories/stories.md` (if produced)
- Existing-code knowledge from `aidlc-docs/inception/reverse-engineering/` (if produced), used as the de-facto component catalogue. There is no separate domain-design stage: derive components from requirements, stories and the repo. Never invent the content of a missing artifact.
- Any architecture decisions or boundary constraints found in the repo or issue (for example, two components that must stay separately deployable cannot be bundled into one Unit).
- Mockups or interaction specs, if the issue or repo provides them: every screen, control and command shown needs a Unit that builds it.

## Steps
Part 1, planning:
1. Load the inputs above.
2. Write `units-generation-questions.md` (see Questions). Propose a default per question.
3. Collect answers per the questions convention. Run an ambiguity analysis: vague language, contradictions, missing details. Add follow-up questions for any ambiguity found and resolve them before continuing.
4. Present the decomposition plan: boundary strategy, estimated Unit count, dependency structure, and the proposed `kind` per Unit, so the human confirms the design-artifact scope each Unit carries into Construction. If answers are still missing, the gate is the questions (conductor).
5. If the human wants the first Unit to be the smallest working integrated slice (walking skeleton), shape the first Unit in DAG order so it has enough real implementation to run its integration path end to end. Do not make it an isolated design document or a layer that cannot run without later Units. Respect real dependencies and boundaries; if the decomposition is incompatible, raise it with the human. Value-first or risk-first ordering of the rest belongs to Delivery Planning.

Part 2, generation (after the plan is settled):
6. Write the three artifacts below.
7. Build the coverage table in the story map (see Artifacts) and verify that every ID is assigned and every Unit has rows.
8. Update `aidlc-docs/aidlc-state.md` and `aidlc-docs/audit.md`, then end the slice per the conductor's author protocol.

## Artifacts
Folder: `aidlc-docs/inception/units-generation/`

`unit-of-work.md`
- Unit definitions: name, description, boundaries.
- Table with `Unit ID` and `Directory`. Each Unit gets a stable short ID `U{n}`; its directory name is `u{n}-{description}` (lowercase letter, then lowercase letters, digits or hyphens, max 64 chars). Construction artifacts go under `aidlc-docs/construction/<unit-name>/`.
- Responsibilities: what each Unit owns and delivers.
- Deployment model per Unit: standalone, shared, embedded.
- Relative complexity per Unit: S/M/L/XL.
- Kind per Unit: `service` (deployed executable) | `spec` (contract/schema consumed in place) | `ui` (frontend surface) | `packaging` (build/distribution artefacts) | `library` (reusable code, no standalone runtime). Kind decides which construction design artifacts apply (a spec owes no scalability doc, a packaging Unit no business-logic model). Omit only if none fits; an untagged Unit gets the full design-artifact set.
- Implementation notes and constraints per Unit.

`unit-of-work-dependency.md`
- Dependency DAG as directed edges ("A depends on B"), cycle-free. A Unit depends on every Unit whose code its own code or tests need to build or pass. Units with no edge between them may be built independently, so each Unit's code and tests must pass with its own code, the Units it depends on, and the project as it stands.
- Integration points between Units (APIs, shared data, events).
- Parallel opportunities: sets of Units with no dependency between them.
- If a walking skeleton was chosen: identify the first Unit in DAG order as the integrated slice and explain how it runs before later Units.
- REQUIRED fenced `yaml` edge block, the machine-readable mirror of the prose. Every Unit named exactly once, every `depends_on` entry a declared Unit, no self-dependency, acyclic, `kind` (when present) one of the five values:
```yaml
units:
  - name: <unit-name>
    kind: service
    depends_on: []
  - name: <another-unit>
    kind: spec
    depends_on: [<unit-name>]
```
- Topology only: no "recommended build order", no critical path.

`unit-of-work-story-map.md`
- One row per upstream item. With `stories.md`, key every row by `USx.y`. Otherwise key by `FR` (optionally an `NFR` row for an NFR this scope also traces); a requirement with sub-requirements is traced through its `FR{n}.{m}` IDs. Each row names the implementing Unit ID and directory, e.g. `| US1.1 | U1 | u1-ledger |`; separate several Units in one cell with `;`. Every Unit named on a row traces all of that row's acceptance criteria in its Functional Design, so name a Unit only when it implements part of that item.
- Rows that span several Units (cross-cutting concerns).
- If mockups exist: every screen, control and command belongs to a Unit whose responsibilities say it builds it. An unowned screen is a plan gap.
- With `stories.md`: a story whose row names only `library`, `spec` or `packaging` Units must also name the Unit that builds its screen, command or endpoint, or say how it is reached in a `Reached through` column: `existing: <where>` when the product already has it, `interface` when the caller is a developer or another system. If one answer holds for all stories, write `Reached through: <answer>` once below the table.
- Implementation order within each Unit.
- A story the human decides no Unit builds (handled outside Construction): write `none` in its Units cell and, in the coverage table, mark it `Deferred` with the reason and where it is handled. `N/A` does not settle it.
- A finished Unit keeps its built work as is: give it no new story or criterion.
- Coverage table (replaces any generated traceability file): every enumerated ID (every `USx.y`, or every `FR`/`FR{n}.{m}` when no stories) with status `OK` (target = one Unit ID or directory that also appears on that ID's row), `Deferred`, or `GAP`. No `GAP` may remain at the gate.

## Depth
- Standard (classic): all three artifacts in full, with the edge block and the coverage table.
- Minimal (only if the human asks for a lighter run): a single Unit may be proposed, but still produce all three files with short content and a one-node edge block.

## Questions
File: `aidlc-docs/inception/units-generation/units-generation-questions.md`, using the conductor's questions convention. Categories:
- Unit boundary strategy: by service, feature, domain, or deployment target.
- Unit granularity: coarse-grained vs fine-grained.
- Dependency ordering: strict topological only, or parallelism between independent Units.
- Integration points and contracts between Units: APIs, shared data, events.
- Deployment model: monolithic deploy, independent deploy, hybrid.

## Gate
Yes. The reviewer approves the Unit decomposition: Units with kinds, the dependency DAG and the requirement/story-to-Unit map. End the slice per the conductor's author protocol.

Adapted from awslabs/aidlc-workflows v2.11.5 core/aidlc-common/stages/inception/units-generation.md (MIT-0).

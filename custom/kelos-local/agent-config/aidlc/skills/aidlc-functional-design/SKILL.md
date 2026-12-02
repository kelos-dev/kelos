---
name: aidlc-functional-design
description: Designs a Unit's entities, business rules, workflows and (for UI) components, technology-agnostic. Construction stage, per Unit, classic profile, conditional on new data models or business logic.
---
# Functional Design

> **Kelos edition:** files named below under `aidlc-docs/` are sections of this stage's artifact comment on the issue, never committed files; `aidlc-state.md` is the state comment and there is no audit file. A "gate" means ending the slice with the label `aidlc:needs-review`: an independent reviewer agent approves or requests changes (the conductor defines the author and reviewer protocols). Only product changes are committed.

A design stage: artifacts describe business logic, domain models and rules at an architectural level, not implementation-ready code. Complete function bodies, class implementations and framework-specific code belong to Code Generation. Limit code to short illustrative snippets (pseudocode or interface-level, 15 lines or fewer) that clarify a design decision. Artifacts are technology-agnostic: no code, no SQL, no framework references.

## When it runs
- Phase: Construction, once per Unit, in the order of `units.md` and the delivery plan. Profile: `classic` only.
- Execution: CONDITIONAL. Run when the Unit needs new data models, complex business logic or business rules designed. Skip (record `skipped: <reason>` in state and audit) for simple logic changes with no new business logic.
- Runs without a stop of its own (conductor, Construction rules); its approval comes with the Unit's later gate.

## Inputs
- `aidlc-docs/inception/units-generation/unit-of-work.md` and `unit-of-work-story-map.md` (the Unit's definition, kind and assigned stories)
- `aidlc-docs/inception/user-stories/stories.md` for the acceptance criteria (`ACx.y.z`) of those stories (if produced)
- `aidlc-docs/inception/requirements-analysis/requirements.md`
- `aidlc-docs/inception/reverse-engineering/` for existing-code knowledge (if produced). With no separate domain-design stage, treat existing code structure as the de-facto domain design.
When an input is absent, work from what exists. Never invent the content of a missing artifact.

## Steps
1. Read the Unit context from the inputs above.
2. Write `functional-design-questions.md` covering the focus areas below, with a proposed default for each. At standard depth, sweep each component for error and edge-case corners (empty/missing input, limits, duplicates, concurrency, partial failure, permissions, retries); carry forward corners the requirements already settled and ask only the open ones that need human judgement.
3. Collect answers per the questions convention. Run an ambiguity analysis: vague answers ("mix of", "not sure", "depends"), contradictions between answers, missing details needed to generate artifacts. Add follow-up questions for any ambiguity and resolve them before step 4. If answers are missing, the gate is the questions (conductor).
4. Generate the artifacts below.
5. Build the coverage table (see Artifacts) and confirm every ID is `OK`, `N/A`, handed to another Unit, or `Deferred`; no `GAP` may remain.
6. Update `aidlc-docs/aidlc-state.md` and `aidlc-docs/audit.md`, summarize the design in the pull request, and continue to the next stage of this Unit.

## Artifacts
Folder: `aidlc-docs/construction/<unit>/functional-design/`. Which files apply depends on the Unit kind: `entities.md` and `rules.md` for `service`, `spec`, `library`; `functional-spec.md` for `service`, `spec`, `ui`, `library`; `frontend-components.md` for `ui`; an untagged Unit gets all.
- `entities.md`: the entity model. A fenced `yaml` source-of-truth block listing each entity with description, attributes (name, logical type, required/unique, references, allowed values, defaults, min/max, constraints), entity-level constraints, and relationships (cardinality and direction). Follow with a short human-readable summary of the entity set.
- `rules.md`: the business rules. A fenced `yaml` source-of-truth block listing each numbered rule (`id: BRx.y`, i.e. `BR{group}.{seq}`, e.g. `BR1.1`) with statement, category (validation/authorization/constraint/calculation/policy), what it applies to, trigger, logic (IF...THEN in plain language), violation behaviour, and source (`FR{n}`/`NFR{n}`). Follow with a short rules summary table.
- `functional-spec.md`: the behavioural specification and source of truth for workflows and state machines: numbered step sequences per use case and lifecycle-entity state transitions (neither is captured by entities or rules). It also carries two derived views: an entity-relationship `mermaid` diagram (derived from `entities.md`, whose YAML is the source of truth) and a rules summary (derived from `rules.md`). For a UI-only Unit without `entities.md`/`rules.md`, it is self-contained and authoritatively specifies interaction workflows and screen/state transitions from the Unit definition and requirements. When `stories.md` exists, name it beside the stories (`USx.y`) this Unit implements.
- `frontend-components.md` (CONDITIONAL, only if the Unit includes frontend/UI): component hierarchy, props/state design, interaction flows, form validation rules, API integration points.
- Coverage table (in `functional-design.md` or at the end of `functional-spec.md`), one row per ID this Unit answers for, all initially `GAP`:
  - With `stories.md` and the story map: every `ACx.y.z` of every story the map assigns to this Unit, including criteria of a shared story that another Unit delivers.
  - Otherwise with the story map: every `FR` on this Unit's rows.
  - Otherwise: every `FR` Requirements Analysis recorded.
  - A requirement with sub-requirements is traced through its `FR{n}.{m}` IDs and needs no row of its own.
  - Set each row: `OK` with a target naming one or more `BRx.y` that exist in `rules.md` (a Unit that writes no `rules.md`, such as `ui`, instead names `functional-spec.md` or `frontend-components.md`, which must exist); `N/A` with the reason as target (e.g. "not offered in this release"); hand-off to another Unit by naming only that Unit (directory or `U{n}`), which must be on the story's row in the story map and counts as built only when that Unit builds it; `Deferred` with the later stage that covers it; or `GAP` while uncovered.
  - Add a `reverse` list for rules that intentionally have no upstream ID (e.g. `BR1.3`: technical validation rule). Any unexplained rule counts as an orphan.

## Depth
- Minimal: only the files the Unit kind needs, short rules and a single main workflow; edge-case sweep limited to obvious failures.
- Standard (classic): full YAML blocks, state machines for lifecycle entities, edge-case sweep, derived diagram and rules summary.
- Scale to the Unit: a thin `spec` or `packaging` Unit carries little; a core domain Unit carries the full set.

## Questions
File: `aidlc-docs/construction/<unit>/functional-design/functional-design-questions.md`, conductor convention. Focus areas:
- Business logic workflows and algorithms
- Domain models and entity relationships
- Business rules, constraints and validation logic
- Data flow and transformations
- Integration points with other Units or external systems
- Error handling and edge cases
- Frontend components: hierarchy, props/state, interaction flows, form validation
- Business scenarios: end-to-end user journeys, happy and unhappy paths, concurrency edge cases

## Gate
No stop of its own: per the conductor, Construction design stages run without a gate. Record the stage as complete in the state comment and continue; the reviewer reviews these artifacts at the Code Generation plan gate or earlier if they comment on the pull request. Questions that cannot be defaulted are the only reason to stop.

Adapted from awslabs/aidlc-workflows v2.11.5 core/aidlc-common/stages/construction/functional-design.md (MIT-0).

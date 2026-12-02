---
name: aidlc-domain-design
description: Identifies the logical building blocks (components) of the system, their responsibilities, interactions and entity ownership, with a decision log. Inception stage, classic profile, conditional.
---
# Domain Design

> **Kelos edition:** files named below under `aidlc-docs/` are sections of this stage's artifact comment on the issue, never committed files; `aidlc-state.md` is the state comment and there is no audit file. A "gate" means ending the slice with the label `aidlc:needs-review`: an independent reviewer agent approves or requests changes (the conductor defines the author and reviewer protocols). Only product changes are committed.

Identify and detail the logical building blocks of the system: the components you will write code for. A component is a bounded piece of software with its own business logic, entities and lifecycle: code you write, not infrastructure you deploy. Databases, caches, queues and third-party services are dependencies OF components, not components.

This stage does NOT decide deployment topology (Units Generation does) and does not choose the tech stack or NFR patterns (the NFR and infrastructure stages do).

## When it runs
- Phase: Inception. Profile: `classic` only (not in `bugfix` or `express`).
- Route position: requirements-analysis, user-stories, **domain-design**, units-generation, contract-design, delivery-planning.
- Execution: CONDITIONAL. Run when new components or logical building blocks are needed. Skip when changes are modifications to existing components only: mark the route `[S]` with the reason in the state comment.
- Ends in a gate.

## Inputs
- Requirements and, if produced, stories sections from their artifact comments (requirements required).
- On existing code: the reverse-engineering artifact (architecture, component inventory, dependencies) and the repo itself.
- Never invent the content of a missing artifact. There are no mockups or design-agent output in this version: derive UI structure only from the requirements, stories and repo.

## Steps
1. Load the inputs above.
2. Write the questions section (see Questions), each with a proposed default.
3. Collect answers per the conductor's question convention. Run a MANDATORY ambiguity analysis: vague language, contradictions, missing details. Add follow-up questions for any ambiguity and resolve them before continuing.
4. Generate the component catalogue (see Artifacts). When a decomposition has more than one viable approach, present the options before recording the decision: Option A and Option B each with pros, cons and reversibility, then a recommendation tied to responsibilities and change rate. The reviewer decides whether the default is acceptable; record the chosen decomposition and an "Alternatives rejected" note in the Rationale. If only one decomposition is viable, say why and skip the options.
5. Record decisions (see Decision records).
6. Build the coverage table: every `USx.y` (or, with no stories, every `FR`; a requirement with sub-requirements is traced through its `FR{n}.{m}` IDs) mapped to the component or entity that realizes it, status `OK` or `GAP`. Method- and API-level targets belong to Contract Design and Functional Design. Resolve every GAP or state why it stays open.
7. Update the state comment and end the slice per the conductor's author protocol.

## Artifacts
Sections of the artifact comment `<!-- aidlc:artifact stage=domain-design -->`:

**Questions**: see Questions.

**Components** (the source of truth is a fenced `yaml` block near the top; the human view is derived from it):
```yaml
components:
  - name: <ComponentName>            # PascalCase, unique
    summary: <one-line purpose>
    behaviour: <business rules, validation, security constraints, key behaviours>
    responsibilities: [<what it owns>]
    depends_on:                      # components it CALLS ([] if none)
      - {component: <Other>, interaction: <why>, style: sync|async|event}
    dependents:                      # components that CALL it ([] if none)
      - {component: <Other>, interaction: <why>}
    external_dependencies:           # infra or third-party it USES (optional)
      - {name: <e.g. PostgreSQL>, kind: database|cache|queue|object-store|third-party-api|other, purpose: <use>}
    entities:                        # owned by THIS component ([] if none)
      - {name: <Entity>, identifier: <attr>, attributes: [<attr>], references: [{entity: <Other>, owned_by: <Component>, relationship: <plain language>}]}
```
Capture entities at ownership and shape level only (owner, identifier, attribute names, cross-component references): no data types, constraints or cardinality, which belong to Functional Design. Well-formedness: component names unique; every `component:` and `owned_by` is declared; no self-dependency; `depends_on` and `dependents` symmetric; every entity has exactly one owner and an identifier; every `references.entity` is declared under its `owned_by` component; the graph is acyclic (explain any deliberate cycle in the Rationale). Infrastructure is `external_dependencies`, never a component.

**Human view** (derived from the block): a mermaid component diagram (one node per component, one labelled edge per `depends_on`); Component Summary table `| Component | Purpose | Depends On | Dependents | Entities Owned |`; Entity Ownership table `| Entity | Owning Component | Identifier | Attributes | References |`; External Dependencies table `| Component | Dependency | Kind | Purpose |`; Rationale table (why each component is separate: lifecycle, concern, data ownership or change rate).

**Decision records** and **Coverage table**: see Steps 5 and 6.

## Decision records
Record every significant design decision (component boundaries, entity ownership, interaction styles, any deliberate cycle) in the artifact comment, one line each, in this form:
`D<n>: <decision> | context | options considered (at least two, with why rejected) | consequences | reversibility: easy|hard|irreversible | needs human: yes|no`
If there is no significant decision (one obvious decomposition), say so in a single record instead of leaving the section empty.
A decision is `needs human: yes` when it is hard or irreversible to undo or touches any of: data store or engine choice, public API or contract breaking change, authentication or tenancy model, destructive data migration, new external vendor or dependency, security boundary, cost-significant infrastructure. The reviewer ESCALATES any `needs human: yes` decision with no explicit human answer on the issue. The author must not answer such a decision itself: propose a default and list it under a "Needs human" heading.

## Depth
Standard (classic): the full catalogue, human view, decision records and coverage table; keep each short enough to review.

## Questions
Use the conductor's question convention (lettered options, `[Answer]:` line, proposed default). Categories:
- Component boundaries (what is a distinct building block, and why).
- Entity ownership (exactly one owning component each; ambiguity is a design smell).
- Component responsibilities (what business logic each owns).
- Interaction between components (who calls whom, and why).
- Integration with existing components (existing code).
- UI component structure (if user-facing, from requirements and stories only).

## Gate
Yes. The reviewer (architect lens) approves the catalogue, ownership, decision records and coverage. End the slice per the conductor's author protocol.

Adapted from awslabs/aidlc-workflows v2.11.5 core/aidlc-common/stages/inception/domain-design.md (MIT-0), with Kelos decision-record rules added.

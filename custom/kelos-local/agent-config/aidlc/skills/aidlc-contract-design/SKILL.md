---
name: aidlc-contract-design
description: Pins down the formal contracts (inter-unit boundaries and public or external APIs) with specs, ownership and versioning rules. Inception stage, classic profile, conditional.
---
# Contract Design

> **Kelos edition:** files named below under `aidlc-docs/` are sections of this stage's artifact comment on the issue, never committed files; `aidlc-state.md` is the state comment and there is no audit file. A "gate" means ending the slice with the label `aidlc:needs-review`: an independent reviewer agent approves or requests changes (the conductor defines the author and reviewer protocols). Only product changes are committed.

Define the formal contracts the system must honour so Units can be built in parallel with confidence. A contract is a formal agreement across a boundary: what data crosses it, in what shape, via what protocol, and what happens when things go wrong. Two kinds of boundary qualify:
- Inter-unit boundaries: the agreement between a provider Unit and a consumer Unit. Treat each like a B2B agreement between two teams; a wrong contract turns integration into rework.
- Public or external API boundaries: the agreement between a Unit and a consumer outside the system. A single-Unit system that exposes such an API still needs it pinned before Code Generation; no other stage owns the external API spec.

This stage runs once per issue (not per Unit): it maps all boundaries at once, using the dependency DAG from Units Generation plus each Unit's externally consumed surface.

## When it runs
- Phase: Inception. Profile: `classic` only (not in `bugfix` or `express`).
- Route position: requirements-analysis, user-stories, domain-design, units-generation, **contract-design**, delivery-planning.
- Execution: CONDITIONAL. Run when there is an inter-unit boundary (more than one Unit that must integrate) or a Unit exposes a public or external API consumed outside the system. Skip only for a single self-contained Unit with no inter-unit boundary and no externally consumed API: mark the route `[S]` with the reason in the state comment.
- Ends in a gate.

## Inputs
- Units Generation sections: `unit-of-work` (definitions and kinds) and `unit-of-work-dependency` (the DAG; every edge is a candidate contract). Required.
- Domain Design components (if produced): entity shapes inform payload design.
- Requirements (if produced): NFRs shape SLAs and error budgets.
- Existing API specs, schemas or clients in the repo for existing boundaries. Never invent the content of a missing artifact.

## Steps
1. Load the inputs above.
2. Write the questions section (see Questions), each with a proposed default.
3. Collect answers per the conductor's question convention. Run a MANDATORY ambiguity analysis: vague language, contradictions, missing details. Add follow-up questions and resolve them before continuing.
4. Generate the contract summary (see Artifacts): one contract per DAG edge that carries data, plus one per externally consumed API.
5. Record decisions (see Decision records).
6. Check upstream coverage: every DAG edge and every externally consumed surface has a contract row or a stated reason it needs none.
7. Update the state comment and end the slice per the conductor's author protocol.

## Artifacts
Sections of the artifact comment `<!-- aidlc:artifact stage=contract-design -->`:
- **Questions**: see Questions.
- **Contracts table**, one row per boundary: `| # | Provider Unit | Consumer | Mechanism | Owner |`. For an external boundary name the outside consumer in the Consumer column (for example `External: partner API`, `External: public web`).
- **Per-contract spec**, one fenced block per boundary in the fitting format: `yaml` OpenAPI for synchronous REST/HTTP; `yaml` AsyncAPI for event or message contracts; `yaml` shared-schema for shared database or model contracts; another format suited to the mechanism (for example gRPC).
- **Contract ownership rules**: who owns each spec, how breaking changes are agreed, how additive changes stay safe (consumers ignore unknown fields).
- **Open questions**: `| Contract | Question | Blocks |`, naming which Unit each blocks.
- **Decision records**: see below.

## Decision records
Record every significant design decision (mechanism per boundary, ownership, versioning and breaking-change policy, error, timeout and retry behaviour) in the artifact comment, one line each, in this form:
`D<n>: <decision> | context | options considered (at least two, with why rejected) | consequences | reversibility: easy|hard|irreversible | needs human: yes|no`
A decision is `needs human: yes` when it is hard or irreversible to undo or touches any of: data store or engine choice, public API or contract breaking change, authentication or tenancy model, destructive data migration, new external vendor or dependency, security boundary, cost-significant infrastructure. Publishing a public API shape, or changing an existing one incompatibly, is almost always `yes`. The reviewer ESCALATES any `needs human: yes` decision with no explicit human answer on the issue. The author must not answer such a decision itself: propose a default and list it under a "Needs human" heading.

## Depth
Standard (classic): every contract with a spec block, ownership rules and open questions. Keep specs to the fields the requirements need; do not pad them.

## Questions
Use the conductor's question convention (lettered options, `[Answer]:` line, proposed default). Categories:
- Public or external API surface (which Units expose an API consumed outside the system, and its shape): the single-Unit trigger for this stage.
- Integration mechanism per boundary (synchronous REST/HTTP, async event or message, shared schema, gRPC, other).
- Contract ownership (which Unit owns each spec).
- Versioning and breaking-change policy.
- Error, timeout and retry behaviour at each boundary.

## Gate
Yes. The reviewer (architect lens, plus the security lens when a boundary touches authentication or data exposure) approves the contracts, ownership rules and decision records. End the slice per the conductor's author protocol.

Adapted from awslabs/aidlc-workflows v2.11.5 core/aidlc-common/stages/inception/contract-design.md (MIT-0), with Kelos decision-record rules added.

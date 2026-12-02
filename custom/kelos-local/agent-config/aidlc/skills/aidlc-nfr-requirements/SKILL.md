---
name: aidlc-nfr-requirements
description: Defines a Unit's quantified non-functional requirements and tech-stack decisions. Construction stage, per Unit, classic profile, conditional on NFR needs or stack selection.
---
# NFR Requirements

> **Kelos edition:** files named below under `aidlc-docs/` are sections of this stage's artifact comment on the issue, never committed files; `aidlc-state.md` is the state comment and there is no audit file. A "gate" means ending the slice with the label `aidlc:needs-review`: an independent reviewer agent approves or requests changes (the conductor defines the author and reviewer protocols). Only product changes are committed.

## When it runs
- Phase: Construction, once per Unit, after `aidlc-functional-design` (or in its place if that was skipped). Profile: `classic` only.
- Execution: CONDITIONAL. Run when the Unit needs performance, security, scalability, reliability or observability requirements, or when a tech stack must be selected. Skip (record `skipped: <reason>` in state and audit) when there are no NFR requirements and the tech stack is already determined.
- Runs without a stop of its own (conductor, Construction rules).

## Inputs
- `aidlc-docs/construction/<unit>/functional-design/` artifacts (entities, rules, functional-spec), if they exist
- `aidlc-docs/inception/requirements-analysis/requirements.md` (the inception `NFR{n}` IDs)
- `aidlc-docs/inception/units-generation/unit-of-work.md` and `unit-of-work-story-map.md` (the Unit's kind and, without stories, its NFR rows)
- `aidlc-docs/inception/reverse-engineering/` artifacts and the existing technology stack for brownfield work (if produced)
If functional-design artifacts are absent, derive the NFR context from the requirements and the existing code. Never invent the content of a missing artifact.

## Steps
1. Read the prior artifacts above.
2. Assess the Unit across the five NFR categories:
   - Performance: response times, throughput, latency targets, resource utilization
   - Security: authentication, authorization, data protection, compliance
   - Scalability: load handling, growth projections, scaling strategies
   - Reliability: availability targets, fault tolerance, disaster recovery, data durability
   - Observability: monitoring, logging, alerting, tracing
3. Write `nfr-requirements-questions.md` for unclear NFR areas. Focus on quantifiable targets and specific constraints; propose a default for each.
4. Collect answers per the questions convention. Run an ambiguity analysis: vague answers ("fast enough", "highly available", "secure"), contradictions between NFR targets, missing quantitative targets. Add follow-up questions for any ambiguity and resolve them before step 5. If answers are missing, the gate is the questions (conductor).
5. Generate the artifacts below. Every detailed requirement inherits its inception NFR ID and appends a sub-number (`NFR4.1`, `NFR4.2`); carry these IDs on every requirement row.
6. Build the NFR coverage table (see Artifacts); no `GAP` may remain.
7. Update `aidlc-docs/aidlc-state.md` and `aidlc-docs/audit.md`, then continue to the next stage of this Unit.

## Artifacts
Folder: `aidlc-docs/construction/<unit>/nfr-requirements/`. Per Unit kind: performance for `service` and `ui`; scalability, reliability and observability for `service` only; security and tech-stack decisions for all kinds; an untagged Unit gets all.
- `performance-requirements.md`: response-time targets, throughput requirements, latency budgets, resource constraints, benchmarks.
- `security-requirements.md`: authentication requirements, authorization model, data protection, compliance, threat considerations.
- `scalability-requirements.md`: load projections, scaling triggers, capacity planning, data growth, concurrency targets.
- `reliability-requirements.md`: availability targets (SLA/SLO), fault-tolerance requirements, backup/recovery, graceful degradation.
- `observability-requirements.md`: monitoring requirements, logging standards, distributed tracing needs, alerting thresholds, dashboard requirements, SLI/SLO definitions.
- `tech-stack-decisions.md`: technology selections and rationale: languages, frameworks, databases, infrastructure tools, and justification for each choice. Prefer the stack already in the repo unless a requirement forces a change.
- NFR coverage table (in `tech-stack-decisions.md` or a short `nfr-coverage.md`): one row per inception `NFR{n}` that Requirements Analysis recorded (or, when User Stories did not run and the story map gives this Unit NFR rows, the NFRs on those rows), initially `GAP`. Set each row to `OK` with the derived `NFRx.y` IDs as target (e.g. `NFR1.1, NFR1.2`), or `N/A` with the reason as target (e.g. "no persistent data in this Unit").

## Depth
- Minimal: only categories the Unit actually has requirements for; one or two quantified targets each.
- Standard (classic): all applicable files for the Unit kind, every target quantified, every requirement carrying an `NFRx.y` ID, stack choices justified.

## Questions
File: `aidlc-docs/construction/<unit>/nfr-requirements/nfr-requirements-questions.md`, conductor convention. Categories: performance, security, scalability, reliability, observability, and tech-stack selection. Ask for numbers (latency percentiles, availability %, load, retention) and specific constraints, not adjectives.

## Gate
No stop of its own: per the conductor, Construction design stages run without a gate. Record the stage as complete in the state comment and continue; the reviewer reviews these artifacts at the Code Generation plan gate or earlier if they comment on the pull request. Questions that cannot be defaulted are the only reason to stop.

Adapted from awslabs/aidlc-workflows v2.11.5 core/aidlc-common/stages/construction/nfr-requirements.md (MIT-0).

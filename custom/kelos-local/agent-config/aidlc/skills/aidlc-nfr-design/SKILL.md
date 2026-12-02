---
name: aidlc-nfr-design
description: Per-Unit NFR design: concrete performance, security, scalability, reliability and observability patterns plus logical components. Runs after nfr-requirements, classic profile only.
---
# NFR Design

> **Kelos edition:** files named below under `aidlc-docs/` are sections of this stage's artifact comment on the issue, never committed files; `aidlc-state.md` is the state comment and there is no audit file. A "gate" means ending the slice with the label `aidlc:needs-review`: an independent reviewer agent approves or requests changes (the conductor defines the author and reviewer protocols). Only product changes are committed.

## When it runs
- Phase: Construction, once per Unit, after `nfr-requirements` and before `infrastructure-design`.
- Profiles: `classic` only. `bugfix` and `express` never run it.
- Execution: CONDITIONAL. Run when NFR Requirements ran for this Unit and its NFR patterns need design. If NFR Requirements was skipped for the Unit, skip this stage: record `skipped: <reason>` in `aidlc-docs/aidlc-state.md` and `STAGE_SKIPPED` in the audit log.

## Constraints
This is a design stage. Artifacts describe patterns, strategies and decisions, not implementation-ready code. Full middleware, interceptors, retry libraries and encryption routines belong in code-generation. Allow only short illustrative snippets (pseudocode or interface level, 15 lines or fewer) that clarify a decision.

## Inputs
- `aidlc-docs/construction/<unit>/nfr-requirements/` (performance, security, scalability, reliability, observability requirements and tech-stack decisions). Required.
- `aidlc-docs/construction/<unit>/functional-design/` (functional spec). Required when it exists.
- `aidlc-docs/inception/units-generation/unit-of-work.md` for the Unit definition.
- Inter-unit contracts or domain component catalogue if the repo or earlier stages produced them (their integration mechanism and failure behaviour at each boundary drive the resilience and scalability patterns).
- Never invent the content of a missing artifact. If one is absent, derive context from the NFR requirements and, on existing code, from the repo and `aidlc-docs/inception/reverse-engineering/`.

## Steps
1. Read the prior artifacts above.
2. Write design questions to `aidlc-docs/construction/<unit>/nfr-design/nfr-design-questions.md` using the questions convention. Ask only what the NFR requirements, the repo and the issue cannot answer, with a proposed default for each.
3. If answers are needed to proceed, the gate is the questions (see Gate). On resume, read the answers, then run a MANDATORY ambiguity analysis: find vague answers ("mix of", "not sure", "depends"), contradictions between answers, and missing details needed for the artifacts. If any ambiguity exists, write follow-up questions and stop on them as above. Do not design on top of unresolved ambiguity.
4. Design concrete solutions per NFR category:
   - Performance: caching strategy, query optimization, connection pooling, async processing, CDN use, lazy loading, pagination.
   - Security: authentication flows, authorization model, encryption at rest and in transit, input validation, CSRF/XSS protection, secrets management, audit logging.
   - Scalability: horizontal/vertical approach, load balancing, data partitioning/sharding, queue-based decoupling, stateless design.
   - Reliability: circuit breakers, retry policies with backoff, health checks, graceful degradation, failover, data replication.
   - Observability: metrics collection, structured logging, distributed tracing, alerting rules, dashboards, SLI/SLO tracking, correlation ID propagation.
5. Write the artifacts (below).
6. Build the NFR coverage table: list every `NFRx.y` from this Unit's NFR requirements (if NFR Requirements did not run, every `NFRn` Requirements Analysis recorded). Map each to the concrete design solution that satisfies it. An ID with no solution is a `GAP`; resolve every GAP before finishing or state why it stays open.
7. Update `aidlc-docs/aidlc-state.md` (stage done, next stage current) and append to `aidlc-docs/audit.md`. This stage has no stop of its own: continue to the next stage in the same Task unless questions are pending.

## Artifacts
In `aidlc-docs/construction/<unit>/nfr-design/`:
- `nfr-design-questions.md`: only when questions are needed.
- `performance-design.md`: caching architecture, optimization strategies, resource pooling, async patterns, performance budgets.
- `security-design.md`: authentication/authorization architecture, encryption design, input validation strategy, security headers, compliance controls.
- `scalability-design.md`: scaling architecture, load distribution, data partitioning strategy, capacity thresholds, auto-scaling rules.
- `reliability-design.md`: resilience patterns, circuit breaker configuration, retry policies, health check design, failover procedures, backup strategy.
- `observability-design.md`: metrics collection architecture, structured logging design, tracing strategy, alerting rules and escalation, dashboard specifications, SLI/SLO definitions, correlation ID propagation.
- `logical-components.md`: logical infrastructure component inventory: service boundaries, failure domains, blast radius mapping, component isolation strategy, shared resource identification. It bridges NFR design decisions to Infrastructure Design by showing where each NFR pattern applies.
- `traceability.md`: the NFR coverage table, one row per `NFRx.y`: `| ID | Status (OK/GAP) | Design solution (file and section) |`.

Applicability by Unit kind: performance-design applies to services and UIs; scalability, reliability and observability designs to services; logical-components to services, UIs and libraries. Omit a file a Unit kind does not owe and say so in the state file.

## Depth
- Minimal: not applicable (the stage does not run in minimal profiles).
- Standard: all applicable files above, each tied to specific NFR IDs, with cited repo paths and marked assumptions. Keep each file short enough to review; do not pad categories with no requirement behind them.

## Questions
Categories (use the questions convention, one block per question):
- Resilience patterns (circuit breakers, bulkheads, fallback strategies).
- Scalability patterns (horizontal vs vertical, data partitioning, caching tiers).
- Performance optimization (latency budgets, throughput targets, resource pooling).
- Security approach (defense in depth, zero trust, encryption standards).
- Observability approach (metrics and SLI/SLO targets, structured logging, tracing depth, alerting philosophy, dashboard needs).
- Logical component boundaries (service isolation, failure domains, blast radius).

## Gate
No stop of its own. Write the artifacts, update the state comment, and continue to `infrastructure-design`. The only reason to stop here is unanswered questions: then end the slice per the conductor's author protocol with the questions as the gate. The Unit's design is reviewed at code-generation plan approval.

Adapted from awslabs/aidlc-workflows v2.11.5 core/aidlc-common/stages/construction/nfr-design.md (MIT-0).

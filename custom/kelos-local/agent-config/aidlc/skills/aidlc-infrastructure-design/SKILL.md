---
name: aidlc-infrastructure-design
description: Per-Unit infrastructure design: deployment, services, monitoring and CI/CD pipeline as tabular docs. Runs after nfr-design when infrastructure must be mapped or changed; classic profile only.
---
# Infrastructure Design

> **Kelos edition:** files named below under `aidlc-docs/` are sections of this stage's artifact comment on the issue, never committed files; `aidlc-state.md` is the state comment and there is no audit file. A "gate" means ending the slice with the label `aidlc:needs-review`: an independent reviewer agent approves or requests changes (the conductor defines the author and reviewer protocols). Only product changes are committed.

## When it runs
- Phase: Construction, once per Unit, after `nfr-design` and before `code-generation`.
- Profiles: `classic` only. `bugfix` and `express` never run it.
- Execution: CONDITIONAL. Run when infrastructure services need mapping, a deployment architecture is required, or cloud resources are needed. Skip when there are no infrastructure changes and infrastructure is already defined: record `skipped: <reason>` in `aidlc-docs/aidlc-state.md` and `STAGE_SKIPPED` in the audit log.

## Constraints
This is a design stage: say what infrastructure is needed and why, not implementation-ready code. Complete IaC (CDK constructs, Terraform modules, CloudFormation), full Lambda handlers and IAM policy documents belong in code-generation, which runs after this stage and writes them under plan approval. Allow only short illustrative snippets (15 lines or fewer).

## Inputs
- `aidlc-docs/construction/<unit>/nfr-design/` (performance, security, scalability, reliability, observability designs and `logical-components.md`).
- `aidlc-docs/construction/<unit>/nfr-requirements/` and `functional-design/` when they exist.
- Component catalogue and inter-unit contracts if produced (boundary mechanisms sync/async/shared store inform networking, messaging and shared-resource provisioning).
- `aidlc-docs/inception/units-generation/unit-of-work.md`, and `aidlc-docs/inception/reverse-engineering/` plus the repo for existing infrastructure.
- Never invent the content of a missing artifact: when inputs are absent, derive the component topology from the NFR requirements and the existing code.

## Steps
1. Read the prior artifacts above.
2. Write infrastructure questions to `aidlc-docs/construction/<unit>/infrastructure-design/infrastructure-design-questions.md` using the questions convention. Ask only what the repo and earlier artifacts cannot answer; propose a default for each.
3. If answers are needed, the gate is the questions (see Gate). On resume, read the answers and run a MANDATORY ambiguity analysis: vague answers ("cloud-based", "auto-scale", "standard monitoring"), contradictions between answers, and missing details needed for the artifacts. Any ambiguity produces follow-up questions; resolve before designing.
4. Design infrastructure across four areas:
   - Deployment Architecture: compute model (containers, serverless, VMs), networking topology, storage strategy, environment layout (dev/staging/prod).
   - Infrastructure Services: databases (type, sizing, replication), caches (strategy, eviction), message queues, search, CDN, DNS, load balancers.
   - Monitoring and Observability: metrics collection, log aggregation, distributed tracing, alerting rules, dashboards, SLI/SLO tracking.
   - CI/CD Pipeline: build, test and deployment stages, environment promotion, rollback strategy, feature flags, artifact management.
5. Write the artifacts (below). Keep content tabular: deployment, services and shared sections are tables; monitoring is tabular wherever it can be. Prose is for rationale only, not for data a table can hold.
6. Build the coverage table: list every `NFRx.y` of this Unit's NFR design (if NFR Design did not run, of NFR Requirements; if that did not run, every `NFRn` Requirements Analysis recorded). Map each design decision that needs infrastructure to the concrete resource or configuration; mark one that needs none `N/A` with the reason. Resolve every GAP.
7. Update `aidlc-docs/aidlc-state.md` and append to `aidlc-docs/audit.md`. Continue to `code-generation` in the same Task unless questions are pending.

## Artifacts
In `aidlc-docs/construction/<unit>/infrastructure-design/`:
- `infrastructure-design-questions.md`: only when questions are needed.
- `infrastructure-specification.md` (deployment, services, shared resources in one document):
  - Deployment: `| Facet | Choice | Rationale |` with rows for compute model, networking topology (ingress/egress, VPC/subnet), storage strategy, environments, IaC approach, resource sizing.
  - Infrastructure Services: `| Service | Role | Configuration | Notes |` (role = database / cache / queue / search / cdn / dns / load-balancer; configuration = sizing, replication, eviction, etc.).
  - Shared Infrastructure (CONDITIONAL, only when multiple Units share resources): `| Shared Resource | Owner Unit | Consumer Units | Access Boundary |`.
- `monitoring-design.md` (the platform-specific implementation of the NFR Design `observability-design` strategy):
  - Metrics and KPIs: `| Metric | Source | Threshold | Why it matters |`
  - Alerts: `| Alert | Condition | Severity | Routes to |`
  - SLIs / SLOs: `| SLI | SLO target | Measurement window |`
  - Logs and Tracing: log aggregation strategy, tracing configuration, dashboard specifications (short prose or small table).
- `cicd-pipeline.md`: build stages, test-automation integration, deployment strategy (blue-green / canary / rolling), rollback procedures, environment promotion, secrets management in CI/CD. Prose or an ordered list is fine; use a table for the stage-to-gate mapping where it helps.
- `traceability.md`: `| NFR ID | Status (OK/GAP/N/A) | Resource or configuration (file and section) |`.

Applicability: infrastructure-specification and monitoring-design apply to services, UIs and packaging Units; cicd-pipeline and traceability also to libraries. A specification-only Unit owes none.

## Depth
- Minimal: not applicable (the stage does not run in minimal profiles).
- Standard: all applicable artifacts, grounded in existing infrastructure in the repo (cite paths) and marked assumptions. No filler rows.

## Questions
Categories (questions convention):
- Deployment strategy (containerized, serverless, hybrid, multi-region).
- Compute/storage/networking (sizing, topology, latency requirements).
- Monitoring approach (metrics, logging, tracing, alerting thresholds).
- CI/CD pipeline (build stages, deployment strategy, rollback procedures).
- Secrets management (vault, environment variables, rotation policy).
- Scaling policy (auto-scaling triggers, capacity limits, cost constraints).

## Gate
No stop of its own. Write artifacts, update the state comment, continue to `code-generation`. Stop only for unanswered questions, then end the slice per the conductor's author protocol with the questions as the gate.

Adapted from awslabs/aidlc-workflows v2.11.5 core/aidlc-common/stages/construction/infrastructure-design.md (MIT-0).

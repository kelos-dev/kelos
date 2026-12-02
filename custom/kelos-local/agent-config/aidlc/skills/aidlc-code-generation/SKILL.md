---
name: aidlc-code-generation
description: Plan-first code generation per Unit: write a plan and test instructions, stop for plan approval, then implement, test and trace to requirements. Runs in every profile.
---
# Code Generation

> **Kelos edition:** files named below under `aidlc-docs/` are sections of this stage's artifact comment on the issue, never committed files; `aidlc-state.md` is the state comment and there is no audit file. A "gate" means ending the slice with the label `aidlc:needs-review`: an independent reviewer agent approves or requests changes (the conductor defines the author and reviewer protocols). Only product changes are committed.

## When it runs
- Phase: Construction. Execution: ALWAYS.
- `classic`: once per Unit, in the order of `units.md` and `delivery-plan.md`, after that Unit's design stages (functional-design, nfr-requirements, nfr-design, infrastructure-design, whichever ran).
- `bugfix` and `express`: zero-Unit. Run exactly one implementation iteration for the whole issue, with no synthetic Unit segment.
- Two Tasks per Unit: the planning Task ends at the plan-approval gate with NO product code written; the resume Task after approval implements.

## Critical rules
- Application code goes to the repository workspace root, never under `aidlc-docs/`. The only edit to the plan during implementation is ticking each step's checkbox.
- Existing code: modify files in place. Never create duplicates like `ClassName_modified.java`.
- Files already in the project that this work did not create (README, LICENSE, docs, configs) belong to the humans: leave them as they are. Change one only when asked or when the work cannot be built without it (on existing code, the code the work changes), and name that change in the plan. Notes on what was built and how to run it go in `code-summary.md`.
- Add `data-testid` attributes to interactive UI elements for test automation.
- Measurable quality targets from NFR Requirements, NFR Design and the coverage floor are inputs, not suggestions. NEVER relax, lower or disable a defined target, including threshold settings in test or build configuration, to make a step pass. Surface the gap instead.
- Work in this order: plan, plan-approval gate, implementation, code summary and traceability, final report. Once the plan is approved, the plan and test instructions on disk are the approved ones: do not rewrite them unless a human asks.
- Never write code to stand in for an unapproved plan. No product code before approval.

## Inputs
Read everything that exists for the Unit (zero-Unit: use the issue and requirements):
- `aidlc-docs/construction/<unit>/functional-design/`, `nfr-requirements/`, `nfr-design/`, `infrastructure-design/`
- `aidlc-docs/inception/requirements-analysis/requirements.md`
- `aidlc-docs/inception/user-stories/` and `aidlc-docs/inception/units-generation/unit-of-work.md` and the story map, when they exist
- `aidlc-docs/inception/reverse-engineering/` and the repo itself for existing conventions
- Component catalogue and inter-unit contracts, when produced

When Units generation, design stages or user stories did not run (`bugfix`, `express`), scope the work from requirements analysis and the repository. Never invent the content of a missing artifact.

## Paths
`<cg>` is `aidlc-docs/construction/<unit>/code-generation/` for a Unit, `aidlc-docs/construction/code-generation/` for zero-Unit work.

## Steps (planning Task)
1. Read all inputs above.
2. Write `<cg>/code-generation-plan.md`: a numbered list (Step 1, Step 2, ...) of implementation steps with a checkbox each, in dependency order. Cover, as applicable to the Unit:
   - business logic; API/endpoint layer; repository/data access; database migrations/schema changes
   - unit tests; integration tests; configuration files
   - documentation (inline and API docs)
   - deployment artifacts (Dockerfiles, IaC)
   Map each step to the requirement ID (and user story or acceptance criterion where they exist) it implements. With no user stories, map to the requirement or NFR.
3. Name data-model elements, never imply them. A step that creates or changes an object, entity, table, field or column names each one, with the requirement, acceptance criterion, business rule or design element that asks for it; a technical column it needs (key, index, created/updated time) shares its reason. "Schema changes" with no names is not a plan step. An element nothing upstream asks for is the human's decision: list it under a `## Assumptions` section (one line each, naming the step that adds it and why the work needs it) and mention it in the Summary's `Adds:` line. If nothing upstream covers an element the work cannot do without, say so there rather than inventing a requirement. A plan that adds no such element has neither the section nor the line.
4. Infrastructure-as-code deliverables: the plan's steps are the IaC changes themselves (CDK constructs, Terraform modules, CloudFormation templates, IAM policies, dashboards, alarms), derived from `infrastructure-specification.md` and `monitoring-design.md` when they exist. Their tests are the IaC's own checks (CDK assertion tests, `terraform test`, policy-as-code). Static checks (`terraform fmt -check`, `terraform validate`, `cdk synth`, `cfn-lint`) run in Build and Test. If the IaC language has no line-coverage tool, say so in the plan rather than reporting a figure. Never apply or deploy from this stage.
5. Test files are MANDATORY in the plan. Size them by the profile's test strategy:
   - Minimal (`bugfix`, `express`): requirement-driven tests, one per requirement with a happy-path floor per component, about 5-15 total. For a bugfix, add a targeted regression at the narrowest level that reproduces the defect (even an integration test beyond the unit default); the existing suite stays green.
   - Standard (`classic`): 5-8 unit tests per component plus integration test stubs for key boundaries.
   - Comprehensive (only when a human asks for it in the issue or an answer): unit, integration and E2E per component, 10-15 tests each.
   Also include in the plan: test files appropriate to the strategy, and test configuration (jest/vitest/pytest/xunit config or equivalent). Tests are not deferred to Build and Test, which verifies and extends them. If the plan omits test steps, add them before presenting it. For new-test volume the stated line-coverage floor (for example 80%) applies additively when the repo, issue or NFRs set one.
6. Testing contract: determine the methodology from the issue, requirements, repo conventions or an earlier answer, and write a `## Testing Contract` section in the plan stating methodology, order, coverage floor and exact unit-scoped run command. If none is stated, default to test-after per layer; if an answer or the repo states TDD, BDD or ATDD, follow it. Do not coerce a mixed posture into TDD.
   - TDD: for each applicable layer (data model, repository, business logic, API, frontend) plan Red (failing tests), Green (minimal implementation), Refactor while green.
   - BDD: executable scenarios before each observable feature slice, implement the slice across all layers, scenarios green, refactor. Not layer-local TDD.
   - ATDD: acceptance tests before the full cross-layer implementation, implement to that contract, acceptance green, refactor.
   - Custom/mixed: preserve the stated ordering text exactly.
   - Test-after: per layer, implement then write and run that layer's tests.
   Test-runner readiness comes before the first executable test step: on a new project bootstrap the minimal runner, configuration and dependencies to run the exact unit-scoped command; on existing code verify that command first. A Red/Green step is invalid if no runnable command exists.
7. Write `<cg>/unit-test-instructions.md` before the gate, sized by the strategy above (Minimal about 5-15 tests total; Standard 5-8 per component; Comprehensive 10-15). Include: test framework setup and configuration; how to run THIS UNIT's tests, with the exact command runnable before the first test-first cycle; expected coverage targets; mocking/stubbing guidance; test data management. Every run command must be scoped to this Unit only (exact test paths or an exact filter); a bare project-wide `npm test` is not acceptable, because Build and Test runs every Unit's commands. Each command must run as written from the repo root, with any folder it needs inside the command.
8. Project-wide coverage floors: a floor set for the whole project (Testing Contract line floor, team rule, or a threshold in coverage config covering all measured source) is judged by Build and Test on the full suite, not by a Unit-scoped run. Never change a threshold to make a Unit's run pass; setting one up when bootstrapping the runner is part of the floor. Under expected coverage targets name the floor and say Build and Test checks it on the full suite. Put any run that the floor's threshold can fail in its own command, with no later step it would stop. A coverage target set for this Unit or one of its paths still gets its own Unit-scoped check.
9. Start the plan with a three-line `## Summary`:
   ```
   - Builds: <what the plan builds, in a few words>
   - Touches: <main files or folders it creates or changes>
   - Tests: <how many tests, of what kind>
   ```
   When the plan adds elements nothing upstream asks for, add: `- Adds: <count, then names>; see Assumptions`.
10. Update `aidlc-docs/aidlc-state.md` (current stage `code-generation`, current Unit) and append to `aidlc-docs/audit.md`, then perform the Gate.

## Steps (resume Task after plan approval)
On the resume Task after plan approval, implement the approved plan end to end, commit per Unit, run the tests that can run in the pod, and say what could not run.
1. Confirm approval per the conductor's "Resuming at a gate". Do not alter the approved plan or test instructions, except ticking checkboxes. If a human approved with a requested tweak ("approve, but add a test for X"), make that change in the plan first, then build.
2. Execute plan steps sequentially, ticking each checkbox as it finishes, following the Testing Contract ordering (a TDD Red step records the failing command output before Green).
3. A data-model element that neither upstream artifacts nor the approved plan name is built only once the plan names it. If the build turns out to need one, add it to the plan as its own step with an `## Assumptions` line and `Adds:` entry first, then write the code, and call out that plan change in the summary and the gate comment.
4. Build verification: compile or build the Unit and run the unit-scoped command from `unit-test-instructions.md` plus any static checks the plan lists. Fix failures within the plan. Never weaken a target or threshold to pass; report the gap.
5. Write `<cg>/code-summary.md`: files created or modified; key implementation decisions; test coverage summary; tests written but NOT executed in this stage, each with the reason (for example: integration suite not run, it needs Docker or Testcontainers that this pod lacks; a test left to CI is not executed when the repo has no CI, so record it here, never as run); deviations from the plan.
6. Write `<cg>/traceability.md`: one row per assigned requirement ID, acceptance criterion and, when those artifacts exist, `NFRx.y` and business rule: `| ID | Status | Target |`. Status `OK` needs an existing repo-relative implementation or test file as target. An ID a human asked to leave out is `Deferred` (not built in this Unit) with their words as the target. `N/A` takes its reason as target; to hand an ID to another Unit name that Unit alone as the target (it must own that story in the story map; the ID counts as built only when that Unit builds it, otherwise Build and Test lists it as uncovered). For a Unit, also list every application-source path created, modified or deleted (including generator-written files) under a `## Source changes` heading in `code-summary.md`.
7. Commit per Unit: commit the code, tests, plan ticks and this Unit's `aidlc-docs/` records together on the branch, with a message that names the Unit and the requirement IDs. Push. Do not use `Closes` in messages.
8. Update state and audit. For `classic`, if more Units remain, start the next Unit's design stages in this Task only if the conductor's rules allow it; otherwise proceed per the route. Code generation of the Unit does not have its own completion gate: the plan-approval gate precedes it, and Build and Test is the integrated final gate. Say plainly in the next gate comment (or the issue) what could not run in the pod.

## Artifacts
In `<cg>/`:
- `code-generation-plan.md`: `## Summary`, optional `## Assumptions`, `## Testing Contract`, numbered checkbox steps with requirement traceability.
- `unit-test-instructions.md`: framework setup, unit-scoped run command, coverage targets, mocking guidance, test data.
- `code-generation-questions.md`: only if questions are needed.
- `code-summary.md`: files, decisions, coverage, tests not run with reasons, deviations, source changes.
- `traceability.md`: ID coverage table.
Application code and tests live in the repo, never in `aidlc-docs/`.

## Depth
- Minimal (`bugfix`, `express`): one short plan (5-10 steps), requirement-driven tests, targeted regression for bugs, short summary and traceability.
- Standard (`classic`): per-Unit plan with full layer coverage, Standard test volume, integration stubs for key boundaries, full traceability including NFR and business-rule IDs.

## Questions
Ask only what the repo and issue cannot answer, with defaults: testing methodology (TDD/BDD/ATDD/test-after), coverage floor, test strategy level, ambiguous scope boundaries (which layers, which data-model elements). Use the questions convention in `<cg>/code-generation-questions.md`. When questions are unresolved, the gate is the questions.

## Gate
Planning Task: end the slice per the conductor's author protocol with the stage named `code-generation plan` and STOP. The gate comment links the plan and test instructions, shows the three-line Summary (including `Adds:` if present) and the `## Assumptions`, and asks for `approve` or `changes: <what to change>`. No product code is written before approval. On `changes:`, revise the plan and test instructions and present the gate again. After approval, the resume Task above implements without a further stop of its own.

Adapted from awslabs/aidlc-workflows v2.11.5 core/aidlc-common/stages/construction/code-generation.md (MIT-0).

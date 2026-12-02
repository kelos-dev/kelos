---
name: aidlc-build-and-test
description: Final integrated build and test across all Units: instructions, executed results, target verification matrix and cross-unit traceability. Runs once at the end of Construction; ends in the final gate.
---
# Build and Test

> **Kelos edition:** files named below under `aidlc-docs/` are sections of this stage's artifact comment on the issue, never committed files; `aidlc-state.md` is the state comment and there is no audit file. A "gate" means ending the slice with the label `aidlc:needs-review`: an independent reviewer agent approves or requests changes (the conductor defines the author and reviewer protocols). Only product changes are committed.

## When it runs
- Phase: Construction, once, after code-generation of every Unit (or of the single zero-Unit iteration).
- Profiles: ALL (`bugfix`, `express`, `classic`). Execution: ALWAYS.
- Never apply or deploy from this stage.

## Inputs
- `aidlc-docs/construction/*/code-generation/code-summary.md`, `unit-test-instructions.md`, `code-generation-plan.md` for every Unit. For zero-Unit work (`bugfix`, `express`), the equivalents under `aidlc-docs/construction/code-generation/`.
- Every artifact under `aidlc-docs/construction/*/nfr-requirements/` and `nfr-design/` (classic).
- `aidlc-docs/inception/requirements-analysis/requirements.md` and the story map when present.
- `aidlc-docs/aidlc-state.md` for the profile and test strategy (Minimal for `bugfix`/`express`, Standard for `classic`).

## Steps
1. Analyze testing requirements. Read the code-generation outputs above. Build a source-complete inventory of every measurable quality target before generating instructions: all NFR requirement and design artifacts, and every `## Testing Contract` in each `code-generation-plan.md` (including any post-approval plan edits; do not call those edits human-approved). A CI obligation ("run the selected tests in CI before merge") applies only if the plan runs a CI stage; this version has none, so record that target `N/A` with the reason "the plan runs no CI Pipeline". For each target record: a stable target ID (derive one from source path and section if none), source path/section, expected value, the check or instruction file that produces its actual value, and, if it cannot be run locally, the later validation that owns it. Catalog all required test types from this inventory.
2. Write `build-instructions.md`: dependency installation, environment setup (env vars, config files, local services), build commands (compile, bundle, transpile), build verification steps, troubleshooting of common build issues. For infrastructure-as-code, the static checks for each changed IaC root or app: format and validation (`terraform fmt -check` and `terraform validate`, `cdk synth`, `cfn-lint`) plus any policy-as-code the project runs.
3. Write test instruction files by strategy:
   - Minimal: no additional files (unit tests are covered per Unit by code-generation).
   - Standard: `integration-test-instructions.md` (key boundary tests, cross-unit interaction).
   - Comprehensive: integration plus `performance-test-instructions.md` (if NFR performance requirements exist: load testing, benchmarks, regression detection), `security-test-instructions.md` (if NFR security requirements exist: SAST/DAST, auth, injection testing) and specifically named files for other types (contract, E2E, accessibility).
   Each file includes: framework setup and configuration, how to run the tests (commands, flags, filters), expected coverage targets for the strategy level, test data management and environment setup. These are soft guidelines: add a test type at any level when context demands it (a Minimal security fix may still warrant security tests).
4. Write `build-and-test-summary.md`: overall build status and prerequisites; test type inventory; coverage expectations for the project and each Unit; a `## Target Verification Matrix` with one row per target and columns Target ID, Source, Expected, Actual, Evidence, Owning Stage, Verdict. Each applicable target starts with Actual and Evidence `Pending` and Verdict `Pending`. `N/A` is valid only when the inventory found no measurable target (write one explanatory `N/A` row) or for a target the plan makes inapplicable (the CI case above); an applicable target never uses `N/A`. Add a readiness assessment (build-ready, test-ready, deployment-ready) and known limitations.
5. Execute build and tests in the pod:
   1. Build: run the commands from `build-instructions.md`; capture output.
   2. Unit tests: collect the run commands from every Unit's `unit-test-instructions.md` (and the stage-level one for zero-Unit work). Deduplicate identical commands and run each distinct command ONCE. Report per-Unit pass/fail without double counting. A project-wide command found in any file runs once, never N times.
      - Coverage floor for the whole project: run the project's full-suite coverage command once on the assembled project with its own coverage configuration; record its command, exit code and report in `test-results.md`. That run, never a Unit-scoped one, is the Evidence for a project-wide coverage-floor row.
      - A Unit-scoped command whose output shows all selected tests passed and whose only non-zero cause is the threshold of a project-wide floor counts as passed; record its exit code and this reason. Not exempt if that exit stopped a later step (a chained `&& lint`, a script or hook it calls, a later build-tool task); then it is a failed command. Any other non-zero exit (failed or errored test, threshold for one path or Unit) is a failed command. A coverage target for one Unit needs its own Unit-scoped check and evidence; a passing full-suite run does not make it `Met`.
   3. Integration tests (if applicable): run and capture results.
   4. Other applicable checks: run every applicable command from performance, security, contract, E2E and accessibility files. A check may be deferred only when it needs a deployed or production-like environment AND a later stage in this route explicitly owns it; record the owner and expected evidence path. Otherwise the target is `Unverified`, never "deferred successfully". Checks the pod cannot run (no Docker, no browser, no cloud credentials, for example `terraform plan`/`cdk diff`) are `Unverified` with the reason stated.
   5. Finalize `test-results.md` and the summary on every exit path, with: build status (success/failure and output); test results (total, passed, failed, skipped); failure details (test name, assertion, stack trace); coverage report if supported; the finalized matrix with actual value, evidence (path or command output), owning stage, and exactly one verdict per applicable target: `Met`, `Not Met` or `Unverified` (no `Pending` may remain); and `## Loop-Back Log` if one exists (append-only; never delete earlier entries).
   - Browser behavior: wherever the stage reports browser behavior as tested, name where it ran: Node, a DOM emulator (jsdom, Happy DOM) or a real browser engine (for example Chromium via Playwright). Node or DOM-emulator runs are integration evidence, not browser or end-to-end evidence. Only a real browser run makes a browser-requiring target `Met`; otherwise it is `Unverified`.
6. Failure predicate: Build and Test has failed when any build or test command fails OR any applicable target is `Not Met` or `Unverified`. The one exception: a browser target whose only gap is that no real browser ran it is stated at the gate, not handled as a failure. Before failure handling, finalize the matrix and summary with all evidence available. Weakening, relaxing, lowering or disabling a defined quality target is never a fix.
7. On failure, apply this ladder (same for command failures, `Not Met` and `Unverified`):
   1. In-stage fix, at most 2 attempts, for causes within this stage's remit (test config, build scripts, environment setup, an executable target check): read the evidence, fix, re-run the failing step, refresh the matrix.
   2. Classify and estimate impact: if in-stage attempts are exhausted or the diagnosis points upstream, decide whether the root cause lies in generated source or test code or in an approach chosen at code-generation (library/version, image, algorithm, flag). Look for an identifiable fix in a swappable dimension and estimate its impact (effort, cost, risk). Never rule a feasible path out of scope on an unestimated assumption.
   3. Halt and ask: there is no autonomous loop-back in this version. Log the failure in `test-results.md` and put it at the final gate, listing every candidate fix WITH ITS ESTIMATED IMPACT, plus the option of retrying with a fix (a human reply of `changes: <fix>` sends the work back to code-generation for the Units the fix names, which writes a revised plan and stops at its own plan-approval gate again). If rung 2 found no identifiable fix, say so and do not offer a fix to retry. Giving up is the human's decision, never yours.
8. On success (every executed command passed and every applicable target `Met`, or the single explanatory `N/A` row): update the summary with a successful readiness result.
9. Cross-unit final coverage: from the `traceability.md` files of every Unit's code-generation, write `cross-unit-traceability.md`: a pass/fail verdict; per-ID coverage (requirement ID, acceptance criterion, NFR, business rule) with owning Unit, target file and status (built, or `N/A` with reason); and every uncovered element. Any uncovered ID, including one a Unit handed to another Unit that never built it, is a finding to surface at the gate.
10. Update `aidlc-docs/aidlc-state.md` and `aidlc-docs/audit.md`, then perform the Gate.

## Artifacts
In `aidlc-docs/construction/build-and-test/`:
- `build-instructions.md`
- `build-and-test-summary.md` (with `## Target Verification Matrix`)
- `test-results.md`
- `cross-unit-traceability.md`
- Conditional: `integration-test-instructions.md` (Standard and above), `performance-test-instructions.md` and `security-test-instructions.md` (Comprehensive, only when that NFR kind exists), plus any specifically named extra test type files.

## Depth
- Minimal (`bugfix`, `express`): build instructions, summary with a short matrix, test results, short cross-unit traceability; no extra instruction files.
- Standard (`classic`): above plus integration test instructions and the full matrix across all Units.

## Questions
Rarely needed. Ask only about test strategy escalation, an unverifiable environment (for example whether to run something requiring Docker elsewhere), or a failure's candidate fixes. Use the questions convention in `build-and-test-questions.md`.

## Gate
This is the final gate. Perform the conductor's author protocol with a summary of build status, test results, the matrix outcome (Met / Not Met / Unverified counts), uncovered IDs, what could not run in the pod, and the readiness assessment. If a browser-requiring target was checked only in Node or a DOM emulator, say so once in one line naming what and where it ran, for example "The transfer journey was checked in Happy DOM, not a real browser." Approval completes the workflow per the conductor's Completion section.

Adapted from awslabs/aidlc-workflows v2.11.5 core/aidlc-common/stages/construction/build-and-test.md (MIT-0).

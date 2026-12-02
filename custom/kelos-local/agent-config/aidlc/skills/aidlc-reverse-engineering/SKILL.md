---
name: aidlc-reverse-engineering
description: Scans an existing (brownfield) codebase and writes a 9-artifact code knowledge base. Runs after workspace detection when the project is brownfield; ends in a gate.
---
# Reverse Engineering

> **Kelos edition:** files named below under `aidlc-docs/` are sections of this stage's artifact comment on the issue, never committed files; `aidlc-state.md` is the state comment and there is no audit file. A "gate" means ending the slice with the label `aidlc:needs-review`: an independent reviewer agent approves or requests changes (the conductor defines the author and reviewer protocols). Only product changes are committed.

## When it runs
- Phase: Inception. Present in all profiles (`bugfix`, `express`, `classic`), straight after workspace-detection.
- Execution: CONDITIONAL. Run when the project is brownfield. For greenfield, record `skipped: greenfield` in the state file, append `STAGE_SKIPPED` to the audit log, and move on. The person's word wins: if the issue or a human says this is existing code, run it even if the scan said greenfield.
- Rerun: if `aidlc-docs/inception/reverse-engineering/` already holds the 9 artifacts (see Step 1), check freshness before rescanning.

## Inputs
- `aidlc-docs/aidlc-state.md` (project type, languages, frameworks, build system from workspace detection).
- `aidlc-docs/initialization/workspace-detection/workspace-detection.md`.
- The repository source itself.

## Steps
1. Check conditions. Confirm in the state file that the project is brownfield; otherwise skip as above.
2. Rerun guard. If a knowledge base already exists, read its `reverse-engineering-timestamp.md` (commit hash, Scope of Analysis). Compare with the current `git log`/`git diff --stat` for the analyzed paths:
   - Unchanged since the recorded commit and the coverage fits the issue: propose reusing it. Ask the human via the questions file (Reuse / Full rescan / Focused scan) and proceed on their answer. If reuse is chosen, record `skipped: knowledge base reused` and go to the gate summary.
   - Changed, unverifiable, or the issue targets code outside the analyzed paths: ask Full rescan vs Focused scan (no reuse option).
   - Full rescan replaces all 9 artifacts. Focused scan merges: update or extend sections covering the newly analyzed area, preserve prior sections outside it, and demote prior deep coverage you cannot re-verify to shallow.
   - No prior store: first scan, no question.
3. Scan the code. Do not run the project's tests, builds or programs unless the issue asks. Scan only what people wrote: list files one folder at a time, honour `.gitignore`, and skip build outputs, dependency folders and IDE or tool caches (`node_modules/`, `dist/`, `build/`, `target/`, `vendor/`, `.NET bin/ and obj/` beside a project file, etc.) without opening them. Do not scan or document AI-DLC's own files (`aidlc-docs/`, agent/skill config directories). Look for:
   - all packages and modules and their purposes
   - build systems, configuration and dependency relationships
   - external and internal APIs (endpoints, contracts, methods)
   - frameworks and libraries with versions
   - test directories, test frameworks, coverage configuration
   - code quality indicators (linting, CI/CD, documentation)
   - technical debt signals
4. Record scan coverage as you go: what was analyzed deeply, what was skimmed, what was left out unopened. The Scope of Analysis block (Step 5, artifact 9) must state what was ACTUALLY verified deeply, not what was aspired to.
5. Synthesize the 9 artifacts (see Artifacts) into `aidlc-docs/inception/reverse-engineering/`. Write complete files; on a focused scan follow the merge rules from Step 2.
6. Check quality: all 9 files exist; every required section is present; architecture contains Mermaid diagrams and an Interaction Diagrams section; every path cited exists in the repo; claims come from files you read, not guesses.
7. Gate. Perform the conductor's author protocol. In the summary list the 9 artifacts with links, the scan breadth (full or focused), and, if a focused merge demoted prior deep coverage, a warning naming the affected paths and components (they remain recorded as shallow) and offering `changes:` to widen the scan.

## Artifacts
Under `aidlc-docs/inception/reverse-engineering/` (for a nested or multi-repo workspace, use one subfolder per repo or nested root):
1. `business-overview.md`: business domain, purpose, key functionality.
2. `architecture.md`: system architecture, patterns, component relationships, with Mermaid diagrams. MUST include an Interaction Diagrams section depicting how business transactions are implemented across components (sequence or flow diagrams).
3. `code-structure.md`: package/module organization, file classification, code patterns.
4. `api-documentation.md`: external and internal API surfaces, endpoints, contracts.
5. `component-inventory.md`: complete component list with responsibilities and dependencies.
6. `technology-stack.md`: languages, frameworks, libraries with versions.
7. `dependencies.md`: external dependencies and internal cross-package dependencies.
8. `code-quality-assessment.md`: test coverage, linting, CI/CD, documentation quality, technical debt.
9. `reverse-engineering-timestamp.md`: when reverse engineering ran (date, `git rev-parse HEAD`) under a `## Run Record` heading, and it MUST end with a structured `## Scope of Analysis` block:
   - `kind: full` (only when analyzed paths include `./`) or `kind: partial` (never put `./` in a partial block)
   - `analyzed.paths` and `analyzed.components`: verified deeply
   - `shallow.paths`: skimmed or demoted
   - what was left out
   This block is the freshness marker the Step 2 rerun guard reads. Focused merge: CURRENT store means union the prior and new analyzed sets (a prior `kind: full` stays full); STALE or unverifiable store means analyzed set from this run only, with prior analyzed paths demoted to shallow; no prior store means a focused first scan is `kind: partial`.

Optionally keep the raw scan notes in `developer-scan.md` in the same folder (Scan Results, Scan Coverage, Handoff Summary); it is not one of the 9.

## Depth
- Minimal (`bugfix`, `express`): all 9 artifacts and every required section still exist, but stay concise. Record each inventory or finding once in its owning artifact and cross-reference elsewhere instead of repeating source lists, dependency tables or persistence findings. Prefer a focused scan of the area the issue touches, plus the build and test setup.
- Standard (`classic`): full scan of the repo (or each repo or nested root) with complete inventories, API documentation and interaction diagrams for the main business transactions.

## Questions
Only the rerun decision: reuse vs full rescan vs focused scan, in `reverse-engineering-questions.md` per the conductor's questions convention (default: reuse when CURRENT and coverage fits, else focused scan of the issue's area). On a first scan ask nothing; proceed.

## Gate
Yes. The reviewer approves that the knowledge base is an accurate picture of the existing code, including any narrower verified coverage after a focused merge. The review follows the conductor's reviewer protocol.

Adapted from awslabs/aidlc-workflows v2.11.5 core/aidlc-common/stages/inception/reverse-engineering.md (MIT-0).

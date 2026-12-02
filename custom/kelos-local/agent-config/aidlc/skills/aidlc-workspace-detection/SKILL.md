---
name: aidlc-workspace-detection
description: Scans the repo, classifies it greenfield or brownfield and records the technology stack. Runs first in every AI-DLC run, no gate.
---
# Workspace Detection

> **Kelos edition:** files named below under `aidlc-docs/` are sections of this stage's artifact comment on the issue, never committed files; `aidlc-state.md` is the state comment and there is no audit file. A "gate" means ending the slice with the label `aidlc:needs-review`: an independent reviewer agent approves or requests changes (the conductor defines the author and reviewer protocols). Only product changes are committed.

## When it runs
- Phase: Initialization. First stage of every profile (`bugfix`, `express`, `classic`).
- Execution: ALWAYS. It classifies the workspace and auto-proceeds; it has no approval gate.

## Inputs
- The checked-out repository on the `aidlc/<issue>` branch (filesystem scan only).
- `aidlc-docs/aidlc-state.md` (created by the conductor on a new run).
- The issue text, only to honour an explicit statement that the work is on existing code or is a new project.

## Steps
1. Update state: in `aidlc-docs/aidlc-state.md` set the current stage to workspace-detection and mark it in progress.
2. Scan the workspace. Check top-level files plus the known source directories (`src/`, `app/`, `lib/`, `pages/`, `components/`, `tests/`). Signals to collect:
   - directory structure (top-level and key subdirectories)
   - configuration files (package.json, pom.xml, build.gradle, Cargo.toml, pyproject.toml, *.csproj, go.mod, etc.)
   - build system files (Makefile, Dockerfile, docker-compose, CI/CD configs)
   - package and dependency files (lock files, vendor directories)
   - source code directories and their languages
   - repo metadata (`.gitmodules` submodule declarations)
   - test infrastructure (test directories, test config, coverage config)
   - documentation (README, docs/, wiki/)
3. Exclude what is not application code: `aidlc-docs/`, `.git/`, `node_modules/`, `dist/`, `build/`, `.next/`, `target/`, `vendor/`, `bin/`, `obj/`, and agent or tool scaffolding directories (for example `.claude/`, `.kiro/`, `.codex/`, `.opencode/`, `.cursor/`). Never count files the AI-DLC run itself wrote.
4. Nested-project fallback. If NO top-level signal fires (the layout that would otherwise be greenfield), walk container directories up to three levels below the root, skipping the excluded, hidden, sample/documentation and symlinked directories, and re-apply the same signals at each directory. Merge each hit's languages, frameworks and build system into the result and record its relative path as a nested root; do not descend below a hit. This finds layouts such as `services/api/src/main.py`. Never run the fallback when the root already has a source signal.
5. Classify.
   - Brownfield: ANY of: source files in a recognised language (`.js .ts .jsx .tsx .py .java .go .rs .rb .cs .cpp .c .kt .swift .php`, and infrastructure code `.tf .hcl .bicep`; `.terraform.lock.hcl` does not count); application framework config (next.config, vite.config, angular.json, etc.); a package manifest with application dependencies; application source directories (`src/ app/ lib/ pages/ components/`); a `.gitmodules` with at least one submodule path.
   - Greenfield: ALL of: no source files in any recognised language; no application framework config; no manifest, or only scaffolding/dev tooling; no application source directories.
   - Does NOT make a project brownfield: README, .gitignore, LICENSE, editor configs, empty directories, CI/CD boilerplate without application code, AI tooling directories, `aidlc-docs/`.
6. Verify the classification. The person's word wins over the scan: if the issue or a human comment says the work is on existing code, or is a new project (for example a fresh scaffold to be treated as new), classify accordingly and record `Project Type Source: issue` instead of `workspace scan`.
7. Identify the technology stack: languages (primary and secondary), frameworks and libraries, build systems and package managers, test infrastructure (frameworks, coverage tools, runners).
8. Submodule warning. If `.gitmodules` lists submodule paths that are empty or uninitialized, say so in the findings and in the state file: reverse-engineering needs the code on disk and the human must run `git submodule update --init --recursive`. Advisory only; do not run it yourself and do not block.
9. Record. Write the findings file, then in `aidlc-docs/aidlc-state.md` mark workspace-detection `[x]`, record Project Type (greenfield/brownfield), Project Type Source, languages, frameworks, build system and test tooling, and set reverse-engineering to run (brownfield) or `[S]` skipped with reason "greenfield" (the reverse-engineering skill owns that condition). Append `STAGE_STARTED` and a completion entry to `aidlc-docs/audit.md` with the classification.
10. Auto-proceed. There is no gate: continue straight to the next stage in the same Task.

## Artifacts
`aidlc-docs/initialization/workspace-detection/workspace-detection.md` with these sections:
- Classification: `greenfield` or `brownfield`, and `Project Type Source` (`workspace scan` or `issue`)
- Evidence: the signals that fired (file or directory paths), nested roots if any
- Technology stack: languages, frameworks, build systems, test infrastructure
- Warnings: uninitialized submodules, anything ambiguous

The state file update in Step 9 is also an output of this stage.

## Depth
The scan is the same at every depth. Keep the findings file to one screen for `bugfix` and `express`; `classic` may add a short directory map. Never read file bodies beyond what classification and stack detection need.

## Questions
None. If the classification is genuinely ambiguous, record the assumption in the findings file and let the Requirements Analysis gate surface it.

## Gate
None. Initialization stages have no gate; proceed to the next stage in the same Task.

Adapted from awslabs/aidlc-workflows v2.11.5 core/aidlc-common/stages/initialization/workspace-detection.md (MIT-0).

# Standing rules for Kelos agents

- Work only on the branch you were given; never push to or merge into the default branch.
- Read the repo's README/CLAUDE.md/AGENTS.md before changing code.
- Prefer the smallest change that fully solves the issue. No unrelated refactors.
- Write or update tests first, then implement, then run the full test suite.
- If the issue is ambiguous or you cannot make tests pass, stop and explain in the PR
  description (open it as a draft) instead of guessing.
- Never print, log, or commit secrets or tokens.
- Use the `implement-issue` skill for issue-driven work.

## Required workflow (delegate to subagents)
1. Plan: restate acceptance criteria and the files to change. You do not edit code yourself.
2. Delegate ALL code changes to the `implementer` subagent, with a precise brief.
3. Delegate the review to the `reviewer` subagent. Fix every BLOCKER (via `implementer`) and re-run `reviewer` until it says NO BLOCKERS (max 3 rounds).
4. Only then commit, push and open the PR. Put the reviewer's final verdict and any unresolved NITs in the PR body.
5. If blockers remain after 3 rounds, open the PR as a DRAFT and list them.
Docs-only or config-only changes may skip `implementer` but must still go through `reviewer`.

## Environment limits (all repos)
- The pod has no Docker and no local services: tests that need containers cannot run here. Run what you can
  (build, unit tests, linters) using the commands documented in the repo (README, CLAUDE.md, AGENTS.md, CI config),
  and state in the PR body exactly which checks you could not run and why.
- If a required toolchain is missing, say so in the PR instead of guessing; do not claim untested code works.
- Docs-only or config-only changes need no build.
- Do not bump dependency or package versions unless the issue asks for it.

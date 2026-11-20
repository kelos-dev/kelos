---
name: implement-issue
description: Use when asked to implement a GitHub issue end to end and open a pull request.
---

# Implement a GitHub issue

1. Restate the issue's acceptance criteria in 3-5 bullets.
2. Explore the code; find where the change belongs and existing test patterns.
3. Write a failing test that captures the behaviour (see references/pr-checklist.md).
4. Implement the minimal change until tests pass; run the whole suite and linters.
5. Commit with a clear message; push the current branch.
6. Open a PR with `gh pr create` (draft if anything is uncertain). Body must include
   `Closes #<issue>`, a summary, how it was tested, and any risks.
7. Do not merge. Do not touch the default branch.

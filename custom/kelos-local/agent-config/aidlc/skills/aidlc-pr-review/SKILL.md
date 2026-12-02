---
name: aidlc-pr-review
description: Two rounds of independent code review and expert fixes on the pull request, with every finding listed and prioritized, before the PR is marked ready. Runs after build-and-test in every profile.
---
# PR Review (two rounds)

> **Kelos edition:** all records are issue comments (see the conductor); only fixes to the product change are committed to the pull request branch.
> This stage is a Kelos addition, not an AWS AI-DLC stage. It reuses the AWS idea of reviewer findings followed by author repair.

## When it runs
- `bugfix`/`express`: after build-and-test is approved, on the single pull request. `classic`: right after each Unit's code-generation, on that Unit's pull request
  (one review cycle per Unit PR, in stack order). A pull request stays a draft for the whole stage and until completion.
- Rounds: review 1, then fixes 1, then review 2, then fixes 2. If review 1 lists no P0, P1 or P2 finding, there is nothing to re-review: skip round 2.

## Priorities (used for every finding)
- **P0** must fix: security flaw, data loss or corruption, broken build, wrong behaviour against a requirement or acceptance criterion.
- **P1** must fix: real bug, missing or false test for a stated acceptance criterion, regression risk, unsafe error handling.
- **P2** should fix: maintainability, minor bug, unclear or wrong docs, missing edge-case test, convention violations.
- **P3** optional: nits and style. Never blocks.

## Reviewer (MODE reviewer, stage `pr-review`)
1. Review the full pull request diff against the approved requirements and the repository's conventions. Do one pass per lens and name each lens
   in the comment: correctness and quality; security; architecture and design fit; tests (do they prove the acceptance criteria, do they really
   run); documentation. When the diff touches C# files also apply the review checklist of the `dotnet` skill. Run the build and the tests that can run.
2. In round 2 start with a fresh independent review of the whole PR, then check each round-1 thread: it must be resolved by the commit the author names, and the fix must really remove the problem. Read the earlier round from the PR reviews (or from the issue comment if that older run kept it there).
3. Post ONE pull request review on the pull request under review (the same applies to a Unit's code-generation implementation review). The agents share
   one GitHub account, which cannot approve or request changes on its own pull request, so submit it with event `COMMENT`; the verdict lives in the body.
   - Review body, first line: `<!-- aidlc:review stage=pr-review round=<n> verdict=FINDINGS|CLEAN -->`, then the lenses used, what ran and what could not
     run, and a one-line count by priority. Verdict `CLEAN` only when there are no P0, P1 or P2 findings. Findings you cannot verify are not findings.
   - One inline comment per finding on the exact changed line (`path`, `line`, `side: RIGHT`), in this form (list ALL findings; never drop minor ones):
     `F<round>.<k> [P0|P1|P2|P3] problem | evidence (what you read or ran) | suggested fix (use a GitHub suggestion block when it is a small code change) | expert: developer|quality|architect|security|dotnet`
     A finding that cannot be anchored to a changed line goes in the review body under the same id.
   - Build the request as JSON and send it with `gh api repos/<owner>/<repo>/pulls/<pr>/reviews --input <file>` (file in `/tmp`, never in the repository), with the
     head commit you reviewed as `commit_id`. Never edit files, resolve threads or comment anywhere else on the PR.
   - Then post ONE line on the issue: `<!-- aidlc:pointer stage=pr-review round=<n> -->` with the PR link, the verdict and the counts by priority.
4. Finish by removing the label `aidlc:needs-review`. Never edit files or comments other than your own verdict.

## Author (MODE author, stage `pr-review`)
1. Start the stage when build-and-test was approved: set the state `current stage: pr-review, round 1`, add `aidlc:needs-review`, and end the slice.
2. On a `FINDINGS` verdict: work through the findings in priority order. Fix every P0, P1 and P2; fix P3 only if it is trivial and safe.
   Delegate each fix to the expert the finding names, running independent fixes in parallel: `developer` (`aidlc-developer`, or `dotnet-backend-expert`
   for C# when available), `quality` (`aidlc-quality`), `architect` (`aidlc-architect`), `security` (`aidlc-reviewer` for analysis, then the developer
   for the change). You integrate the results; experts do not commit.
3. Rebuild and run the tests that can run. Commit in small commits named `fix(review r<n>): F<n>.<k> <summary>`, push to the branch.
4. For every finding: reply on its review thread with the fix commit (`gh api repos/<owner>/<repo>/pulls/<pr>/comments/<comment-id>/replies`) and resolve the
   thread when it is fixed (GraphQL `resolveReviewThread`); leave a thread unresolved with the reason when you did not fix it. Then post one comment on the
   PR (`gh pr comment`) starting `<!-- aidlc:fixes stage=pr-review round=<n> -->`: a table of every finding id, its priority, `fixed (<commit sha>)` or
   `not fixed (<reason>)`, and one pointer line on the issue (`<!-- aidlc:pointer stage=pr-review round=<n> fixes -->` with the counts).
   You may decline a finding only when you can show, with evidence from the code, that it is wrong; a declined P0 or P1 is escalated by adding
   `aidlc:escalated` with an `<!-- aidlc:escalation -->` comment on the issue that names the finding and the disagreement.
5. After fixes 1 add `aidlc:needs-review` for round 2. After fixes 2, or after a `CLEAN` verdict, go to Completion: no P0 or P1 may remain unfixed;
   if one does, escalate instead. Findings of round 2 that are fixed are not re-reviewed (two rounds is the limit); list any unfixed P2 or P3 in the
   completion comment.

## Gate
The reviewer verdicts above are the approval for this stage. After round 2 fixes (or round 1 `CLEAN`) the conductor's Completion steps apply: the PR is
marked ready for review, the completion comment summarizes both rounds (counts of findings by priority, fixed versus open), and a human merges.

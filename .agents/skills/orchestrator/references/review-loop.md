# Review loop

One procedure for every stage: DESIGN (O1), PLAN (O2), CODE per track (O6), CODE whole branch
(O7). Inline runs use it too. A `cli` reviewer runs read-only from its reviewer row. An Orca
reviewer has no sandbox: it runs in a detached review worktree with a no-write spec and a `git status`
check before and after (`transports.md` §3, L274).

Effort: propose effort `high` for the DESIGN, PLAN, and CODE reviewers; the roster records the user's choice (Codex
`-c model_reasoning_effort=high`, AGY `--effort high`; `roster.md` §2). In the 2026-10-20 flow
trial, a PLAN reviewer at effort `medium` found one new medium finding per round for 6 rounds.
Run every Codex CODE review slice at effort `high`, and tell the reviewer it may read any repo file.
Medium-effort Codex slices stopped unread (L557). The prompt also asks for all findings in one reply (`.agents/prompt-review.md`, rule 7).

| Stage | Reviewer | Target | Saved as |
|---|---|---|---|
| DESIGN | doc reviewer | `docs/modules/<module>/` at the commit; for a workflow-docs job (flow §2.0) the saved `git diff <base>..<head>`, scripts included | `docs/reviews/<date>-<topic>-design-r<n>.md` |
| PLAN | doc reviewer | the plan + module docs at the commit. Standard: one combined DESIGN+PLAN round set on the module docs delta and the plan (flow §7) | `docs/reviews/<date>-<topic>-plan-r<n>.md` |
| CODE track (Full only) | code reviewer | `git diff <fork-sha>..<track-head>`, saved to `/tmp/<topic>/review-<sha>.diff` (fork SHA: orchestrator O5) | `docs/reviews/<date>-<topic>-code-<track>-r<n>.md` |
| CODE branch (Standard: the only CODE review, cap 2) | code reviewer | `git diff <base>..HEAD`, saved to `/tmp/<topic>/review-<sha>.diff` | `docs/reviews/<date>-<topic>-code-branch-r<n>.md` |

A track worktree that merged another track for module parity (an `fe` branch that merged the
`be` module folder) limits the CODE track diff to its own paths:
`git diff <fork-sha>..<track-head> -- apps/web/`.

## Slicing

This is the default for every CODE and DESIGN review round (L597, L557):

1. Cut the saved diff into slices of at most 400 diff lines.
2. Paste each slice into its own prompt between `BEGIN EXCERPT` and `END EXCERPT`. Write the exact line count.
3. Do not fold the excerpt. A fold at 180 characters broke expressions and caused false findings.
4. Never tell the reviewer to read the excerpt with `sed` in ranges.
5. Say that a chunk may start or end in the middle of a file on purpose.
6. Say: "BLOCKED is not allowed for reading."
7. Start 8 to 10 slices in parallel.
8. Run a BLOCKED slice again with the same inline method.
9. Count the lines of a verdict: an `APPROVED` that names fewer lines than the excerpt is unread.

## Procedure

1. **Bind.** Start only when the target is complete: all module docs, the whole plan, a settled
   track, the merged branch, or the whole workflow-docs diff. Never send a partial doc, one
   task, or one layer. Commit the target. Record the SHA. A review covers only that SHA.
   Fill the reviewed SHA from `git rev-parse --short HEAD` in the same command as the launch. Never type it (L301).
2. **Send.** On `orca`, start every slice of a round at once, one worker each (L333).
   The slices of one SHA share one detached review worktree; a second SHA gets its own (`transports.md` §3).
   Fill `.agents/prompt-review.md` (stage, SHA, author, module docs path, plan path,
   saved diff file path, round, previous review file). Launch the reviewer. Save the full reply
   with the reviewed SHA, the reviewer agent, the model, and the effort at the top.
   - Round 1 sends the whole target.
   - Round 2 and later send the **delta**: `git diff <last reviewed SHA>..<new SHA>`, saved to
     `/tmp/<topic>/review-<sha>.diff`, plus the previous review file with the dispositions.
   - In a delta round, the reviewer checks that each accepted finding is fixed. It also checks
     that the delta adds no defect. It does not re-read the whole target.
   - A new finding outside the delta is valid only at high severity. The reviewer marks it
     `outside delta`.
3. **Read the verdict.** The `Verdict:` line decides.
   - `APPROVED` → leave the loop at once. Never send another round on an approved SHA. A later
     edit to the target starts a delta round on the new SHA.
   - `BLOCKED` → stop and report to the user. Agents cannot create missing evidence.
   - `REVISE` → step 4.
   - No verdict, empty reply, or non-zero exit → not an approval. On `orca`, when a slice stays `ready` after activity `done`, read its transcript for the verdict before a retry (L437). Retry the round once. If it
     fails again, stop and report the raw output path.
4. **Disposition.** For each finding, check it against the code or docs. Accept it, or reject it
   with evidence (a `path:line`, a test, or a rule). Write the disposition under the finding in
   the saved file. A rejection without evidence is not allowed. Before you commit the record, match the finding IDs of every slice reply to the dispositions (L448). An unclear finding gets a
   question to the reviewer in the next round, not a guess. Name the business rules a fix touches;
   a fix that changes an approved rule (README `BR*`, `AB*`) goes to the user first (L022).
   Check claimed technical requirements against the cited rules and approved design before accepting review findings (L207).
5. **Fix.**
   - DESIGN or PLAN: the doc author fixes. If the doc author is the orchestrator, it edits. Put a fix to README or `ui.md` text in an `SA` commit with its ledger row (L485).
   - CODE: send a fix dispatch (`worker-spec.md`) to the track owner. The orchestrator never
     edits worker code. The owner reruns its track checks and commits.
6. **Next round** starts at step 1 with the new SHA and the previous review file. Start it only
   after every accepted finding of the round is fixed. Send one round per batch of fixes, never
   one round per finding. DESIGN and PLAN rounds may reuse the reviewer session. CODE rounds
   always use a new session; the delta and the previous review file give it the context.
   Write the next-round prompt from a quoted heredoc; never derive it with `sed` (L282).
   Low findings never start a new round. Fix the cheap ones with the next batch, or record
   them under "Accepted risks". A round with only low findings open counts as `APPROVED`.
7. **Cap** (roster line 7, default 5 on Full; Standard and hotfix 2, flow §7). At the cap:
   - any open high or medium finding → stop and list them for the user (a flow §5 blocker);
   - only low findings open → leave the loop and record them under "Accepted risks".

   On Full, when the round at the cap returned `REVISE` and the author fixed every accepted
   finding, one more delta round may close the loop. Save it as round `r<cap+1>` with
   `scope: fix-only` at the top. A high or medium finding in that round goes to the user, not
   to another round. On Standard, round 2 is the last round.

## What a passing loop closes

Inline and in a pipeline, the gates do not wait for the user (`docs/ai-development-flow.md` §5):

| Event | Closes |
|---|---|
| Accepted or rejected disposition of every security finding, fixes committed | The track's security gate |
| `APPROVED` CODE track verdict (or only low findings at the cap) | The track's code review gate |
| `APPROVED` CODE branch verdict | Integration; move to O8 |

DESIGN and PLAN loops never replace the user's approval. The user approves the docs and the
plan in the start bundle, after the doc loop is `APPROVED`. In team mode, the `QA` final
review comes after the CODE branch loop. Its sign-off is a user stop
(`docs/team.md` → Team mode, `.agents/prompt-review.md` → Team mode).

## What the reviewer checks

The full list is in `.agents/prompt-review.md`. In short:

- DESIGN and PLAN: gaps against the intent, an unclear BE ↔ FE contract, steps that cannot be
  checked, wrong dependency order, missing edge cases and security risks, rule violations, a
  task without `REQUIRED SKILL`, an endpoint with no consumer, and a screen field with no source.
- CODE: bugs, regressions, plan and rule violations, permission gaps, tests that only confirm
  the implementation, missed files, and the checklists of `backend-code-review`,
  `frontend-code-review`, `backend-security-review`, and `frontend-security-review` for the
  touched layers. The reviewer does not run tests; the worker report carries the evidence.

## Ledger row per round

One row in the plan's ledger (`docs/ai-development-flow.md` §7): `Stage` = `review-<STAGE>`,
`Task` = the round number (`r<n>`), `Agent:model` = the reviewer, `Exit` = the verdict, the
reviewed SHA, and the open high/medium count, `Evidence` = the review file.

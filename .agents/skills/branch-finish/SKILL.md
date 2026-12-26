---
name: branch-finish
description: 'Closes a branch: one full verify on the final commit, security and parity checks, docs, ledger, self-review rows, the QA report, a readiness level, the end stop, then push and a PR only on the go-ahead. Use for "tutup branch", "bikin PR", "siap merge", "finish the branch".'
---

# Branch Finish

**Team mode position:** `QA` for the final PR to `staging` (or `main` for a hotfix); the track position for a track PR. The
final PR holds the work of several positions. CI checks it as an integration PR: each commit
counts for the login of the track PR that brought it in (`docs/team.md` → Position guard).
Run `bun run team:whoami` first. Another position's work gets
the refusal of `docs/team.md` → Position guard, even when the user insists.

"Done" is a claim about the final code, with evidence from this session.

## 1. Gate

- [ ] Every plan task has a ledger row with a commit (or the bug report exists).
- [ ] The security and code review gates of every touched track are closed, with
      dispositions recorded.
- [ ] Every position with a task group in the plan (not `n/a`) has its `self-review <code>`
      ledger row (`docs/team.md` → Review rules).
- [ ] The QA report `docs/qa/<YYYY-MM-DD>-<topic>.md` exists with `Result: PASS`, no open high
      or medium finding, and the QA sign-off, when `docs/qa/README.md` → When a report is
      required says so. Otherwise the plan records `QA report: n/a — <reason>`. In `solo` mode the
      user signs the black box part in the end stop (§5): until then the report may show
      `Result: PENDING (user black box sign-off)` with every other row PASS. Write the result and
      the sign-off after the user's answer, before you claim `Ready for PR`.
- Fast tier (plan mini): skip the checklist items above (review gates, self-review, and QA). §2 still applies. The full verify output goes in the PR body and in a `verify` ledger row (flow §2.1). A
  change to `apps/api/internal/`, `apps/api/cmd/`, or `apps/web/src/` needs the evidence file of the Fast security check (`docs/ai-development-flow.md` §2.1). Check the
  ledger of a Fast job with a reviewer. Flow §2.1 and §7 set what its review record must show. The
  approval holds for HEAD per `POLICY.md` → Manual merge rule, item 3. Flow §2.0 sets when a job has a reviewer.
- Bug tier (`bugfix`, or `hotfix` for a production bug; a plan mini from `bug-fix`): the bug report goes in its `## Record`.
  Its `## Ledger` keeps the `self-review` rows (`feature-plan/templates/plan-mini.md`). The bug report's `Security:` entry
  in `## Record` closes the security gate. The `bug-fix` §7 review file at the final commit closes the
  code review gate (or `Review: none (user decision)`, or the user's hotfix decision).
- [ ] `git status --short` is clean, or shows only files you will commit now.
- [ ] The branch has a job-type prefix (`docs/ai-development-flow.md` §2.0), never `main` or
      `staging`, and the PR base fits it (§2.0.1):
      `bun scripts/check-protected-branch.ts --branch "$(git branch --show-current)" --base <pr-base>`
      exits 0. `<pr-base>` is `staging`, or `main` for `hotfix/*` (`bun scripts/base-branch.ts`).
- [ ] `hotfix/*` only: the branch holds no `staging`-only work. Run flow §2.0.2 item 4 in full.
      Run the fetch first. The fetch must exit 0.
      Then run the ref check. It must exit 0.
      Then run both checks (same commits, same patches); each must print `0`.
      An urgent change has its `Urgent:` line in the plan and the PR (flow §2.0.2).
- [ ] Team mode: `base=$(bun scripts/base-branch.ts --fetch --require) && mb=$(git merge-base "$base" HEAD) && bun run check:positions -- --base "$mb" --head HEAD`
      exits 0. It is advisory, by commit email. The CI `positions` job decides with the PR author
      and the pusher of the head SHA (`docs/team.md` → Position guard). Solo mode passes; CI still guards
      `docs/team.md`.
- [ ] Every commit subject is Conventional Commits:
      `base=$(bun scripts/base-branch.ts --fetch --require) && bun scripts/check-commit-msg.ts --range "$base"..HEAD` exits 0. The repo has no
      Git hooks (flow §8.2), so this step is the check. The script skips subjects that start
      with `Merge` or `Revert` (`checkSubject` in `scripts/check-commit-msg.ts`), so a
      track merge keeps git's default message (`orchestrator` O7).
- [ ] The plan was approved before any commit changed a path outside the planning paths:
      `bun run check:plan-gate` exits 0. It proves the order of the commits, not the consent of
      the user (ADR 0018). The repo has no Git hooks (flow §8.2), so this step is the check.
- [ ] Every changed golden fixture case has a new reason and approval date, and no case was
      removed: `bun run check:golden` exits 0 (rule T13, ADR 0019).
- [ ] After merging the PR base, compare the goose numbers in `apps/api/migrations/`, not the file names.
      Renumber each branch file with a number at or below the PR base maximum.
      Give it a number above that maximum. Then recreate the local databases (L138, L599).

A failed item stops here. Go back to `feature-execute` or `bug-fix`.

## 2. Verify once on the final commit

After merging the PR base, run the build check (`go build ./...` or the web typecheck) and affected tests for every file changed by both branches (L151). When a merge joins `AGENTS.md` changes of both sides, run `bun run check:workflow` before the push (L421).

Run the full gate for each touched track once, on the final commit. This holds for every tier,
Bug and Fast included. Reuse the `orchestrator` O7 integration output when every later commit
only adds the QA report (`docs/qa/`), review records (`docs/reviews/`), or ledger rows
(`POLICY.md` → Manual merge rule, item 3), and cite its ledger row. Never run the same gate
twice on one commit:

- `apps/api`, `packages/contract` → `backend-verify`
- `apps/web`, `packages/shared` → `frontend-verify`
- Both when the contract changed (`packages/contract/openapi/`, `packages/contract/permissions.yaml`,
  `apps/api/migrations/`).

Then run the four repo checks below on the final commit; CI also runs items 1, 2, and 4:

1. Scan when the branch changes production source under
   `apps/api/internal/`, `apps/api/cmd/`, or `apps/web/src/`. Test files (`*_test.go`) and `/test/` folders do not count. The scan
   starts at the merge base of the PR base and `HEAD`. The command is
   `base=$(bun scripts/base-branch.ts --fetch --require) && mb=$(git merge-base "$base" HEAD) && bun run check:security -- --base "$mb" --head HEAD`.
   `--fetch` updates the PR base ref first. A failed fetch or a missing ref exits 1, so the scan
   does not run on a wrong or stale base.
   It scans the BSEC and FSEC patterns. It also needs a security evidence file in that diff,
   in the format of `feature-execute` §4 step 1. `--base <sha>` and `--head <sha>` change the range.
2. `bun scripts/check-parity.ts --strict` — the spec enums must equal the database enums of the goose files.
   The spec tags, the Go module folders in `apps/api/internal/modules/`, and the web feature
   and route folders must agree.
3. `bun run check:bun` — the local Bun matches the `packageManager` pin. A frontend-only branch
   runs no `backend-verify`, so this is its only Bun pin check.
4. `bun run test:scripts` when the branch changes `scripts/` or a script under `.agents/skills/`.
   The CI job `workflow` runs it (L586).

While CI cannot run, also run `bun run --cwd apps/api check:arch` without env files and a fresh `migrate` on an empty `_test` database before the PR (L065).
While CI cannot run, run the full build check of `apps/api` (`bun run --cwd apps/api typecheck`) and the typecheck of `apps/web` locally before you merge to `staging` or `main` (L257).
While CI cannot run, a back-merge head also runs `test:logic`, `test:ui`, and the API suite before its merge (L352).

Earlier output does not count once the code changed after it. The O7 reuse above is one exception,
and only when no code or docs outside those paths changed. Fast tier only (flow §2.1): a commit that
only adds ledger rows after this verify keeps its result for `Ready for PR`. The `verify` ledger row
names the SHA that this verify checked. A step that cannot run
(Postgres or Redis down, no `apps/api/.env.test`) makes the readiness
`Implementation complete` at most; say which step.

When tracking is on, tick the gate boxes of each track issue now. The issue shows them open during the
build; that is expected. A gate written as `n/a` has no box (`github-tracking/templates/issue-track.md`).
1. When the issue has a G1 box, run `issue tick --number <n> --task G1` (security).
2. When the issue has a G2 box, run `issue tick --number <n> --task G2` (code review).

A failed tick is reported, not retried.
A two-track plan mini shares one issue, and its author runs every tick. Tick G1 after every
security check that applies has passed. A Bug job ticks G2 from the `bug-fix` §7 review file or
the recorded user decision.

## 3. Docs and records

Check these. The status edits were made before the last CODE review round (`feature-execute`
§4 step 3, `orchestrator` O7), so the approved commit contains them:

- `docs/modules/<module>/`: items of this change are `implemented`; the plan link is there.
- `docs/prd/README.md`: solo mode, the module rows are `implemented` with `Next: -`. Team
  mode, the rows are `qa` with `Next: QA` (records done). Nobody edits them after the CODE
  approval: `team:queue` shows `qa-passed` from the PASS QA report. The next branch that touches
  a released row sets `implemented` (only rows that exist).
- The OpenAPI path file of the module (`packages/contract/openapi/paths/`) has the new or changed
  endpoints: `bun run --cwd packages/contract gate` exits 0.
- A change with UI scope has its black box cases in the QA report (`docs/qa/`), or the plan
  records `QA report: n/a — <reason>`.
- The plan: every ledger row filled; the review records in `docs/reviews/` are linked.
- The QA report is linked from the plan's `Execution Context` (`QA report:`), or the plan says
  `n/a — <reason>`.
- When a merge of the PR base conflicts in `docs/lessons/README.md`, renumber this branch's lessons to free ids. Update every citation (L118).
  After the approval this is a change: send the new head to the reviewer, as the end of this section says.
- Before merging the PR base, compare the module README AC and AB ids (L141).
  On a collision, renumber this branch's ids and their citations.
- Before merging the PR base, compare the ADR and lesson numbers with the PR base (`bun scripts/base-branch.ts`, L280).
  On a collision, renumber this branch's file and its citations.
- After a merge of the PR base, grep the new readers of each table whose rows this branch hides (L241).
  Apply the filter in each reader.
- `bun .agents/skills/lessons-learned/scripts/lessons.ts check` passes. Every ledger row with a
  failed command, a retry, or an accepted review finding names a lesson or says `no lesson`.
- Run the `lessons-learned` close-out, also for a docs job without a plan or a code track. The
  finish report ends with its `Lessons:` line. Skip it for a Bug job whose plan mini `## Record`
  already has the `Lessons:` line from `bug-fix` §8; cite that line.
- When `check` warns past the fold threshold, add `Fold due: N active lessons`. The fold runs on its
  own `docs/lessons-fold-YYYY-MM-DD` branch (`lessons-learned` → Fold). Do not fold on this branch.

After the approval, add only ledger rows and `docs/reviews/` files. Commit them with
`docs(<module>): finish <topic>`. A missing status edit now is a change after the approval:
make it, then send the new head to the reviewer (`POLICY.md` → Manual merge rule, item 3).

## 4. Readiness

State exactly one level, with the evidence:

| Level | Needs |
|---|---|
| Implementation complete | Tasks done; some verification missing — name it |
| Ready for PR | Full verify green on the final commit; security and parity checks green; gates closed; QA report PASS when required; docs current |
| Ready to merge | Ready for PR + `ci-ok` green on the PR head (`POLICY.md` → Manual merge rule, item 2) + no open blocking review |
| Ready to deploy | Ready to merge + migration, rollback, configuration, and observability checks |

Never claim a higher level than the evidence shows. A build does not prove UI behavior.

## 5. Push and PR

List user-authorized skipped gates under "Not done" in the PR; close them on a follow-up branch (L150).

The end stop is the user's last stop (flow §5). Show in one message: the readiness level, the
QA report path and its result, and the open items. With `QA report: n/a`, show the reason instead.
In `team` mode the `QA` holder sends it. If a QA report exists, include its sign-off in that
message (flow §5). In `solo` mode, when a QA report exists, ask the black box sign-off here:
`Black box OK? ya / revisi <apa>`.

Push and PR only when the user says so in this session, or the plan's `Finish` (inline or
orchestrator roster) says `push + draft PR`. Ask before the push otherwise.
Run git push as its own command, after this branch's go-ahead; an earlier approval does not carry over (L173).
After `pr create`, read the PR base; a branch on an old base runs the old repo scripts (L330).

```bash
git push -u origin <branch>
bun .agents/skills/github-tracking/scripts/gh.ts pr create --draft --head <branch> \
  --title "<type>(<module>): <summary>" --body-file <file>      # prints the PR url
# without --base the PR targets the PR base (staging; main for hotfix/*, flow §2.0.1)
# team mode, track PR: add --base <feature branch>
bun .agents/skills/github-tracking/scripts/gh.ts pr checks --sha <head sha>   # once; no loop
```

Right after a push `pr checks` often prints `no check runs` or `in_progress`. Report that as
"CI pending", never as green. The `Ready to merge` level needs a completed `success` for the
`ci-ok` job of `.github/workflows/sop-gate.yml`. A draft PR runs no CI: mark it ready for
review once the readiness is `Ready for PR`, then read `ci-ok` (`docs/testing/ci.md`) (L590).
When `no check runs` lasts, check the PR for a merge conflict first. GitHub runs no
`pull_request` workflow for a PR that cannot merge (L095).

The workflow does not use `gh`; the script uses the REST API with the git credential token.
Tracking lines apply when the plan records `GitHub tracking: yes`, or `ya (issue #<n>)` on a Fast or
Bug plan mini (`github-tracking` → PR opened). Put them above the attribution lines:
- `Closes #<issue>` for every track issue the PR completes. On Fast or Bug, the recorded issue.
- `Milestone: #<n>`, only when the job has a milestone.

PR body:

```markdown
## Summary
<what changed and why, 3–5 lines>

## Scope
- Tier: <Standard | Full | Bug>
- Team mode: <solo | team> (`docs/team.md`); positions: SA=<holder>; ARC=<holder>; BE=<holder>; FE=<holder>; QA=<holder>
- QA report: docs/qa/<file>.md (<PASS>), or n/a — <reason>
- Module docs: docs/modules/<module>/
- Plan: docs/plans/<file>.md
- Reviews: docs/reviews/<files>
- Security evidence: docs/reviews/<file>-security.md

## Verification
<backend-verify and/or frontend-verify report, check:security and check:parity output, as it came out>

## Risks and follow-ups
- <accepted low findings, unverified steps, open questions>
```

End the body with the attribution line that the session's commit and PR instructions require.

## 6. Merge

The user merges. GitHub does not enforce `ci-ok` or the PR base on `main` or `staging`. Before you call a PR ready to
merge, check each `POLICY.md` → Manual merge rule item and report its evidence:

- the `ci-ok` result on the head commit, with each skipped job named;
- the approved review file and SHA, and the diff comparison when the head moved after the
  approval (or the reviewer-`none` reason);
- the open findings.

`POLICY.md` → Repository settings records `delete_branch_on_merge`. When it is on, GitHub deletes
the head branch when the PR merges. Ask the branch cleanup choice only when the setting is on and the
plan has GitHub tracking. Never ask it for a PR whose head is `main` or `staging`. Tracking means `GitHub tracking: yes` or `ya (issue #<n>)` in the plan
(`github-tracking` → Branch cleanup). Then ask once,
with the §4 readiness report. Ask before the push in §5. A `keep` answer adds a ledger `cleanup` row. Commit that row before the push, so
CI runs on that head:

```text
Branch cleanup setelah merge? 1 = hapus otomatis (default repo), 2 = simpan branch
```

After the user reports the merge, do these steps for every PR. Never delete `main` or `staging`:
skip the branch steps below for them.

1. Run `pr view --number <n>`. It prints the head SHA and the merge SHA.
2. Run `git ls-remote --exit-code --heads origin "refs/heads/<branch>"`. Stop on an exit code other
   than 0 or 2. Read only the line whose ref column is exactly `refs/heads/<branch>`. That line gives
   the SHA of the remote branch. Exit 2, or no such line, means the remote branch does not exist.
3. Compare the result with `POLICY.md` → Repository settings. A deleted branch fits `on`; a branch
   that still exists fits `off`. When the result does not fit, tell the user that the record may be
   stale. Ask the user to check the setting before you edit `POLICY.md`.

Then the branch:

- Setting on, tracking answer `2`: when the branch does not exist, restore it at the head SHA
  (`github-tracking` → Branch cleanup). When it exists at the head SHA, do nothing. When it exists
  at another SHA, report that SHA. Keep the branch.
- Setting off: do not delete the remote branch. A plain delete can remove a commit that arrived
  after the check. The agent permissions deny `--force-with-lease` (`git push --force*`). When the
  branch exists at the head SHA, tell the user its name and SHA. The user decides whether to delete
  it on GitHub. When it exists at another SHA, report the branch name and both SHAs. Keep the branch.
- The local branch: ask the user. On `ya`, switch every worktree away from it. Then run
  `git branch -d <branch>`.

When tracking is on, close the related issues that are still open.
Close the milestone only when the plan records one and all its issues are closed
(`github-tracking` → PR merged). A Fast or Bug job records an issue only, so it closes no milestone.

Team mode (`docs/team.md`): a track PR targets `<branch>`, not `staging`, and the peer developer
reviews it (`BE` ↔ `FE`). After its track PR, a `BE` or `FE` session stops and hands off to `QA`
(`docs/team.md` → Position boundary). Only the final PR from `<branch>` to its PR base runs this
section in full: `staging`, or `main` for a hotfix (flow §2.0.1). When a QA report exists, it runs
after the QA sign-off. The `QA` holder asks its own roster at the start of its phase (`docs/team.md` → Position boundary →
Roster per position). A team plan mini with two tracks follows the same stop for each track.

## Never

- Push to `main` or `staging`.
- Force-push a shared branch.
- Call a PR ready to merge while one Manual merge rule item fails.
- Mark the PR ready for review when the readiness is below `Ready for PR`.
- Delete branches or worktrees without the user's go-ahead. The repo's auto-delete on merge
  is the one exception; the cleanup question above lets the user keep a branch.

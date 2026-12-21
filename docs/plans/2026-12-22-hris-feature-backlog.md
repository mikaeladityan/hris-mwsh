# Plan: HRIS feature backlog

Date: 2026-12-22 · Branch: `docs/hris-feature-backlog` (flow §2.0) · Tier: Fast · Job: docs
Modules: `-`

## Brief

- Goal: the HRIS target domains (`docs/product-context.md` → Target domains) have no rows in
  `docs/prd/README.md`. An upfront GitHub backlog (9 milestones, issues #8–#63) was created outside
  the flow, so it duplicates the PRD role and breaks `github-tracking` (one milestone per job).
- Expected result: every HRIS target feature is one `idea` row with `Next: SA` in the PRD, and
  `bun run team:queue` lists it. The off-flow milestones are deleted, and the open off-flow issues
  are closed as not planned, each with a link to its PRD row.
- Non-goals: discovery or design of any feature; the stale ERP rows of the PRD (a separate docs
  job); code changes.

## Design

- T1 appends 54 rows to `docs/prd/README.md` → Features, after the last row and before "Add a row
  before the design session starts". Shape: `| <Area> | <feature>. Input: issue #<n> (closed draft) | `<module>` | idea | SA | — |`.
- Areas: Platform, HR core, Attendance, Time off, Payroll, Service desk, Employee lifecycle.
  Module names are proposals; `feature-discovery` confirms them before a module folder exists.
- Rows cover only work that `origin/staging` does not have. #8 (monorepo, CI) and #9 (outbox:
  River `InsertTx` and activity `LogTx` in one transaction) exist. #10 splits: storage and in-app
  notifications exist; its file access audit goes to the data protection row, the evidence
  checksum to the Clock In/Out row, and Web Push gets its own row.
- T2 closes issues #9–#63 as not planned with a comment that names the PRD row, deletes milestones
  #1–#9, and deletes the off-flow labels (`module:*`, `needs-decision`, `security`). See N1.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | SA | docs | `docs/prd/README.md` | `module-documentation` | `rg -c -F "(closed draft)" docs/prd/README.md` prints 54 (positive control: `rg -c -F "(closed draft)" docs/plans/2026-12-22-hris-feature-backlog.md` prints at least 1); `bun run team:queue` exit 0 lists the new rows under SA; `git diff --check` exit 0 | – |
| T2 | docs | SA | records | – (GitHub: issues #9–#63, milestones #1–#9, off-flow labels) | `github-tracking` | `gh issue list -R mikaeladityan/hris-mwsh --state open --json number` prints `[]` (positive control: the same command before T2 prints 55 numbers); `gh api repos/mikaeladityan/hris-mwsh/milestones?state=all` prints `[]` | T1 |

N1. `github-tracking/scripts/gh.ts` has no "close as not planned", no milestone delete, and no
label delete. The off-flow items were created with the `gh` CLI, so T2 removes them with the
`gh` CLI too. T2 creates nothing on GitHub, so no tracking moment applies.

## Execution Context

- Plan approved: PENDING
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline. When the Main executor is not this session, hand the plan mini to that
  executor's session; it runs inline there. A plan mini never goes to the `orchestrator`
- Main executor: PENDING
- Code reviewer: none (docs job outside the agent docs, flow §2.0)
- Review cap: n/a (no reviewer)
- Finish: stop before push (default)
- Team mode: solo
- Positions: SA=Mikael; ARC=Mikael; BE=n/a; FE=n/a; QA=n/a

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|

## Record

Fast: the verify output goes here.

QA report: n/a — docs-only change, no endpoint, screen, or form

Lessons: <L0NN | none — reason>

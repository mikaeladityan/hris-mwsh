# Plan: QA records tidy-up

Date: 2026-12-26 · Branch: `docs/qa-records-tidy` (flow §2.0) · Tier: Fast · Job: docs
Modules: [attendance](../modules/attendance/README.md), [leave](../modules/leave/README.md)

## Brief

- Goal: the QA records on `staging` do not match the merged work.
- Expected result: each PRD row and QA report shows the real QA state of the code on `staging`.
- Non-goals: no product code change. No black box run beyond the rows of Q1–Q4. No QA review of the two rows with status `qa`
  (session persistence, Data Master import). No change to `main` or a release PR.

## Design

1. `docs/prd/README.md`: 19 rows say "QA review pending". 11 rows (lines 96–112) link
   `docs/qa/2026-12-23-attendance.md`: PASS, black box signed by the user on 2026-12-23.
   8 rows (lines 113–120) link `docs/qa/2026-12-24-time-off.md`: PASS, signed on 2026-12-26.
   Replace each "QA review pending" with the report link and its result.
2. `docs/qa/2026-12-23-attendance.md:8`: the Result line says the sign-off is pending. Line 245
   says SIGNED. Align the Result line with the Sign-off section.
3. `docs/qa/2026-12-25-attendance-mobile-redesign.md`: Result FAIL, Q1–Q4 open. PRs #135 (Q1),
   #136 (Q4), #137 (Q2), and #138 (Q3) merged into `staging`. Set each status to "fixed in `<merge sha>`
   (PR #n)". Check WB13, WB15, and WB17 again on `staging` by code and test name. Keep each BB row
   as it was. Do not edit the historical rows; add a `## Follow-up 2026-12-26` section.
4. Re-run BB13, BB14, BB18, BB20, BB27, BB28, and BB47 on `staging` (user yes at the Plan stop,
   2026-12-26). The old harness is gone, so build a new one in `.design-board/qa/attendance-mobile-rerun/`:
   Playwright Chromium, Pixel 7 profile, fake camera, emulated position, offline switch, and a
   saved assertion per Expected clause (L379). Run API, worker, BFF, and MinIO on a copy of the
   development database (`createdb -T`). The Result stays FAIL while BB43–BB45 fail on low findings Q7–Q9.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | `docs/prd/README.md` | `module-documentation` | `rg -c -e 'QA review pending' docs/prd/README.md` prints nothing and exits 1; positive control `rg -c -e 'qa/2026-12-24-time-off.md' docs/prd/README.md` prints 8 or more | – |
| T2 | qa | QA | docs | `docs/qa/2026-12-25-attendance-mobile-redesign.md`, `docs/qa/2026-12-23-attendance.md` | `none (QA checklist: docs/qa/README.md)` | `rg -n -e '^- Result' docs/qa/2026-12-23-attendance.md docs/qa/2026-12-25-attendance-mobile-redesign.md` matches the Sign-off and Follow-up sections; `rg -c -e 'fixed in' docs/qa/2026-12-25-attendance-mobile-redesign.md` is 6 or more | – |
| T3 | qa | QA | docs | `docs/qa/2026-12-25-attendance-mobile-redesign.md` (Follow-up BB table); harness in `.design-board/qa/attendance-mobile-rerun/` (gitignored) | `frontend-testing`, `none (QA checklist: docs/qa/README.md)` | `results.tsv` of the harness has one PASS or FAIL line per Expected clause of the 7 rows; the Follow-up table quotes each line; self-review against `docs/qa/README.md` → Findings and result; hand-off: end stop to the user (stop before push) | T2 |

## Execution Context

- Plan approved: user, 2026-12-26 (Plan stop, flow §5; revision 1: T3 re-runs the BB rows of Q1–Q4)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline. When the Main executor is not this session, hand the plan mini to that
  executor's session; it runs inline there. A plan mini never goes to the `orchestrator`
- Main executor: claude:opus-5.5 (this session, user answer 2026-12-26)
- Code reviewer: none (docs job; no agent docs touched, flow §2.0)
- Review cap: 0
- Finish: stop before push
- Team mode: solo
- Positions: SA=n/a; ARC=Mikael; BE=n/a; FE=n/a; QA=Mikael

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| execute | T1 | claude:opus-5.5 | `9f4f6677` → `85ccc763` | `rg -c -e 'QA review pending' docs/prd/README.md`; `rg -c -e 'qa/2026-12-24-time-off.md' docs/prd/README.md`; `bun run check:workflow` | 1 (no match); 0 (8); 0 | 19 rows link their QA report; attendance 11, time off 8 |
| execute | T2 | claude:opus-5.5 | `85ccc763` → `76a2cdd2` | `go test -race -count=1 ./internal/modules/attendance/ -run <5 tests>`; `vitest --config vitest.logic.config.ts` (2 files); `vitest --config vitest.ui.config.ts -t 'names the zone only when the server says OUT_OF_ZONE'` | 0; 0; 0 | Go 5 PASS; logic 68 passed; ui 1 passed; `fixed in` count 6 |
| execute | T3 | claude:opus-5.5 (harness by a general-purpose subagent, claude:opus-5.5) | `76a2cdd2` → this commit | Playwright harness `.design-board/qa/attendance-mobile-rerun/` on `hris_qa_rerun`; `psql -d hris_qa_rerun` row check; `lessons.ts check` | 0; 0; 0 | `results.tsv`: 12 of 12 clauses PASS; DB rows and 3 screenshots checked by this session; L614, L615 |
| self-review QA | T3 | claude:opus-5.5 | – | `docs/qa/README.md` → Findings and result | – | Result stays FAIL: BB43 to BB45 fail on low Q7 to Q9; header cell count 6 on 12 new rows (L517) |
| hand-off | T3 | claude:opus-5.5 | – | end stop to the user, stop before push | – | – |

## Record

QA report: n/a — docs-only job; it edits the QA records of merged branches. Follow-up re-run recorded in `docs/qa/2026-12-25-attendance-mobile-redesign.md` → Follow-up 2026-12-26.

Lessons: L614 (QA finding status after a bugfix), L615 (live attendance QA fixture on a fresh database)

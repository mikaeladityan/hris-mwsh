# QA final review — settings, round 1

- Stage: QA final review (stage CODE with the QA additions of `.agents/prompt-review.md` → Team mode)
- Reviewed commit: `b031812` (report `docs/qa/2026-12-22-settings.md`)
- Reviewer: `codex:gpt-6-luna` effort high (cli, read-only, detached review worktree), 3 slices in parallel: f01 BB1–BB51, f02 BB52–BB140, f03 WB rows, security, code review, findings, ledger self-review rows, coverage
- Author: claude:opus-5-5 (QA, solo)

Round verdict: REVISE (0 high, 5 medium, 0 low). Slice f03 APPROVED. The review worktree had no change after the review.

## Disposition

| ID | Severity | Decision | Action |
|---|---|---|---|
| f01-F1 | medium | Accepted. BB2 claimed the level names; its API test checks the count. BB1 (UI) checks the names | BB2 Expected narrowed to what the test asserts |
| f02-F1 | medium | Accepted. BB85 used `...` in two titles | Full titles |
| f02-F2 | medium | Accepted. BB97 named one title for eight routes | Eight exact `it.each` titles |
| f02-F3 | medium | Accepted. BB98 used `...` in two titles | Full titles |
| f02-F4 | medium | Accepted. BB101 claimed the workflow and template reads with one parameter test | Route guard titles for the three tabs and the workflow and template API tests |

## Raw reply

=== slice f01
Verdict: REVISE  
Summary: BB2 is marked PASS, but its API test checks only the number of scope levels. It does not verify the `global` and `division` levels required by AC1.

Findings:
- id: F1
  severity: medium
  row: BB2
  path: apps/api/internal/modules/settings/version_test.go:797
  evidence: The test asserts `len(p.ScopeLevels) != 4`; it never checks which levels are present. AC1 requires the entry to have `global` and `division` levels.
  fix: Assert that the returned scope levels are exactly `global` and `division`, or revise the row’s fixture and expected result to match AC1.

Coverage: Checked BB1–BB51 (report lines 18–68), AC1–AC32, the cited UI test, and the cited API and reader test bodies.  
Limitations: None.
=== slice f02
Verdict: REVISE  
Summary: The review found incomplete test-title evidence in four PASS rows. The report’s state rows checked here match the states defined in `ui.md`.

Findings:
- id: F1
  severity: medium
  row: BB85
  path: docs/qa/2026-12-22-settings.md:79
  evidence: The evidence uses `... > shows Diajukan Saya to a maker and hides Menunggu Saya` and `... > shows only Semua Menunggu and Selesai to a viewer, and has no filter row`. These are not exact test titles.
  fix: Replace each ellipsis with the full exact title from its test file.
- id: F2
  severity: medium
  row: BB97
  path: docs/qa/2026-12-22-settings.md:91
  evidence: The row claims coverage of eight read routes but gives one exact title and says “one case per route, for example” instead of naming the other exact test titles.
  fix: List the exact test title for each route covered.
- id: F3
  severity: medium
  row: BB98
  path: docs/qa/2026-12-22-settings.md:92
  evidence: The evidence uses `... > version form (edit) needs settings:manage` and `... > workflow version form needs settings:manage`; neither is an exact title.
  fix: Replace each ellipsis with the full exact title from the test file.
- id: F4
  severity: medium
  row: BB101
  path: docs/qa/2026-12-22-settings.md:95
  evidence: The row covers multiple roles and routes but cites only one route-guard title. The API title checks missing permission keys; the evidence does not name exact test titles for the other route cases claimed.
  fix: List the exact test titles that cover each claimed role and route, or narrow the row to the cited coverage.

Coverage: Checked BB52–BB140 and the referenced `docs/modules/settings/ui.md` permission matrix and states. Read `docs/qa/README.md`; searched the named frontend test files for relevant titles.  
Limitations: I did not inspect every referenced test body in this slice, so assertion coverage beyond the findings above remains unchecked.
=== slice f03
Verdict: APPROVED  
Summary: No high or medium findings remain. The report covers BB cases for AC1–AC51 and WB rows for BR1–BR37 and AB1–AB12; its ledger records self-reviews for SA, ARC, BE, FE, and QA at named commits.

Findings:
- None.

Coverage: WB1–WB55; Security evidence, Code review, Findings, and Sign-off; plan ledger; AC/BR/AB coverage; security report statuses and dispositions; listed code-review records and verdicts; AC43 catalog assertion. Read the report, QA README, module business rules, plan ledger, catalog test, and security evidence.  
Limitations: Read-only review; I did not run tests or security scans.

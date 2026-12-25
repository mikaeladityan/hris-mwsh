# Review: employee import limit tests — CODE round 1

- Reviewed commit: `f6b915e2` (full branch diff `6c0943cb..f6b915e2`)
- Reviewer: Codex CLI 0.179.0, model `gpt-6.2-astra`, effort `high`, `codex exec -s read-only`
- Builder: claude:claude-sonnet-5-5
- Stage: CODE
- Verdict: **REVISE** (1 medium, 1 low)

The reviewer replied in Indonesian. The reply is summarized in English.

## Reply (summary)

Verdict: REVISE. The employee test checks 2,000 stored rows and the refusal of 2,001 rows with no extra batch. The CSV test does not yet detect a change of the 100-column limit of Q1.

Findings:

- F1 (medium, BR2) `apps/api/internal/platform/csvimport/read_test.go:153`: the input column count and the expected result both use `MaxColumns`. If the constant drops to 99, the test still passes although the reader refuses a file of 100 columns. Fix: use the literal 100 for the accepted case and 101 for the refused case. Assert that the first case holds 100 headers and one row.
- F2 (low) `docs/prd/README.md:75`: the row is `implemented` but still says that only 101 columns is tested and that the row rule is proved at the value 3. Both clauses describe the state before the change. Fix: remove both `today` clauses. Keep the limit text, the QA source, and the plan link.

Coverage (reviewer): `apps/api/internal/platform/csvimport/read_test.go`, `apps/api/internal/modules/employee/import_stage_test.go`, `docs/plans/2026-12-24-employee-import-limit-tests.md`, `docs/prd/README.md`, and the backend testing rules T01–T13.

Limitations (reviewer): static review of `6c0943cb..f6b915e2`. Execution proof follows CI.

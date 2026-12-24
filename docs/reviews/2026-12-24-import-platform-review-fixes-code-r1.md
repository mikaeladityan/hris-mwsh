# Review: import platform review fixes — CODE round 1

- Reviewed commit: `b1a0be52`, base `origin/staging` (`6c0943cb`)
- Reviewer: Codex CLI 0.179.0, model `gpt-6.2-astra`, effort `high`, `codex exec -s read-only`
- Builder: claude-sonnet-5-5 (worker)
- Stage: CODE, four slices
- Verdict: **REVISE** (four medium and three low findings)

The reviewer replied in Indonesian. The replies are summarized in English.

## Reply (summary)

Slices 1 and 2 returned REVISE. Slices 3 and 4 returned APPROVED with one low finding each. The column scanner and the separator detector still rejected valid CSV. After a wrong header, the reader skipped the cell count check of later rows. One cleanup test could pass with the old SQL.

| ID | Severity | Rule | Finding | Disposition |
|---|---|---|---|---|
| cip-r1-r1-s0-F1 | medium | BR2, AB4 | `exceedsColumns` skips only ASCII space and tab before an opening quote. `encoding/csv` with `TrimLeadingSpace` also skips U+00A0. A valid two-column row returned 413. | Fixed in `3ec25b19`: shared helper `skipSpace` (`unicode.IsSpace`); test `TestReadColumnCountSkipsUnicodeSpaceBeforeQuote` |
| cip-r1-r1-s0-F2 | medium | BR3, BR5 | `quotedComment` skips only ASCII space and tab. With U+00A0 before `#`, the detector chose the comma of the comment line and read a one-column header. | Fixed in `3ec25b19`: `quotedComment` uses `skipSpace`; cases added to `TestReadQuotedCommentBeforeHeader` |
| cip-r1-r1-s0-F3 | medium | BR2, BR5 | After `matchHeader` failed, the reader skipped the width check of later rows. `wrong,header\nA\n` gave `IMPORT_HEADER_INVALID` instead of `IMPORT_FILE_INVALID`. | Fixed in `3ec25b19`: the header width is kept; a row of another width gives `IMPORT_FILE_INVALID` on line 2 |
| cip-r1-r1-s1-F1 | medium | D03, BR16 | The cleanup race test waits 300 ms. It passes with the old SQL when the `DELETE` starts after the commit. | Fixed in `9f244736`: the test commits only after `pg_blocking_pids` shows the `DELETE` waiting; it fails on a 10 s timeout or an early end |
| cip-r1-r1-s1-F2 | low | BR13 | `TestRunChunksRejectsGapSpans` ignores the `GetStatus` error before `ChunksDone == 0`. | Fixed in `9f244736`: the error is checked first |
| cip-r1-r1-s2-F1 | low | BR12 | `TestCompleteBeforeAllChunksConflicts` passes if a rejected `Complete` resets the progress to zero. | Fixed in `9f244736`: progress is read before `Complete` (0 and 33) and compared after the rejection |
| cip-r1-r1-s3-F1 | low | BR2, BR5 | BR5 says an all-empty record is skipped for any cell count. A record of 101 empty cells exceeds the 100-column limit of BR2. | Fixed in `3ec25b19`: BR5 names the 100-column limit; test `TestReadEmptyRecordKeepsTheColumnLimit`. The code was already right. |

Ledger rows: `docs/plans/2026-12-24-import-platform-review-fixes.md`, `review-fix r1` (`846b9bc1`).

Coverage (reviewer): CSV reading, separator detection, error order, allocation limit, multipart, span validation before the transaction, progress and chunk tests, cleanup against `Enqueue`, `FinishTx` rollback and retry, BFF upload checks, progress display, docs against the plan.

Limitations (reviewer): static review. Slice 1 and slice 2 did not include the cleanup SQL and the `CompleteTx` implementation. Slices 2 and 3 did not include the callers of `CompleteTx`.

Candidate lessons: a test for a lock race must observe the lock (`pg_blocking_pids`), not sleep.

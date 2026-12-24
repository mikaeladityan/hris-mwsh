# Plan: import-platform-review-fixes

Date: 2026-12-24 · Branch: `bugfix/import-platform-review-fixes` · Tier: Bug · Job: bugfix
Modules: [import-platform](../modules/import-platform/README.md)

## Brief

- Goal: fix the confirmed findings of the retroactive CODE review of the shared CSV import platform (merged by PR #95, merge `416d8714`).
- Expected result: the platform meets its own rules (BR2, BR3, BR8, BR12 to BR16, BR25) in the cases that the review proved. Each fix has a test that fails first.
- Non-goals: any change to `packages/contract/`, a migration, a permission key, or the files of the tracks session-persistence and master-data-import. The 87 raw findings are triaged below; only confirmed ones are fixed.

## Design

Source: `/tmp/retro/findings-import-platform.md` (87 raw findings: 4 high, 38 medium, 45 low; Codex gpt-6.2-astra, slices of the PR #95 diff). Base `origin/staging` `6c0943cb`.
Dedupe: 87 raw findings give 38 high or medium items (3 high findings merge into D1; `s13-F1` and `s16-F1` merge; `s8-F2` and `s10-F1` merge). I checked every item against the code on this branch, the BR and AC rows, and the tests.
Result: 23 CONFIRMED, 11 REJECTED, 4 NEEDS-USER. Eight tasks fix 20 confirmed items; 3 confirmed items (test-only) go to the follow-up rows.
Highest risks: D1 (a cleanup `DELETE` can remove a queued run whose job then loses its data) and `s2-F1` (a 10 MiB line of separators makes the reader allocate about 40 times the upload size).
Root causes live in `platform/csvimport`, `platform/importrun`, and `apps/web/src/lib/import-file-route.server.ts`. The tracks of this plan stay inside those paths (the import-platform track).
Two tracks (`be` and `fe`) in solo mode: the orchestrator launch fixed Bug tier with a be and an fe security file, so this is not a tier escalation. T1 and T3 change `queries.sql`; `go tool sqlc generate` (offline, v1.31.1) regenerates `store/`. No migration, no contract change.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | be | BE | endpoint | `apps/api/internal/platform/importrun/queries.sql`, `apps/api/internal/platform/importrun/store/queries.sql.go`, `apps/api/internal/platform/importrun/store.go`, `apps/api/internal/platform/importrun/store_test.go`, `apps/api/internal/platform/importrun/cleanup_test.go` | `backend-dev-flow`, `backend-database`, `backend-testing`, `import-pipeline` | CI only: `TestCleanupSkipsRunQueuedByOpenEnqueue`, `TestEnqueueAfterCleanupIsNotFound` (fail first); local: `go build ./...` | – |
| T2 | be | BE | endpoint | `apps/api/internal/platform/csvimport/read.go`, `apps/api/internal/platform/csvimport/read_test.go` | `backend-dev-flow`, `backend-testing`, `backend-security-review`, `import-pipeline` | `go test ./internal/platform/csvimport/ -run TestReadWideRecord` (no database; fails first); `go vet ./internal/platform/csvimport/` | – |
| T3 | be | BE | endpoint | `apps/api/internal/platform/importrun/queries.sql`, `apps/api/internal/platform/importrun/store/queries.sql.go`, `apps/api/internal/platform/importrun/status.go`, `apps/api/internal/platform/importrun/store_test.go`, `apps/api/internal/platform/importrun/status_test.go` | `backend-dev-flow`, `backend-database`, `backend-testing`, `import-pipeline` | CI only: `TestCompleteBeforeAllChunksConflicts`, `TestToStatusHidesPartialResult` (fail first); local: `go build ./...` | T1 |
| T4 | be | BE | jobs | `apps/api/internal/platform/importrun/chunks.go`, `apps/api/internal/platform/importrun/chunks_test.go` | `backend-dev-flow`, `backend-jobs`, `backend-testing`, `import-pipeline` | CI only: `TestRunChunksRejectsGapSpans`, `TestRetryWritesSpansThreeToFive` (fail first); local: `go build ./...` | T3 |
| T5 | be | BE | jobs | `apps/api/internal/platform/importrun/work.go`, `apps/api/internal/platform/importrun/work_test.go`, `apps/api/internal/platform/importrun/work_failure_test.go` | `backend-dev-flow`, `backend-jobs`, `backend-testing`, `import-pipeline` | CI only: `TestHandleWorkErrorLastAttemptDeadlineFails`, `TestHandleWorkErrorRecordFailureKeepsRetryOnDoneContext` (fail first); local: `go build ./...` | T4 |
| T6 | be | BE | endpoint | `apps/api/internal/platform/csvimport/read.go`, `apps/api/internal/platform/csvimport/read_test.go`, `docs/modules/import-platform/README.md` | `backend-dev-flow`, `backend-testing`, `module-documentation`, `import-pipeline` | `go test ./internal/platform/csvimport/ -run TestReadQuotedCommentBeforeHeader` and `-run TestReadFormatErrorBeforeHeaderError` (no database; fail first); `go vet ./internal/platform/csvimport/` | T2 |
| T7 | be | BE | endpoint | `apps/api/internal/platform/csvimport/upload.go`, `apps/api/internal/platform/csvimport/upload_test.go` | `backend-dev-flow`, `backend-testing`, `backend-security-review`, `import-pipeline` | `go test ./internal/platform/csvimport/ -run TestReadUploadTruncatedBoundary` and `-run TestReadUploadFieldCeiling` (no database; fail first); `go vet ./internal/platform/csvimport/` | T6 |
| T8 | fe | FE | api-client | `apps/web/src/lib/import-file-route.server.ts`, `apps/web/src/test/lib/import-file-route.test.ts`, `apps/web/src/test/lib/import-status-poll.test.ts` | `frontend-dev-flow`, `frontend-api-client`, `frontend-testing`, `frontend-security-review`, `frontend-auth`, `import-pipeline` | `bun run --cwd apps/web test:logic src/test/lib/import-file-route.test.ts src/test/lib/import-status-poll.test.ts` (fails first); `bun run --cwd apps/web typecheck:heap` | – |
| T9 | fe | FE | ui | `apps/web/src/components/import/import-progress.tsx`, `apps/web/src/test/components/import/import-progress.test.tsx`, `docs/modules/import-platform/ui.md`, `docs/modules/import-platform/README.md` | `frontend-dev-flow`, `frontend-design`, `frontend-ui`, `frontend-testing`, `import-pipeline` | `bun run --cwd apps/web test:ui src/test/components/import` (fails first); `bun run --cwd apps/web typecheck:heap` | T8 |
| T10 | be | BE | jobs | `apps/api/internal/platform/importrun/job.go`, `apps/api/internal/platform/importrun/job_test.go` | `backend-dev-flow`, `backend-jobs`, `backend-testing`, `import-pipeline` | CI only: `TestRunJobFinishTxCommitsWithCompletion` (fails first); local: `go build ./...` and `go vet ./internal/platform/importrun/` | T5 |
| T11 | fe | FE | ui | `apps/web/src/components/import/csv-upload-panel.tsx`, `apps/web/src/test/components/import/csv-upload-panel.test.tsx` | `frontend-dev-flow`, `frontend-design`, `frontend-ui`, `frontend-testing`, `import-pipeline` | `bun run --cwd apps/web test:ui src/test/components/import` (fails first); `bun run --cwd apps/web typecheck:heap` | T9 |

Notes per task. Each starts with the item IDs.

- **T1** (high; D1 = `s7-F1`, `s8-F1`, `s9-F1`; `s9-F2`). Present code: `queries.sql:85-91` deletes with `WHERE id IN (subquery)` only. An `Enqueue` transaction that moves a run to `queued` before expiry but commits after it makes the `DELETE` wait on the row lock, then delete the now-queued run (Postgres re-checks only the outer condition). Fix: add `AND state = 'previewed' AND expires_at < now` to the outer `DELETE` (same `now` argument). `Store.Enqueue` (`store.go:240`): when the `UPDATE` changes 0 rows, read the run again with the same scope. A missing row returns `ErrNotFound`; any other state keeps `ErrNotPreviewed`. Failing tests: tx A runs `Enqueue` and stays open; the store clock passes expiry; `DeleteExpiredPreviews` runs in a goroutine; A commits; the run must still exist as `queued` and the delete count must be 0. Second test: delete the preview between the read and the `UPDATE` (clock hook) and expect `ErrNotFound`. Regenerate `store/` with `go tool sqlc generate`.
- **T2** (high; `s2-F1`, `s3-F1`). Present code: `read.go:89` `rd.Read()` allocates every field of a record before `read.go:106` checks `MaxColumns`. A 10 MiB header line of commas makes about 10 million fields. Fix: before `csv.NewReader`, scan the text once, quote-aware, with the same comment rule as the reader; when a record holds more than `MaxColumns` separators, return `413 IMPORT_FILE_TOO_LARGE` "too many columns" with the line. Keep the later check as a guard. Failing test `TestReadWideRecord`: a 2 MiB line of commas must give 413 and the test measures allocations (`testing.AllocsPerRun` or `runtime.MemStats` delta under a fixed bound). `s3-F1`: tighten `read_test.go:125` to `src.n > lim.MaxBytes+1` (one line; production already reads `MaxBytes+1`, `read.go:66`).
- **T3** (medium; `s8-F2` + `s10-F1`, `s8-F4`). Present code: `queries.sql:74` `CompleteImportRun` has no chunk check, so a direct `Complete` on an active run with `chunks_done 0 of 1` sets progress 100 and clears the payload. `status.go:31` returns `Result` for any state, but `store.go:289` states that only a completed run shows `result`; `SavePartialTx` fills it during `active`. Fix: add `AND chunks_done = chunk_total` to `CompleteImportRun`; in `ToStatus` fill `Result` only for `StateCompleted`. Check callers first: `RunJob` and the calendar and schedule jobs call `Complete` after `RunChunks`, so every chunk is done (`job.go:82`, `import_job.go:125`, `assignment_import_job.go:180`). Tests: fix the helper `activeRun` so that `Complete` tests advance all chunks; add `Complete` on 0 of 1 chunk keeps `active`, progress 0, and the payload; add `ToStatus` of an `active` run with `{"last_id":42}` has `Result == nil`. Before the commit grep module tests for a direct `Complete` on a run without chunks.
- **T4** (medium; `s5-F1`, `s6-F1`, `s6-F2`; lows `s6-F3`, `s6-F5`, `s6-F6`). Present code: `chunks.go:57` checks only the span count. Fix: before the first transaction, require that spans are non-empty, start at 0, and each `From` equals the previous `To`; return `ErrInvalidPayload` otherwise. Do not require the last `To` to equal `TotalRows`: the calendar job builds one span per group (`modules/calendar/import_job.go:93`) while `TotalRows` counts rows. Tests: spans `[0,2)` and `[3,4)` with `ChunkTotal 2` give `ErrInvalidPayload`, no write, `chunks_done 0`; five spans where span 3 fails once, then one retry writes spans 3 to 5 and not 1 and 2 (AC12); the concurrent-worker test checks both worker errors and requires `ChunksDone == 4`. One-line low fixes in the same test file: `seen` is `0, 33, 67` before the clear (`s6-F3`), `rows.Err()` in `written` (`s6-F5`), the `GetStatus` error returns (`s6-F6`).
- **T5** (medium; `s11-F1`, `s11-F2`). Present code: `work.go:38` returns `JobCancel` when `ctx.Err() != nil` even though the failure is not recorded; `work.go:50` returns before `failFinal` on a done context, also on the last attempt. River v0.51.3 reschedules a soft-stopped job without a failure (`job_executor.go:502`, `isSoftStopCancelError`), so a plain `context.Canceled` must keep the run `active` (design test at `work_test.go:121`). A `DeadlineExceeded` is a failure: on the last attempt River discards the job and the run stays `active` for ever. Fix: remove `&& ctx.Err() == nil` at line 38 (a plain retryable error is safe on a done context); at line 50 treat a context that ended with `DeadlineExceeded` on the last attempt as a normal failure and call `failFinal(... FailedInternal)`. Tests: last attempt with an expired deadline and a working database gives `failed` and `INTERNAL`; `INVALID_PAYLOAD` on attempt 1 of 3 with a done context and a failing `Store.Fail` returns a non-cancel error. The existing test `TestHandleWorkErrorShutdownKeepsTheRunActive` stays.
- **T6** (medium, low impact; `s2-F3`, `s2-F6`; docs for `s1-F1` and `s2-F5` after Q4). `s2-F3`: `read.go:170` `detectSeparator` skips only an unquoted `#` line, but `Read` also skips a quoted first cell that starts with `#` (`read.go:157`); in `"# note"\nkode;nama\n1;Ani` the separator comes from the comment, so the header reads as one cell. Fix: the detector skips a record whose first cell, quoted or not, starts with `#`. `s2-F6`: `read.go:127-131` returns the header error at the first record, before a later quote error shows; BR2 puts format before header. Fix: keep the header error, read on only to find a `csv.ParseError`, return `IMPORT_FILE_INVALID` first when one exists, else the header error; keep memory bounded by dropping the rows. Failing tests: `TestReadQuotedCommentBeforeHeader`, `TestReadFormatErrorBeforeHeaderError` (file `salah\n"terbuka`, required header `kode`, want `IMPORT_FILE_INVALID`). Docs: BR8 says "then by column order"; `Issues` keeps arrival order (`issues.go:55`, AC31) and has no column index. Change the BR8 words to "then by arrival order (modules check the columns from left to right)". With Q4 = 1, add to BR5 that a record with only empty cells is skipped, whatever its cell count. A docs edit in `docs/modules/` needs a doc review by another model family (flow §7).
- **T7** (medium; `s4-F1`, `s4-F2`; low `s5-F2`). `upload.go:51` uses `errors.Is(err, io.EOF)`; `mime/multipart` wraps `io.EOF` for a body cut before the final boundary, so a cut-off upload counts as complete. Fix: `err == io.EOF` ends the loop; any other error goes to `uploadError` (400). `upload.go:33` takes `opt.MaxFieldBytes` as it is: cap the effective value at `DefaultMaxFieldBytes` (BR25, AC27); a smaller value stays. No module sets the option today (`rg MaxFieldBytes`), so the cap closes a latent gap. Failing tests: a body cut right after the boundary of the `file` part gives 400; `MaxFieldBytes 4096` with a 2,049-byte `reason` gives 400. Low `s5-F2`: add the case "wrong header and one byte over the limit gives 413 `IMPORT_FILE_TOO_LARGE`" in `upload_test.go`.
- **T8** (medium; `s15-F1`, `s15-F2`, `s19-F1`, `s19-F2`). `import-file-route.server.ts:34` `isCsvFile` uses `||`: `data.xlsx` with type `text/csv` passes; require the `.csv` suffix (case-insensitive). Line 72-73: the 400 refusals for a bad or long field carry no code; add `IMPORT_FILE_INVALID` (AC27). Test changes: `data.xlsx` with `text/csv` is refused and the API mock has no call; the refusal bodies carry the code; the 413 test keeps the `Request` and asserts `request.bodyUsed === false`; the poll test runs 401, 403, and 429 with `data.state = "active"` and expects `false`. The poll code is already correct (`import-status-poll.ts:13`); the test was too weak.
- **T9** (medium; `s13-F1` + `s16-F1`; Q1 = 1). Present code: `import-progress.tsx:45` computes `floor(progress × total_rows / 100)`; with chunks of unequal size it shows a wrong count (101 rows in chunks of 100 and 1: "50 of 101"). Fix: the running body shows the percent and the total only: "Memproses {total} baris." plus the bar. Edit `ui.md` (lines 129 and 142) and AC15 in `README.md` to the same text. No contract change. Tests: the existing test of 54 percent is replaced by one that fails on any "Diproses x dari y" text; add the AC25 case (progress 33 of 20 rows shows no derived count).
- **T10** (addition of the master-data-import track). `JobSpec.Finish` (`job.go:31`) stays as it is, so `settings/import_job.go:95`, `organization/import_job.go:87`, and `rbac/import_job.go:371` still compile. Add the optional field `FinishTx func(ctx context.Context, tx pgx.Tx, res Res) error`: when set, `RunJob` completes the run and calls it in one transaction (a failure rolls back the completion, and the job retries). `Complete` gets a `CompleteTx` variant for this (new query is not needed: the same `CompleteImportRun` runs on the transaction). Failing test: with `FinishTx` that fails once, the run stays `active` and a retry completes it once; with `FinishTx` that succeeds, the side effect and the `completed` state commit together. A spec without `FinishTx` behaves as before.
- **T11** (addition of the master-data-import track). Make `maxRows` of `CsvUploadPanel` optional. Without it the hint shows no number: the sentence "Jumlah baris mengikuti pengaturan impor." replaces the row-count part (wording checked against DS-W in `docs/DESIGN.md` before the code). With `maxRows` the text stays as it is. Tests: no prop gives the new text and no digit for rows; the prop gives the old text. The module pages stay on their own track.

## Disposition

Verdicts: CONFIRMED = the failing scenario holds on this branch; REJECTED = evidence that it cannot happen or the docs allow it; NEEDS-USER = the docs do not decide it. Finding IDs have the prefix `cip-` in the source file; here I write `sN-Fn`.

| Item | Sev | Verdict | Evidence or scenario | Action |
|---|---|---|---|---|
| D1: s7-F1, s8-F1, s9-F1 | high | CONFIRMED | `queries.sql:85-91`: outer `DELETE` has only `id IN (...)`. An open `Enqueue` tx (state `queued`, uncommitted) is seen as `previewed` by the subquery; the `DELETE` then removes the committed `queued` run | T1 |
| s2-F1 | high | CONFIRMED | `read.go:89` allocates all fields before `read.go:106`; a 10 MiB line of commas gives about 10 million fields, far above the upload size | T2 |
| s0-F1 | med | REJECTED | `formula.go:57-81` allows only digits, space, `.,-()` after one sign; BR7 (`README.md:65`) lists exactly that set in any order. No letter means no function or DDE call, so `+1)(2` is not an attack | none |
| s1-F1 | med | CONFIRMED (doc and code differ) | `issues.go:55-56` keeps arrival order (AC31); BR8 says column order; `Issues` has no column index. A code fix needs a new API for every module | T6 docs: align BR8 with the code |
| s1-F2 | med | REJECTED | Every producer builds `Params` from limits or counts (`calendar/source_import_preview.go:99` uses `strconv.Itoa` of a constant); BR26 binds the producer. [Likely] No producer passes cell text | none |
| s2-F2 | med | REJECTED | `read.go:110-113`: the stored cell is the trimmed value and is at most `MaxCellBytes` plus leading spaces that `csv` already removed; no memory or data effect. The file size limit still bounds the spaces | none |
| s2-F3 | med | CONFIRMED (low impact) | `read.go:183` skips only an unquoted `#` line; `read.go:157` skips a quoted one. A quoted comment line before the header gives the wrong separator | T6 |
| s2-F4 | med | REJECTED | `encoding/csv` `Comment` skips one physical line. A fix that reads the comment as a whole record breaks the common comment with a stray quote (`# Isi "ya"`), because a bare quote is a parse error. No AC covers a multi-line quoted comment; BR9 template comments are one line | none (accepted limit) |
| s2-F5 | med | NEEDS-USER | BR5 says "a blank line is skipped" and "a wrong cell count gives 400"; it does not say what a record of only separators is (`read.go:115`, `skippable`) | Q4 |
| s2-F6 | med | CONFIRMED (low impact) | `read.go:127-131` returns at the first record; BR2 puts format before header. Both answers are 400; only the code differs | T6 |
| s3-F1 | med | CONFIRMED (test too loose) | Production reads `MaxBytes+1` (`read.go:66`); `read_test.go:125` allows `MaxBytes+64 KiB` | T2 (one line) |
| s4-F1 | med | CONFIRMED | `upload.go:51` `errors.Is(err, io.EOF)` also matches the wrapped EOF of a body cut before the final boundary; the request counts as complete and a later text field is lost | T7 |
| s4-F2 | med | CONFIRMED (latent) | `upload.go:33-36` takes any `MaxFieldBytes`; BR25 and AC27 fix 2,048. No module sets it | T7 |
| s5-F1 | med | CONFIRMED (latent) | `chunks.go:57` checks the count only: `[0,2)` and `[3,4)` pass. The suggested end check `To == TotalRows` is wrong: calendar spans are per group (`calendar/import_job.go:93`) | T4 (contiguity only) |
| s6-F1 | med | CONFIRMED (test) | `chunks_test.go:256` ignores both worker errors; two failures pass | T4 |
| s6-F2 | med | CONFIRMED (test) | AC12 asks for a retry that writes spans 3 to 5; the test leaves one span | T4 |
| s7-F2 | med | REJECTED | The two jobs touch different tables (`import_runs` and the activity log); N4 asks only for different start times (`cleanup.go:96-98`). An overlap costs load, not data | none |
| s8-F2 + s10-F1 | med | CONFIRMED | `queries.sql:74` has no `chunks_done = chunk_total`; a direct `Complete` on 0 of 1 sets progress 100 and clears the payload; `store_test.go` `activeRun` never advances. The jobs call `Complete` after `RunChunks`, so the fix is safe for them | T3 |
| s8-F3 | med | REJECTED | The only caller of `AdvanceTx` is `chunks.go:69`, which passes `run.ChunkTotal`; `chunks.go:57` proves it equals the span count. The scenario needs a caller that does not exist | none |
| s8-F4 | med | CONFIRMED | `status.go:31` reads `result` of an `active` run; `store.go:289` promises `completed` only. The module partial `{"last_id":42}` becomes a zero result | T3 |
| s9-F2 | med | CONFIRMED (rare) | `store.go:240`: a deleted row gives 409 `ErrNotPreviewed`; BR10 says an unknown id is 404 | T1 |
| s10-F2 | med | CONFIRMED (test) | `createRun(..., 0, 0)` with `valid_rows 2` mixes contradictory data | follow-up F-3 |
| s11-F1 | med | CONFIRMED | `work.go:38`: with a done context and a failing `Fail`, the code cancels the job; the run stays queued or active | T5 |
| s11-F2 | med | CONFIRMED for a deadline; REJECTED for `context.Canceled` | River discards a job after the last attempt; `work.go:50` returns before `failFinal`. A soft stop is not a failure in River (`job_executor.go:502`, v0.51.3), so a `Canceled` context must keep the run active | T5 |
| s11-F3 | med | NEEDS-USER | A failed final `Fail` leaves a run `active` for ever; the platform has no sweeper and BR16 does not describe one | Q3 |
| s12-F1 | med | REJECTED | River soft-stops reschedule the job (see `s11-F2`); `work_test.go:121` documents the design; the test needs no River run | none |
| s13-F1 + s16-F1 | med | NEEDS-USER | `import-progress.tsx:45` derives rows from a chunk-based percent (101 rows, 2 chunks: "50 of 101" when 100 are done). `ui.md:129,142` and AC15 specify "Diproses {x} dari {total} baris" | Q1 |
| s13-F2 | med | REJECTED | `code` is a module constant; `column` is a canonical header name (no module sets `AllowUnknown`, `rg` finds no user); no cell text reaches the lookup | none (revisit if a module sets `AllowUnknown`) |
| s14-F1 | med | REJECTED | Same cause: `preview.headers` are canonical names from `matchHeader` | none |
| s15-F1 | med | CONFIRMED | `import-file-route.server.ts:34` `||`; `data.xlsx` with `text/csv` reaches the API | T8 |
| s15-F2 | med | CONFIRMED | Lines 72-73 refuse with 400 and no code; AC27 names `IMPORT_FILE_INVALID` | T8 |
| s15-F3 | med | REJECTED | `path` is a constant of the module route code, not input of the user; `credentials: "same-origin"` is set; no user value reaches `fetch` | none |
| s15-F4 | med | REJECTED | The only producer is the BFF route; `respond()` always sets `data` or the failure body. A proxy answer is HTML or text and takes the existing 413 or generic branch | none |
| s18-F1 | med | CONFIRMED (test) | A slot object that also has `onExecute` still matches `objectContaining` | follow-up F-2 |
| s18-F2 | med | CONFIRMED (test) | Two samples and one issue do not test the 10-sample or 20-issue limits | follow-up F-2 |
| s19-F1 | med | CONFIRMED (test) | The 413 test cannot see a body read before the check (`handleCsvUpload` is correct at lines 54-57) | T8 |
| s19-F2 | med | CONFIRMED (test) | `import-status-poll.ts` is correct; the test does not prove it with `active` data | T8 |
| s20-F1 | med | NEEDS-USER | `components/import.yaml:143` `failed_code` is a free string. The fix changes `packages/contract/`: a shared area and a tier escalation. The API stores only the two fixed codes (`store.go:340`) | Q2 |

Low items (45), grouped. "Fix" means a one-line change in a file that this plan already changes.

| Group | IDs | Action |
|---|---|---|
| Fixed in a task | `s6-F3`, `s6-F5`, `s6-F6` (T4); `s5-F2` (T7) | Fix |
| csvimport tests and small gaps | `s3-F2`, `s3-F3`, `s3-F4`, `s4-F3`, `s4-F4`, `s1-F3` | Follow-up F-1 |
| importrun tests | `s6-F4`, `s7-F3`, `s7-F4`, `s7-F5`, `s7-F6`, `s10-F3` to `s10-F8`, `s11-F4`, `s11-F5`, `s12-F2` | Follow-up F-3 |
| Web components and tests | `s12-F3`, `s12-F4`, `s13-F3`, `s15-F5`, `s15-F6`, `s16-F2`, `s18-F3` to `s18-F8`, `s19-F3` to `s19-F6` | Follow-up F-2 |
| Outside the three tracks or a shared area | `s0-F2` (`apps/api/cmd/worker/`), `s20-F2` (`packages/contract/`), `s18-F9` (`api.server.test.ts`) | Follow-up F-4, ask before change |
| Handed to another track | `s20-F3`, `s20-F4` (`session-call.server.test.ts`: track session-persistence) | Handed to another track |

Follow-up rows (not in this plan; the PRD file stays untouched, the orchestrator records them): **F-5** `s20-F1` tighten `failed_code` in the contract (Q2 = 1). **F-6** `s11-F3` sweeper for runs that stay `active` after a failed final write (Q3 = 1). **F-1** csvimport low fixes (Params copy, template UTF-8 check, small test gaps); **F-2** web test hardening and low UI items (`s18-F1`, `s18-F2` and the lows above); **F-3** importrun test hardening (`s10-F2` and the lows above); **F-4** items in shared areas (`s0-F2`, `s20-F2`, `s18-F9`).

## Questions for the user (Plan stop)

- **Q1** (`s13-F1`, `s16-F1`): the loader shows rows done from the chunk percent, which is wrong. 1 = show the percent and the total only ("Memproses {total} baris.") and edit `ui.md` and AC15; no contract change; adds task T9 (cap exception). 2 = add `processed_rows` to the status: contract and API change, Standard tier, own branch. 3 = leave it. Recommended: 1.
- **Q2** (`s20-F1`): tighten `failed_code` in the contract to `INVALID_PAYLOAD`, `INTERNAL`, or null. 1 = follow-up row; the API cannot emit another code (recommended). 2 = escalate to Standard now.
- **Q3** (`s11-F3`): a failed final `Fail` leaves a run `active` for ever. 1 = follow-up row (recommended). 2 = add a sweeper that fails runs `active` for too long: new BR16 rule, Standard tier.
- **Q4** (`s2-F5`): a record of only separators (`,` under 3 columns). 1 = keep skipping it and write that in BR5 (recommended: a spreadsheet export adds such rows and no data is lost). 2 = refuse it with 400 and the line.

## Execution Context

- Plan approved: user, 2026-12-24 (Plan stop, flow §5). Answers: Q1 = 1 (T9), Q2 = 1 (follow-up F-5), Q3 = 1 (follow-up F-6), Q4 = 1 (BR5 sentence in T6). Additions of the master-data-import track, accepted by the user: T10 and T11.
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:claude-sonnet-5-5 (user answer 2026-12-24)
- Code reviewer: cli codex gpt-6.2-astra, effort high (run by the orchestrator)
- Doc reviewer: cli codex gpt-6.2-astra, effort high (T6 docs edit; run by the orchestrator)
- Review cap: 5
- Finish: stop before push (the orchestrator pushes and opens the draft PR)
- Team mode: solo
- Positions: SA=solo holder; ARC=solo holder; BE=solo holder; FE=solo holder; QA=solo holder

## Ledger

Format: `docs/ai-development-flow.md` §7.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| build | T1 | claude:claude-sonnet-5-5 | 2a8e3ff5 → ae7d2039 | `go -C apps/api build ./...`; `go vet ./internal/platform/importrun/` | 0 | Tests need Postgres: CI only (`TestCleanupSkipsRunQueuedByOpenEnqueue`, `TestEnqueueAfterPreviewDeletedIsNotFound`) |
| build | T2 | claude:claude-sonnet-5-5 | ae7d2039 → b529d7ad | `go test ./internal/platform/csvimport/ -run TestReadWideRecord` | 1 → 0 | RED: allocated 309 MiB for a 2 MiB input; GREEN: package ok |
| build | T3 | claude:claude-sonnet-5-5 | b529d7ad → d9deb808 | `go -C apps/api vet ./internal/platform/importrun/ ./internal/modules/calendar/ ./internal/modules/schedule/` | 0 | CI only: `TestCompleteBeforeAllChunksConflicts`, `TestToStatusHidesPartialResult`; helper `doneRun` added to the tests that call `Complete` |
| build | T4 | claude:claude-sonnet-5-5 | d9deb808 → 35e31a95 | `go -C apps/api vet ./internal/platform/importrun/` | 0 | CI only: `TestRunChunksRejectsGapSpans`, `TestRunChunksAcceptsPerGroupSpans`, `TestRetryWritesSpansThreeToFive` |
| build | T5 | claude:claude-sonnet-5-5 | 35e31a95 → 92b245d0 | `go -C apps/api vet ./internal/platform/importrun/` | 0 | CI only: `TestHandleWorkErrorLastAttemptDeadlineFails`, `TestHandleWorkErrorRecordFailureKeepsRetryOnDoneContext` |
| build | T6 | claude:claude-sonnet-5-5 | 92b245d0 → a6c86386 | `go test ./internal/platform/csvimport/ -run TestReadQuotedCommentBeforeHeader` and `-run TestReadFormatErrorBeforeHeaderError` | 1 → 0 | RED: 4 sub-cases and 1 test failed with IMPORT_HEADER_INVALID; GREEN: package ok |
| build | T7 | claude:claude-sonnet-5-5 | a6c86386 → 3ac81cf6 | `go test ./internal/platform/csvimport/ -run TestReadUploadTruncatedBoundary` and `-run TestReadUploadFieldCeiling` | 1 → 0 | RED: both returned no error; GREEN: package ok |
| build | T8 | claude:claude-sonnet-5-5 | 3ac81cf6 → 36ae6929 | `bun run --cwd apps/web test:logic src/test/lib/import-file-route.test.ts src/test/lib/import-status-poll.test.ts` | 1 → 0 | RED: 4 failed; GREEN: 42 passed; schedule and calendar route tests 109 passed |
| build | T9 | claude:claude-sonnet-5-5 | 36ae6929 → 15e9b4be | `bun run --cwd apps/web test:ui src/test/components/import` | 1 → 0 | RED: 3 failed; GREEN with the two calendar tests: 134 passed |
| build | T10 | claude:claude-sonnet-5-5 | 15e9b4be → 36e528cc | `go -C apps/api build ./...`; `go vet ./internal/platform/importrun/` | 0 | CI only: `TestRunJobFinishTxCommitsWithCompletion`; the three module `Finish` callbacks compile |
| build | T11 | claude:claude-sonnet-5-5 | 36e528cc → 8e88d702 | `bun run --cwd apps/web test:ui src/test/components/import`; `bun run --cwd apps/web typecheck:heap` | 1 → 0 | RED: 1 failed; GREEN: 92 passed; typecheck exit 0 |
| self-review | BE, FE | claude:claude-sonnet-5-5 | 8e88d702 → HEAD | backend-security-review, frontend-security-review | – | `docs/reviews/2026-12-24-import-platform-review-fixes-be-security.md`, `-fe-security.md`: Status PASS, no finding |

## Record

Bug: the retro CODE review of PR #95 found defects in the CSV import platform; the confirmed ones are in `## Disposition`.
Root cause: see `## Tasks` notes, one cause per task, each with `path:line`.
Fix: T1 `ae7d2039`, T2 `b529d7ad`, T3 `d9deb808`, T4 `35e31a95`, T5 `92b245d0`, T6 `a6c86386`, T7 `3ac81cf6`, T8 `36ae6929`, T9 `15e9b4be`, T10 `36e528cc`, T11 `8e88d702`.
Test: the new tests are listed in the ledger. RED outputs are attached for the tests that run without a database (T2, T6, T7, T8, T9, T11); the `importrun` tests need Postgres and Redis and run in CI only.
Verification: CI only (user decision 2026-12-23, temporary deviation). Local checks run: `go build ./...` and `go vet` of the touched packages (exit 0), `go test ./internal/platform/csvimport/` (exit 0), web `test:logic` and `test:ui` of the touched folders (exit 0), `typecheck:heap` (exit 0). Not run: `go test` of `importrun` and the module packages, `check:security`, the gates.
Security: none — checked: owner scope, input limits, races, error exposure, BFF check order. Evidence files: `docs/reviews/2026-12-24-import-platform-review-fixes-be-security.md` and `-fe-security.md` (Status PASS).
Review: pending (orchestrator, Codex).
Related risks: T9 changes the text that `docs/modules/settings/ui.md` (lines 582 and 635, master-data-import track) still shows as "Diproses 480 dari 1.000 baris."; that track updates its doc and its tests. T3 changes `CompleteImportRun`: a module test that calls `Complete` on a run without chunks fails in CI. T10: the module callbacks keep `Finish`; the master-data-import track adopts `FinishTx` on its own branch.

QA report: n/a — the platform has no route or screen of its own; the adopting modules carry the black box cases.

Lessons: none yet — set after the CODE review by the orchestrator.

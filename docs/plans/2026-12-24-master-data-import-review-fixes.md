# Plan: Data Master import review fixes

Date: 2026-12-24 · Branch: `bugfix/master-data-import-review-fixes` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: [settings](../modules/settings/README.md), [organization](../modules/organization/README.md), [rbac](../modules/rbac/README.md)

## Brief

- Goal: fix the confirmed defects that the retroactive CODE review found in the Data Master CSV import (PR #101, merge `e436b5dc`).
- Expected result: each confirmed item has a failing test first and a fix at its root cause. Each rejected item has evidence. Each open business rule has a user answer.
- Non-goals: platform files (`platform/importrun/`, `platform/csvimport/`, `components/import/`), session files, contract files, migrations. Those items are handed over (see Handed over).

## Design

Input: `/tmp/retro/findings-master-data-import.md` (143 findings from Codex gpt-6.2-astra, high effort: 6 high, 67 medium, 70 low). The findings repeat across slices.
Dedupe gives 3 high items and 29 medium items (rows H1 to H3 and M1 to M29); the 70 low findings are grouped. Every high and medium item was checked against the code of `origin/staging` `6c0943cb`. The evidence is in each row of the disposition table.

Triage counts: high 3 items (1 confirmed, 1 needs user, 1 handed over); medium 29 items (11 confirmed into tasks, 7 confirmed as test gap or low impact and kept as follow-up, 4 rejected, 3 needs user, 4 handed over). Total of 32 items: 19 confirmed (12 go into tasks, 7 stay as follow-up), 4 rejected, 4 needs user (H1, M20, M24, M28), 5 handed over (H3, M6, M23, M26, M29). Every low finding that is not named as fixed or handed over goes to follow-up F1 or F2.
Test-gap mediums were checked by reading the cited test lines for the route tests (settings `routes_import_test.go:83-89`, rbac `:107`, org `:104`) and the sleep waits (org `import_contract_type_test.go:370`). The other test-gap mediums are taken from the reviewer excerpt and sit in follow-up row F1, so a wrong item costs no code.

Root causes of the tasks:

- The worker takes the actor scope once, from the job args, not from the database at each chunk (`settings/import_job.go:72-75`). L142 requires a new check in the worker.
- A job is unique by all args, not by `import_id` (`settings/import_job.go:40`). BR52 names `import_id`.
- The worker decides insert or update from the database state at write time. It ignores the state at preview (`settings/import_write.go:67-70`). It also trusts empty required cells of a key that vanished (`:143`).
- The division review stops at the first row that is in progress, so row order changes the verdict (`rbac/import_division.go:97-104`). The duplicate check ignores rows that are `skipped` or have another error (`:158`, `import_position.go:68`).
- A chunk writer runs one `INSERT` per row (`rbac/import_position.go:124`). Rule D09 forbids it (L145).
- The final activity line of rbac lists four counts. BR55 needs five (`rbac/import_job.go:373`).
- Route tests miss the 401 case of preview and the owner case of execute (`settings/routes_import_test.go:83-89`).
- Data Master issue codes have no Indonesian text, so the table shows the fallback text (`features/settings/master-data/import/import.labels.ts:45`, `components/import/import-row-errors.tsx:67`). AC71 needs the text of the manual form.

Expected results come from: settings BR26, BR45, BR46, BR48, BR50, BR51, BR52, BR55, BR59, AC71, AC77, AC84; organization BR27, BR29, AC47; rbac AC16, AC17; lesson L142, L145.

## Tasks

Every task: test first, fix at the root cause, one `fix:` commit. A task that needs a user answer waits for it (Open questions).

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | be | BE | job, service | `apps/api/internal/modules/settings/import_job.go`, `import_execute.go`, `import_write.go`, `import_job_test.go` | `backend-dev-flow`, `backend-jobs`, `backend-auth`, `backend-testing` | `TestImportJobReadsScopeFresh` (CI only) fails first; `go vet ./internal/modules/settings/` | – |
| T2 | be | BE | job | `apps/api/internal/modules/{settings,organization,rbac}/import_job.go` and their `import_job_test.go` | `backend-dev-flow`, `backend-jobs`, `backend-testing` | `TestImportArgsUniqueByImportIDOnly` in three packages (pure, RED before the fix); `go vet` of three packages | – |
| T3 | be | BE | job, service | `settings/import_preview.go`, `import_write.go`; `organization/import_contract_type.go`, `import_job.go`; their tests | `backend-dev-flow`, `backend-jobs`, `backend-database`, `backend-testing` | `TestImportKeyCreatedAfterPreview…`, `TestImportInsertRechecksRequiredCells` (CI only) fail first; `go vet` | Q1, Q2 |
| T4 | be | BE | service (pure) | `apps/api/internal/modules/rbac/import_division.go`, `import_position.go`, `import_division_test.go`, `import_position_test.go` | `backend-dev-flow`, `backend-testing` | `TestReviewDivisionsCycleOrder`, `TestReviewDuplicateKeyCounts…` (pure, RED before the fix); `go vet ./internal/modules/rbac/` | – |
| T5 | be | BE | query, job | `apps/api/internal/modules/rbac/queries.sql`, `store/` (sqlc output), `import_position.go`, `import_division.go`, tests | `backend-dev-flow`, `backend-database`, `backend-testing` | `TestPositionChunkInsertsOneStatement` (CI only) fails first; `go tool sqlc generate`; `go build ./...` | – |
| T6 | be | BE | job | `apps/api/internal/modules/rbac/import_job.go`, `import_division_test.go`, `import_position_test.go` | `backend-dev-flow`, `backend-testing` | `TestImportFinishLogHasFiveCounts` (CI only) fails first; `go vet` | – |
| T7 | be | BE | route test | `settings/routes_import_test.go`, `organization/routes_import_test.go`, `rbac/routes_import_test.go` | `backend-testing`, `backend-auth` | the new route cases (CI only); `go vet` of three packages | – |
| T8 | fe | FE | labels | `apps/web/src/features/settings/master-data/import/import.labels.ts`, `apps/web/src/test/settings/import/` | `frontend-dev-flow`, `frontend-design`, `frontend-testing` | `bun run --cwd apps/web test:logic src/test/settings/import` (RED first); `bun run --cwd apps/web typecheck:heap` | – |

### Task detail

- **T1** (s10-F1, s10-F2). Failing test: enqueue a `companies` run and a `locations` run for an actor with `company:access:all`, remove the key, run the worker. Today both write. After the fix the company rows are `failed`, and a location of a company outside the access list is `failed`. Fix: remove `ScopeAll` from `ImportArgs`. `Write` reads the scope of `args.ActorID` inside the chunk transaction with `rbac.ReadActAsActor` on the transaction. A missing or inactive actor fails every row of the chunk. `ExecuteImport` stops reading the scope with `s.pool` inside its transaction.
- **T2** (s3-F2, s7-F3, s10-F4). Failing test: a reflection test reads the struct tags of the three `ImportArgs` types. Only `ImportID` has `river:"unique"`. Fix: add the tag; keep `ByArgs: true`. A CI test inserts two jobs with one `import_id` and different `actor_email`, and expects one live job.
- **T3** (s1-F1, s3-F1, s13-F1, s15-F1 per Q1; s15-F2; s13-F3 per Q2). Failing test (Q1 = 1): preview `JKT` as new, create `JKT` by hand, run mode `update`: the name stays and `skipped` is 1. Test for s15-F2: preview an existing `JKT` with empty `location_type_code`, delete `JKT`, run: that row is `failed` and the other rows of the chunk are written. Fix: the payload row keeps a `new` flag set at preview. A new row uses the atomic `INSERT … ON CONFLICT DO NOTHING` in both modes. An insert checks the required cells again and fails the row, not the chunk. A run created before the deploy has no flag and keeps today's behavior.
- **T4** (s5-F1, s5-F2, s8-F1; low s6-F5). Failing tests (pure): the file `A,A` then `A,` on an empty tree gives row 2 valid as a child of row 3, as the reverse order does. `Keuangan,` and `keuangan,` under an existing root give a `DUPLICATE_KEY` error on row 3. `Staf,mungkin` then `staf,ya` gives `DUPLICATE_KEY` on row 3 with `first_row` 2. Fix: `lookup` tries every candidate row and marks a cycle only when no other candidate resolves. The duplicate map records the first row of every key that resolves, also a `skipped` row and a row with another cell error. The test guard for a nil `Params` is the one-line low fix.
- **T5** (s8-F2; low s8-F4, s5-F5). Failing test: a chunk of 500 new positions runs one insert statement and keeps file order for the ranks. Fix: new query `ImportInsertPositions` with `unnest` and an ordered source; one slug index per chunk, updated after each pick, replaces the clone per row. Division inserts stay one per row: a child needs the id of its parent.
- **T6** (s6-F1, s7-F4). Failing test: the final activity line of a division import and of a position import holds `dibuat`, `diperbarui`, `dilewati`, `gagal`, `ditolak`. Fix: add `diperbarui %d` to the line, as settings and organization already do.
- **T7** (s4-F1, s4-F2, s9-F1, s9-F2, s16-F2, s9-F3, s4-F4). Add tests: a multipart upload without a session answers 401 for every list; an account of another owner cannot execute the import id of the owner (404 and zero jobs); the check order of AC84 is proved with three runs: an expired `previewed` run with a valid row answers 400 `IMPORT_PREVIEW_EXPIRED`; a not expired run with 0 valid rows answers 400 `IMPORT_NO_VALID_ROWS`; one `previewed` run that is already expired and has 0 valid rows answers 400 `IMPORT_PREVIEW_EXPIRED`, because both conditions give HTTP 400 and the expiry check comes first. No production file changes.
- **T8** (s22-F2). Failing test: each API issue code of the Data Master preview (`REQUIRED`, `INVALID_CODE`, `TOO_LONG`, `INVALID_TIME_ZONE`, `INVALID_SORT_ORDER`, `REFERENCE_NOT_FOUND`, `DUPLICATE_KEY`) has an Indonesian text. The time zone text equals the text of the manual location form. Wording follows `frontend-design` → UX writing.

## Open questions (user)

- **Q1** (s1-F1, s3-F1, s13-F1, s15-F1; high). BR51 says "A key that another writer created in the meantime counts as skipped". Does "meantime" mean after the preview, or only between the worker read and its write? Today only the second case is skipped; in mode `update` a key that appeared after the preview is updated.
- **Q2** (s13-F3). BR46 says an empty update column keeps the stored value. `api.md` marks `legal_name`, `name`, `location_type_code`, `time_zone` as required, and an empty required cell is a row error. The code allows an empty cell for an existing key (AC67 allows it for `time_zone`). Which rule holds for the other columns?
- **Q3** (s20-F1, s22-F1, s23-F1). The upload hint shows the fixed 1,000 rows (`CSV_IMPORT_DEFAULT_MAX_ROWS`). Other imports read the limit from a server config. A Data Master config endpoint is a contract change.
- **Q4** (s29-F1, s29-F2). The shared wizard text differs from the settings docs. Shared: "Impor 112 baris valid? 8 baris tidak valid tidak akan diimpor." and "Sebagian baris mungkin sudah tersimpan." (`components/import/import-messages.ts:21`, `import-progress.tsx:95`). AC83 and `ui.md`: "Jalankan impor 112 baris valid? 8 baris bermasalah tidak diimpor." and "Sebagian data mungkin sudah tersimpan. Unggah berkas lagi dengan mode Lewati." The wizard serves every import (L149).
- **Q5** (s33-F1; low s32-F1, s33-F2, s30-F2, s31-F1, s31-F2). Contract text fixes touch `packages/contract/openapi/` (shared area, flow §6.3).

### Answers (user, 2026-12-24)

- Q1 = 1: the payload row keeps a `new at preview` flag. A new key uses insert-on-conflict-skip in both modes. A run without the flag keeps the old behavior. No contract change.
- Q2 = 1: an empty required update cell of an existing key keeps the stored value. Docs fixed: `settings/README.md` BR46, `settings/api.md` Import columns.
- Q3 = 1: the hint shows no row number. Dependency: the import-platform track makes `CsvUploadPanel` `rules.maxRows` optional. After that lands, the three pages (`rbac-import-page.tsx`, `master-data-import-page.tsx`, `contract-type-import-page.tsx`) stop passing it. Until then the pages stay unchanged (follow-up F4).
- Q4 = 1: settings docs now use the shared wizard text (`settings/README.md` BR59, AC83; `settings/ui.md` Confirm and States).
- Q5 = 1: contract text fixes are follow-up F5.
- Coordination = 1: import-platform keeps `JobSpec.Finish` and adds a new field. The three module callbacks do not change.

## Disposition table

Status: CONFIRMED (c), REJECTED (r), NEEDS-USER (u), HANDED (platform or contract track). `Follow-up` means a confirmed item that is not a task (cap of 8 tasks, or low impact).

| Item | IDs | Status | Evidence or scenario | Disposition |
|---|---|---|---|---|
| H1 | s1-F1, s3-F1, s13-F1, s15-F1 (high) | u | Preview `JKT` new; another admin creates `JKT`; mode `update` run updates its name (`settings/import_write.go:67-70`, `:145-150`, `:197-200`; `organization/import_job.go:143-153`). Payload keeps `Row` and `Cells` only (`import_preview.go:231`). BR51 wording is open | Q1 → T3 |
| H2 | s10-F1 | c | Revoke `company:access:all` after execute: `ScopeAll` comes from the args (`import_job.go:72-75`), the scope is read once (`:75`), the companies chunk has no check (`import_write.go:53`). L142 | T1 |
| H3 | s17-F1 | HANDED | `platform/importrun/job.go:44` returns `JobCancel` and `HandleWorkError` fails the run by id | platform |
| M1 | s1-F2 | r | Organization AC47 (README.md:298) states that the preview rejects the row, in every mode | none |
| M2 | s1-F3 | c | Go `ToLower` and PostgreSQL `lower()` differ only for a `C` collation database; the deployment database is not `C`. Theory | follow-up F2 |
| M3 | s2-F1, s6-F2, s8-F5 (low) | c | `import_contract_type_test.go:370` waits 500 ms. Settings has `waitForLockWaiter` (`helpers_test.go:364`) | follow-up F1 |
| M4 | s3-F2, s7-F3 (low), s10-F4 (low) | c | `ImportID` has no `river:"unique"` tag in three `InsertOpts` (`settings/import_job.go:40`, `organization/import_job.go:46`, `rbac/import_job.go:248`); BR52 | T2 |
| M5 | s3-F3 | c | Insert order of `unnest` is not sorted; two imports `A,B` and `B,A` can deadlock. River retries the chunk, so the run still ends | follow-up F2 |
| M6 | s3-F4, s7-F1, s10-F3, s17-F3 | HANDED | `Finish` returns nothing and runs after `Complete` (`platform/importrun/job.go:82-87`) | platform keeps `Finish` and adds a new field; the module callbacks do not change (Coordination = 1) |
| M7 | s4-F1, s9-F1, s16-F2 | c | The 401 loop covers template, execute, and status; `upload` is called with a token only (`settings/routes_import_test.go:83-89`, `rbac/routes_import_test.go:107`, `organization/routes_import_test.go:104`) | T7 |
| M8 | s4-F2, s9-F2 | c | Only `/status` is called with the `other` token | T7 |
| M9 | s4-F3 | c | AC48 checks only an empty `employee_contracts` table | follow-up F1 |
| M10 | s5-F1 | c | Candidate loop meets the row in progress first and marks a cycle (`import_division.go:96-104`); reverse order passes | T4 |
| M11 | s5-F2, s8-F1 | c | `seen` skips `skipped` rows (`import_division.go:158`) and rows with another error (`import_position.go:68`); BR50 | T4 |
| M12 | s5-F3 | r | Every writer of `divisions` takes `lockDivisionTree`: `service_division.go:189`, `:242`, `:314`, `:390`; `service_role.go:92` | none |
| M13 | s6-F1 | c | The final line has four counts (`rbac/import_job.go:373`); BR55 needs five | T6 |
| M14 | s6-F3, s14-F1, s14-F2, s11-F1, s11-F2, s11-F3, s12-F1, s16-F3 | c | Test gaps from the reviewer excerpt | follow-up F1 |
| M15 | s7-F2, s8-F3 | r | One whole-table read per chunk is not N+1. The name rule is unique across all rows, a hidden one included (`queries.sql:71-78`, BR10) | none |
| M16 | s8-F2 | c | `q.InsertPosition` in the row loop (`import_position.go:124`); D09, L145 | T5 |
| M17 | s9-F3 | c | Test uses a `noValid` run that is not expired; the check order of AC84 is not proved | T7 |
| M18 | s10-F2 | c | `scopeOf(ctx, user)` uses `s.pool` inside `inTx` (`import_execute.go:45`) | T1 |
| M19 | s13-F2, s15-F4, s16-F1 | c | `ImportLocationKeys` matches company and code in two `ANY` lists (`queries.sql:204-208`); it returns only existing rows, so cost is bounded by the stored locations | follow-up F3 |
| M20 | s13-F3 | u | Code and AC67 allow an empty cell for an existing key; `api.md:156` and BR46 second sentence conflict | Q2 → T3 |
| M21 | s15-F2 | c | An existing key with an empty type, deleted before the run, inserts `location_type_id ''` (`import_write.go:138-155`); the foreign key aborts the chunk | T3 |
| M22 | s15-F3 | r | The manual `CreateLocation` does not require an active company (`service_masterdata.go:366` checks the type only); BR49 says the import follows the manual rule | none |
| M23 | s17-F2, s18-F1 | HANDED | `platform/importrun/job.go:57`; `job_test.go:48` | platform |
| M24 | s20-F1, s22-F1, s23-F1 | u | Three pages pass `CSV_IMPORT_DEFAULT_MAX_ROWS` (`rbac-import-page.tsx:50`, `master-data-import-page.tsx:55`, `contract-type-import-page.tsx:53`); the panel prints it (`csv-upload-panel.tsx:67`) | Q3 |
| M25 | s22-F2 | c | `IMPORT_ISSUE_MESSAGES` copies the two common codes only (`import.labels.ts:45`); other codes show the fallback (`import-row-errors.tsx:67`) | T8 |
| M26 | s23-F2 | HANDED | `importUploadErrorMessage` returns the API message (`components/import/import-error-messages.ts:32`); the English file messages are mapped only by the employee import | platform |
| M27 | s24-F1…F4, s25-F1…F3, s26-F1…F3, s27-F1, s27-F2, s28-F1, s28-F4, s29-F3, s29-F4, s30-F1 | c | Web test gaps from the reviewer excerpt; no production change | follow-up F1 |
| M28 | s29-F1, s29-F2 | u | Production text of the shared wizard differs from AC83 | Q4 |
| M29 | s33-F1 | HANDED | `packages/contract/openapi/paths/settings.yaml:1161` | Q5 |

Low items (21), grouped. None is fixed here unless noted.

- Test strength, Go: s0-F1, s2-F2, s2-F3, s3-F5, s3-F6, s4-F4 (T7), s6-F4, s9-F4, s11-F4, s11-F5, s12-F2, s12-F3, s14-F3 to s14-F6, s15-F5, s16-F4 to s16-F6, s18-F2 to s18-F6 → follow-up F1. s6-F5 (nil `Params` guard) is fixed in T4.
- Test strength, web: s23-F3, s23-F4, s24-F5 to s24-F8, s25-F4, s25-F5, s26-F4 to s26-F7, s27-F3 to s27-F5, s28-F2, s28-F3, s28-F5, s29-F5, s29-F6, s30-F3, s30-F4 → follow-up F1.
- Duplicate rules and speed: s1-F4, s13-F5 (preview JSON has a zero `expires_at`; no reader uses it); s5-F4, s13-F4 (shared name validator); s5-F5, s8-F4 (slug index, T5) → follow-up F2.
- Web code: s19-F1 to s19-F3, s20-F2, s20-F3, s21-F1 (shared components and hooks, platform paths); s21-F2 (docs wording "file") → follow-up F2.
- Contract: s30-F2 (schema), s31-F1, s31-F2, s32-F1, s33-F2 → Q5.

Follow-up rows (not in this plan): F1 test-gap hardening of the web and Go import tests; F2 low items above; F3 pair-based `ImportLocationKeys`; F2 also holds the deadlock order (M5) and the collation key (M2); F4 the three pages that stop passing `maxRows` (Q3); F5 the contract text fixes (Q5).

## Handed over

| Item | Track |
|---|---|
| H3 s17-F1, M23 s17-F2, s18-F1, M6 `Finish` in one transaction (s3-F4, s7-F1, s10-F3, s17-F3), M26 s23-F2, M28 shared wizard text (after Q4), s19-F1 to s19-F3, s20-F2 to s21-F1 (shared hooks), s30-F2 low | import-platform |
| M29 contract text (s33-F1, s32-F1, s33-F2, s30-F2, s31-F1, s31-F2) | contract owner (ARC), after Q5 |

Coordination note (user decision, Coordination = 1): import-platform keeps `JobSpec.Finish` and adds a new field. The three module callbacks (`settings/import_job.go`, `organization/import_job.go`, `rbac/import_job.go`) do not change in this branch. A module moves to the new field in a later change.

## Execution Context

- Plan approved: user, 2026-12-24 (Plan stop, flow §5; answers Q1=1, Q2=1, Q3=1, Q4=1, Q5=1, coordination=1)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline.
- Main executor: claude:claude-sonnet-5-5 (user answer 2026-12-24)
- Code reviewer: cli codex gpt-6.2-astra high, run by the orchestrator
- Review cap: 5
- Finish: stop before push; the orchestrator pushes and opens the draft PR
- Team mode: solo
- Positions: SA=solo; ARC=solo; BE=solo; FE=solo; QA=solo

## Ledger

Format: `docs/ai-development-flow.md` §7.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| build | T1 | claude:claude-sonnet-5-5 | e61876ba → 77034e89 | `go vet ./internal/modules/settings/` | 0 | `TestImportJobReadsScopeFresh` written first; CI only (needs Postgres) |
| build | T2 | claude:claude-sonnet-5-5 | 32b9eb07 → d313773f | `go vet` of settings, organization, rbac | 0 | `TestImportArgsUniqueByImportIDOnly` in three packages; the integration test `TestImportJobTwoInsertsOfOneImportIDGiveOneLiveJob` (settings, round 1; two inserts, same `import_id`, different `actor_email`, exactly one live job); CI only (package TestMain needs Postgres) |
| build | T4 | claude:claude-sonnet-5-5 | d313773f → 7a3d2a38 | `go vet ./internal/modules/rbac/` | 0 | four pure review tests in `import_review_unit_test.go`; CI only (package TestMain needs Postgres) |
| build | T6 | claude:claude-sonnet-5-5 | 7a3d2a38 → ee6b9d11 | `go vet ./internal/modules/rbac/` | 0 | end line test of divisions and positions; CI only |
| build | T5 | claude:claude-sonnet-5-5 | ee6b9d11 → 494faf9c | `go tool sqlc generate`; `go build ./...` | 0; 0 | `TestSlugIndexReturnsTheRunOfAPrefixAndKeepsNewSlugs`, `TestPositionImportChunkKeepsRankOrderAndSlugsForManyNewPositions` (round 1: one chunk of 500 new positions; a statement trigger counts the INSERT statements on `positions`, exactly 1 of 500 rows); CI only |
| build | T3 | claude:claude-sonnet-5-5 | 494faf9c → 3c876287 | `go vet` of settings, organization | 0 | `TestImportKeyMadeAfterThePreviewIsSkippedInModeUpdate`, `TestImportInsertRechecksRequiredCells`, `TestContractTypeImportSkipsANameMadeAfterThePreviewInModeUpdate`; CI only |
| build | T7 | claude:claude-sonnet-5-5 | 3c876287 → 7b542384 | `go vet` of three packages | 0 | new route cases in three `routes_import_test.go`; CI only |
| build | T8 | claude:claude-sonnet-5-5 | 7b542384 → bdd0637e | `bun run --cwd apps/web test:logic src/test/settings/import-labels` | 1 → 0 | RED: 10 of 10 failed; GREEN: 7 files, 78 tests pass; `test:ui` 25 pass; `typecheck:heap` exit 0 |
| fix r1 | mdi-r1-r1-s0-F1 | claude:claude-sonnet-5-5 | 6fdd7a5b → 25abf535 | `go vet ./internal/modules/rbac/` | 0 | `TestReviewDivisionsMatchesAParentByItsFullPath` (4 row orders; fails on the old walk for the deepest-first order: `A,B` / `B,B > A` / `B,`); `TestDivisionImportRefusesACycleInsideTheFile` stays valid because the name walk is the fallback; CI only |
| fix r1 | mdi-r1-r1-s1-F1 | claude:claude-sonnet-5-5 | 25abf535 → 329f0c6a | `go vet ./internal/modules/rbac/` | 0 | `TestReviewPositionsRecordsTheFirstRowOfANameWithAFormulaInTheFlag` (row 2 FORMULA_CHARACTER, row 3 DUPLICATE_KEY first_row 2, 0 valid); fails on the old row-wide `formula` flag; CI only |
| fix r1 | mdi-r1-r1-s1-F2 | claude:claude-sonnet-5-5 | 329f0c6a → 015995e4 | `go vet ./internal/modules/rbac/` | 0 | 500-row chunk test with an INSERT counter on `positions`; fails with 500 statements on a per-row writer; CI only |
| fix r1 | mdi-r1-r1-s2-F1 | claude:claude-sonnet-5-5 | 015995e4 → 27ac8e59 | `go vet ./internal/modules/settings/` | 0 | `TestImportJobWritesNothingWhenTheActorIsInactiveAtTheChunk` (`location-types` item not saved, row 2 NOT_PERMITTED); `TestImportJobWritesAListWithoutCompanyAccessForAnActiveActorWithNoCompany` keeps BR53; CI only |
| fix r1 | mdi-r1-r1-s2-F2 | claude:claude-sonnet-5-5 | 27ac8e59 → 1dd745d6 | `go vet ./internal/modules/settings/` | 0 | `TestImportJobTwoInsertsOfOneImportIDGiveOneLiveJob`; fails if `ByArgs` is off, as the second insert makes a second live job; CI only |
| fix r1 | mdi-r1-r1-s3-F1 | claude:claude-sonnet-5-5 | 1dd745d6 → e54fce44 | none (docs only) | – | `docs/modules/settings/flow.md` step 4 follows decision Q1 |
| fix r1 | mdi-r1-r1-s4-F1 to F5 | claude:claude-sonnet-5-5 | e54fce44 → a12a2cf6 | none (docs only) | – | T2 and T5 ledger rows list the two tests; T7 states the expired run with 0 valid rows; coordination note and M6 follow the user decision; Record count is 143 |
| self-review | BE | claude:claude-sonnet-5-5 | – | `docs/reviews/2026-12-24-master-data-import-review-fixes-be-security.md` | – | Status PASS, 2 observations |
| self-review | FE | claude:claude-sonnet-5-5 | – | `docs/reviews/2026-12-24-master-data-import-review-fixes-fe-security.md` | – | Status PASS, no observation |

## Record

Verification: CI only (user decision 2026-12-23, temporary deviation, re-confirmed by the user on 2026-12-24). Local runs are limited to `bun test`, `test:logic`, `test:ui`, `typecheck:heap`, `go vet` of one package, and `go build ./...`.

Bug: the retroactive review of the Data Master import reports 143 findings (6 high, 67 medium, 70 low); 32 high or medium items after dedupe.
Root cause: see Design.
Fix: T1 `77034e89`, T2 `d313773f`, T3 `3c876287`, T4 `7a3d2a38`, T5 `494faf9c`, T6 `ee6b9d11`, T7 `7b542384` (tests), T8 `bdd0637e`.
Test: see the ledger. T8 failed 10 of 10 before the fix and passes after. The Go tests need Postgres and Redis: CI only.
Security: BE and FE evidence files, both `Status: PASS`; no high or medium finding. `bun run check:security` not run here (CI only).
Review: PENDING (the orchestrator runs the CODE review with cli codex gpt-6.2-astra).
Related risks: follow-up rows F1 to F5. A dependency of Q3 is open: the three pages keep passing `CSV_IMPORT_DEFAULT_MAX_ROWS` until the import-platform track makes `CsvUploadPanel` `rules.maxRows` optional. Organization and rbac issue codes have no own Indonesian text either (only the settings import got it, T8).
Lessons: none yet; the orchestrator decides after the CODE review.

QA report: n/a — Bug tier in solo mode; the orchestrator runs the CODE review.

Lessons: none — no mistake or blocked command in this launch.

# Plan: csv-import-platform (shared CSV import parts: Go reader and run record, shared contract schemas, web parts)

Date: 2026-12-23 · Branch: `feature/csv-import-platform` (flow §2.0) · Tier: Standard
Modules: [import-platform](../modules/import-platform/README.md) (new platform area; delta design), `employee` (adopts later, PRD follow-up row only)
Design: [README](../modules/import-platform/README.md), [api](../modules/import-platform/api.md), [data](../modules/import-platform/data.md), [flow](../modules/import-platform/flow.md), [ui](../modules/import-platform/ui.md)

## Change brief

The platform gives every CSV import of HRIS the same parts: a safe reader with limits, a template writer, a run record with progress for a River job, shared contract schemas, and four web parts. The user requirement of 2026-12-23 asks for import in every module that can use it, a queue for heavy work, a visible loader, and a CSV template download. The calendar, schedule, and Data Master imports (other branches) build on this platform.

- In: `apps/api/internal/platform/csvimport/`, `apps/api/internal/platform/importrun/`, table `import_runs`, `components/import.yaml`, `apps/web/src/components/import/` parts and the composed `ImportWizard` (T23; Data Master, calendar, and schedule share one page body, the employee import keeps its own wizard), BFF helpers in `apps/web/src/lib/`, glossary rows in `docs/DESIGN.md`.
- Out: any module import, XLSX, export writer, the employee import change (a PRD follow-up row records it: "employee import adopts the platform after merge").
- The platform has no route, no permission key, and no screen. Its tests are unit and package tests.
- Contract lock: the migration `import_runs` and the shared schemas. No path, so the lock adds no route stub.
- Tables inspected (flow §6.2 step 1): none existing is touched. `import_runs` is new; `rg import_runs` finds no code on staging.
- Fit with `feature/employee-import` (not merged): same file error codes, same `#` comment rows, same separator rule, same issue fields. That import keeps its own batch tables and uses no `importrun` (README BR20).

Codebase findings: see the [README](../modules/import-platform/README.md) → Codebase findings.

## Decisions (2026-12-23, user and ARC)

Recorded in the [README](../modules/import-platform/README.md) → Clarifications. The design questions Q1 to Q7 are closed.

- Q1: run store is the Postgres table `import_runs`. Q2: preview in the request, execute always in a River job. Q3: `+` or `-` refused unless the column is a number or phone column (`Spec.SignedColumns`). Q4: up to 10 sample rows in `ImportPreview`. Q5: row error table paged, 20 per page. Q6: preview 30 minutes, result 7 days. Q7: pure `deriveImportStep` only; a thin shared hook only when two imports use the same code.
- R1 (user rule): review before execute. Execute processes valid rows only. The review shows the valid and invalid counts. The confirm text names both (`importConfirmText`, T15). Execute with 0 valid rows is 400.
- M1: the migration number is 00029 (`apps/api/migrations/00029_import_runs.sql`). T5 checks with `git fetch` and `git ls-tree` on every local branch that 00029 is still free before it commits.

## Per position

Solo mode: one developer holds every position (`docs/team.md`). The groups keep the hand-off order.

| Position | Holder | Tasks | Done when | Hand-off to |
|---|---|---|---|---|
| SA | Mikael | T1–T3 | Module docs written; self-review noted | ARC (Mikael) |
| ARC | Mikael | T4–T7, T19–T20 | Start bundle approved; glossary rows; contract commit with the `packages/contract` gate green; records done | BE, FE; after T20: QA |
| BE | Mikael | T8–T13 | `be` tasks in the ledger; package tests and API typecheck green; security self-review | ARC (records) |
| FE | Mikael | T14–T18, T23 | `fe` tasks in the ledger; logic and UI tests and web typecheck green; security self-review | ARC (records) |
| QA | Mikael | T21–T22 | `QA report: n/a` reason checked; branch finish | User (end stop) |

## Tasks

Verification rule of this plan (orchestrator rule 2026-12-23): after each task the worker runs the tests of the packages or files it changed and fixes them to green, and shows the output. The full suites, the gates (`backend-verify`, `frontend-verify`), and the scans run in CI. Tests that need the database run only when the local test Postgres and Redis are up (`.env.test`). If they are down, the task says which step did not run (`AGENTS.md` → Definition of done).

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | docs | SA | discovery | `docs/modules/import-platform/README.md`, `ui.md` | `feature-design`, `module-documentation` | – | Done before this plan: BR, AC, abuse cases, screen design decisions | – |
| T2 | docs | SA | self-review | – | `feature-design` | – | Ledger row `self-review SA`: every BR has an AC, every AC has a test or QA case, every part names its data source | T1 |
| T3 | docs | SA | hand-off | – | none (hand-off) | – | Hand-off note: docs commits, decisions Q1–Q7, R1, M1 recorded, next ARC (Mikael). SA stops | T2 |
| T4 | docs | ARC | docs | `docs/DESIGN.md` (Glossary rows: Impor, Berkas, Templat, Baris) | `module-documentation` | DS-W07 | The four rows exist in the Glossary before any `fe` task; `rg "Templat" docs/DESIGN.md` finds the row (positive control: `rg "Unggah" docs/DESIGN.md` finds the old row) | T3 |
| T5 | contract | ARC | migration, contract | `apps/api/migrations/00029_import_runs.sql`, `packages/contract/openapi/components/import.yaml`, `packages/contract/openapi/openapi.yaml` (register the components, see N2), the regenerated files (`packages/contract/openapi.bundled.yaml`, `packages/contract/src/api.gen.ts`, `apps/api/internal/contract/api.gen.go`, the `store/models.go` files that sqlc regenerates for the new table) | `import-pipeline`, `backend-database`, `backend-module` | D01, D11, H01, H07 | One contract-lock commit (L111). Review the whole migration SQL (no `DROP`). Run from the repo root: `bun run --cwd apps/api migrate`; `bun run --cwd apps/api test:setup`; `bun run --cwd packages/contract gate`; `bun run --cwd apps/api typecheck`; `bun run --cwd apps/web typecheck`; `bun run check:parity` (warnings only; no path exists). Check that the generated types hold `ImportRunStatus`, `ImportPreview`, and the optional `params` of `ImportRowIssue` (positive control for N2); the migration holds `chunk_total` and its CHECK, and `owner_account_id TEXT NOT NULL` with its foreign key to `accounts(id)` (cascade) and the index `(owner_account_id, created_at DESC)` (data.md) | T3 |
| T6 | contract | ARC | self-review | – | `feature-plan` | – | Ledger row `self-review ARC`: plan checklist and `references/plan-checks.md` greps run before the start bundle | T5 |
| T7 | contract | ARC | hand-off | – | none (hand-off) | – | Hand-off message: contract SHA; next BE and FE (Mikael). ARC stops until the T13 and T18 hand-offs | T4, T5, T6 |
| T8 | be | BE | service | `apps/api/internal/platform/csvimport/{limits,read,table,formula,issues}.go`, `{limits,read,formula,issues}_test.go` | `import-pipeline`, `backend-testing` | A08, S06, S19, D09, L405 | `cd apps/api && go test -race -count=1 ./internal/platform/csvimport/...` (the AC1, AC2, AC5, AC6, AC7, AC8, AC21, AC31 (`Issues` keeps `min(total, 200)` items and never more than `Total()`), AC24 (`TestTrimThenFormulaCheck`: leading spaces and a leading tab), AB4, AB5, AB6 cases fail first); `bun run --cwd apps/api typecheck` | T7 |
| T9 | be | BE | endpoint helper | `apps/api/internal/platform/csvimport/{upload,template,errors}.go`, `{upload,template,errors}_test.go` | `import-pipeline`, `file-upload`, `backend-testing` | S06, S19, E01, E04 | `cd apps/api && go test -race -count=1 ./internal/platform/csvimport/...` (AC3, AC4, AC9, AC27 (`UploadOptions` fields: allowed, undeclared, repeated, too long), AC29 (`FileError.Issue()`) fail first; a test reads the template bytes for BOM, CRLF, and `#` rows); `bun run --cwd apps/api typecheck` | T8 |
| T10 | be | BE | database | `apps/api/internal/platform/importrun/{queries.sql,store.go,store_test.go,main_test.go}`, `apps/api/internal/platform/importrun/store/` (sqlc output), `apps/api/sqlc.yaml` (one entry) | `import-pipeline`, `backend-database`, `backend-testing` | D03, A08, S05, T04 | `cd apps/api && go test -race -count=1 ./internal/platform/importrun/...` on the real test Postgres (AC10 (the owner is the account id: an account that takes the old email of the owner gets `ErrNotFound`), AC19 (`Enqueue` refuses 0 valid rows), the `Enqueue` conflict cases, and the CHECK of the payload fail first); `bun run --cwd apps/api sqlc:diff` | T7 |
| T11 | be | BE | jobs | `apps/api/internal/platform/importrun/{chunks,work,status,cleanup}.go` and tests, `apps/api/internal/platform/jobs/jobs.go` (`KindImportRunCleanup`), `apps/api/cmd/worker/jobs.go` (`RegisterCleanup` call) | `import-pipeline`, `backend-jobs`, `backend-testing` | J01, J03, J04, J05, J10, D03, A08 | `cd apps/api && go test -race -count=1 ./internal/platform/importrun/... ./internal/platform/jobs/... ./cmd/worker/...` (AC11, AC12, AC13, AC14, AC25 (three group spans, a failure after span 2, the retry writes span 3 only), AC26 (`FixedSpans`), AB3 fail first; the chunk test forces an error after the second span); `bun run --cwd apps/api typecheck` | T9, T10 |
| T12 | be | BE | self-review | – | `backend-security-review` | – | Package tests above green; `bun run --cwd apps/api gate` (CI is the gate; run only when the tools are present); security evidence file; ledger row `self-review BE` | T11 |
| T13 | be | BE | hand-off | – | none (hand-off) | – | Track commits on `<branch>`; next ARC (Mikael) for records. BE stops | T12 |
| T14 | fe | FE | api-client | `apps/web/src/lib/import-file-route.server.ts`, `apps/web/src/lib/session-call.server.ts` (one raw-body call), `apps/web/src/features/me/file-route.server.ts` (export `respond` and `refuse`, no other change), `apps/web/src/lib/import-upload.ts`, `apps/web/src/lib/contract-types.ts` (aliases of the shared schemas), `apps/web/src/test/lib/import-file-route.test.ts`, `apps/web/src/test/lib/import-upload.test.ts` | `import-pipeline`, `frontend-api-client`, `frontend-testing` | FA02, FT02, FS08, FQ07, FF05 | `bun run --cwd apps/web test:logic src/test/lib/import-file-route.test.ts src/test/lib/import-upload.test.ts` (refusals fail first: CSRF, no session, no length, over limit, not one file, non-CSV name, an undeclared text field, a declared field over 2,048 bytes; the declared field `reason` is forwarded with the file (AC27) and `uploadCsv` sends `fields`; a raw download keeps the API headers); `bun run --cwd apps/web typecheck` | T7 |
| T15 | fe | FE | ui | `apps/web/src/components/import/{template-download-button,csv-upload-panel,import-step}.tsx` and `import-step.ts`, `apps/web/src/components/import/csv-rules-alert.tsx` ("berkas CSV" text), `apps/web/src/test/components/import/{template-download-button,csv-upload-panel}.test.tsx`, `apps/web/src/test/components/import/import-step.test.ts` | `import-pipeline`, `frontend-ui`, `frontend-testing` | FU01, FU04, FU05, FU08, FF05, FT05, DS-N03, DS-W06, DS-W07 | `bun run --cwd apps/web test:logic src/test/components/import/import-step.test.ts`; `bun run --cwd apps/web test:ui src/test/components/import` (AC17, AC18 (`importConfirmText` with and without invalid rows), and the hidden input fail first); `bun run --cwd apps/web typecheck`; `visual: the Unggah step on a scratch page under /tmp` | T4, T14 |
| T16 | fe | FE | ui | `apps/web/src/components/import/{import-progress,import-row-errors}.tsx`, `apps/web/src/test/components/import/{import-progress,import-row-errors}.test.tsx`, `apps/web/src/test/lib/import-status-poll.test.ts` (extend if present, else create) | `import-pipeline`, `frontend-ui`, `frontend-testing` | FU01, FU04, FU05, FU08, FS08, DS-W09, DS-W11 | `bun run --cwd apps/web test:logic src/test/lib/import-status-poll.test.ts`; `bun run --cwd apps/web test:ui src/test/components/import` (AC15, AC16, AC30 (more than 10 sample rows and more than 20 issues: 45 issues give "Halaman 1 dari 3" and pages of 20, 20, 5 with the count line "45 masalah"; 200 of 450 give 10 pages and "Menampilkan 200 dari 450 masalah"; 20 give no pager and "20 masalah"; the previous and next buttons disable at the ends), AC28 (`{max}` filled from `params`; no `params` shows the text as written), the `aria-live` region, and a message for every state of ui.md fail first); `bun run --cwd apps/web typecheck`; `visual: queued, active, completed, failed, and error states`; a check of each `ui.md` Elements row and each state against the component | T15 |
| T23 | fe | FE | ui | `apps/web/src/components/import/import-wizard.tsx`, `apps/web/src/test/components/import/import-wizard.test.tsx` | `import-pipeline`, `frontend-ui`, `frontend-testing` | FU01, FU03, FU04, FU05, FU08, FT05, DS-W11 | `bun run --cwd apps/web test:ui src/test/components/import/import-wizard.test.tsx` (AC22: each step renders from `deriveImportStep`, and the review step shows the counts card, the sample table, the paged issues, "Unggah Ulang" (calls `onRestart`), and "Jalankan Impor" whose confirm dialog holds the text with the valid and invalid counts and calls `onExecute` only on confirm; AC23 (a) to (e): each slot shows in its step only, there is no `step` prop, `onExecute` is reachable only through the confirm button, 0 valid rows disables the action, a status removes the review controls; the confirm text of AC18; Jalankan Impor disabled at 0 valid rows (AC19); fails first); `bun run --cwd apps/web typecheck`; `visual: the four steps with sample slot content`; a check of each `ui.md` ImportWizard row against the component | T15, T16 |
| T17 | fe | FE | self-review | – | `frontend-security-review` | – | Web tests above green; `bun run --cwd apps/web test:logic src/test/lib src/test/components/import` whole folder; security evidence file (CSRF, session, no token in the browser); ledger row `self-review FE` | T23 |
| T18 | fe | FE | hand-off | – | none (hand-off) | – | Track commits on `<branch>`; next ARC (Mikael) for records. FE stops | T17 |
| T19 | docs | ARC | docs | `docs/modules/import-platform/` (status `implemented`), `docs/modules/README.md`, `docs/prd/README.md`, `.agents/skills/import-pipeline/` (mark the platform as implemented, name the reference code) | `module-documentation` | – | Links resolve; PRD row `implemented`, `Next: -` (solo); the OpenAPI check is `n/a` (no path); the skill text names real symbols (`rg "csvimport" .agents/skills/import-pipeline` finds them, `bun run check:skills`) | T13, T18 |
| T20 | docs | ARC | hand-off | – | none (hand-off) | – | Hand-off message: records commit, next QA (Mikael). ARC stops | T19 |
| T21 | qa | QA | self-review | – | none (QA checklist: docs/qa/README.md) | – | Ledger row `self-review QA`: the reason `n/a — the platform has no route or screen; the first adopting module carries AC4, AC9, AC15 as black box cases` still holds (`rg "ImportRunStatus" packages/contract/openapi/paths` finds nothing) | T20 |
| T22 | qa | QA | hand-off | – | none (hand-off) | – | `branch-finish`; end stop to the user, no QA sign-off (no QA report) | T21 |

Notes:

- N1 (Q1): state and payload in Postgres. Present code: no CSV or run code exists (`rg` on staging). The reader is bounded: `Read` wraps the source in a limit reader of `MaxBytes+1`, so a 1 GiB body never loads (AB4). T8 owns this.
- N2: the generated bundle may drop schemas that no path references. T5 checks the bundle. If a schema is missing, T5 registers each schema under `components.schemas` in `openapi.yaml`, as the other component files are registered there. T5 does not add a path.
- N3: `session-call.server.ts` and `file-route.server.ts` are shared files with other tracks (employee import adds a download route). T14 changes only an additive export and one new function. A merge with the employee branch resolves by keeping both. The employee follow-up plan switches its routes to `handleCsvUpload` and `handleCsvDownload`.
- N4: the cleanup job time (03:30 `Asia/Jakarta`) follows the activity log run at 03:00 (`apps/api/internal/modules/activitylog/jobs.go:113`). It must not overlap. [Guessing] the exact time.
- N5: `HandleWorkError` needs the attempt count of the job: `river.Job.Attempt` and `MaxAttempts` (the activity log job uses `MaxAttempts: 3`, `jobs.go:36`). T11 passes both values as plain ints, so the package test needs no River client.
- N6: a module adopts the platform with its own plan. A module plan must not start `be` and `fe` tasks before this plan's T7 hand-off (contract SHA) and T13 and T18 merge. A module plan may start its design earlier.
- N8 (calendar gaps F1 to F4, 2026-12-23, from `feature/calendar-privacy`): F1 closed by `Span`, `FixedSpans`, and `chunk_total` (BR24, T10, T11). F2 closed by `UploadOptions.Fields`, the route rule `fields`, and `uploadCsv(path, file, fields)` (BR25, T9, T14). F3 closed by the optional `params` and `{name}` placeholders (BR26, T5, T16). F4 stays in the module: the platform keeps 400 and 413 and gives `FileError.Issue()` (BR27, T9).
- N7: the employee import follow-up is a PRD row (`idea`, owner `SA`): "Employee import adopts the platform after the merge of both branches: `csvimport.Read` and `WriteTemplate` replace its parser and template writer, its issue becomes `ImportRowIssue`, its screens use the four web parts."

## Ownership

| Track | Owner | Worktree / branch | May write | Must not write |
|---|---|---|---|---|
| contract | Mikael (ARC) | `feature/csv-import-platform` | `apps/api/migrations/`, `packages/contract/openapi/components/import.yaml`, `packages/contract/openapi/openapi.yaml`, the regenerated files (ADR 0032) | `apps/web/`, `apps/api/internal/`, `packages/shared/` |
| be | Mikael (BE) | `feature/csv-import-platform` (solo, sequential) | `apps/api/internal/platform/csvimport/`, `apps/api/internal/platform/importrun/`, `apps/api/internal/platform/jobs/jobs.go`, `apps/api/cmd/worker/jobs.go`, `apps/api/sqlc.yaml` | `apps/web/`, `packages/` |
| fe | Mikael (FE) | `feature/csv-import-platform` (solo, sequential) | `apps/web/src/components/import/`, `apps/web/src/lib/import-*.ts`, `apps/web/src/lib/session-call.server.ts`, `apps/web/src/lib/contract-types.ts`, `apps/web/src/features/me/file-route.server.ts` (export only), `apps/web/src/test/lib/`, `apps/web/src/test/components/import/` | `apps/api/`, `packages/` |
| docs | Mikael (ARC) | `feature/csv-import-platform` | `docs/modules/import-platform/`, `docs/modules/README.md`, `docs/prd/README.md`, `docs/DESIGN.md` (glossary rows), `.agents/skills/import-pipeline/`, the plan ledger | `apps/`, `packages/` |
| qa | Mikael (QA) | `feature/csv-import-platform` | the plan ledger | `apps/`, `packages/`, `docs/modules/` |

No path appears in two tracks. The shared §6.3 files (`jobs.go`, `cmd/worker/jobs.go`, `sqlc.yaml`) have the `be` track as the one writer. `permission-scopes.ts` is not touched: the plan adds no permission key.

## Execution Context

- Start bundle: approved 2026-12-23 by the user's standing instruction (build everything without more questions, merge when CI is green; import rules in `/tmp/next/import-common.md`). DESIGN and PLAN reviewed at commit `153b04d`.
- Execution mode: `1` (Full execution)
- Transport: `orca`
- Orchestrator: `Orca coordinator session e1805c75`
- Doc author: `Claude Sonnet 5.5` (this design session)
- Doc reviewer: `codex, rounds 1 to 7` (another family, `docs/ai-development-flow.md` §7). Round 7 runs on `153b04d`; a late finding comes as a follow-up.
- Main executor (contract, or the only track; solo: may also run `be`): `Claude Sonnet 5.5` (Orca worker, contract track)
- Parallel executors (one per other track): `be = PENDING; fe = PENDING`
- Code reviewer: `PENDING`
- Review cap: `PENDING`
- Finish: `PENDING` (default `stop before push`)
- GitHub tracking: `PENDING`
- Team mode: `solo` (`docs/team.md`)
- Positions: `SA=Mikael; ARC=Mikael; BE=Mikael; FE=Mikael; QA=Mikael`
- QA report: `n/a — the platform has no route or screen; the first adopting module covers AC4, AC9, and AC15 as black box cases`
- Contract SHA: `e677c37` (`e677c374e4668df9a08f2a5729b8a0e4e4a71e11`): migration 00029 (owner is `owner_account_id`, SQL review fix), `components/import.yaml`, regenerated files, and `skip-prune: true` in `apps/api/internal/contract/oapi-codegen.yaml`. It replaces `c1a6d42`.
- Fork SHA: `e677c37` (the be and fe tracks fork from the contract commit; the commit after it changes this file only)
- Base commit: `f5f372d` (staging at branch creation)
- Environment per track (development database, test template database, base `REDIS_DB` index, BFF session Redis index, API port, Vite port): `contract: hris_imppf_contract / hris_imppf_contract_test; be: hris_imppf_be / hris_imppf_be_test; Redis port 6400 with 64 databases; the other values PENDING`

## Ledger

Format and writer: `docs/ai-development-flow.md` §7.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| start bundle | – | Claude Sonnet 5.5 (Orca worker) | `153b04d` → this commit | merge `origin/staging` (conflict in `docs/prd/README.md` resolved: stale idea row dropped); record bundle and mode 1 | 0 | Execution Context filled; PRD row `planned` |
| contract | T5 | Claude Sonnet 5.5 (Orca worker) | `68b7031` → `c1a6d42` | `migrate`; `migrate status`; `migrate down`; `migrate`; `test:setup`; `go build ./...`; `packages/contract gate`; `packages/shared gate` | 0 each | Migration 00029 Up and Down ran; contract gate 15 pass; shared gate 168 pass; generated types hold `ImportRunStatus`, `ImportPreview`, optional `params` of `ImportRowIssue` (TS and Go) |
| contract | T5 (SQL review fix) | Claude Sonnet 5.5 (Orca worker) | `42f95a5` → `e677c37` | `migrate down`; `migrate`; `.env.test` `migrate down`; `test:setup`; `generate`; `go build ./...`; `packages/contract gate`; grep of `contract.Active`, `All`, `Hidden` on staging and the feature branches | 0 each | Owner is `owner_account_id TEXT` (FK to `accounts(id)`, cascade) with index `(owner_account_id, created_at DESC)`; the old constants have no use in code |
| be | T8 | Claude Sonnet 5.5 (Orca worker) | `e8a31d0` → `1077f87` | `migrate`; `test:setup`; `go test -race -count=1 ./internal/platform/csvimport/...`; `go build ./...`; `go test ./internal/archtest/...`; `gofmt`; `go vet` | 0 each (RED: build failed, symbols undefined) | AC1, AC2, AC5, AC6, AC7, AC8, AC21, AC24, AC31, AB1, AB4, AB5, AB6 covered by tests in `csvimport`; no lesson |
| be | T9 | Claude Sonnet 5.5 (Orca worker) | `1077f87` → `d8dc548` | same package test, build, archtest, gofmt, vet | 0 each (RED: build failed, `AppError` and `Issue` undefined) | AC3, AC4, AC9, AC27, AC29 covered; template bytes test reads BOM, CRLF, and `#` rows; no lesson |
| be | T10 | Claude Sonnet 5.5 (Orca worker) | `d8dc548` → `ffce861` | `sqlc generate`; `go test -race -count=1 ./internal/platform/importrun/...`; `sqlc diff`; archtest; gofmt; vet | 0 each | AC10 (incl. old-email account), AC11 and AB3 (8 parallel `Enqueue`, one winner), AC19, expiry, table CHECKs covered. The `sqlc generate` run also added the `ImportRun` struct to the 13 other `store/models.go` files (the contract commit did not include them); no RED run (store and tests written together); no lesson |
| be | T11 | Claude Sonnet 5.5 (Orca worker) | `ffce861` → `745e000` | `go test -race -count=1 ./internal/platform/importrun/... ./internal/platform/jobs/... ./cmd/worker/...`; `go test ./internal/archtest/...`; `sqlc diff`; `golangci-lint` on the changed packages; `go build ./...` | 0 each | AC12, AC13, AC14, AC25, AC26, AB3 covered; the chunk test forces an error after span 2 and checks the rolled-back rows in a scratch table; `cmd/worker/jobs_test.go` now expects 7 periodic jobs and the `import_run_cleanup` kind; no lesson |
| security | T12 | Claude Sonnet 5.5 (Orca worker) | `ecc9070` → this commit | `go test -race -count=1` of `csvimport`, `importrun`, `jobs`, `cmd/worker`; `go test ./internal/archtest/...`; `go vet ./...`; `gofmt -l .`; `golangci-lint run ./...`; `sqlc diff` | 0 each | `docs/reviews/2026-12-23-import-platform-be-security.md`, `Status: PASS`: 2 should-fix fixed with tests (header detail bounded; `Fail` stores fixed codes only), 2 nits accepted; `check:security`, `vulncheck`, and `check:audit` left to O7 and CI; ledger row `self-review BE`; no lesson |
| be | T13 (done) | Claude Sonnet 5.5 (Orca worker) | `efa5330` | code review fixes of the be track (q0, q7, q8, q9); BE hand-off merged by O7 (`c9791af`) | 0 | BE track is in the feature branch; ARC records |
| fe | T14 (done) | Claude Sonnet 5.5 (Orca worker) | `31dfb1e` | `import-file-route` and `import-upload` logic tests; web typecheck | 0 | BFF file route, raw-body call, `uploadCsv` with `fields` |
| fe | T15 (done) | Claude Sonnet 5.5 (Orca worker) | `dd37148` | `import-step` logic test; UI tests of the upload parts | 0 | Upload step parts and `deriveImportStep` |
| fe | T16 (done) | Claude Sonnet 5.5 (Orca worker) | `a776cd2`, `1be0ea8` | `import-status-poll` logic test; UI tests of progress and row errors | 0 | Progress loader and paged row errors; the pager resets per list (`1be0ea8`) |
| fe | T17 (done) | Claude Sonnet 5.5 (Orca worker) | `5392d56` | web logic and UI tests of `src/test/lib` and `src/test/components/import` | 0 | `docs/reviews/2026-12-23-import-platform-fe-security.md`; ledger row `self-review FE` |
| fe | T23 (done) | Claude Sonnet 5.5 (Orca worker) | `9131e3b` | `import-wizard.test.tsx` UI test; web typecheck | 0 | Shared `ImportWizard` with the four steps; AC22, AC23 |
| fe | T18 (done) | Claude Sonnet 5.5 (Orca worker) | `14f07e8` | FE hand-off merged by O7 | 0 | FE track is in the feature branch; ARC records |
| integration | O7 | Claude Sonnet 5.5 (Orca worker) | `c9791af` (be merge), `14f07e8` (fe merge), `413181e` (staging merge) | `migrate`; `test:setup`; `go build ./...`; `go vet ./...`; `bun run --cwd apps/api test`; `packages/contract gate`; `packages/shared gate`; `check-parity --strict`; `apps/web gate`; `apps/web test:ui`; `apps/api gate`; `test:scripts` | 0 each | The staging merge had 7 conflicts: `worker/jobs.go`, `jobs_test.go` (9 periodic jobs), `sqlc.yaml`, `docs/modules/README.md`, the skill `backend.md`, and the two generated contract files (rebuilt with `bundle` and `generate`). Migration 00029 is the highest and unique. The dev and test DBs were at version 29 before the merge, so `migrate` refused staging 00015 to 00017 as out of order; `goose -allow-missing up` applied them. Web gate: 171 logic files, 1582 tests; UI: 118 files, 1304 tests. `check:security`, `vulncheck`, and `check:audit` are left to CI |

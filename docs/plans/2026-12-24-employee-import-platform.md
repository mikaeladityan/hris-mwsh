# Plan: employee import adopts the CSV import platform

Date: 2026-12-24 · Branch: `refactor/employee-import-platform` (flow §2.0) · Tier: Full
Modules: [employee](../modules/employee/README.md) (Import platform adoption delta), [import-platform](../modules/import-platform/README.md) (BR28, `CsvUploadPanel` props, shared code map)

## Change brief

The employee import keeps its batch tables, approval flow, publish job, Talenta mapping, and credential file. It drops its own CSV reader, template writer, issue type, two file routes, and upload card. It uses the shared platform instead (employee README → Import platform adoption delta, BR60 to BR69):

- `csvimport.ReadUpload` reads the file; a new optional `Spec.Choose` picks the Talenta or HRIS header list at the header line (BR69, import-platform BR28).
- `csvimport.ServeTemplate` sends the template with a BOM (BR62); `csvimport.CheckFormula` runs the formula check with the BR48 phone rule (BR63).
- Each row issue on the wire is `ImportRowIssue`; the row number is the source line of the file (BR64, BR68).
- The upload step uses `CsvUploadPanel` (two new optional props), `TemplateDownloadButton`, and a shared Indonesian map of the four file codes; the two CSV file routes use `handleCsvUpload` and `handleCsvDownload` (BR61, BR65, BR66).

Non-goals: `ImportWizard`, `ImportProgress`, `importrun`, the batch states, the permissions, the Settings parameters, the row rules BR28 to BR59, the credential route, the Data Master screens (PRD row "Data Master import screens show the English file error text"). Tables: no migration. Inspected `employee_import_rows` (`row_number` without CHECK, `issues` JSONB with an array CHECK of at most 30 items, migration `00035_employee_import.sql`) and `employee_import_batches` (`failed_row_number` without CHECK); both fit the source line and the stored issue shape (`data.md` → Platform adoption).

Design and review: [`ui.md`](../modules/employee/ui.md) → Import wizard step 1, platform adoption; [`api.md`](../modules/employee/api.md) → Platform adoption; [`data.md`](../modules/employee/data.md) → Platform adoption; [`flow.md`](../modules/employee/flow.md) → Upload with the CSV import platform; DESIGN review records `docs/reviews/2026-12-24-employee-import-platform-design-r*.md`.

## Per position

Hand-off order: SA → ARC → BE / FE → ARC (records) → QA (`docs/team.md` → Hand-offs). Solo mode: one holder for every position.

| Position | Holder | Tasks | Done when | Hand-off to |
|---|---|---|---|---|
| SA | Mikael Aditya N | T1–T3 | Ready stop passed 2026-12-24; SA hand-off note in the README `### Adoption Ready` | ARC (Mikael Aditya N) |
| ARC | Mikael Aditya N | T4–T6, T19–T20 | Start bundle approved, `self-review ARC` row, contract lock commit with the contract gate green and only the listed caller errors (N1). Records: module docs `implemented`, PRD row, OpenAPI check | BE, FE (Mikael Aditya N); after T20: QA |
| BE | Mikael Aditya N | T7–T12 | `be` tasks in the ledger, employee and `csvimport` tests and API type check green, security evidence file, CODE review of the `be` track `APPROVED` | ARC (records) |
| FE | Mikael Aditya N | T13–T18 | `fe` tasks in the ledger, web logic and UI tests and web type check green, security evidence file, CODE review of the `fe` track `APPROVED` | ARC (records) |
| QA | Mikael Aditya N | T21–T24 | CODE branch review `APPROVED`, QA report with white box PASS and black box rows ready for the user, no open high or medium finding | User (end stop, black box sign-off) |

The full gate (`backend-verify`, `frontend-verify`) runs once on the final commit in `branch-finish` §2. It is not a task.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | docs | SA | discovery | `docs/modules/employee/README.md` (Import platform adoption delta: BR60–BR69, AC137–AC152, AB38–AB41), `docs/prd/README.md` | `feature-discovery`, `module-documentation` | – | Ready stop recorded 2026-12-24 (commit `04a209b4`, done before this plan) | – |
| T2 | docs | SA | self-review | – | `feature-discovery` | – | Ledger row `self-review SA`: every BR has an AC, every rejecting BR has a negative AC, every `ui.md` element names its source | T1 |
| T3 | docs | SA | hand-off | – | none (hand-off) | – | Hand-off note in README `### Adoption Ready` (commit `04a209b4`), next ARC. SA stops | T2 |
| T4 | contract | ARC | contract | `packages/contract/openapi/components/employee.yaml` (`ResponseEmployeeImportRow.issues` items → `./import.yaml#/ImportRowIssue`, `row_number` minimum 2, `failed_row_number` minimum 2, remove `ResponseEmployeeImportIssue`), `packages/contract/openapi/openapi.yaml` (register `EmployeeImportIssueCode`, `EmployeeImportIssueSeverity`), the regenerated files (ADR 0032), web callers of the lock (solo, plan-checks): `apps/web/src/features/employee/import/import.labels.ts`, `apps/web/src/test/employee/import/import-step-review.test.tsx` | `backend-endpoint`, `frontend-api-client`, `import-pipeline` | H01, H06, H07 | One contract-lock commit (L111). From the repo root: `bun run --cwd packages/contract gate`; `bun run check:parity`; `bun run --cwd apps/web typecheck` green; `bun run --cwd apps/api typecheck` fails only at `internal/modules/employee/import_read.go:220` and `:222` (`undefined: contract.ResponseEmployeeImportIssue`, N1); `rg -c -e EmployeeImportIssueCode apps/api/internal/contract/api.gen.go` prints a count above 0 (positive control) | T5 |
| T5 | contract | ARC | self-review | – | `feature-plan` | – | Ledger row `self-review ARC` before the start bundle: plan checklist and `references/plan-checks.md` greps; every endpoint change has a consumer | T3 |
| T6 | contract | ARC | hand-off | – | none (hand-off) | – | Hand-off message: contract SHA, next BE and FE (Mikael Aditya N), with the caller error list of N1. ARC stops until T12 and T18 | T4, T5 |
| T7 | be | BE | endpoint | `apps/api/internal/modules/employee/import_read.go`, `import_read_test.go` | `backend-endpoint`, `backend-testing`, `import-pipeline` | H06, E04 | Lock caller first: `cd apps/api && go test -race -count=1 -run 'ImportRow' ./internal/modules/employee/...` (AC151 and the `row_number` of AC145 on the issue item fail first); `bun run --cwd apps/api typecheck` green | T6 |
| T8 | be | BE | platform | `apps/api/internal/platform/csvimport/table.go`, `read.go`, `read_test.go` | `import-pipeline`, `backend-testing` | A08, S06, S22, S26 | `cd apps/api && go test -race -count=1 ./internal/platform/csvimport/...` (AC152 / import-platform AC32 fail first: `Choose` true, false, nil, `SignedColumns` of the chosen spec, refused header line and 64-rune name); `bun run --cwd apps/api typecheck` | T7 |
| T9 | be | BE | endpoint | `apps/api/internal/modules/employee/import_parse.go`, `import_talenta.go`, `import_handler.go`, `import_stage.go`, `import_validate.go`, `import_columns.go`, and their `_test.go` files, `import_fixture_test.go`, `import_handler_test.go`, `import_decide_test.go`, `import_decide_handler_test.go`, `import_read_test.go`, `import_template_test.go` (see N5) | `import-pipeline`, `backend-endpoint`, `file-upload`, `backend-testing` | S06, S19, E01, E04, BR48 | `cd apps/api && go test -race -count=1 ./internal/modules/employee/...` (AC137, AC138, AC139, AC140, AC143, AC144, AC145, AC149 fail first; see N2, N3, N5); `bun run --cwd apps/api typecheck`; `rg -l -e 'encoding/csv' apps/api/internal/modules/employee --glob '!*_test.go'` prints no file, and `rg -l -e 'csvimport.ReadUpload' apps/api/internal/modules/employee` prints `import_handler.go` (positive control) | T8 |
| T10 | be | BE | endpoint | `apps/api/internal/modules/employee/import_template.go`, `import_config.go`, `import_handler.go`, `import_template_test.go`, `import_handler_test.go`, `import_parse_test.go` (it parses `BuildImportTemplate` output, line 200), `apps/api/internal/archtest/import_columns_test.go` (it reads `BuildImportTemplate(nil)`, line 76; see N4) | `import-pipeline`, `backend-endpoint`, `backend-testing` | S01, H05 | `cd apps/api && go test -race -count=1 -run 'Template' ./internal/modules/employee/...` (AC142 BOM and line 1 fail first; AC51, AC52 still pass: 401, 403); `bun run --cwd apps/api typecheck` | T9 |
| T11 | be | BE | self-review | – | `backend-security-review` | – | `bun run --cwd apps/api typecheck` and the employee plus `csvimport` tests green (AC148: each changed test names its row); security evidence file `docs/reviews/2026-12-24-employee-import-platform-be-security.md`; ledger row `self-review BE` with the security checklist | T10 |
| T12 | be | BE | hand-off | – | none (hand-off) | – | Commits on `refactor/employee-import-platform` (single worktree, no track branch); CODE review of the `be` track by `codex:gpt-6.2-sol` `APPROVED`; next ARC (records). BE stops | T11 |
| T13 | fe | FE | ui | `apps/web/src/components/import/csv-upload-panel.tsx`, `apps/web/src/components/import/import-error-messages.ts`, `apps/web/src/test/components/import/csv-upload-panel.test.tsx`, `apps/web/src/test/components/import/import-page-parts.test.tsx` | `frontend-design`, `frontend-ui`, `frontend-testing`, `import-pipeline` | DS-N01, FU01, FT02 | `bun run --cwd apps/web test:ui src/test/components/import` (`onSelect` file and null, `blockReason` disables and shows the text, no prop = before; `IMPORT_FILE_ERROR_MESSAGES` has the four codes; fail first); `bun run --cwd apps/web test:ui src/test/settings src/test/schedule src/test/calendar` (AC150 existing suites); `bun run --cwd apps/web typecheck` | T6 |
| T14 | fe | FE | api-client | `apps/web/src/app/api/files/employee-import.ts`, `apps/web/src/app/api/files/employee-import-template.ts`, `apps/web/src/features/employee/import/import-file-route.server.ts`, `import-file-route-deps.server.ts`, `import.service.ts`, `use.import-form.ts`, `apps/web/src/test/employee/import/import-file-route.server.test.ts`, `import-raw-transport.test.ts`, `import.service.test.ts`, `use.import-form.test.tsx` | `frontend-api-client`, `frontend-auth`, `file-upload`, `import-pipeline`, `frontend-testing` | FA02, FS08, FD10, FT02, FT03 | `bun run --cwd apps/web test:logic src/test/employee/import` (AC147: extra field `role`, two files, no session; the upload through `handleCsvUpload` with `company_code` and `work_arrangement`; `importErrorMessage` maps the four codes from the shared map, AC141 logic; fail first); `bun run --cwd apps/web typecheck` | T13 |
| T15 | fe | FE | ui | `apps/web/src/features/employee/import/components/import-step-upload.tsx`, `apps/web/src/features/employee/import/import.labels.ts`, `apps/web/src/test/employee/import/import-step-upload.test.tsx`, `import-wizard-route.test.tsx` | `frontend-design`, `frontend-ui`, `frontend-forms`, `frontend-testing`, `import-pipeline` | DS-F05, DS-B01, DS-M, DS-N01, FU01, FU03 | `bun run --cwd apps/web test:ui src/test/employee/import` (AC141, AC146: reading reason, Talenta fields in `uploadExtra`, Talenta reason; template link `href`; fail first); `bun run --cwd apps/web typecheck`; visual: `/employee/import` step 1 (idle, reading, Talenta fields missing, error alert) | T14 |
| T16 | fe | FE | ui | `apps/web/src/features/employee/import/components/import-rows-table.tsx`, `import-batch-detail.tsx`, `apps/web/src/test/employee/import/import-step-review.test.tsx`, `import-batch-detail.test.tsx` | `frontend-design`, `frontend-ui`, `frontend-testing`, `import-pipeline` | FU01, FT02 | `bun run --cwd apps/web test:ui src/test/employee/import` ("Baris 4" from `row_number` 4; the issue message from `code` typed by `EmployeeImportIssueCode`, column label from `column` with a `null` guard; FAILED alert names `failed_row_number`); `bun run --cwd apps/web typecheck`; last `fe` task: check each `ui.md` → Import wizard step 1, platform adoption `Elements` row and the permission rows against the components (L230); `bun run check:parity` | T15 |
| T17 | fe | FE | self-review | – | `frontend-security-review` | – | `bun run --cwd apps/web typecheck`, `test:logic src/test/employee/import`, and `test:ui src/test/employee/import src/test/components/import` green (AC148: each changed test names its row); security evidence file `docs/reviews/2026-12-24-employee-import-platform-fe-security.md`; ledger row `self-review FE` | T16 |
| T18 | fe | FE | hand-off | – | none (hand-off) | – | Commits on `refactor/employee-import-platform`; CODE review of the `fe` track by `codex:gpt-6.2-sol` `APPROVED`; next ARC (records). FE stops | T17 |
| T19 | docs | ARC | docs | `docs/modules/employee/` (README adoption rows, `ui.md`, `api.md`, `data.md`, `flow.md`), `docs/modules/import-platform/` (README BR28, AC32, `api.md`, `ui.md`), `docs/prd/README.md` | `module-documentation` | – | Links resolve; the adoption rows and BR28 status `implemented`; PRD row `implemented` with `Next: -` (solo); `bun run --cwd packages/contract gate`; the paths file matches `api.md` → Platform adoption; committed before the CODE branch review | T12, T18 |
| T20 | docs | ARC | hand-off | – | none (hand-off) | – | Hand-off message: records commit, next QA. ARC stops | T19 |
| T21 | qa | QA | black box | `docs/qa/2026-12-24-employee-import-platform.md` → Black box | `import-pipeline`, `frontend-testing`, `backend-testing` | – | Per `docs/qa/README.md` → Black box testing: one case per AC137–AC152 with negative, boundary (100 and 101 columns, 4,096 and 4,097 bytes, 2,000 and 2,001 rows at the maximum Settings value), and permission cases (`employee:import` allowed, without it 403 and hidden, no session 401); rows ready for the user sign-off (solo) | T20 |
| T22 | qa | QA | white box | `docs/qa/2026-12-24-employee-import-platform.md` → White box, Security review | `import-pipeline`, `backend-security-review`, `frontend-security-review`, `backend-code-review`, `frontend-code-review` | – | One row per BR60–BR69 and import-platform BR28 with `path:line` and its test; security evidence files PASS; CODE branch review `APPROVED` | T20 |
| T23 | qa | QA | self-review | – | none (QA checklist: docs/qa/README.md) | – | Ledger row `self-review QA`: every AC has a black box case, every BR a white box row, every finding a status | T21, T22 |
| T24 | qa | QA | hand-off | `docs/qa/2026-12-24-employee-import-platform.md` → Sign-off | none (hand-off) | – | `branch-finish`, then the end stop to the user with `PENDING (user black box sign-off)`. QA stops | T23 |

T4 is the contract lock: one commit for the spec, the regenerated files, and the web callers of the lock (solo mode). It has no migration (see the change brief).

Notes (only decisions a skill template cannot show):
- N1: lock callers, from a typecheck of the draft lock in a scratch worktree (L566, 2026-12-24). Go: `apps/api/internal/modules/employee/import_read.go:220`, `:222` (`contract.ResponseEmployeeImportIssue` removed); T7 fixes them, so `apps/api` stays red only between T4 and T7. Web: `features/employee/import/import.labels.ts:146` (`column` is `string | null`, TS2538) and five fixtures in `test/employee/import/import-step-review.test.tsx` (lines 109, 110, 126, 195, 201: `row_number` missing); T4 fixes them. Accepted deviation from L212 and L246: the item type swap of `issues` cannot be additive (`api.md` → Contract changes, breaking). Flow §6.2 step 4 allows lock errors in the listed callers only. One worktree and one executor run T4 and then T7 at once; no parallel track reads the old schema, and the web callers are fixed inside the lock. Without the `openapi.yaml` registration, the Go generator drops `EmployeeImportIssueCode` and `EmployeeImportIssueSeverity` (seen in the draft: 9 errors in `import_validate.go` and `import_stage.go`).
- N2: `Spec.Choose` (BR69). Present code: `read.go:85` sets `tbl.signed = signedSet(spec)` before the loop, and `read.go:120` calls `matchHeader(rec, spec)` at the first non-skippable line. T8 calls `spec.Choose(rec)` first when it is set. It uses the returned spec for `matchHeader` and the rows, and recomputes `tbl.signed` from it (DESIGN r2 F1). The employee `Choose` returns the Talenta spec when `isTalentaHeader` (`import_talenta.go:66`) is true; it moves no other rule.
- N3: T9 replaces `ParseImportFile` and `DetectImportFormat` (`import_parse.go:91`, `:118`) with a function that maps a `*csvimport.Table` to the `ImportRow` values: HRIS by `Table.Col`, Talenta by the `talentaColumns` targets, dropping the discarded columns at once (S19). `ImportRow.Number` takes `Row.Number`. `StageImport` (`import_stage.go:290`, `:320`) takes the table instead of the bytes; its tests build the table with `csvimport.Read` on the fixture bytes. The formula check (`import_validate.go:77`) calls `csvimport.CheckFormula` and keeps the phone rule.

- N4: `BuildImportTemplate` (`import_template.go:23`) returns bytes today, and the archtest `apps/api/internal/archtest/import_columns_test.go:76` parses them with `encoding/csv`. T10 makes it return the header and the note rows for `csvimport.ServeTemplate`; the archtest then compares the header list directly. A BOM in bytes would make the first parsed header `\uFEFFcompany_code`.

- N5: callers of the row number change (plan-checks L174, L121, 2026-12-24). Present code: tests that stage a file through `StageImport` (`import_stage_test.go:76`, `mustStage`) select or assert `row_number` as the data-row index. They are `import_stage_test.go`, `import_decide_test.go:366`, `:376`, `import_decide_handler_test.go:93`, `:95`, `import_read_test.go:238`, `:287`, `:315`, `:320`, and `import_handler_test.go:307`. T9 moves each value to the source line (BR68). Tests that insert rows directly (`import_fixture_test.go:175`: `import_publish_test.go`, `import_publish_r2_test.go`, `import_positions_test.go`) keep their numbers. `import_template_test.go:93` calls `ParseImportFile`; T9 moves it to the new read path.

## Ownership

Single worktree, one executor at a time (user decision 2026-12-24: no track worktrees).

| Track | Owner | Worktree / branch | May write | Must not write |
|---|---|---|---|---|
| contract | Main executor | `refactor/employee-import-platform` | `packages/contract/openapi/`, the regenerated files (ADR 0032), the T4 web caller files of N1 | `apps/api/internal/modules/`, `apps/api/internal/platform/` |
| be | be executor | `refactor/employee-import-platform`, after T6 | `apps/api/internal/modules/employee/`, `apps/api/internal/platform/csvimport/`, `apps/api/internal/archtest/import_columns_test.go` | `apps/web/`, `packages/` |
| fe | fe executor | `refactor/employee-import-platform`, after T6 and after T12 (one executor at a time) | `apps/web/src/components/import/`, `apps/web/src/features/employee/import/`, `apps/web/src/app/api/files/employee-import.ts`, `apps/web/src/app/api/files/employee-import-template.ts`, `apps/web/src/test/employee/import/`, `apps/web/src/test/components/import/` | `apps/api/`, `packages/` |
| docs | plan owner (this session) | `refactor/employee-import-platform`, after T12 and T18 | `docs/modules/employee/`, `docs/modules/import-platform/`, `docs/prd/README.md`, the plan's ledger | `apps/`, `packages/` |
| qa | QA (this session) | `refactor/employee-import-platform`, after the records commit | `docs/qa/2026-12-24-employee-import-platform.md`, its review records in `docs/reviews/`, the plan's ledger | `apps/`, `packages/`, `docs/modules/` |

## Execution Context

- Execution mode: `PENDING`
- Transport: `orca` (executor worker on the current worktree); reviewers: DESIGN on Orca `antigravity` workers, PLAN and CODE on the Codex CLI
- Orchestrator: `none` (inline; this session plans, reviews, and dispatches one executor worker)
- Doc author: `claude:claude-opus-5-5`
- Doc reviewer: DESIGN `agy:gemini-4-neon-high high` (Orca worker; user choice 2026-12-24 after the Orca Codex account hit its usage limit); PLAN `codex:gpt-6.2-sol medium (cli, CODEX_HOME=~/.codex)` (user, 2026-12-24)
- Main executor (contract): `PENDING`
- Parallel executors: `be = claude:claude-sonnet-5-5; fe = claude:claude-sonnet-5-5` (user, 2026-12-24: one Orca claude worker `--model claude-sonnet-5-5` on `--worktree current`)
- Code reviewer: `codex:gpt-6.2-sol medium (cli, CODEX_HOME=~/.codex)` per track and whole branch (user, 2026-12-24)
- Review cap: 5 per stage (Full)
- Finish: `push + draft PR + CI check`, pre-approved only at the end of `branch-finish`, after the final verify (user, 2026-12-24)
- GitHub tracking: `no`
- Team mode: `solo`
- Positions: `SA=Mikael Aditya N; ARC=Mikael Aditya N; BE=Mikael Aditya N; FE=Mikael Aditya N; QA=Mikael Aditya N`
- QA report: `docs/qa/2026-12-24-employee-import-platform.md` (a screen and an endpoint change; solo: the agent fills white box, the user signs black box)
- Contract SHA: `PENDING`
- Fork SHA: `n/a` (no track worktrees)
- Base commit: `PENDING`
- Environment per track (development database, test template database, base `REDIS_DB` index, BFF session Redis index, API port, Vite port): `PENDING`

## Ledger

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| self-review SA | – | claude:claude-opus-5-5 | `04a209b4` | – | – | Every BR60–BR69 has an AC; rejecting rules BR60, BR61, BR63, BR66 have negative ACs (AC138, AC140, AC143, AC144, AC147); every `ui.md` step 1 element names its source (config, lookups, BFF routes) |
| review-DESIGN | r1 | agy:gemini-4-neon high (orca, 3 slices) | `95688365` | Orca `worker-start --agent antigravity` | 0 | `docs/reviews/2026-12-24-employee-import-platform-design-r1.md`: REVISE, 4 high, 13 medium, 7 low; all accepted, fixed in `c4f2b235` |
| review-DESIGN | r2 | agy:gemini-4-neon high (orca, 1 slice) | `c4f2b235` | Orca `worker-start --agent antigravity` | 0 | `docs/reviews/2026-12-24-employee-import-platform-design-r2.md`: APPROVED, 4 low; all accepted, fixed in `6f8b5d76`. DESIGN review closed |
| self-review ARC | – | claude:claude-opus-5-5 | `6f8b5d76` | `references/plan-checks.md` greps | 0 | Checklist passed: every task has Owner, skill, rules, Verification; AC137–AC152 map to Verifications; lock callers from the draft typecheck (N1) with the L212/L246 deviation recorded; row-number callers listed (N5); no path in two tracks; `Execution mode` and `Main executor` PENDING |

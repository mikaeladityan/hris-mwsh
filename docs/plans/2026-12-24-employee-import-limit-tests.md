# Plan: employee import limit boundaries proved at the edge

Date: 2026-12-24 · Branch: `refactor/employee-import-limit-tests` (flow §2.0) · Tier: Fast · Job: refactor (tests only, same behavior)
Modules: `employee`, `import-platform`

## Brief

- Goal: close the QA findings Q1 and Q2 of `docs/qa/2026-12-24-employee-import-platform.md` (low). Prove the two limits at their edge.
- Q1: a file of exactly 100 columns (`csvimport.MaxColumns`) is read. Today only 101 columns answering 413 has a test.
- Q2: with `employee.import.max_rows` at its Settings maximum 2,000, 2,000 rows are staged and 2,001 rows answer 413 `IMPORT_ROW_LIMIT`. Today the rule is proved at the value 3.
- Non-goals: no production code, no contract, no migration. No change to a limit value.

## Design

- Boundary check (read first): `read.go:106` refuses only `len(rec) > MaxColumns`. So 100 columns pass today. The row matches the code; this is not a bug.
- The employee spec has no `AllowUnknown` (`import_*` spec; `csvimport/read.go:246`). A file of 100 columns with 73 unknown headers answers 400 `IMPORT_HEADER_INVALID`, not 413. So the 100-column edge is a platform fact and the test lives in `csvimport`, beside `TestReadColumnAndCellCeilings`.
- Row edge: `TestStageImportRowLimitFollowsTheSettingsValue` is the model. The new test sets 2,000 and uses the same helpers (`e.goodRow`, `fileOf`, `e.stage`, `e.batchCount`). The CSV is built in memory.
- Size check: 2,001 rows of about 200 bytes stay under `ImportMaxFileBytes` (5 MiB), so the 413 comes from the row limit, not the byte limit. The test checks the code `IMPORT_ROW_LIMIT`.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | BE | BE | test | `apps/api/internal/platform/csvimport/read_test.go` | `backend-testing` | `go vet ./internal/platform/csvimport/`; `go test -count=1 -run TestReadColumnCeilingAtTheEdge ./internal/platform/csvimport/` (no database) | – |
| T2 | BE | BE | test | `apps/api/internal/modules/employee/import_stage_test.go` | `backend-testing` | `go vet ./internal/modules/employee/`; the test runs in CI (needs Postgres) | – |

- T1: add `TestReadColumnCeilingAtTheEdge`. A header of exactly `MaxColumns` columns and one data row of 100 cells is read with `Spec{AllowUnknown: true}`; the table holds 100 headers and 1 row. The 101-column case stays in the old test.
- T2: add `TestStageImportRowLimitAtTheSettingsMaximum`. Set `employee.import.max_rows` to `2000`; stage 2,000 rows (`TotalRows` 2,000 and 2,000 staged rows in Postgres); stage 2,001 rows and expect 413 `IMPORT_ROW_LIMIT` with no new batch.

## Execution Context

- Plan approved: user, 2026-12-24 (Plan stop, flow §5; answer "1 = ya" relayed by the orchestrator)
- Execution mode: 1 (tests only, two small tasks)
- Transport: orchestrator-dispatched worker
- Main executor: claude:claude-sonnet-5-5 (user answer 2026-12-24)
- Code reviewer and doc reviewer: cli codex gpt-6.2-astra, effort high (run by the orchestrator)
- Finish: stop before push; the orchestrator pushes and opens the draft PR
- GitHub tracking: no
- Team mode: solo
- Positions: SA, ARC, BE, FE, QA = the user (solo)

## Ledger

Format: `docs/ai-development-flow.md` §7.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| build | T1 | claude:claude-sonnet-5-5 | `6c0943cb` → `74065179` | `go vet ./internal/platform/csvimport/`; `go test -count=1 -run TestReadColumn ./internal/platform/csvimport/` | 0 | `TestReadColumnCeilingAtTheEdge`: 100 columns read, 100 headers and 1 row. The test passes at once because the boundary already holds (tests-only refactor, no RED) |
| build | T2 | claude:claude-sonnet-5-5 | `74065179` → `7d3b6cde` | `go vet ./internal/modules/employee/` | 0 | `TestStageImportRowLimitAtTheSettingsMaximum` runs in CI only (needs Postgres) |

## Record

Verification: CI only (user decision 2026-12-23, temporary deviation).
Security evidence: no production source changes, so no `docs/reviews/*-security.md` file is needed.

# Export CSV — Plan Task Rows

**Pattern (no HRIS implementation yet).** Copy into the `feature-plan` task table. Replace
`<module>` and `<X>`. A backend-only export (Standard) keeps T1–T3 and uses row T6b instead of T6 (no
FE screen; depends on T3 only). The `qa` row T7 then depends on T6b and holds API cases only. Full tier:
every `fe` task depends on T1 (contract SHA).

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | contract | ARC | contract | `packages/contract/openapi/` (report paths, request and response schemas, column enum), `packages/contract/permissions.yaml` (only for a new `*:export` key) | `export-csv`, `backend-module`, `backend-auth` | H01, S18 | `bun run --cwd packages/contract gate`; `bun run --cwd apps/api gate`; `bun run --cwd apps/web gate` (L247) | – |
| T2 | be | BE | endpoint | `apps/api/internal/modules/<module>/report.go` (`reportRows`, `reportCSV`), `queries.sql`, `report_test.go` | `export-csv`, `backend-endpoint`, `backend-database`, `backend-testing` | S18, D09, C05, T01 | `bun run --cwd apps/api test` (fails first); `bun run --cwd apps/api gate` | T1 |
| T3 | be | BE | route | `routes.go` (`/report/csv`, `/report/print`), the handlers, `uploadPaths` in `apps/api/internal/app/app.go`, route tests | `export-csv`, `backend-endpoint`, `backend-auth`, `backend-testing` | S01, S02, S06, S15, H05, T02 | `bun run --cwd apps/api test` (401 and 403 fail first); `bun run --cwd apps/api gate` | T2 |
| T4 | fe | FE | BFF, api-client | `apps/web/src/features/<module>/<module>.functions.ts` (print), the CSV server route under `apps/web/src/app/api/`, `<module>.service.ts`, `use.<module>.ts` (`build<X>ReportRequest`, `useAction<X>Report`), `apps/web/src/lib/api-paths.ts`, `apps/web/src/test/<module>/` | `export-csv`, `frontend-api-client`, `frontend-testing` | FA02, FT03, FT09, FD02, FD03, FQ01, FQ07 | `bun run --cwd apps/web test:logic src/test/<module>` (fails first) | T1 |
| T5 | fe | FE | ui | `apps/web/src/features/<module>/components/` (selection hook, `GenericReportActions`, `<Can>`) | `export-csv`, `frontend-ui`, `frontend-auth` | FU01, FU04, FU06, FS01 | `visual: /<module>` (ALL, SELECTED, pending, error, no permission) | T4 |
| T6 | docs | ARC | docs | `docs/modules/table-reports.md` (dataset row), `docs/modules/<module>/api.md` (`module-documentation` → Project records) | `module-documentation` | – | links resolve | T3, T5 |
| T7 | qa | QA | qa | `docs/qa/<YYYY-MM-DD>-<topic>.md` → Black box, White box | `frontend-testing`, `backend-testing`, `backend-security-review`, `frontend-security-review` | – | Per `docs/qa/README.md`: BB cases: ALL with a filter, SELECTED across pages, no permission, over cap, stale selection; WB row per BR; every row PASS | T6 |
| T6b | docs | ARC | docs | `docs/modules/table-reports.md` (dataset row), `docs/modules/<module>/api.md` (`module-documentation` → Project records) | `module-documentation` | – | links resolve | T3 |

Self-review, hand-off, and `qa` rows: `../../import-pipeline/references/cross-track-common.md` → Plan rows.

T3 mounts the routes (`../../import-pipeline/references/cross-track-common.md` → Contract lock).

Notes the planner may add (no code):
- N1: permission choice (read key, or a dedicated `*:export` key for CSV).
- N2: columns that the actor may not read and how they are stripped.
- N3: the route limiter for the new routes (S15; `references/backend.md` → Rate limit).
- N4: round-trip escaping marker when the file re-imports text that may start with `=`, `+`, `-`, `@`.
- N5: how the BFF returns the CSV body (`reference-implementations.md` → Choices that ADR 0031–0034 do not make).

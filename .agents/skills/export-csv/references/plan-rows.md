# Export CSV — Plan Task Rows

Copy into the `feature-plan` task table. Replace `<module>`, `<scope>`, and `<X>`. A
backend-only export (Standard) keeps T1–T3 and uses row T6b instead of T6 (no FE screen;
depends on T3 only). The `qa` row T7 then depends on T6b and holds API cases only. Full tier: every `fe` task depends on T1 (contract SHA).

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | contract | ARC | shared contract | `packages/shared/src/<module>/<scope>/<scope>.schema.ts` (`<X>_REPORT_COLUMN_KEYS`, `Request<X>ReportSchema`, `Response<X>ReportSchema`), `<scope>.schema.test.ts`, `packages/shared/src/rbac/permissions.ts` (only for a new `*:export` key), `apps/api/prisma/seed-data/rbac.ts` | `export-csv`, `backend-module`, `backend-auth` | H01, D05, S18 | `cd packages/shared && bun test src/<module>/<scope>` (fails first); `bun run --cwd packages/shared gate`; `bunx turbo run typecheck --filter=@hris/api --filter=@hris/web` (L247) | – |
| T2 | be | BE | endpoint | `<scope>.service.ts` (`reportRows`, `reportCsv`), `apps/api/src/test/<module>/<scope>/<scope>-report.service.test.ts` | `export-csv`, `backend-endpoint`, `backend-database`, `backend-testing` | S18, D04, D05, D09, C05, T01 | `bun run --cwd apps/api test src/test/<module>/<scope>/<scope>-report.service.test.ts` (fails first); `bun run --cwd apps/api typecheck` | T1 |
| T3 | be | BE | route | `<scope>.{route,controller}.ts` (`/report/csv`, `/report/print`), `apps/api/src/test/<module>/<scope>/<scope>-report.routes.test.ts` | `export-csv`, `backend-endpoint`, `backend-auth`, `backend-testing` | S01, S02, S06, S15, H05, T02 | `bun run --cwd apps/api test src/test/<module>/<scope>/<scope>-report.routes.test.ts` (401/403 fail first); `bun run --cwd apps/api gate`; `bunx turbo run typecheck --filter=@hris/web` | T2 |
| T4 | fe | FE | api-client | `apps/web/src/features/<module>/<scope>/<scope>.service.ts`, `use.<scope>.ts` (`build<X>ReportRequest`, `useAction<X>Report`), `apps/web/src/test/<module>/<scope>/` | `export-csv`, `frontend-api-client`, `frontend-testing` | FA02, FT03, FT09, FD02, FD03, FQ01, FQ07 | `bun run --cwd apps/web test:logic src/test/<module>/<scope>` (fails first) | T1 |
| T5 | fe | FE | ui | `apps/web/src/features/<module>/<scope>/components/` (selection hook, `GenericReportActions`, `<Can>`) | `export-csv`, `frontend-ui`, `frontend-auth` | FU01, FU04, FU06, FS01 | `visual: /<module>/<scope>` (ALL, SELECTED, pending, error, no permission) | T4 |
| T6 | docs | ARC | docs | `docs/modules/table-reports.md` (dataset row), `docs/modules/<module>/api.md`, the Postman collection (`module-documentation` → Project records) | `module-documentation` | – | links resolve; `bun run --cwd apps/api postman:validate` | T3, T5 |
| T7 | qa | QA | qa | `docs/qa/<YYYY-MM-DD>-<topic>.md` → Black box, White box | `frontend-testing`, `backend-testing`, `backend-security-review`, `frontend-security-review` | – | Per `docs/qa/README.md`: BB cases: ALL with a filter, SELECTED across pages, no permission, over cap, stale selection; WB row per BR; every row PASS | T6 |
| T6b | docs | ARC | docs | `docs/modules/table-reports.md` (dataset row), `docs/modules/<module>/api.md`, the Postman collection (`module-documentation` → Project records) | `module-documentation` | – | links resolve; `bun run --cwd apps/api postman:validate` | T3 |

Self-review, hand-off, and `qa` rows: `../../import-pipeline/references/cross-track-common.md` → Plan rows.

T3 mounts the routes (`../../import-pipeline/references/cross-track-common.md` → Contract lock).

Notes the planner may add (no code):
- N1: permission choice (read key, or a dedicated `*:export` key for CSV).
- N2: columns that the actor may not read and how they are stripped.
- N3: the route limiter for the new routes (S15; `references/backend.md` → Rate limit).
- N4: round-trip escaping marker when the file re-imports text that may start with `=`, `+`, `-`, `@`.

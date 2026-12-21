# Import Pipeline — Plan Task Rows

**Pattern (no HRIS implementation yet).** Copy into the `feature-plan` task table. Replace
`<module>` and `<X>`. T1 is the contract lock: one task and one commit (L111). Keep its migration
part when the change needs a table (for example a result table). Without a migration, drop the
migration files and commands. Then record the inspected tables in the plan (flow §6.2 step 1).
Full tier: every `fe` task depends on T1 (contract SHA).

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | contract | ARC | migration, contract | `apps/api/migrations/<ts>_<name>.sql` (when a table is needed), `packages/contract/openapi/` (import paths and schemas), `packages/contract/permissions.yaml` (the import key) | `import-pipeline`, `backend-database`, `backend-module`, `backend-auth` | D01, D13, H01, S01 | One contract-lock commit (L111). From the repo root: `bun run --cwd packages/contract gate`; `bun run --cwd apps/api migrate`; `bun run --cwd apps/api sqlc:diff`. Review the whole migration SQL before you apply it (no unintended `DROP`) | – |
| T2 | be | BE | endpoint | `apps/api/internal/modules/<module>/import_preview.go`, `routes.go` (preview routes), `*_test.go` | `import-pipeline`, `backend-endpoint`, `backend-testing` | S05, S06, S19, D09, E01 | `bun run --cwd apps/api test` (fails first); `bun run --cwd apps/api gate` | T1 |
| T3 | be | BE | jobs | `import_execute.go`, `import_job.go`, `queries.sql`, `apps/api/internal/platform/jobs/jobs.go` (the kind constant), `apps/api/cmd/worker/jobs.go`, tests | `import-pipeline`, `backend-jobs`, `backend-database`, `backend-testing` | J01, J03, J04, J05, J06, D03, S02, T07 | `bun run --cwd apps/api test` (fails first); `bun run --cwd apps/api gate`; a worker run against the local Postgres | T2 |
| T4 | be | BE | route | `routes.go` (execute and status routes), `apps/api/internal/app/app.go` (`uploadPaths`, `Register`), route tests | `import-pipeline`, `backend-endpoint`, `backend-auth` | A01, S01, H05 | `bun run --cwd apps/api test` (401 and 403 fail first); `bun run --cwd apps/api gate` | T3 |
| T5 | fe | FE | BFF, api-client | `apps/web/src/app/api/files/<import>.ts`, `apps/web/src/features/<module>/import/{import.functions,import.service,import.queries}.ts`, `use.import.ts`, `apps/web/src/lib/api-paths.ts`, `apps/web/src/test/<module>/import/` | `import-pipeline`, `frontend-api-client`, `frontend-testing` | FA02, FT02, FT03, FT09, FD05, FD10, FS08, FQ01, FQ07 | `bun run --cwd apps/web test:logic src/test/<module>/import` (fails first) | T1 |
| T6 | fe | FE | route | `apps/web/src/app/(application)/<module>/import/index.tsx`, list-page entry button, `apps/web/src/routeTree.gen.ts` | `frontend-route`, `frontend-auth` | FS01, FQ04 | `bun run --cwd apps/web gate` | T5 |
| T7 | fe | FE | ui | `apps/web/src/features/<module>/import/components/` | `import-pipeline`, `frontend-ui` | FU01, FU03, FU04, FU05, FU08, FA08 | `visual: /<module>/import` (upload, preview, executing, done, error) | T6 |
| T8 | docs | ARC | docs | `docs/modules/<module>/README.md`, `docs/modules/<module>/data.md` (when T1 has a migration), `docs/modules/<module>/api.md`, `docs/modules/<module>/ui.md`, `docs/prd/README.md` (`module-documentation` → Project records) | `module-documentation` | – | links resolve; module docs `implemented`; PRD row `qa` with `Next: QA` (team) or `implemented` with `Next: -` (solo) | T4, T7 |
| T9 | docs | ARC | hand-off | – | none (hand-off) | – | Hand-off message: records commit, next QA (<holder>). ARC stops. The QA rows run after the CODE branch review is `APPROVED` (flow §7) | T8 |
| T10 | qa | QA | black box | `docs/qa/<YYYY-MM-DD>-<topic>.md` → Black box | `import-pipeline`, `frontend-testing`, `backend-testing` | – | Per `docs/qa/README.md` → Black box testing: one BB case per AC, with negative, boundary, and permission cases; the cases of `references/tests.md` → QA black box cases are the minimum; every row PASS | T9 |
| T11 | qa | QA | white box | `docs/qa/<YYYY-MM-DD>-<topic>.md` → White box, Security review | `import-pipeline`, `backend-security-review`, `frontend-security-review`, `backend-code-review`, `frontend-code-review` | – | Per `docs/qa/README.md` → White box testing: one WB row per BR with `path:line` and its test; security evidence files PASS; CODE branch review `APPROVED` | T9 |

Self-review, hand-off, and `qa` rows: `cross-track-common.md` → Plan rows. T9 is the hand-off of
the `ARC` records group; do not add a second one.

T4 mounts the routes (`cross-track-common.md` → Contract lock).

Notes the planner may add (no code):
- N1: the unique-job rule (unique by `import_id`; what a second mode does) and the reason.
- N2: the preview cache store and the result retention (Redis with TTL, or a Postgres table for J10).
- N3: permission key (dedicated `:import`, or the module `write` key).

Ownership: `contract` owns the migration, `packages/contract/`, and the permission catalog until the
contract SHA. `be` owns the route mount. `be` owns `apps/api/internal/platform/jobs/jobs.go`,
`apps/api/cmd/worker/jobs.go`, and `apps/api/internal/app/app.go` in this plan (flow §6.3 single-writer files).

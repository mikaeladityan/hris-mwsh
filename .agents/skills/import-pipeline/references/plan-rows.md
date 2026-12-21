# Import Pipeline — Plan Task Rows

Copy into the `feature-plan` task table. Replace `<module>`, `<scope>`, and `<X>`. T1 is the
contract lock: one task and one commit (L111). Keep its migration part when the change needs a
migration. That is a Prisma schema change, or SQL only (a `CHECK`, a backfill; D01). List `schema.prisma` only when it changes.
Without a migration, drop the migration files and commands. Then record the inspected model in the plan (flow §6.2 step 1). Full tier: every `fe` task depends on T1 (contract SHA).

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | contract | ARC | migration, shared contract | `apps/api/prisma/migrations/<ts>_<name>/migration.sql` (when a migration is needed), `apps/api/prisma/schema.prisma` (only when it changes), `packages/shared/src/<module>/<scope>/import/import.schema.ts`, `import.schema.test.ts`, `packages/shared/src/rbac/permissions.ts`, `apps/api/prisma/seed-data/rbac.ts` | `import-pipeline`, `backend-database`, `backend-module`, `backend-auth` | D01, D13, H01, H02, G12, S01 | One contract-lock commit (L111). Two phases (`orchestrator` O4): schema edit, if any → `migrate dev --create-only` by the main session → custom SQL added if needed → the whole `migration.sql` reviewed before apply (no unintended `DROP`). From `apps/api`: `env DATABASE_URL=<track dev db> bunx prisma migrate deploy`; same with `migrate status`; `bunx prisma generate`; `env DATABASE_URL=<track test db> bunx prisma migrate deploy`; `bun run test:migration`. From `packages/shared`: `bun test src/<module>/<scope>/import` (fails first). From the repo root: `bun run --cwd packages/shared gate`; `bun run check:parity`; `bunx turbo run typecheck --filter=@hris/api --filter=@hris/web` (flow §6.2 step 4, L247) | – |
| T2 | be | BE | endpoint | `apps/api/src/modules/application/<module>/<scope>/import/import.{schema,service}.ts` (preview, getPreview), `apps/api/src/test/<module>/<scope>/import/import.preview.test.ts` | `import-pipeline`, `backend-endpoint`, `backend-testing` | S05, S06, S19, D09, E01 | `bun run --cwd apps/api test src/test/<module>/<scope>/import/import.preview.test.ts` (fails first); `bun run --cwd apps/api typecheck` | T1 |
| T3 | be | BE | jobs | `.../import/import.service.ts` (execute, getStatus), `queue/<x>-import.{queue,worker}.ts`, `bulk/bulk.upsert.ts`, `apps/api/src/config/queue.ts`, `apps/api/src/worker.ts`, tests `import.{lifecycle,worker,bulk}.test.ts` | `import-pipeline`, `backend-jobs`, `backend-database`, `backend-testing` | J01, J03, J04, J05, J06, J07, D03, D04, S02, T07 | `bun run --cwd apps/api test src/test/<module>/<scope>/import/import.lifecycle.test.ts src/test/<module>/<scope>/import/import.worker.test.ts src/test/<module>/<scope>/import/import.bulk.test.ts` (fails first); `bun run --cwd apps/api typecheck`; worker run against local Redis | T2 |
| T4 | be | BE | route | `.../import/import.{route,controller}.ts`, mount in `<scope>.route.ts`, `import.routes.test.ts` | `import-pipeline`, `backend-endpoint`, `backend-auth` | A01, S01, H05 | `bun run --cwd apps/api test src/test/<module>/<scope>/import/import.routes.test.ts` (401/403 fail first); `bun run --cwd apps/api gate`; `bunx turbo run typecheck --filter=@hris/web` | T3 |
| T5 | fe | FE | api-client | `apps/web/src/features/<module>/<scope>/import/{import.service,import.queries}.ts`, `use.import.ts`, `apps/web/src/test/<module>/<scope>/import/` | `import-pipeline`, `frontend-api-client`, `frontend-testing` | FA02, FT02, FT03, FT09, FD05, FD10, FS08, FQ01, FQ07 | `bun run --cwd apps/web test:logic src/test/<module>/<scope>/import` (fails first) | T1 |
| T6 | fe | FE | route | `apps/web/src/app/(application)/<module>/<scope>/import/index.tsx`, list-page entry button, `apps/web/src/routeTree.gen.ts` | `frontend-route`, `frontend-auth` | FS01, FQ04 | `bun run --cwd apps/web gate` | T5 |
| T7 | fe | FE | ui | `apps/web/src/features/<module>/<scope>/import/components/` | `import-pipeline`, `frontend-ui` | FU01, FU03, FU04, FU05, FU08, FA08 | `visual: /<module>/<scope>/import` (upload, preview, executing, done, error) | T6 |
| T8 | docs | ARC | docs | `docs/modules/<module>/README.md`, `docs/modules/<module>/data.md` (when T1 has a migration), `docs/modules/<module>/api.md`, `docs/modules/<module>/ui.md`, `docs/prd/README.md`, the Postman collection (`module-documentation` → Project records) | `module-documentation` | – | links resolve; module docs `implemented`; PRD row `qa` with `Next: QA` (team) or `implemented` with `Next: -` (solo); `bun run --cwd apps/api postman:validate` | T4, T7 |
| T9 | docs | ARC | hand-off | – | none (hand-off) | – | Hand-off message: records commit, next QA (<holder>). ARC stops. The QA rows run after the CODE branch review is `APPROVED` (flow §7) | T8 |
| T10 | qa | QA | black box | `docs/qa/<YYYY-MM-DD>-<topic>.md` → Black box | `import-pipeline`, `frontend-testing`, `backend-testing` | – | Per `docs/qa/README.md` → Black box testing: one BB case per AC, with negative, boundary, and permission cases; the cases of `references/tests.md` → QA black box cases are the minimum; every row PASS | T9 |
| T11 | qa | QA | white box | `docs/qa/<YYYY-MM-DD>-<topic>.md` → White box, Security review | `import-pipeline`, `backend-security-review`, `frontend-security-review`, `backend-code-review`, `frontend-code-review` | – | Per `docs/qa/README.md` → White box testing: one WB row per BR with `path:line` and its test; security evidence files PASS; CODE branch review `APPROVED` | T9 |

Self-review, hand-off, and `qa` rows: `cross-track-common.md` → Plan rows. T9 is the hand-off of
the `ARC` records group; do not add a second one.

T4 mounts the routes (`cross-track-common.md` → Contract lock).

Notes the planner may add (no code):
- N1: lock form (token-fenced 60 s + request marker, or simple 1800 s) and the reason.
- N2: result retention (Redis 1 hour, or a Postgres result table for J10).
- N3: permission key (dedicated `:import`, or the module `write` key).

Ownership: `contract` owns `packages/shared/src/<module>/`, `permissions.ts`, and the seed until the
contract SHA. `be` owns the route mount. `be` owns `apps/api/src/config/queue.ts` and
`apps/api/src/worker.ts` in this plan (flow §6.3 single-writer files).

# Cross-track skills — common rules

These rules apply to `import-pipeline`, `export-csv`, `print-report`, `sheet-sync`, and
`file-upload`. Each skill keeps only what differs.

Stack in one paragraph: the Go API in `apps/api` serves the work. A River job runs long work
(`apps/api/internal/platform/jobs/`). The browser calls only the BFF in `apps/web`. A BFF server
function calls the Go API through `apps/web/src/lib/api.server.ts` (ADR 0033). The contract is the
OpenAPI spec in `packages/contract/openapi/` (ADR 0032).

## Status of each skill

| Skill | Status in HRIS |
|---|---|
| `file-upload` | Implemented for the profile photo and the signature (`apps/api/internal/modules/me/`) |
| `import-pipeline`, `export-csv`, `print-report`, `sheet-sync` | `Pattern (no HRIS implementation yet)`. No reference code exists |

A pattern skill describes the target design for Go and the BFF. Do not treat it as a description of
existing code. The first feature that follows it becomes the reference. Record that feature in the
`references/reference-implementations.md` or `references/implementations.md` file of the skill.

## Tier

- flow §2 owns the tier rules, Full included. With several triggers, the highest tier applies.
- A new endpoint of these features is **Standard** at least.
- Each skill names its own extra triggers.

## Contract lock

The `contract` task commits the skill's contract items in one commit before any `fe` task
starts (H07, L111). Each skill lists its items and their order. The rules of the lock are in
`feature-plan` → Task rules, rule 2, and flow §6.2.

The contract items of these features are:

1. The goose migration in `apps/api/migrations/`, when the feature needs a table or a column.
2. The OpenAPI paths and schemas in `packages/contract/openapi/` (paths per module, shared schemas in `components/`).
3. The permission keys in `packages/contract/permissions.yaml`.
4. The form-only Zod schemas in `packages/shared/src/<module>/`. Each one uses `satisfies` with a generated type.
5. The generated files. Run `bun run --cwd packages/contract gate` and commit the result.

Migration in the `contract` task, when one is needed:

- Worker-owned: follow `orchestrator` O4 for the whole path. It applies the migration to the track test database.
- Inline: create the goose file per `backend-database` → Migration workflow (D01). Read its SQL.
  Run `bun run --cwd apps/api migrate`. Run `bun run --cwd apps/api sqlc:diff` after you change `queries.sql`.

Without a migration, drop these steps. Record the inspected tables instead (flow §6.2 step 1).

## Tests and QA

- Test-first per `docs/conventions/testing-policy.md`. Add a component test only for behavior
  risk (FQ02).
- Go tests use the real test Postgres and Redis through `apps/api/internal/platform/db/dbtest`.
  Fake only external IO: object storage, the clock, a Google client (T04).
- QA black box: the feature is user-facing. Add its cases to the QA report (`docs/qa/`) when
  `docs/qa/README.md` requires a QA report. On Fast or Bug without a report, record the checks
  in the plan mini `## Record`. Write no new UIT document (`feature-plan` rule 5).

## Plan rows

Each skill lists its example task rows. Add the `self-review` and `hand-off` rows of each
position group from the `feature-plan` template (`.agents/skills/feature-plan/templates/plan.md`).
The black box and white box rows exist only when `docs/qa/README.md` requires a QA report.
Otherwise the plan records `QA report: n/a — <reason>`, and `feature-plan` → Task rules, rule 0
sets the QA rows. Do not copy the template's black box and white box rows.

Verification commands in plan rows:

| Track | Command |
|---|---|
| Contract | `bun run --cwd packages/contract gate` |
| Go API | `bun run --cwd apps/api gate`; `bun run --cwd apps/api test` |
| Web | `bun run --cwd apps/web gate` |

## Drift

Each skill lists the drift between its implementations that still affects new work. Do not fix
drift inside an unrelated task. Name it in the plan as a follow-up.

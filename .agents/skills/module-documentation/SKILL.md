---
name: module-documentation
description: 'Templates and rules for the module docs in docs/modules/ (README with BR/AC, data, flow, api, ui), the OpenAPI spec record, and the QA report. Use when a change alters a module, for "dokumentasi modul", "PRD", "ERD", "postman", or when docs and code disagree.'
---

# Module Documentation

Each module has one folder: `docs/modules/<module>/`. The name matches
`apps/api/internal/modules/<module>/`, `packages/contract/openapi/paths/<module>.yaml`, and
`apps/web/src/features/<module>/`. The folder describes the module as it is designed now, for
the backend and the frontend together. It is permanent: every change that alters the module
updates it. `feature-context-load` reads it before code.

This replaces a per-change spec. The per-change part (tasks, owners, order) lives in the plan
(`feature-plan`).

A module with several features (for example `rbac` with `division`, `position`, `role`)
keeps one folder. Each file has one section per feature. When the README grows
over 200 lines, split it: `docs/modules/<module>/<feature>/` with the same file set.

## Owners in `team` mode

`docs/team.md` sets the positions. The System Analyst (`SA`) owns the requirement sections of
`README.md` (Problem and impact, Business rules, Acceptance criteria, Abuse cases, Coverage,
Clarifications, Ready) and the requirement sections of `ui.md` (Screen flow, Elements,
Permission matrix). The System Architect (`ARC`) owns `api.md`, `data.md`, `flow.md`, and
`SOP decisions`. QA Security (`QA`) reads the `ACn` and `Abuse cases` rows as the source of
its black-box cases. Each owner self-reviews with the checklist below before the commit. In
`solo` mode, one session owns every file.

## Files

Write only the files that the module needs. An empty template is noise.

| File | Required when | Template |
|---|---|---|
| `README.md` | Always. `feature-discovery` writes its requirement sections (problem, `BRn`, `ACn`, coverage, clarifications, Ready). Include `Abuse cases` when the module touches money, balances, permissions, imports, exports, or scoped data (division, own account) | `templates/README.md` |
| `data.md` | The module owns tables (goose migration and sqlc queries) | `templates/data.md` |
| `flow.md` | A multi-step flow, a status lifecycle, a River job, or a cross-module call exists | `templates/flow.md` |
| `api.md` | The module has endpoints | `templates/api.md` |
| `ui.md` | The module has screens in `apps/web`. Written first on such a change (`feature-design` step 3): Screen flow, Elements per screen, Permission matrix. **Transition:** these three sections are required for a new module and for every screen a change touches. An untouched screen of an existing `ui.md` keeps its old sections | `templates/ui.md` |

`docs/modules/README.md` is the index: one line per module with its status. Add the line when you
create a module folder.

## Rules

1. **One fact, one place.** Do not repeat a fact in two files. Link to it: `see data.md#division`.
2. **The code wins after it exists.** After the contract lock, the source of the wire contract
   is the OpenAPI spec (`packages/contract/openapi/paths/<module>.yaml`) and the route files
   (`apps/api/internal/modules/<module>/routes.go`). `api.md` names
   endpoints, permissions, and error cases. It never copies schema fields. The goose files in
   `apps/api/migrations/` are the schema source. `data.md` shows the tables and the
   decisions, not every column type. `ui.md` → `Elements` names data and endpoints; it copies
   no DTO shape.
   **Consumer rule** (this rule's owner). It applies to a module with screens. Every endpoint
   in `api.md` has a consumer. A consumer is an `Elements` row, a job in `flow.md`, or an
   external caller (for example a server-to-server client). Name an external caller in the
   endpoint's `Purpose` cell. A module without screens is exempt.
3. **Mark the status of each item:** `implemented`, `planned (<plan path>)`, or `removed`. An
   agent must see what exists today. The `Status` column of `docs/modules/README.md` uses the
   product vocabulary of `docs/prd/README.md` (`idea` … `implemented`).
4. **Diagrams are Mermaid** (`erDiagram`, `stateDiagram-v2`, `sequenceDiagram`, `flowchart`).
   No images. `ui.md` may add one `wireframe` fenced block per screen
   (`design-board/references/wireframe.md`). `design-board` renders both.
   Never write a semicolon in Mermaid diagram text; use a comma or the word then (L180).
5. **SOP decisions only.** `README.md` has a short `SOP decisions` table. List only the rules
   where the design makes a choice: delete strategy (D11), ownership scope (S05), queue job or
   direct call (J02), list pagination (D10, FD04), breaking contract (H06), and similar. The
   review gates check the other rules.
6. **Abuse cases.** A module that touches money, balances, permissions, imports, exports, or scoped
   data has an `Abuse cases` table in `README.md`. The AB4 cross-scope row is required for every
   model that belongs to a scope (S09, T10). One row per attack: case, attack, expected result,
   rule ID, and test. Each row becomes a test (T11).
7. **Product vocabulary** comes from `docs/product-context.md`. Do not invent domain terms. If a
   term is `PENDING` there, ask the user. HRIS has no built-in organization or tenant: do not
   describe a deployment's organization as a scope.
8. **Write in simplified English** (`docs/conventions/writing-standard.md`). UI text quoted from
   the screens stays in Indonesian.
9. **Keep it short.** A module README over 200 lines usually holds plan content. Move task
   detail to the plan.
10. **Never fabricate.** Read the source before you write a fact. An unknown value is
    `TBD <!-- verify -->`.
    Before you write a status code, read the response codes of the spec operation, the `httpx.WriteSuccess` status in the handler, and the schema strictness (L106).
11. **Runbook steps pass the API.** A step that tells an operator to run an HRIS action must pass
    that action's validators. Read them before you write the step (L046).

## Sources — read before writing

| Source | For |
|---|---|
| `packages/contract/openapi/paths/<module>.yaml`, `packages/contract/openapi/components/<module>.yaml` | Operations, schema and enum names → `api.md`, `ui.md` forms |
| `packages/contract/permissions.yaml` | Permission keys → README, `api.md`, `ui.md` |
| `apps/api/internal/modules/<module>/routes.go` | Endpoint list, `RequirePerm` key, per-route middleware → `api.md` |
| `handler*.go` | Status codes from `httpx.WriteSuccess(w, <code>, data)`: 201 create, 202 enqueue, 200 read → `api.md` |
| `service*.go`, `errors.go` | Business rules, returned `*httpx.AppError` values, limits → README, `api.md` errors |
| `apps/api/migrations/*.sql`, `queries.sql` of the module | Tables, relations, indexes, enums, `deleted_at`, the queries → `data.md` |
| `apps/web/src/app/(application)/<module>/`, `apps/web/src/features/<module>/` | Routes, screens, forms → `ui.md` |

## Project records

These records exist outside `docs/modules/` and stay current with every change:

| Record | Path | Rule |
|---|---|---|
| OpenAPI spec | `packages/contract/openapi/` (ADR 0032) | The spec replaces the Postman collection as the API record. One path file per module. Check: `bun run --cwd packages/contract gate`. A script that edits a file keeps its escape style; the diff holds only the intended lines (L044, L445). A `.min(1)` query rule answers 422: keep an empty query item out of examples (L188) |
| Postman collection (optional) | Under `apps/api/docs/`: `postman/<collection>.postman_collection.json`. HRIS has none | Pattern (no HRIS implementation yet). When a team asks for one, build it from `packages/contract/openapi.bundled.yaml`. Structure: root → module folder → feature folder → endpoint items. Template: `templates/postman-folder.json.tmpl`. The browser never calls the API (ADR 0033): a collection needs the `X-BFF-Secret` header and an access token from the auth module |
| QA report | `docs/qa/<YYYY-MM-DD>-<topic>.md` | Replaces the frontend UIT document for new work. Required when `docs/qa/README.md` says so: black box per AC, white box per BR, QA sign-off. Format: `docs/qa/README.md`. Otherwise the plan records `QA report: n/a — <reason>` |
| Frontend UIT document (legacy) | `docs/testing/<scope>-fe-uit.md` | History. Existing UIT documents stay; update one only when the plan of a running scope already names it |
| Global API docs | `apps/api/docs/CONVENTIONS.md`, `ERROR_HANDLING.md`, `AUTH.md`, `DATABASE.md` | Written once for the project: boundary casing (`snake_case` responses), ISO 8601 UTC dates, pagination `page` and `take` (max 100), the error envelope, the PASETO and BFF session flow, the ERD. Link to them; never copy them into a module folder |
| Legacy module docs | `apps/api/docs/application/<module>/<feature>/README.md`, `frontend-integration.md` | History. Read them as input when a module has no `docs/modules/` folder yet. Do not add new content there |

## Contract-ready gate

An endpoint is ready for the frontend when all of these are true:

1. The request and response schemas exist once in `packages/contract/openapi/`. The Go and
   TypeScript types are generated from it. No mirror exists.
2. A backend test sends a real request through the handler and asserts the response fields that
   the spec names. The parity test (`apps/api/internal/parity/routes_test.go`) runs every spec
   operation against the real handler.
3. `api.md` lists the endpoint, its permission, its success code, and its error cases.
4. `bun run --cwd packages/contract gate` passes.
5. A scope with UI has its QA report planned, or the plan records `QA report: n/a — <reason>`.

## When to update

| Change | Update |
|---|---|
| New module | Create the folder and the index line (`feature-design`) |
| New or changed business rule | `README.md` → Business rules and its `ACn` rows, and `flow.md` if it changes a flow |
| New attack path found in review or production | `README.md` → Abuse cases, and a test (T11) |
| Goose migration | `data.md` |
| Endpoint added, changed, or removed | `api.md`, the OpenAPI path file |
| Screen, route, form, or list filter | `ui.md` (Screen flow, Elements, Permission matrix of that screen), the QA report black box cases |
| Plan finished | Change `planned (...)` to `implemented` in the same branch |

The last task of every plan that changes a module updates its docs. The code review gate checks
that docs and code agree.

## Checklist before commit

- [ ] Every file in the folder is required by the table above.
- [ ] Every item has a status.
- [ ] No schema fields or column types are copied from code.
- [ ] Every permission key in `api.md` and `ui.md` exists in, or is planned for,
      `packages/contract/permissions.yaml`, with the form `<module>:<action>` or
      `<module>:<feature>:<action>`.
- [ ] Every `BRn` has at least one `ACn`, and every `ACn` names its `BRn`.
- [ ] With screens: `ui.md` has a Screen flow and an `Elements` table per new or touched
      screen (the Transition note above).
- [ ] With screens: the Permission matrix has no empty cell. The Consumer rule (rule 2)
      holds.
- [ ] With screens: every new or touched `ACn` in `README.md` names its screen or `-`.
- [ ] `SOP decisions` lists each choice with its rule ID.
- [ ] A module that touches money, balances, permissions, imports, exports, or scoped data has an
      `Abuse cases` table, and each row names its rule ID and test (T11).
- [ ] Design: the README `## Acceptance criteria` section records the QA scope. Either a report
      is needed (ACs for black box, BRs for white box), or `QA report: n/a — <reason>` where
      `docs/qa/README.md` allows it. `feature-plan` copies the scope into `Execution Context`.
- [ ] Finish (`branch-finish`): the OpenAPI path file matches the change. A required QA report
      has a result for every planned case and the QA sign-off. Otherwise the plan records
      `QA report: n/a — <reason>`.
- [ ] A module with new models has the `Normalization` table in `data.md`, and a `Reference check` when it used another schema.
- [ ] Links between files resolve.

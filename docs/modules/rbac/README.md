# RBAC — permission editor UX and hidden Divisions

Status: implemented (docs/plans/2026-10-26-open-issues-batch-2.md, Part A for hidden Divisions, §B for the editor)

Commit `40f88c54` (2026-12-21) imported these module docs without the earlier plans, benchmarks, or QA reports.

Owner modules: backend `apps/api/internal/modules/rbac/`, contract `packages/contract/permissions.yaml`, frontend `apps/web/src/features/rbac/`
Base path: `/api/app/rbac`
Plans: `2026-10-26-open-issues-batch-2`
Issues (earlier repository): #111 (editor), #114 (hidden Divisions). Legacy docs: `apps/api/docs/application/rbac/`.

## Purpose

An admin assigns permission keys to a Jabatan (Role). The editor had one checkbox per key,
hidden prerequisites, and no shortcut per feature. This change adds an access level
per feature and automatic prerequisite keys, so an admin builds a correct Jabatan without
knowing the key list.

## Problem and impact

Division name uniqueness (2026-12-21, branch `bugfix/division-name-unique`, tier Standard):
- Problem: the rule "a Division name is unique among its siblings" lives only in the service. Rule D13
  requires a database constraint too. A writer that skips the service check can store two sibling Divisions with one name.
- Who: the RBAC admin (`system:division:manage`), and every later code path that writes `divisions`.
- Outcome: the database refuses a duplicate sibling name, and the API answers 409 for it on every path, never 500.
- Success signal: AC8–AC11 pass; the 2026-12-21 backend audit gap D13 is closed.
- Non-goals: no change to the rule itself, to the slug rule, or to the screens.
- Affected: module `rbac` (Division create and update), `apps/api/migrations/`, the `divisions` table.

## Codebase findings

- Exists: the permission catalog `packages/contract/permissions.yaml`; each key has `group`,
  `level`, and `depends_on`. `bun run --cwd packages/contract generate` builds the Go and TS constants.
- Exists: the editor groups keys into ordered scopes (`apps/web/src/features/rbac/permission/permission-scopes.ts:16`),
  selection helpers (`apps/web/src/features/rbac/role/permission-selection.ts`), "Salin dari
  Jabatan" (`use.permission-editor.ts:77-92`, `copy-role-picker.tsx`), and a change summary
  (`permission-change-summary.tsx`).
- Exists: `PUT /rbac/roles/:id/permissions` replaces the full list; `assertPermissionsDelegable`
  refuses keys the actor does not hold (`role.service.ts:126-153`).
- Not found: an access level concept; a generic dependency map.
- Exists (2026-12-21): the sibling name check `assertSiblingNameFree` (`apps/api/internal/modules/rbac/service_division.go:153-166`,
  query `DivisionSiblingNameTaken` at `apps/api/internal/modules/rbac/queries.sql:54-61`). Create and update run it under
  the advisory lock `lockDivisionTree` (`service_division.go:181`, `:189`, `:230`, `:273`).
- Not found (2026-12-21): a database constraint for that rule. `apps/api/migrations/00001_hris_init.sql:165` has only
  `divisions_slug_key`.
- Exists (2026-12-21): create maps every unique violation to "Slug divisi sudah digunakan" (`service_division.go:203`);
  update maps none, so a unique violation there answers 500 (`service_division.go:286-288`).
- Exists (2026-12-21): writers outside the service: the seed (`apps/api/internal/seed/queries.sql:15`, it skips a name
  that exists, case-insensitive), `apps/api/internal/platform/db/dbtest/seed.go:37`, and six test fixtures. Probe
  2026-12-21: with the index of BR8 on the test template, the full `go test -race` suite passed (27 packages, exit 0).
- Data (2026-12-21): 0 duplicate sibling names in `hris_dev` and `hris_divname`. The data of the staging server is unknown.
- Practice: a unique index treats NULL values as distinct; `NULLS NOT DISTINCT` exists from PostgreSQL 15
  (https://www.postgresql.org/docs/current/indexes-unique.html). The repo supports PostgreSQL 14 or later (`AGENTS.md` →
  Local setup), so the root level needs an expression: `COALESCE(parent_id, '')`
  (https://www.postgresql.org/docs/current/indexes-expressional.html).
- Recommendation (2026-12-21): one goose migration with a unique expression index on `(COALESCE(parent_id, ''), lower(name))`;
  create and update map its unique violation, by constraint name, to the 409 of BR8.
- Recommendation: a pure dependency map in `@hris/shared` (data, tested against the registry), and
  access levels computed in the frontend from the scope keys. No endpoint or schema change.

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| RBAC admin | Edit the keys of a Jabatan with levels and automatic prerequisites | `system:role:manage` | Delegation rule: only keys the actor holds (`is_system` bypass) | implemented |

## Scope

In scope:
- Access level per scope: "Tidak ada", "Lihat", "Kelola", "Penuh", plus "Kustom" when the selection matches no level.
- Automatic prerequisite keys when a key is selected, with a notice of what was added.
- "Salin dari Jabatan" stays as it is (implemented).

Out of scope:
- Access matrix Jabatan × feature and "who can do X" (user decision 2026-10-26).
- A backend change to the save contract or the delegation rule.

## Business rules

| ID | Rule | Enforced in | Status |
|---|---|---|---|
| BR1 | Every registry key has exactly one level, written as data in the `level` field of `packages/contract/permissions.yaml` (no name heuristic at runtime). Default by the last key segment: `read` and `*-read` → "Lihat"; `create`, `update`, `write`, `*-write`, `order`, `adjust`, `import`, `upload`, `refresh`, `submit`, `receive` → "Kelola"; every other key → "Penuh". The data file lists each key with its level; a shared test checks that every registry key appears once and that each override from the default has a one-line reason. | shared map + FE | implemented |
| BR2 | Choosing a level selects every key of that level and of the lower levels in the scope, and clears the higher ones. "Tidak ada" clears the scope. | FE | implemented |
| BR3 | Selecting a key also selects its prerequisites, from the `depends_on` field of `packages/contract/permissions.yaml`. The map lists, per key, the keys it needs: the scope "Lihat" key when the scope has one (for example `system` has none, so `system:role:manage` needs nothing from it). The editor lists the added keys. | shared map + FE | implemented |
| BR4 | Clearing a key that another selected key needs also clears the dependents, after a confirm that lists them (user decision 2026-10-26). | FE | implemented |
| BR5 | A prerequisite the actor cannot delegate is shown as blocked; the backend still refuses the save (delegation). | FE (UX) + backend (authority) | implemented |
| BR6 | The level and dependency logic is UX only. The backend validates every key on save. | backend | implemented |
| BR7 | Removed 2026-12-22: HRIS has no scoped record keys. | – | removed |
| BR8 | A Division name is unique among the Divisions with the same parent, case-insensitive. A hidden Division counts. The root Divisions (no parent) are one sibling group. A duplicate answers 409 "Nama divisi sudah digunakan di induk yang sama". Source: `service_division.go:153-166`, rule D13. | backend service (under `lockDivisionTree`) + unique index | implemented (docs/plans/2026-12-21-division-name-unique.md) |

## Acceptance criteria

| ID | Given / when / then | Covered by |
|---|---|---|
| AC1 | Given a scope with read, write, and delete keys, when the admin picks "Kelola", then read and write are selected and delete is cleared. | logic test |
| AC2 | When the admin picks "Penuh", every key of the scope is selected; "Tidak ada" clears all. | logic test |
| AC3 | Given a custom selection, the scope shows "Kustom". | logic test |
| AC4 | When the admin selects `user:update`, the read key `user:read` is added and listed. | logic test |
| AC5 | Removed 2026-11-22: the rule applied only to a removed module. | – |
| AC6 | Every key in the dependency map exists in the registry, and the map has no cycle. | shared test |
| AC7 | Every registry key appears exactly once in the level map; every non-default level has a reason; a scope without a "Lihat" key adds no read prerequisite. | shared test |
| AC8 | Given the Division "Keuangan" under parent P, when an admin creates or renames a Division under P to "keuangan", then the API answers 409 "Nama divisi sudah digunakan di induk yang sama" and no row changes. | route test |
| AC9 | Given the root Division "Keuangan", when a writer that skips the service inserts the root Division "KEUANGAN", then the database refuses it with a unique violation of the BR8 index. | database test |
| AC10 | Given a sibling insert with the same name that commits while a create or an update waits on the index, when the write finishes, then it answers 409 with the BR8 message, not 500 and not the slug message. | route test (held insert) |
| AC11 | Given the Division "Keuangan" under P, when an admin creates "Keuangan" under another parent Q or at the root, then the API answers 201. | route test |

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Privilege escalation through auto-add | An admin without a prerequisite key selects a key; the editor auto-adds the prerequisite | The save is refused by delegation (403); nothing changes | BR5, S14 | existing delegation route test | implemented |
| AB2 | Duplicate through a parallel or unchecked write | Two writes of one sibling name commit at the same time, or a new code path skips `assertSiblingNameFree` | One write succeeds; the other answers 409 (BR8); the table never holds two sibling rows with one name | BR8, D13, D14 | AC9, AC10 | implemented |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| H01 | Level and prerequisites as explicit data per key in `packages/contract/permissions.yaml` | One source; deterministic for every key. No gate rejects a key without a `level` yet |
| H06 | No wire contract change | The save stays `PUT /roles/:id/permissions` with the full list |
| S14 | Delegation stays the backend authority | Auto-add is UX only |
| D13 | BR8 has a database constraint: the unique expression index `divisions_sibling_name_key` on `(COALESCE(parent_id, ''), lower(name))`, in goose migration `00002` (implemented, docs/plans/2026-12-21-division-name-unique.md). No `deleted_at` filter: a hidden Division counts | `NULLS NOT DISTINCT` needs PostgreSQL 15; the repo supports 14 or later |
| D14 | The service check stays under `lockDivisionTree`; create and update map a unique violation of `divisions_sibling_name_key` to the BR8 409 and of `divisions_slug_key` to the slug 409, by constraint name | A writer that skips the lock still gets 409, never 500 |
| D11 | The migration refuses a database that holds duplicate sibling names: it raises an error that names them and changes nothing (Q1) | No silent rename of data |

## Coverage

Division name uniqueness (2026-12-21):

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | `Problem and impact` |
| C2 | Actors, permissions, scope | Clear | `system:division:manage`, existing route guards (`apps/api/internal/modules/rbac/routes.go`) |
| C3 | Scope and non-goals | Clear | `Problem and impact` |
| C4 | Rules and examples | Clear | BR8, AC8–AC11 |
| C5 | Data, lifecycle, delete strategy | Clear | Hidden Divisions count (BR8). Existing duplicates stop the migration (Q1) |
| C6 | States and transitions | N/A | No state change; hide and show stay as they are |
| C7 | UX flow and list mode | N/A | No screen change; the 409 message exists |
| C8 | Edge, failure, and abuse cases | Clear | AC10, AB2 |
| C9 | Integrations and background work | N/A | No job or integration |
| C10 | Non-functional, privacy, compliance | Clear | No personal data; the index build is one statement on a small table |
| C11 | Impact on modules and the contract | Clear | `rbac` only; the contract already lists 409 for Division create and update (checked in the plan) |
| C12 | Terminology | Clear | Division, Divisi induk (`docs/product-context.md`) |
| C13 | Completion signal | Clear | AC8–AC11 as automated tests |

## Clarifications

### Session 2026-12-21

- Q1 (C5): What does the migration do when a database already holds two sibling Divisions with one name? → It fails with a clear message that names the duplicates. An admin renames them, then runs the migration again. No data changes silently (user, 2026-12-21).

## Ready

Ready: 2026-12-21, user (division name uniqueness)

## Delta: division and position import

Status: `implemented` ([`2026-12-23-master-data-import`](../../plans/2026-12-23-master-data-import.md); built and integrated at O7, QA deferred). Tier Full. Shared rules (file, queue, loader, template, limits, the shared platform): `settings` [BR41–BR59](../settings/README.md). This delta holds what is special to divisions and positions. The user answered MQ1 (`parent_path`) and MQ3 (entry in Struktur Organisasi).

Problem and impact: an administrator builds the division tree and the position list one record at a time in Struktur Organisasi. Outcome: one CSV file per list creates many records with the same checks as the manual form. Non-goals: import of Jabatan (Role, the pair division + position with permission keys): a bulk grant of keys is a privilege path and stays manual (S14, `rbac` BR5); a move, rename, hide, or delete by import; an order of existing positions.

Codebase findings: `CreateDivision` takes `lockDivisionTree`, checks the visible parent, the sibling name (a hidden sibling counts), and makes the slug (`service_division.go:180-216`). `CreatePosition` takes `lockPositionOrder`, checks the name without regard to case (`PositionNameTaken`, `queries.sql:148-153`), and sets `rank` to the highest non-system rank plus 1 (`service_position.go:59-94`). `lockDivisionTree` and `lockPositionOrder` are existing namespaces (`helpers.go:18-19`). Names are 1–100 characters and the API trims them (`EntityName`). The system Division and the system positions cannot be made by import: the import creates no `is_system` row.

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR9 | A division row has `name` (required) and `parent_path` (optional, the path of names of the parent, for example `Operasi > Gudang`; segments split at `>` and trimmed; an empty cell means a root division). The path is resolved from the visible divisions: the first segment is a root division, each next segment a child of the previous. A path that does not resolve, or that names a hidden division, is a row error. A name that holds `>` cannot be named as a parent path and gives a row error when used as one. The parent may be a division that an earlier row of the same file creates. | BR8; `assertParentVisible`; MQ1 | service | planned |
| BR10 | Divisions and positions have no mode. A division name is unique per parent, and the root divisions are one group (BR8). A division whose name already exists under the same parent in `parent_path` (a hidden sibling counts) is `skipped`, not an error, and it is not made visible. The same name under another parent is a new record. A position whose name exists (without regard to case) is `skipped`. A new row creates the record with the same checks, lock, slug, and (positions) rank as the manual create. | settings BR45; BR8 | service | planned |
| BR11 | A position row has `name` (required) and `is_cross_division` (optional: `ya` or `tidak`, also `true` or `false`; empty means `tidak`). New positions get ranks in file order after the highest non-system rank. The import changes no rank of an existing position. | `CreatePosition`; settings BR46 | service | planned |
| BR12 | The job writes divisions in order of depth, so a parent comes before its children. A cycle inside the file (A under B and B under A, both new) is a preview error on both rows. The import needs `system:division:manage` for divisions and `system:position:manage` for positions (settings BR53, MQ2), and on every import route also `company:access:all` (`x-permission-also`, ADR 0035, user decision 2026-12-23): the import never allows what the manual form of a division or position refuses, because a change of the structure affects every company. It writes no Jabatan and never touches `roles`. A new position has no Jabatan until an administrator makes one. | settings BR49–BR53; S14 | service + `RequirePerm` | planned |

Acceptance criteria:

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC12 | BR9 | Given the file rows `Operasi,` and `Gudang,Operasi`, when the import runs, then `Operasi` is a root division and `Gudang` is its child, also when the child row comes first in the file. | `/settings/import/divisions` | service test |
| AC13 | BR9 | Given `parent_path` `Operasi > Tidak Ada`, then the row has an error. Given a hidden division `Lama`, then `parent_path` `Lama` gives an error. | `/settings/import/divisions` | service test |
| AC14 | BR10 | Given root division `Keuangan` exists (also when hidden) and root division `Operasi` exists, when a file has the row `keuangan` with an empty `parent_path` and the row `Keuangan` with `parent_path` `Operasi`, then row 1 is `skipped` (same parent group: root) and row 2 is created (another parent). The hidden division stays hidden. | `/settings/import/divisions` | service test |
| AC15 | BR10, BR11 | Given position `Manajer` exists, when a file has `manajer` and `Staf`, then `manajer` is skipped and `Staf` is created with the next rank. Given `is_cross_division` `mungkin`, then the row has an error. | `/settings/import/positions` | service test |
| AC16 | BR12 | Given a file where A is under B and B is under A, then both rows have an error and nothing is written. | `/settings/import/divisions` | service test |
| AC17 | BR12 | Given an account with `system:division:manage` only, when it calls the position import routes, then each reply is 403. Given an account with a manage key but without `company:access:all`, when it calls each of the eight import routes of its list, then each reply is 403. A division or position import creates no row in `roles`. | – | route test |

QA scope: black box AC12–AC17 and the shared cases of `settings` AC62–AC88; white box BR9–BR12.

Abuse cases: AB3 | Jabatan by import | A file or column that tries to create a Jabatan or to give permission keys | No such list or column; header check answers 400 | BR12, `settings` BR41 | AC17 | planned. AB4 | Tree race | An import and a manual create write the same sibling name in parallel | The same lock `lockDivisionTree` serializes both; the loser is `skipped` or answers 409 in the manual path (BR8) | BR10 | AC14 | planned.

## Delta: name tidy-up (implemented, job `name-tidy-up`, rules in [`employee`](../employee/README.md) → Name tidy-up delta)

| Item | Change |
|---|---|
| Position create and update | The service tidies `name` (BR70, BR74) before `PositionNameTaken` and before the slug. The response holds the tidy name. The 409 `Nama posisi sudah digunakan` compares the tidy name. The slug never changes on an update (the existing rule) |
| Shared create | `rbacadmin.CreatePosition` takes a name that its caller has already tidied; the function does not read Settings (A08). The employee import (BR50) and the RBAC service both call it with a tidy name |
| Data Master import of positions | The cache of the preview keeps the typed name in `importRow.Cells["name"]`, as today. `reviewPositions` reads the rules once and tidies the name only to build the key of the `KEY_EXISTS` and duplicate checks (the match key of BR72, built from the tidy result and compared with the same Go function for the cache duplicates and the stored names; a rule change moves only letter case, which the key ignores, so the key is the same under any valid rules). `writePositionChunk` receives the rules that the job read at its start, tidies the cached typed name, builds the key again from that result, re-checks it, and writes the tidy name. The name check of every position write path (create, rename, `rbacadmin.CreatePosition`, the job) runs inside the `POSITION_ORDER` lock and compares the match key of the tidy result of each stored name with the key of the proposed tidy name (employee README BR74, AC182): a stored `Staff  A` (two spaces) blocks a new `Staff A` with 409, which SQL `lower` alone would not. The database check `PositionNameTaken` (SQL `lower`) stays as an additional guard. So a change of `short_capitals_max_letters` between the preview and the job (for example 3 to 4: `Budi BPJS` is stored as `Budi BPJS`, not `Budi Bpjs`) applies at the job (employee README AC164, AC181; `employee/flow.md` → Name tidy-up, ASSUMPTION A6) |
| Divisions | Not tidied (user answer Q1). The `divisions_sibling_name_key` index and the division import do not change |
| Constructor | `rbac.NewService` receives `*hrsettings.Policy` (D4) |
| Tests | AC162, AC163, AC164, AC177, AC181 of the employee README |

## Open questions

- Import (2026-12-23): none. MQ1–MQ5 are answered (see the [`settings` README](../settings/README.md) → Clarifications).
- None open. BR4 decided by the user on 2026-10-26: clear the dependents after a confirm.

## Delta: company access scope (discovery 2026-12-22, branch `feature/company-access-scope`, tier Full)

Shared discovery (problem, weak points, findings, coverage, Clarifications Q1–Q5, ASSUMPTION A1–A4):
[`user`](../user/README.md). This section holds the rules and examples of `rbac`. ADR:
[0035](../../architecture/0035-company-access-scope.md). Prefix `BR-R` and `AC-R` so the three modules do not collide.
Design (2026-12-22): [api.md](api.md) and [ui.md](ui.md) (each has a "Delta: company access scope" section). No new table, so
`rbac` has no `data.md` change; the queries that change are listed in [`user` data](../user/data.md). Status of every item: implemented (docs/plans/2026-12-22-company-access-scope.md).
Setup names: companies A and B; `hr-a` scope {A}; `group` holds `company:access:all`; accounts `u-a`, `u-b`, `u-none`, `dev`.

### Business rules (company access scope)

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR-R1 | The company access list of an account stays managed by `PUT /rbac/accounts/{id}/companies` with `system:account:assign`. A non-all actor changes only links inside its scope. The S2-F2 rule, the protected-target rule, and the idempotency key stay. This job adds no new manager. | ADR 0035 point 2; `service_account_companies.go:99-210` | service (exists) | implemented |
| BR-R2 | `GET /rbac/accounts` applies the account rule of `user` BR1: a non-all actor sees only accounts whose list touches its scope, never an account with an empty list, the all-companies key, a system or developer position. `total` counts visible rows. A hidden id answers 404 on the company routes. `company_count` counts only companies inside the scope of the actor (design D-1); for an actor with the all-companies scope it counts every company of the account. | Q1; `user` BR1, BR2; ADR 0035 point 5 | query + service | implemented |
| BR-R3 | Division, position, and role lists and details stay global. The `account_count` of a role, the account counts of the division tree, and the count in a delete message show only accounts inside the scope of a non-all actor. | Q3; ADR 0035 point 6 | query | implemented |
| BR-R4 | A create, change, visibility change, order change, or delete of a division, position, or role, and a change of the permission keys of a role, needs `company:access:all` on top of the `system:*:manage` key. A holder of the manage key without the all-companies key answers 403. `PATCH /rbac/accounts/{id}/role` keeps `system:account:assign` and the account scope of BR-R2, because it changes one account. | Q3; Settings BR27 (global value needs the all-companies key) | service | implemented |
| BR-R5 | A guard that blocks a delete because accounts use a Jabatan counts every account, not only the visible ones. BR-R4 means the deleting actor holds the all-companies scope, so the count and the guard agree. | D13 | service | implemented |
| BR-R6 | The company options in `GET /rbac/accounts/{id}/companies` and the list stay limited to the scope of the actor (exists). The read of a divisions, positions, or roles list for a holder of any RBAC read key is unchanged. | ADR 0035 point 5; `service_account_companies.go:81-110` | service (exists) | implemented |

### Acceptance criteria (company access scope)

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC-R1 | BR-R1 | Given `hr-a`, when it replaces the list of `u-a` with {A, B}, then 404 and the list stays; with {A}, then 200 | `/settings` → Jabatan → Akun | route test (exists; keep) |
| AC-R2 | BR-R2 | Given `hr-a`, when it calls `GET /rbac/accounts`, then `u-a` appears; `u-b`, `u-none`, `dev` are absent and `total` counts only the visible rows | `/settings` → Jabatan → Akun | service test |
| AC-R10 | BR-R2 | Given an account `u-ab` with list {A, B}, when `hr-a` (scope {A}) calls `GET /rbac/accounts`, then the row of `u-ab` has `company_count` 1; when `group` (all-companies scope) calls it, then the row has `company_count` 2 | `/settings` → Jabatan → Akun | service test |
| AC-R3 | BR-R2 | Given `hr-a`, when it calls `GET /rbac/accounts/{u-b}/companies` and `PUT` for `u-b`, then each answers 404, equal to an unknown id | - | route test |
| AC-R4 | BR-R3 | Given a role with 3 accounts: `u-a`, `u-b`, `u-none`, when `hr-a` lists roles, then `account_count` is 1; when `group` lists, then 3 | `/settings` → Jabatan | service test |
| AC-R5 | BR-R4 | Given `hr-a` holds `system:role:manage` and not the all-companies key, when it sends `PUT /rbac/roles/{id}/permissions`, then 403 and the keys stay; given `group`, then 200 | `/settings` → Jabatan | route test |
| AC-R6 | BR-R4 | Given `hr-a` holds `system:position:manage` and `system:division:manage` without the all-key, when it creates, renames, or deletes a position and a division, then each answers 403 | - | route test (one case per route) |
| AC-R7 | BR-R4 | Given `hr-a` holds `system:account:assign`, when it assigns an assignable Jabatan to `u-a`, then 200 as today | `/settings` → Jabatan → Akun | route test |
| AC-R8 | BR-R5 | Given a Jabatan used by `u-b` only, when `group` deletes it, then the answer is the "in use" conflict; the count in the message is 1 | - | service test |
| AC-R9 | BR-R2 | Given no token, the account routes answer 401; given a token without `system:account:assign`, 403 | - | route test |

QA scope: black box AC-R1–AC-R10; white box BR-R1–BR-R6. `feature-plan` copies this line into `Execution Context`.

### Abuse cases (company access scope)

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB-R1 | Count oracle | `hr-a` reads `account_count` to learn how many accounts company B has | The count holds in-scope accounts only | BR-R3 | AC-R4 | implemented |
| AB-R2 | Global role edit | A company administrator adds a key to a Jabatan that company B uses | 403 without the all-companies key | BR-R4 | AC-R5 | implemented |
| AB-R3 | Developer listing | A holder of `system:account:assign` lists developer accounts | Absent for a non-system actor | BR-R2 | AC-R2 | implemented |
| AB-R4 | Self grant | `hr-a` adds company B to its own list | 404 (outside the scope), as today | BR-R1 | AC-R1 | implemented |

### Clarifications and Ready

Q3 → A: see [`user` → Clarifications](../user/README.md#clarifications) (user, 2026-12-22).
Ready: 2026-12-22, user (see [`user` → Ready](../user/README.md#ready)).

### SOP decisions (company access scope)

| Rule | Decision | Reason |
|---|---|---|
| S05 | A Jabatan is global data: reads stay open to the RBAC read keys, counts narrow to the scope, writes need `company:access:all` too | Q3; ADR 0035 point 6 |
| S01 | The second guard reuses `middleware.RequirePerm` after the manage key; no new middleware | `api.md` |
| H06 | No schema change; a behavior change for a manage-key holder without the all-key | `api.md` → Contract changes |
| DS-O03 | The write controls are hidden from an actor that can never use them | `ui.md` |
| D13 | The in-use check of a Jabatan counts every account (BR-R5) | BR-R5 |

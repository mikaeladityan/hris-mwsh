# Settings — Data

Source of truth after migration: the goose files in `apps/api/migrations/`, the sqlc queries in
`apps/api/internal/modules/settings/queries.sql`, and the platform queries in
`apps/api/internal/platform/db/queries.sql` (reader, company scope, notification insert; ADR 0036).
This file shows the tables and the decisions, not every column type. Every item is
`implemented (`docs/plans/2026-12-22-settings.md`)`.

Ids are `TEXT` from `gen_random_uuid()::text`, as in the existing tables
(`apps/api/internal/modules/rbac/queries.sql:67-68`). Times are `TIMESTAMPTZ(3)`. Effective dates are `DATE`.
The migration adds `CREATE EXTENSION IF NOT EXISTS btree_gist` for the exclusion constraints.

Columns every table gets (`backend-database` step 2–5): `created_at` with a default; `updated_at` that
every update sets; `updated_by` (the actor's email, S10) on the master data tables `companies`,
`locations`, and `reference_list_items`. Every FK column has an index (D02).

## Model

```mermaid
erDiagram
    COMPANIES ||--o{ LOCATIONS : has
    COMPANIES ||--o{ ACCOUNT_COMPANIES : "granted in"
    ACCOUNTS ||--o{ ACCOUNT_COMPANIES : holds
    REFERENCE_LIST_KINDS ||--o{ REFERENCE_LIST_ITEMS : contains
    REFERENCE_LIST_ITEMS ||--o{ LOCATIONS : "location type"
    SETTINGS_PARAMETERS ||--o{ SETTINGS_PARAMETER_VERSIONS : has
    COMPANIES ||--o{ SETTINGS_PARAMETER_VERSIONS : "scope"
    LOCATIONS ||--o{ SETTINGS_PARAMETER_VERSIONS : "scope"
    DIVISIONS ||--o{ SETTINGS_PARAMETER_VERSIONS : "scope"
    POSITIONS ||--o{ SETTINGS_PARAMETER_VERSIONS : "scope"
    REFERENCE_LIST_ITEMS ||--o{ SETTINGS_PARAMETER_VERSIONS : "employee type scope"
    WORKFLOW_PROCESSES ||--o{ WORKFLOW_VERSIONS : has
    WORKFLOW_VERSIONS ||--|{ WORKFLOW_STEPS : lists
    TEMPLATES ||--o{ TEMPLATE_VERSIONS : has
    WORKFLOW_VERSIONS ||--o{ SETTINGS_CHANGES : "used at submit"
    SETTINGS_CHANGES ||--|{ SETTINGS_CHANGE_STEPS : "copied steps"
    SETTINGS_CHANGES ||--o{ SETTINGS_HISTORY : "decided into"
    SETTINGS_PARAMETER_VERSIONS {
        text id PK
        text parameter_key FK
        enum scope_level
        text company_id FK
        text location_id FK
        text division_id FK
        text position_id FK
        text employee_type_id FK
        text scope_key "generated"
        jsonb value
        date effective_from
        date effective_to
        timestamptz cancelled_at
    }
    SETTINGS_CHANGES {
        text id PK
        enum target_type
        text target_key
        enum action
        enum status
        int current_step
        jsonb payload
        jsonb impact
    }
```

## Tables

| Table | Purpose | Key constraints | Indexes | Status |
|---|---|---|---|---|
| `companies` | Legal entities (ADR 0035) | `UNIQUE (code)`; `CHECK code ~ '^[A-Z0-9_-]{1,20}$'`; `legal_name` 1–200 chars | PK; trigram on `legal_name` for search | implemented |
| `account_companies` | Company access list per account (owner module `rbac`, ADR 0035) | PK `(account_id, company_id)`; FK `account_id` → `accounts` ON DELETE CASCADE; FK `company_id` → `companies` RESTRICT | `(company_id)` | implemented |
| `reference_list_kinds` | List kinds a module registers: `location_type`, `employee_type` in this job | PK `kind`; `CHECK kind ~ '^[a-z][a-z0-9_]{1,49}$'` | PK | implemented |
| `reference_list_items` | Items of a list kind (BR30) | `UNIQUE (kind, code)`; `UNIQUE (kind, id)` for the composite FKs; `sort_order` 0–9999 | `(kind, active, sort_order)` | implemented |
| `locations` | Work places (BR29) | `UNIQUE (company_id, code)`; FK `company_id` RESTRICT; composite FK `(location_type_kind, location_type_id)` → `reference_list_items (kind, id)` with `CHECK location_type_kind = 'location_type'`; `time_zone` NOT NULL, `CHECK time_zone ~ '^[A-Za-z_]+(/[A-Za-z0-9_+-]+)+$'` | `(company_id, active)` | implemented |
| `settings_parameters` | Catalog (BR1). Written only by the catalog sync (ADR 0036) | PK `key`; `CHECK key ~ '^[a-z][a-z0-9_]*(\.[a-z0-9_]+)+$'`; `cardinality(scope_levels) >= 1`; `value_schema` NOT NULL | PK | implemented |
| `settings_parameter_versions` | Versions of a value at one scope (BR8, BR10–BR12) | One scope column set per level: `CHECK` that exactly the column of `scope_level` is not null (all null for `global`); real FKs RESTRICT to `companies`, `locations`, `divisions`, `positions`, and `reference_list_items` (`employee_type` kind, composite FK); generated `scope_key`; `CHECK effective_to IS NULL OR effective_to > effective_from`; `EXCLUDE USING gist (parameter_key WITH =, scope_key WITH =, daterange(effective_from, effective_to, '[)') WITH &&) WHERE (cancelled_at IS NULL)` | `(parameter_key, scope_key, effective_from)`; `(division_id)`, `(position_id)`, `(location_id)`, `(company_id)`, `(employee_type_id)` for the FK checks | implemented |
| `workflow_processes` | Processes that use a workflow; seeded (ADR 0036). First: `settings.change_approval` | PK `key`; `approver_permissions TEXT[]` and `conditions TEXT[]` | PK | implemented |
| `workflow_versions` | Versions of a workflow, for one company or all companies (BR21, BR22, D8) | FK `process_key`; `company_id` NULL (all companies) or FK RESTRICT; generated `company_key` (`coalesce(company_id, '*')`); `CHECK effective_to > effective_from`; `EXCLUDE USING gist (process_key WITH =, company_key WITH =, daterange(...) WITH &&) WHERE (cancelled_at IS NULL)` | `(process_key, company_key, effective_from)`; `(company_id)` | implemented |
| `workflow_steps` | Ordered steps of a version | PK `(version_id, step_order)`; `step_order` 1–10; `time_limit_hours` 1–720; `approver_permission` and `escalation_permission` NOT NULL | PK | implemented |
| `templates` | Template keys with kind and allowed placeholders; seeded | PK `key`; `kind` enum; `allowed_placeholders TEXT[]` | PK | implemented |
| `template_versions` | Versions of a template text (BR24) | FK `template_key`; `title` 1–200 chars; `body` 1–2000 chars; same date checks and `EXCLUDE` as above | `(template_key, effective_from)` | implemented |
| `settings_changes` | Pending changes and their outcome (BR14–BR18) | `status` enum; `CHECK (status = 'pending') = (decided_at IS NULL)`; FK `workflow_version_id` RESTRICT; `reason` 1–500 chars; partial unique index `(target_type, target_key, scope_key) WHERE status = 'pending'` | `(status, submitted_at)`, `(maker_id, submitted_at)` | implemented |
| `settings_change_steps` | Steps copied from the workflow version at submit (BR22) | PK `(change_id, step_order)`; `maker_id` copied from the change; `CHECK decided_by IS NULL OR decided_by <> maker_id` (BR15); `status` enum | `(status, due_at) WHERE status = 'waiting'` for the escalation job | implemented |
| `settings_history` | Append-only change history (BR19, BR20, BR37) | `reason` NOT NULL; `actor_email` NULL except during act-as, where it holds the real actor (act-as BR12); trigger `settings_history_append_only` raises on `UPDATE` and `DELETE`; `CHECK checker_id IS NULL OR checker_id <> maker_id` | `(target_type, target_key, created_at DESC)` | implemented |
| `settings_requests` | Idempotency of Settings writes (S11, AB7) | PK `(account_id, idempotency_key)`; `request_hash BYTEA` NOT NULL; `result_type`, `result_id` NOT NULL | PK | implemented |
| `settings_revision` | One row: a counter that every version write and every division tree change raises (BR34, D10) | PK `id` with `CHECK id = 1`; `revision BIGINT` NOT NULL | PK | implemented |

`employee_id` on `settings_parameter_versions` comes with the Employee record module. Until then the
`CHECK` refuses `scope_level = 'employee'`, so the catalog may list the level but no version can use it.

## Enums

| Database enum | Spec enum (`packages/contract/openapi/components/settings.yaml`) | Values | Status |
|---|---|---|---|
| `settings_scope_level` | `SettingsScopeLevel` | `global`, `company`, `location`, `division`, `position`, `employee_type`, `employee` | implemented |
| `settings_value_type` | `SettingsValueType` | `integer`, `decimal`, `boolean`, `text`, `enum`, `object` | implemented |
| `settings_target_type` | `SettingsTargetType` | `parameter`, `workflow`, `template` | implemented |
| `settings_change_action` | `SettingsChangeAction` | `create`, `correct`, `cancel` | implemented |
| `settings_change_status` | `SettingsChangeStatus` | `pending`, `approved`, `rejected`, `expired` | implemented |
| `settings_step_status` | `SettingsStepStatus` | `waiting`, `approved`, `rejected`, `skipped` | implemented |
| `template_kind` | `TemplateKind` | `notification` | implemented |

The version status that the screens show (Terjadwal, Berlaku, Berakhir, Dibatalkan) is derived from
`cancelled_at` and the dates against the business date. It is not stored, so it cannot go stale.

## Queries

| Query (sqlc name) | Used by | Notes (lock, join, page) | Status |
|---|---|---|---|
| `ReadSettingsRevision` | `platform/settings` reader, before each cached read | One PK row (D10) | implemented |
| `ListSettingVersions`, `ListSettingDivisions` | `platform/settings` reader, on a new revision | Two statements load every version and the division tree into the reader cache; the reader resolves BR5 and BR6 in memory (`apps/api/internal/platform/settings/reader.go`). The cache holds until `ReadSettingsRevision` changes | implemented |
| `ReadCompanyScope` | `platform/rbac` | Holds `company:access:all` (from the caller) or the `account_companies` ids of the account (ADR 0035) | implemented |
| `InsertNotification` | `platform/notify` | Inside the caller's transaction | implemented |
| `LockParameterScope` | version create, correct, cancel | `pg_advisory_xact_lock` on hash of `(parameter_key, scope_key)` before the check-then-act of BR10–BR12 (D14) | implemented |
| `CloseOpenVersion` | version create | Sets `effective_to` of the open-ended version at the same scope (BR10) in the same transaction | implemented |
| `DecideChangeStep` | approve, reject | `UPDATE settings_change_steps … WHERE change_id = $1 AND step_order = $2 AND status = 'waiting'`; 0 rows → 409 (BR17, D12) | implemented |
| `ListChanges` | approvals worklist | Filters `status`, `assigned_to_me`, `made_by_me`; company scope join; page and take with tie-break `id` (D10) | implemented |
| `ListDueSteps` | escalation job | `status = 'waiting' AND due_at <= now() AND escalated_at IS NULL` | implemented |
| `CountAccountsInScope` | impact preview | Accounts whose Jabatan sits in the division and its descendants, or holds the position (BR33) | implemented |
| `MaxLocalToday` | BR9 check | `max((now() AT TIME ZONE time_zone)::date)` over active locations; the environment zone when none (`flow.md`) | implemented |

## Normalization

| Table | Determinants | Check | Form |
|---|---|---|---|
| `settings_parameter_versions` | `id` | `scope_key` is generated from the scope columns, so it cannot disagree with them. The company of a location is read by join, not copied | BCNF |
| `settings_changes` | `id` | `payload` holds the proposed value, steps, or text until approval; `impact` is a snapshot at submit, stored so the checker sees what the maker saw (BR33) | BCNF except the two snapshots, kept by design |
| `settings_change_steps` | `(change_id, step_order)` | `maker_id` is copied from the change so a `CHECK` can enforce BR15 on the row | BCNF except `maker_id`, kept for the constraint |
| `settings_history` | `id` | Snapshots of old and new value, scope label, and the maker and checker emails: history must not change when the source rows change (NIST AU-9) | snapshot by design |
| `locations` | `id`; `(company_id, code)` | `location_type_kind` is constant, kept for the composite FK | BCNF |

## Delete strategy (D11)

| Table | Strategy | Archive / retention | Reason |
|---|---|---|---|
| `companies`, `locations`, `reference_list_items` | status (`active`); hard delete only when no row references it (FK RESTRICT → 409) | none | BR31 |
| `account_companies` | hard | none; the activity log records each change | An access link has no history value of its own |
| `settings_parameters`, `workflow_processes`, `templates`, `reference_list_kinds` | never through the API; the catalog sync refuses to drop a key with rows | none | BR2 |
| `settings_parameter_versions`, `workflow_versions`, `template_versions` | never; a cancel sets `cancelled_at` on a future version | none | BR11, BR12, history |
| `settings_changes`, `settings_change_steps` | never | none | Audit (BR19) |
| `settings_history` | never; a trigger refuses `UPDATE` and `DELETE` | none in this job | BR20, NIST AU-9 |
| `settings_revision` | never; one row | none | Cache freshness |
| `settings_requests` | never in this job | none; low volume (administrator writes only) | S11 replay window |

## Data rules

- Every write of `settings_parameter_versions` raises `settings_revision` in the same transaction. A trigger on
  `divisions` raises it on `INSERT`, on `DELETE`, and on an `UPDATE` of `parent_id` or `deleted_at` (the only
  columns the cached parent map holds), so a cached ancestor chain never goes stale (BR34, AC51).
- No two versions of one key at one scope overlap (BR8): the `EXCLUDE` constraint. It skips cancelled
  rows, because a cancelled version never applies; the reader ignores them too (`cancelled_at IS NULL`).
- Every writer of `settings_parameter_versions` (create, correct, cancel, approval) takes
  `LockParameterScope` first in its transaction (D14). A violation of the `EXCLUDE` constraint that still
  happens maps to 409 `CONFLICT`. The same holds for the workflow and template version tables, with a
  lock on the process key or the template key.
- A version names the scope column of its level only; a global version names none: `CHECK`.
- A step decision is never made by the maker (BR15): `CHECK` on `settings_change_steps`.
- One step gets one decision (BR17): the conditional `UPDATE` of `DecideChangeStep`.
- One pending change per target and scope at a time: partial unique index; a second submit gets 409.
- The history table is append-only (BR20): trigger.
- A master data item in use cannot be deleted (BR31): FK RESTRICT; the service maps the violation to 409.
- A location type item is of kind `location_type`, and an employee type scope is of kind `employee_type`: composite FKs with a constant kind column.
- A replayed write returns the first result; the same key with another body gets 409 (S11): `settings_requests` in the same transaction as the effect.

## Delta: Data Master import

Status: `planned` ([plan](../../plans/2026-12-23-master-data-import.md)). No new table and no column. The run state, the valid rows (payload), and the result live in the platform table `import_runs` (platform migration 00029; see `data.md` of `import-platform` on `feature/csv-import-platform`). Retention: a preview 30 minutes, a finished run 7 days.

Inspected: `companies`, `locations`, `reference_list_items` (`apps/api/migrations/00003_settings.sql:21-110`). Their keys fit the import: `companies_code_key`, `locations_company_id_code_key`, `reference_list_items_kind_code_key`. Each key makes `ON CONFLICT` possible, so D03 needs no check-then-act.

| Item | Delta |
|---|---|
| Parameter `master_data.import.max_rows` | Integer 1 to 5,000, seed 1,000, global scope only, not sensitive, no approval flow. Registered in `apps/api/internal/platform/hrsettings/hrsettings.go` (BR43) |
| Delete strategy | Unchanged (D11, BR31). The import deletes and deactivates nothing (BR47) |

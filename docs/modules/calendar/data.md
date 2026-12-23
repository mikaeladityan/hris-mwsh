# Calendar — Data

Every table is `planned`. Migrations are goose files in `apps/api/migrations/`; the plan names the numbers. Rules: [README](README.md). API: [api.md](api.md).
Old rows: every new column has a default or is nullable, so a migration needs no backfill. The new tables have no old rows.

## Types in the migration

The tables below are written in `apps/api/migrations/00015_calendar.sql`. The file follows the types of the existing schema (`00003`, `00006`), which differ from the Type column of the tables:

- Every `bigint identity` id and every `bigint` foreign key or account id is `TEXT` with the default `gen_random_uuid()::text`. The wire type is a GUID.
- Client text is `VARCHAR(n)` with the length check of the table. `text` that has no length stays a short `VARCHAR`, for example `approver_permission` `VARCHAR(100)`.
- `idempotency_key` is `VARCHAR(64)` and `request_hash` is `BYTEA`, the same as `settings_requests`.
- `employee_type_ids` and `scope_key` hold employee type ids as `TEXT`.
- Timestamps are `TIMESTAMPTZ(3)`. `updated_at` has no database default; the query sets it.
- The enum type of the run status is `calendar_run_status`, and the other enum types are `calendar_effect`, `calendar_entry_status`, `calendar_entry_origin`, `calendar_change_status`, `calendar_change_origin`, `calendar_change_action`, `calendar_step_status`, `calendar_source_trigger`, `calendar_source_kind`, and `calendar_source_day_kind`.
- `calendar_source_run_years` has the check `year BETWEEN 2000 AND 2100`. `calendar_source_runs` has the checks `finished_at` set for `SUCCEEDED`, `FAILED`, and `SKIPPED`, `error_code` set for `FAILED`, and four counts of 0 or more.
- `calendar_entries` has the unique key `(id, calendar_id, entry_date)` that the composite foreign key of `calendar_entry_scopes` uses.
- `locations` gets the additive constraint `locations_id_company_id_key UNIQUE (id, company_id)` (plan N1).
- The migration needs a database role that may run `CREATE EXTENSION btree_gist` (the `IF NOT EXISTS` form).

## Entity overview

```mermaid
erDiagram
  companies ||--o{ calendars : owns
  calendars ||--o{ calendar_entries : has
  calendar_entries ||--o{ calendar_entry_scopes : scopes
  calendars ||--o{ calendar_location_assignments : links
  locations ||--o{ calendar_location_assignments : uses
  calendars ||--o{ calendar_changes : receives
  calendar_changes ||--o{ calendar_change_items : holds
  calendar_changes ||--o{ calendar_change_steps : decides
  calendar_source_runs ||--o{ calendar_source_days : fetched
  calendar_source_runs ||--o{ calendar_changes : proposes
```

## Tables

### `calendars`

| Column | Type | Constraint |
|---|---|---|
| `id` | bigint identity | primary key |
| `company_id` | bigint | not null, foreign key `companies`, restrict |
| `name` | text | not null, check length 1 to 100 |
| `is_default` | boolean | not null, default false |
| `follows_source` | boolean | not null, default false (BR32) |
| `active` | boolean | not null, default true |
| `created_at`, `updated_at` | timestamptz | not null, default now |

Constraints: `UNIQUE (id, company_id)` for composite foreign keys; unique index on `(company_id, lower(name))` (BR1); partial unique index on `(company_id) WHERE is_default` (BR19). Delete strategy: no delete; `active` is the soft flag (D11).

### `calendar_entries`

| Column | Type | Constraint |
|---|---|---|
| `id` | bigint identity | primary key |
| `calendar_id` | bigint | not null, foreign key `calendars`, restrict |
| `entry_date` | date | not null |
| `effect` | enum `calendar_effect` (`OFF`, `WORK`, `HALF`) | not null (BR28) |
| `work_from`, `work_until` | time | nullable |
| `day_type_kind` | text | not null, default `day_type`, check `= 'day_type'` |
| `day_type_id` | bigint | not null |
| `name` | text | not null, check length 1 to 100 |
| `status` | enum `calendar_entry_status` (`LIVE`, `CANCELLED`) | not null, default `LIVE` |
| `origin` | enum `calendar_entry_origin` (`SOURCE`, `MANUAL`) | not null |
| `source_date`, `source_name`, `source_day_kind` | date, text, text | nullable copies of the source row (BR26); not a foreign key |
| `moved_from_entry_id` | bigint | nullable, foreign key `calendar_entries` |
| `replaces_entry_id` | bigint | nullable, foreign key `calendar_entries` |
| `created_by_change_id` | bigint | not null, foreign key `calendar_changes` |
| `cancelled_by_change_id` | bigint | nullable, foreign key `calendar_changes` |
| `cancelled_at` | timestamptz | nullable |

Checks: `effect = 'HALF'` requires `work_from` or `work_until`, and both times need `work_from < work_until` (BR28); `effect <> 'HALF'` requires both null; `(status = 'CANCELLED') = (cancelled_at IS NOT NULL)`; `origin = 'SOURCE'` requires `source_date` not null. Composite foreign key `(day_type_kind, day_type_id)` to `reference_list_items (kind, id)`. Delete strategy: none; a removal sets `CANCELLED` (D11). The table never loses a row, so the audit trail stays (BR26).

### `calendar_entry_scopes`

One row per employee type of an entry. An entry with no employee type has one row with `scope_key = '*'` (BR10).

| Column | Type | Constraint |
|---|---|---|
| `entry_id` | bigint | not null, foreign key `calendar_entries`, cascade is not used: restrict |
| `calendar_id` | bigint | not null |
| `entry_date` | date | not null |
| `scope_key` | text | not null; an employee type id as text, or `*` |
| `live` | boolean | not null |

Constraints: partial unique index on `(calendar_id, entry_date, scope_key) WHERE live` (BR10, same scope twice). Overlap of `*` with a specific type cannot be a plain index: the service checks it again under the calendar lock at submit and at approval. A cancel updates the entry and its scope rows in one transaction. A composite foreign key `(entry_id, calendar_id, entry_date)` to a unique key of `calendar_entries` keeps the copies equal.

### `calendar_location_assignments`

| Column | Type | Constraint |
|---|---|---|
| `id` | bigint identity | primary key |
| `location_id` | bigint | not null |
| `calendar_id` | bigint | not null |
| `company_id` | bigint | not null |
| `period` | daterange | not null, `[start, end)`, end may be unbounded |
| `created_by` | bigint | not null, account id |
| `created_at` | timestamptz | not null |

Constraints: composite foreign key `(location_id, company_id)` to `locations (id, company_id)` and `(calendar_id, company_id)` to `calendars (id, company_id)` (BR19). `EXCLUDE USING gist (location_id WITH =, period WITH &&)` (BR21). Extension `btree_gist` is needed; the plan checks it. **The `locations` table has no `UNIQUE (id, company_id)` today; the migration adds it** (ARC open item). Delete strategy: none; closing sets the period end.

### `calendar_changes`

| Column | Type | Constraint |
|---|---|---|
| `id` | bigint identity | primary key |
| `calendar_id` | bigint | not null, foreign key restrict |
| `status` | enum `calendar_change_status` (`PENDING`, `APPROVED`, `REJECTED`, `EXPIRED`, `CANCELLED`, `SUPERSEDED`) | not null, default `PENDING` |
| `origin` | enum (`MANUAL`, `SYNC`) | not null |
| `source_run_id` | bigint | nullable, foreign key `calendar_source_runs` |
| `maker_account_id` | bigint | nullable |
| `reason` | text | not null, length 1 to 500 |
| `workflow_version_id` | bigint | not null, foreign key restrict (BR9) |
| `submitted_at` | timestamptz | not null |
| `decided_at` | timestamptz | nullable |

Checks: `(origin = 'MANUAL') = (maker_account_id IS NOT NULL)` (BR25); `(origin = 'SYNC') = (source_run_id IS NOT NULL)`; `(status = 'PENDING') = (decided_at IS NULL)`. Partial unique index on `(calendar_id) WHERE status = 'PENDING' AND origin = 'SYNC'`: at most one pending SYNC request per calendar (BR34). Index on `(status, calendar_id)` and on `(maker_account_id)`. `SUPERSEDED` and `EXPIRED` set `decided_at` with no decider on the request. Delete strategy: none (D11).

### `calendar_change_items`

| Column | Type | Constraint |
|---|---|---|
| `change_id` | bigint | not null, foreign key restrict |
| `seq` | smallint | not null; primary key `(change_id, seq)` |
| `action` | enum (`ADD`, `MOVE`, `REMOVE`, `CHANGE`) | not null |
| `entry_id` | bigint | nullable, foreign key `calendar_entries` |
| `entry_date` | date | nullable (the date of an ADD, the new date of a MOVE) |
| `effect` | enum `calendar_effect` | nullable |
| `work_from`, `work_until` | time | nullable |
| `day_type_kind`, `day_type_id` | text, bigint | nullable, composite foreign key as above |
| `name` | text | nullable |
| `employee_type_ids` | bigint[] | not null, default empty (snapshot; no foreign key) |

Checks per action (BR38): `ADD` requires `entry_date`, `effect`, `day_type_id`, `name` and has `entry_id` null; `MOVE` requires `entry_id` and `entry_date`, and `effect`, both times, `day_type_id`, `name` are null and `employee_type_ids` is empty; `CHANGE` requires `entry_id`, has `entry_date` null, and at least one of `effect`, `day_type_id`, `name`, or a non-empty `employee_type_ids` is set; `REMOVE` requires `entry_id` and every other field null or empty; the time checks of `calendar_entries` repeat here; `seq` between 1 and 100.

### `calendar_change_steps`

| Column | Type | Constraint |
|---|---|---|
| `change_id` | bigint | not null, foreign key restrict |
| `step_order` | smallint | not null; primary key `(change_id, step_order)` |
| `approver_permission` | text | not null |
| `escalation_permission` | text | nullable |
| `time_limit_hours` | integer | nullable, check > 0 |
| `status` | enum (`WAITING`, `APPROVED`, `REJECTED`, `SKIPPED`, `EXPIRED`) | not null |
| `due_at` | timestamptz | nullable |
| `maker_account_id` | bigint | nullable (copy for the check below) |
| `decided_by` | bigint | nullable |
| `decided_at` | timestamptz | nullable |
| `reason` | text | nullable, length 0 to 500 |
| `escalated_at` | timestamptz | nullable |

Checks: `decided_by IS NULL OR maker_account_id IS NULL OR decided_by <> maker_account_id` (BR11; a SYNC request has a null maker, so the check passes; `IS DISTINCT FROM` would refuse a waiting step of a SYNC request, because null against null is not distinct); `(status IN ('APPROVED','REJECTED')) = (decided_by IS NOT NULL)`. The check allows `EXPIRED` and `SKIPPED` with `decided_by` null: expiry, cancel, and supersede end open steps with no decider (BR39, BR34).

### `calendar_requests` (idempotency, S11)

| Column | Type | Constraint |
|---|---|---|
| `account_id` | bigint | not null |
| `idempotency_key` | uuid | not null; primary key `(account_id, idempotency_key)` |
| `request_hash` | text | not null (SHA-256 of the canonical body) |
| `change_id` | bigint | not null, foreign key restrict |
| `created_at` | timestamptz | not null |

### `calendar_source_runs`

| Column | Type | Constraint |
|---|---|---|
| `id` | bigint identity | primary key |
| `trigger` | enum (`SCHEDULE`, `MANUAL`, `UPLOAD`) | not null |
| `kind` | enum (`API`, `CSV`) | not null |
| `status` | enum (`QUEUED`, `RUNNING`, `SUCCEEDED`, `FAILED`, `SKIPPED`) | not null |
| `started_by` | bigint | nullable, account id; null for `SCHEDULE` |
| `started_at`, `finished_at` | timestamptz | `started_at` not null |
| `error_code` | text | nullable |
| `rows_fetched`, `requests_created`, `skipped_overrides`, `skipped_past` | integer | not null, default 0, check >= 0 |

Constraints: partial unique index on `((true)) WHERE status IN ('QUEUED','RUNNING')` allows one active run (BR33); `(status IN ('SUCCEEDED','FAILED','SKIPPED')) = (finished_at IS NOT NULL)`; `(status = 'FAILED') = (error_code IS NOT NULL)`. Delete strategy: none; the run list reads the last 20 rows.

### `calendar_source_days`

| Column | Type | Constraint |
|---|---|---|
| `run_id` | bigint | not null, foreign key `calendar_source_runs`, restrict |
| `source_date` | date | not null; primary key `(run_id, source_date)` |
| `day_kind` | enum (`NATIONAL_HOLIDAY`, `COLLECTIVE_LEAVE`) | not null |
| `name` | text | not null, length 1 to 200 |
| `fetched_at` | timestamptz | not null |

### `calendar_source_run_years`

Columns `run_id` (foreign key `calendar_source_runs`, restrict) and `year` (smallint, check 2000 to 2100); primary key `(run_id, year)`. The service inserts the covered years in the same transaction that sets the run `SUCCEEDED`, so a year with no holiday is still covered (BR37).

The current snapshot of a year is the set of source days of the latest `SUCCEEDED` run that has a row in `calendar_source_run_years` for the year. A run stores days and years only in the transaction that sets `SUCCEEDED`, so a `FAILED`, `QUEUED`, or `RUNNING` run has none (BR37). A year has at most 100 rows per run, enforced by the service before insert (BR30). Delete strategy: none.

## Invariant map

| Rule | Database guard | Service guard |
|---|---|---|
| BR1 name unique per company | unique index on `(company_id, lower(name))` | map the unique violation to `NAME_TAKEN` |
| BR8 one live entry per date and scope | partial unique index on `calendar_entry_scopes` | re-check `*` against specific types under the calendar lock |
| BR10 `*` vs specific type | – | same re-check |
| BR11 maker is not the checker | check on `calendar_change_steps` | conditional update in the same statement |
| BR9 flow frozen | foreign key `workflow_version_id` restrict | – |
| BR19 default and in-use calendar | partial unique index; `FOR SHARE` on the calendar row for an assignment | refuse the deactivation under the lock |
| BR20 assignment starts in the future | – | service compares with the most advanced local date of the company |
| BR21 no overlap of assignments | `EXCLUDE USING gist` | map the violation to `ASSIGNMENT_OVERLAP` |
| BR25 sync has no maker | checks on `calendar_changes` | worker sets `origin` |
| BR26 source value kept | copy columns, no foreign key | service copies at create and at replace |
| BR28 HALF times | checks on `calendar_entries` and items | schema in the contract |
| BR33 one active run | partial unique index | map the violation to `SYNC_RUNNING` |
| BR34 one pending SYNC request per calendar | partial unique index on `calendar_changes` | supersede under the calendar lock before the insert |
| BR35 protected dates | `origin` and `source_*` columns on `calendar_entries` (a MANUAL replacement keeps the source copies) | the diff reads the origin and the cancelling request origin |
| BR36 SYNC has no maker | checks on `calendar_changes` | recipient lookup by the step key |
| BR37 atomic promotion | `calendar_source_days` and `calendar_source_run_years` written only with `SUCCEEDED` in one `InTx` | worker fetches and checks all years first |
| BR38 item fields per action | checks on `calendar_change_items` | schema in the contract |
| BR39 expiry vs approval | conditional `UPDATE ... WHERE status = 'PENDING'` on one row; the step check allows `EXPIRED` with null `decided_by` | the job and the approval both use it |
| S11 idempotency | primary key and `request_hash` of `calendar_requests` | compare the hash, else `IDEMPOTENCY_KEY_REUSED` |

## Normalization

| Table | Key | Depends on | Reason for any denormalized column |
|---|---|---|---|
| `calendars` | `id` | the whole key | – |
| `calendar_entries` | `id` | the whole key | `source_*` are copies by design: the source value must survive a later source change (BR26) |
| `calendar_entry_scopes` | `(entry_id, scope_key)` | the whole key | `calendar_id`, `entry_date`, `live` repeat the entry so one partial unique index can express BR8; a composite foreign key keeps them equal |
| `calendar_location_assignments` | `id` | the whole key | `company_id` repeats the calendar and the location for the composite foreign keys |
| `calendar_changes` | `id` | the whole key | – |
| `calendar_change_items` | `(change_id, seq)` | the whole key | `employee_type_ids` is a snapshot of the request, as a record of what the maker asked |
| `calendar_change_steps` | `(change_id, step_order)` | the whole key | `maker_account_id` repeats the request for the check BR11 |
| `calendar_requests` | `(account_id, idempotency_key)` | the whole key | – |
| `calendar_source_runs` | `id` | the whole key | – |
| `calendar_source_days` | `(run_id, source_date)` | the whole key | – |
| `calendar_source_run_years` | `(run_id, year)` | the whole key | – |

## Locks

Names only. The ARC assigns the namespace numbers in the registry of `.agents/skills/backend-database/references/queries.md` → Lock namespace registry.

| Lock name | Scope | Taken by | Why |
|---|---|---|---|
| calendar entries | one calendar | change approval at the last step; calendar deactivation; `FOR SHARE` on the calendar row by an assignment insert | BR8, BR10, BR19 |
| calendar request | one account and one key | change submit | S11, D13 |

Order for the final approval and for the expiry (BR39): the calendar lock, then the request row, then the step rows. The reconcile of a sync run (BR34) takes the calendar lock, then the request rows of that calendar. Approval at an earlier step, reject, and cancel take the request row and the step rows only and never take the calendar lock afterwards, so no cycle exists. Every path that takes the calendar lock takes it first.

## Settings objects (planned delta, owned by Settings)

| Object | Kind | Value |
|---|---|---|
| `day_type` | reference list kind | `HOLIDAY_NATIONAL`, `COLLECTIVE_LEAVE`, `HOLIDAY_LOCAL`, `HOLIDAY_COMPANY`, `MALL_CLOSURE`, `SUBSTITUTE_WORKDAY` |
| `calendar.sync.enabled` | parameter, boolean, global | kill switch (BR29) |
| `calendar.source_day_types` | parameter, object, global | maps the source kinds `NATIONAL_HOLIDAY` and `COLLECTIVE_LEAVE` to day type codes (BR23). A missing key or a code that is no active day type ends a run FAILED with `DAY_TYPE_MISSING` |
| `calendar.sync.years_ahead` | parameter, integer 0 to 2, seed 1 | years to keep after the current year. The source is one ICS file with no year parameter, so the adapter drops the other years |
| `HOLIDAY_SOURCE_BASE_URL`, `HOLIDAY_SOURCE_TIMEOUT`, `HOLIDAY_SOURCE_MAX_BYTES` | process configuration (not Settings) | the full https URL of the ICS file, the fetch time limit (default 10s), the size cap (default 1048576 bytes) |
| `calendar.change_approval` | workflow process | see [README](README.md) |
| `calendar.import.max_rows` | parameter, integer 1 to 2,000, seed 500, global, not sensitive | data rows in one import file (BR45). Planned, delta 2026-12-23 |
| `calendar.import.max_items` | parameter, integer 1 to 100, seed 100, global, not sensitive | ADD items in one request of an import (BR45). The ceiling 100 is the check `seq BETWEEN 1 AND 100` of `calendar_change_items` and BR22 |
| `calendar.import.max_file_kib` | parameter, integer 16 to 2,048, seed 256, global, not sensitive | file size of an import in KiB (BR45) |

## Entry import (delta 2026-12-23): no calendar table

The import adds no calendar table and no calendar migration. The run record is the platform table `import_runs` (migration 00029 of `feature/csv-import-platform`, `docs/modules/import-platform/data.md`). Inspected tables and the reason:

| Need | Existing table | Reason it fits |
|---|---|---|
| The result of an import | `calendar_changes`, `calendar_change_items`, `calendar_change_steps` | An import makes manual requests with ADD items (BR40). The activity log line has `via = import` (BR52) |
| The preview and the run | the platform table `import_runs`: `module` = `calendar`, `import_type` = `entries`, `owner_account_id`, `state`, `progress`, `chunk_total`, `chunks_done`, `payload` (`{reason, groups[]}` with the valid rows), `result`, `expires_at` | Owner scope, 30 minutes for a preview, 7 days for a result, and the resume point `chunks_done` come from the platform (BR47, BR49). The payload is deleted at a final state. Calendar sets `chunk_total` to the number of calendar groups and builds one span for each group (README follow-up F1) |
| Idempotency of the execute (L455) | `calendar_requests` (`account_id`, `idempotency_key`, `request_hash`, `change_id`) | One row for each request. The key is a UUID v5 of the `import_id` and the calendar id. The first attempt is stored by this row and by the request it points to (BR48) |

Checks that the design read: `calendar_change_items.seq` has the check 1 to 100 (the reason for the ceiling of `calendar.import.max_items`); `calendar_requests.idempotency_key` is `VARCHAR(64)` and holds the 36 characters of a UUID; no `CHECK` ties the request `origin` to an import, so an import request is a plain `MANUAL` request. The contract lock needs no migration change. Lock namespaces: none new (the idempotency lock `7_308_002` and the calendar lock `7_308_001` serve the import through the submit function).

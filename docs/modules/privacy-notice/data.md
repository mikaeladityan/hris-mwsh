# Privacy notice — Data

Every table is `planned`. Rules: [README](README.md). API: [api.md](api.md).
Old rows: all tables are new, so no backfill exists.

## Types in the migration

The tables below are written in `apps/api/migrations/00016_privacy_notice.sql`. The file follows the types of the existing schema (`00003`, `00006`), which differ from the Type column of the tables:

- Every `bigint identity` id and every `bigint` foreign key or account id is `TEXT` with the default `gen_random_uuid()::text`. The wire type is a GUID.
- Client text is `VARCHAR(n)` with the length check of the table. `body` stays `TEXT` with the check 1 to 20,000. `content_hash` is `VARCHAR(64)` with the check `^[0-9a-f]{64}$`.
- `idempotency_key` is `VARCHAR(64)` and `request_hash` is `BYTEA`, the same as `settings_requests`.
- Timestamps are `TIMESTAMPTZ(3)`. `updated_at` has no database default; the query sets it.
- The enum types are `privacy_notice_status`, `privacy_notice_step_status` (`WAITING`, `APPROVED`, `REJECTED`, `SKIPPED`), and `privacy_notice_decision_kind` (`APPROVED`, `REJECTED`).
- `privacy_notice_counter` has a `singleton` column (boolean, primary key, check true) next to `last_no`, so a second row is impossible. The row itself comes from the data-only migration `00017_calendar_privacy_seed.sql`.
- The audience tables have no trigger. The service checks that the version is a `DRAFT` (BR2), as the section below allows.
- The `privacy_notice_acknowledgements` insert trigger compares `content_hash` with the version and also requires the status `PUBLISHED`.
- `privacy_notice_steps` has the check `decided_by IS DISTINCT FROM author_account_id`. The author is never null, so this form is correct here.

## Entity overview

```mermaid
erDiagram
  privacy_notice_versions ||--o{ privacy_notice_version_companies : audience
  privacy_notice_versions ||--o{ privacy_notice_version_employee_types : audience
  privacy_notice_versions ||--o{ privacy_notice_version_categories : categories
  privacy_notice_versions ||--o{ privacy_notice_steps : review
  privacy_notice_versions ||--o{ privacy_notice_decisions : history
  privacy_notice_versions ||--o{ privacy_notice_acknowledgements : acknowledged
  employees ||--o{ privacy_notice_acknowledgements : gives
```

## Tables

### `privacy_notice_versions`

| Column | Type | Constraint |
|---|---|---|
| `id` | bigint identity | primary key |
| `version_no` | integer | nullable until the first submit; unique when not null; check > 0 |
| `title` | text | not null, check length 1 to 200 |
| `body` | text | not null, check length 1 to 20,000 (BR20) |
| `status` | enum `privacy_notice_status` (`DRAFT`, `IN_REVIEW`, `PUBLISHED`) | not null, default `DRAFT` |
| `submit_round` | integer | not null, default 0, check >= 0 |
| `material` | boolean | nullable until submit |
| `content_hash` | text | nullable until submit; 64 hex characters |
| `author_account_id` | bigint | not null |
| `submitted_at`, `published_at` | timestamptz | nullable |
| `workflow_version_id` | bigint | nullable until submit; foreign key restrict (BR3) |
| `created_at`, `updated_at` | timestamptz | not null |

Checks: `(status = 'DRAFT') OR (version_no IS NOT NULL AND material IS NOT NULL AND content_hash IS NOT NULL AND workflow_version_id IS NOT NULL)`; `(status = 'PUBLISHED') = (published_at IS NOT NULL)`. A trigger refuses an update of `title`, `body`, or `content_hash` when the old status is `PUBLISHED` (BR2, BR7). Unique index on `version_no`. Delete strategy: a hard delete only for a draft with `version_no IS NULL` and no step row; nothing else is deleted (D11).

### `privacy_notice_counter`

One row. Column `last_no` (integer, not null, check >= 0). The submit takes the lock, increments the counter, and assigns the number in one transaction, so the numbers have no gap and grow by one (BR1).

### Audience and category tables

| Table | Columns | Constraint |
|---|---|---|
| `privacy_notice_version_companies` | `version_id`, `company_id` | primary key `(version_id, company_id)`; foreign keys to the version (restrict) and `companies` (restrict) |
| `privacy_notice_version_employee_types` | `version_id`, `employee_type_kind`, `employee_type_id` | primary key `(version_id, employee_type_id)`; check `employee_type_kind = 'employee_type'`; composite foreign key `(employee_type_kind, employee_type_id)` to `reference_list_items (kind, id)` |
| `privacy_notice_version_categories` | `version_id`, `category_kind`, `category_id` | primary key `(version_id, category_id)`; check `category_kind = 'privacy_change_category'`; composite foreign key to `reference_list_items (kind, id)` |

A trigger or a service check refuses a change to these rows when the version is not `DRAFT` (BR2). The service does the check under the conditional update of the version.

### `privacy_notice_steps`

| Column | Type | Constraint |
|---|---|---|
| `version_id` | bigint | not null, foreign key restrict |
| `round` | integer | not null, check > 0 |
| `step_order` | smallint | not null; primary key `(version_id, round, step_order)` |
| `approver_permission` | text | not null |
| `escalation_permission` | text | nullable |
| `time_limit_hours` | integer | nullable, check > 0 |
| `status` | enum (`WAITING`, `APPROVED`, `REJECTED`, `SKIPPED`) | not null |
| `due_at` | timestamptz | nullable |
| `author_account_id` | bigint | not null (copy for the check below) |
| `decided_by` | bigint | nullable |
| `decided_at` | timestamptz | nullable |
| `escalated_at` | timestamptz | nullable |

Checks: `decided_by IS DISTINCT FROM author_account_id` (BR4); `(status IN ('APPROVED','REJECTED')) = (decided_by IS NOT NULL)`. Partial unique index on `(version_id, round, step_order) WHERE status = 'WAITING'` is not needed: the conditional update decides one step.

### `privacy_notice_decisions` (append-only, BR22)

| Column | Type | Constraint |
|---|---|---|
| `id` | bigint identity | primary key |
| `version_id`, `round`, `step_order` | bigint, integer, smallint | not null; foreign key `(version_id, round, step_order)` to `privacy_notice_steps` |
| `actor_account_id` | bigint | not null |
| `decision` | enum (`APPROVED`, `REJECTED`) | not null |
| `reason` | text | nullable, length 0 to 500; required for `REJECTED` by a check |
| `decided_at` | timestamptz | not null |

Unique `(version_id, round, step_order)`: one decision per step (BR4). A trigger refuses update and delete.

### `privacy_notice_acknowledgements` (append-only, BR14)

| Column | Type | Constraint |
|---|---|---|
| `id` | bigint identity | primary key |
| `employee_id` | bigint | not null, foreign key `employees`, restrict |
| `version_id` | bigint | not null, foreign key restrict |
| `content_hash` | text | not null, 64 hex characters |
| `account_id` | bigint | not null; no foreign key, so the proof stays if the account is removed |
| `acknowledged_at` | timestamptz | not null |

Unique `(employee_id, version_id)`. A trigger refuses update and delete. An index on `(version_id)` serves the counts. A check in the service compares `content_hash` to the version hash before insert; a trigger on insert also compares it (defense in depth).

### `privacy_notice_requests` (idempotency, S11, BR23)

| Column | Type | Constraint |
|---|---|---|
| `account_id` | bigint | not null |
| `idempotency_key` | uuid | not null; primary key `(account_id, idempotency_key)` |
| `request_hash` | text | not null |
| `version_id` | bigint | not null, foreign key restrict |
| `created_at` | timestamptz | not null |

### `privacy_notice_notices` (notification dedupe, BR16)

Columns `version_id`, `account_id`, `sent_at`; primary key `(version_id, account_id)`. The publish job inserts with `ON CONFLICT DO NOTHING` and sends only for new rows, so a rerun sends no second message (AC27).

## Invariant map

| Rule | Database guard | Service guard |
|---|---|---|
| BR1 number unique, no gap | unique index on `version_no`; counter row | lock of the counter at the first submit |
| BR2 edit only in draft | trigger on published rows; conditional update | `WHERE status = 'DRAFT'` |
| BR4 author does not decide; one decision per step | check on steps; unique on decisions | conditional update; `SELF_APPROVAL` |
| BR7 text and hash fixed after publish | trigger | `InTx` at the last step |
| BR13 exact version | trigger compares the hash on insert | compare to the current required version |
| BR14 one acknowledgement per employee and version | unique; no-update trigger | `ON CONFLICT DO NOTHING` |
| BR22 history append-only | trigger | – |
| BR23 idempotent submit | primary key and `request_hash` | compare the hash |
| BR21 no hardcode | – | archtest and seed |

## Normalization

| Table | Key | Depends on | Reason for any denormalized column |
|---|---|---|---|
| `privacy_notice_versions` | `id` | the whole key | – |
| `privacy_notice_version_*` | version and value | the whole key | – |
| `privacy_notice_steps` | `(version_id, round, step_order)` | the whole key | `author_account_id` repeats the version for the check BR4 |
| `privacy_notice_decisions` | `id` | the whole key | – |
| `privacy_notice_acknowledgements` | `id` | the whole key | `content_hash` repeats the version hash on purpose: it is the proof of the exact text (UU 27/2022) |
| `privacy_notice_requests` | `(account_id, idempotency_key)` | the whole key | – |
| `privacy_notice_notices` | `(version_id, account_id)` | the whole key | – |

## Locks

Names only. The ARC assigns the namespace numbers in the registry.

| Lock name | Scope | Taken by | Why |
|---|---|---|---|
| privacy notice version counter | the counter row | the first submit of a version | BR1 |
| privacy notice request | one account and one key | submit | S11, D13 |

## Settings objects (planned delta, owned by Settings)

| Object | Kind | Value |
|---|---|---|
| `privacy_change_category` | reference list kind | `NEW_DATA_CATEGORY`, `NEW_PURPOSE`, `NEW_RECIPIENT`, `LONGER_RETENTION`, `NEW_COLLECT_METHOD`, `WORDING_ONLY`, `CONTACT_UPDATE` |
| `privacy_notice.material_categories` | parameter, object, global | `{"codes": [...]}`; first value the first five categories [Guessing] |
| `privacy_notice.ack_grace_days` | parameter, integer 0 to 90, seed 0 | BR11 |
| `privacy_notice.publication` | workflow process | three steps; see [README](README.md) |

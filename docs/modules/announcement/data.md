# Announcement — Data

Source of truth after migration: the goose files in `apps/api/migrations/` and the sqlc queries in
`apps/api/internal/modules/announcement/queries.sql` (HR side) and `apps/api/internal/platform/announcementread/queries.sql` (employee side, shared with `me`).
This file shows the tables and the decisions, not every column type. Global ERD: `apps/api/docs/DATABASE.md`. Every item is `planned`.
Old rows: all tables are new, so no backfill exists. Ids are TEXT with a UUID default and times are `TIMESTAMPTZ(3)`, as in `apps/api/migrations/00006_employee.sql`.
`updated_at` has no database default: a query sets it, as in 00001, 00003, and 00006.

## Model

```mermaid
erDiagram
    ANNOUNCEMENTS ||--|{ ANNOUNCEMENT_VERSIONS : has
    ANNOUNCEMENTS ||--o{ ANNOUNCEMENT_AUDIENCE_COMPANIES : audience
    ANNOUNCEMENTS ||--o{ ANNOUNCEMENT_AUDIENCE_EMPLOYEE_TYPES : audience
    ANNOUNCEMENTS ||--o{ ANNOUNCEMENT_AUDIENCE_DIVISIONS : audience
    ANNOUNCEMENTS ||--o{ ANNOUNCEMENT_AUDIENCE_POSITIONS : audience
    ANNOUNCEMENTS ||--o{ ANNOUNCEMENT_AUDIENCE_LOCATIONS : audience
    ANNOUNCEMENTS ||--o{ ANNOUNCEMENT_AUDIENCE_EMPLOYEES : audience
    ANNOUNCEMENTS ||--o{ ANNOUNCEMENT_RECIPIENTS : fixed
    EMPLOYEES ||--o{ ANNOUNCEMENT_RECIPIENTS : receives
    ANNOUNCEMENT_RECIPIENTS ||--o{ ANNOUNCEMENT_ACKNOWLEDGEMENTS : gives
    ANNOUNCEMENT_VERSIONS ||--o{ ANNOUNCEMENT_ACKNOWLEDGEMENTS : acknowledged
    ANNOUNCEMENT_VERSIONS ||--o{ ANNOUNCEMENT_REMINDERS : reminded
    ANNOUNCEMENT_RECIPIENTS ||--o{ ANNOUNCEMENT_REMINDERS : reminded
    ANNOUNCEMENTS ||--o{ ANNOUNCEMENT_REQUESTS : idempotency
```

## Tables

| Table | Purpose | Key constraints | Indexes | Migration file | Status |
|---|---|---|---|---|---|
| `announcements` | The identity of an announcement, its audience mode, and the time its recipients were fixed (BR6, BR8) | PK `id`; enum `announcement_audience_mode`; `CHECK (NOT (audience_mode = 'employees' AND all_companies))`; `CHECK ((recipients_fixed_at IS NULL) = (recipients_fixed_date IS NULL))`; `created_by_account_id` and `created_by_name` stored with no FK, as `employee_assignments.decided_by_*` (the actor may be deleted later) | `(created_at DESC, id)` for the list | `apps/api/migrations/00011_announcement.sql` (number set by `ARC` in the plan) | planned |
| `announcement_audience_companies` | The companies of the audience. Always stored: for the mode `employees` they are the companies of the listed employees, derived at the save (the company of an employee never changes, `employee` BR4) | PK `(announcement_id, company_id)`; FK `announcement_id` RESTRICT and `company_id` → `companies` RESTRICT; a deferred constraint trigger checks `all_companies = (no company row)` at commit (BR7) | the PK; `(company_id)` for the scope filter of the list | same | planned |
| `announcement_audience_employee_types` | Filter: employee types | PK `(announcement_id, employee_type_id)`; constant column `employee_type_kind` with `CHECK = 'employee_type'`; composite FK to `reference_list_items (kind, id)`, as `employee_assignments` | the PK | same | planned |
| `announcement_audience_divisions`, `announcement_audience_positions`, `announcement_audience_locations` | Filters: divisions (with children, BR6), positions, locations | PK `(announcement_id, <x>_id)`; FK to `divisions`, `positions`, `locations` RESTRICT | the PK | same | planned |
| `announcement_audience_employees` | Mode `employees`: the listed employees (BR6, BR27) | PK `(announcement_id, employee_id)`; FK `employee_id` → `employees` RESTRICT | the PK | same | planned |
| `announcement_versions` | One version: text, flags, dates, status, and the content hash (BR1–BR5, BR12) | PK `id`; `UNIQUE (announcement_id, number)`; `UNIQUE (announcement_id, id, content_hash)` (target of the acknowledgement FK); enum `announcement_version_status`; checks below; two partial unique indexes below | `(announcement_id, number DESC)`; `(display_ends_at) WHERE status = 'PUBLISHED'` (expiry job); `(publish_at) WHERE status = 'SCHEDULED'` (schedule job) | same | planned |
| `announcement_recipients` | The recipient snapshot, one row per employee, fixed once (BR8, BR9) | PK `id`; `UNIQUE (announcement_id, employee_id)`; `UNIQUE (announcement_id, id)`; FK `announcement_id` RESTRICT, `employee_id` → `employees` RESTRICT; append-only trigger | `(employee_id, announcement_id)` for the own list | same | planned |
| `announcement_acknowledgements` | One acknowledgement of one recipient for one version (BR15, BR16) | PK `id`; `UNIQUE (recipient_id, version_id)`; composite FK `(announcement_id, recipient_id)` → recipients; composite FK `(announcement_id, version_id, content_hash)` → versions; FK `account_id` → `accounts` RESTRICT; `CHECK (content_hash ~ '^[0-9a-f]{64}$')`; append-only trigger | the unique key; `(version_id)` for the counts | same | planned |
| `announcement_reminders` | The log of sent reminders; the unique key makes the daily job idempotent (BR22) | PK `(version_id, recipient_id, offset_days)`; FK to versions and recipients RESTRICT; `CHECK (offset_days BETWEEN 0 AND 30)` | the PK | same | planned |
| `announcement_requests` | Idempotency of publish, schedule, expire, and archive (BR14, S11) | PK `(actor_account_id, idempotency_key)`; `request_hash` (BYTEA); `action`; FK `announcement_id` RESTRICT and `actor_account_id` → `accounts` CASCADE, as `employee_create_requests` | `(announcement_id)`; `(created_at)` for a later retention delete | same | planned |

### Checks and triggers of `announcement_versions`

| Name | Rule | Source |
|---|---|---|
| `title` and `body` checks | `char_length(title) BETWEEN 1 AND 200`; `char_length(body) BETWEEN 1 AND 20000`; `number > 0` | BR1, BR26 |
| `due_date` check | `due_date IS NULL OR ack_required` | BR1, BR22 |
| status flag checks | DRAFT: `publish_at`, `published_at`, `content_hash`, `ended_at` are null. SCHEDULED: `publish_at` is not null; the others stay null. PUBLISHED, SUPERSEDED, EXPIRED, ARCHIVED: `published_at`, `content_hash`, `display_ends_at`, and `settings_versions` are not null | BR1, BR2, BR12, BR23; L223 (the flag is the status, so old rows need no backfill) |
| `ended_at` check | `ended_at` is not null only for EXPIRED and ARCHIVED, and is the time that the version stopped to accept acknowledgements (the job time or "expire now") | BR12 |
| Partial unique `one_published` | `UNIQUE (announcement_id) WHERE status = 'PUBLISHED'`: one current published version | BR4 |
| Partial unique `one_open_draft` | `UNIQUE (announcement_id) WHERE status IN ('DRAFT','SCHEDULED')`: at most one open version beyond the published one | BR4 |
| Trigger `announcement_versions_guard` (before update) | Refuses a change of `title`, `body`, `ack_required`, `due_date`, `number`, or `announcement_id` when `OLD.status <> 'DRAFT'`. Refuses a change of `content_hash`, `published_at`, `display_ends_at`, or `settings_versions` when `OLD.status` is PUBLISHED, SUPERSEDED, EXPIRED, or ARCHIVED. Allows only the pairs of BR2 (DRAFT→PUBLISHED, DRAFT→SCHEDULED, SCHEDULED→PUBLISHED, SCHEDULED→DRAFT, PUBLISHED→SUPERSEDED, PUBLISHED→EXPIRED, EXPIRED→ARCHIVED) | BR2, BR3, D12, D13 |

`content_hash` is the lower-case hex SHA-256 of the JSON array `[title, body]` in UTF-8. A JSON tuple tells an empty value from the text "null" and no delimiter can
appear in the text (L267). The service computes it at the publish; the database only checks its shape.

`settings_versions` is a JSON object `{<parameter key>: <version id>}` of the Settings versions that the publish read (BR23, issue #52).

### Triggers of the other tables

| Name | Table | Rule | Source |
|---|---|---|---|
| `announcement_audience_locked` | the six audience tables | Before insert, update, or delete: refuse when the announcement has `recipients_fixed_at` set. Before the first publish, HR changes the audience freely; after it, never | BR9, BR10 |
| `announcement_audience_companies_rule` | `announcement_audience_companies` and `announcements` | Deferred constraint trigger: at commit, an announcement has at least one company row, or `all_companies` is true and it has none | BR6, BR7 |
| `announcement_recipients_append_only` | `announcement_recipients` | Refuses update and delete | BR9, AB10 |
| `announcement_acknowledgements_append_only` | `announcement_acknowledgements` | Refuses update and delete | BR16, S17 |

The pattern of the append-only trigger is `employee_status_history_append_only` in `apps/api/migrations/00006_employee.sql`. Before the migration is written, the plan
greps `scripts/`, seeds, and test fixtures for each table name (none exist: the tables are new) and checks that the account-delete and employee-delete helpers of
tests list the new tables, because every FK is RESTRICT (L137, L290).

## Queries

| Query (sqlc name) | Used by | Notes (lock, join, page) | Status |
|---|---|---|---|
| `ListAnnouncements` | HR list | One statement with a lateral join for the shown version and two counts (no N+1, D09); scope filter: no audience company outside the list (`NOT EXISTS`); sort whitelist (D05) | planned |
| `GetAnnouncementForUpdate` | every transition | `SELECT … FOR UPDATE` of the `announcements` row; the lock order is in flow.md | planned |
| `InsertAnnouncement`, `InsertVersion`, `InsertAudience…` (one per audience table), `DeleteAudience…` | create, edit | `unnest` arrays, one statement per table (D09) | planned |
| `UpdateVersionDraft` | edit | `UPDATE … WHERE status = 'DRAFT'`; 0 rows → 409 `NOT_DRAFT` (D12) | planned |
| `TransitionVersion` | publish, schedule, cancel, expire, archive, the jobs | `UPDATE … WHERE id = … AND status = <from>`; 0 rows → 409 `INVALID_TRANSITION` (D12); returns the new row | planned |
| `SupersedeCurrent` | publish of a correction | `UPDATE … SET status = 'SUPERSEDED' WHERE announcement_id = … AND status = 'PUBLISHED'`, run before the new version turns PUBLISHED, in the same transaction | planned |
| `ResolveAudienceEmployeeIDs` (platform/placement) | publish, audience count | One statement: ACTIVE employees on the date whose company is in the audience and whose effective assignment (the `GetEffectivePlacement` predicate, `apps/api/internal/platform/placement/queries.sql:84`) matches the filters; division filter with a recursive CTE over `parent_id`; `LIMIT` = the safety limit + 1 | planned |
| `InsertRecipients` | publish | `INSERT … SELECT unnest(@ids)` plus `ON CONFLICT DO NOTHING`; sets `recipients_fixed_at` and the date in the same transaction (BR8) | planned |
| `ListRecipientsForVersion` | recipient table | Join of recipients, employees, and the acknowledgement of the version; filter `pending` or `acknowledged`; order by employee number; paged (D10) | planned |
| `CountVersionAcks` | detail, list | `count(*) FILTER` in one statement for a list of version ids | planned |
| `ListOwnAnnouncements` (platform/announcementread) | `GET /me/announcements` | Own recipient rows joined to the visible version (PUBLISHED or EXPIRED) with the own acknowledgement; order `(pending DESC, published_at DESC, id DESC)`; paged | planned |
| `GetOwnAnnouncement`, `LockVersionForShare` | `GET /me/announcements/{id}`, acknowledge | `FOR SHARE` of the version row inside the acknowledge transaction (BR15; L356 pattern) | planned |
| `InsertAcknowledgement` | acknowledge | `INSERT … ON CONFLICT (recipient_id, version_id) DO NOTHING RETURNING`; no row → re-read the existing row (L393) | planned |
| `ListDueReminders` | reminder job | Pending recipients of PUBLISHED versions with a due date, joined to the offsets; anti-join on `announcement_reminders`; row limit per run | planned |
| `InsertReminder` | reminder job | `ON CONFLICT DO NOTHING RETURNING`: a returned row means "send" | planned |
| `ListRecipientAccountIDs` | publish fan-out job | Account ids of a recipient chunk; ids only in the job args (J04) | planned |
| `GetRequest`, `InsertRequest` | publish, schedule, expire, archive | The idempotency pair; same key and hash → the stored result; other hash → 409 `IDEMPOTENCY_CONFLICT` | planned |
| `SearchEmployeesInScope` | employee lookup | `employees` with the company scope filter; trigram search on name and number (indexes of `00006_employee.sql`); `take` ≤ 20 | planned |

## Enums

| Database enum | Spec enum (`packages/contract/openapi/components/announcement.yaml`) | Values | Status |
|---|---|---|---|
| `announcement_version_status` | `AnnouncementVersionStatus` | `DRAFT`, `SCHEDULED`, `PUBLISHED`, `SUPERSEDED`, `EXPIRED`, `ARCHIVED` | planned |
| `announcement_audience_mode` | `AnnouncementAudienceMode` | `filters`, `employees` | planned |

`bun run check:parity` fails when the two lists differ. The request status `action` of `announcement_requests` is a text column with a CHECK over `publish`, `schedule`, `expire`, `archive`.

## Settings parameters

The module registers three catalog entries (owner module `announcement`). The delta is in `docs/modules/settings/README.md` → Delta of the announcement job.

| Key | Value type | Schema (limits) | Scope levels | Sensitive | First value | Status |
|---|---|---|---|---|---|---|
| `announcement.ack_required_default` | boolean | `true` or `false` | global | no | `true` [Menebak] | planned |
| `announcement.default_display_days` | integer, unit days | 1 to 365 | global | no | 14 [Menebak] | planned |
| `announcement.reminder_offsets` | object | `{"days": [integer 0 to 30], unique, up to 5 items}` | global | no | `{"days":[1]}` [Menebak] | planned |

The three keys are non-sensitive, so the catalog sync writes the first value once (the `FirstValue` rule of `docs/modules/settings/README.md` → Web Push decision A12).
A reader fails closed on `ErrNoValue`: a publish without a version of `default_display_days` answers 422 and names the key (never a code default, Settings BR7).

## Normalization

| Table | Determinants | Check | Form |
|---|---|---|---|
| `announcements` | `id` | Each column depends on the announcement. The company name is read by join, not stored. `created_by_name` is stored because the actor may be deleted later | BCNF (one stored derived value, named) |
| `announcement_versions` | `id`; `(announcement_id, number)` | Each column depends on the version. `content_hash` and `settings_versions` are derived and stored on purpose: the proof that the text and the parameters that applied are fixed (BR1, BR23) | BCNF |
| `announcement_audience_*` | the composite PK | Link tables; no other column | BCNF |
| `announcement_recipients` | `id`; `(announcement_id, employee_id)` | The employee name, number, and state are read by join | BCNF |
| `announcement_acknowledgements` | `id`; `(recipient_id, version_id)` | `content_hash` is copied from the version on purpose so that the composite FK proves the text; `announcement_id` repeats the version's to build the composite FKs | BCNF with two named repeated columns |
| `announcement_reminders`, `announcement_requests` | the PK | The request hash is derived and stored on purpose (S11) | BCNF |

## Delete strategy (D11)

| Table | Strategy | Archive / retention | Reason |
|---|---|---|---|
| `announcements`, `announcement_audience_*` | hard delete only while the first version is a DRAFT and the recipients are not fixed; never after | none | A draft has no history value. After the publish the audience is a record (BR9, A8) |
| `announcement_versions` | hard delete only for a DRAFT; never for another status. The statuses SUPERSEDED, EXPIRED, and ARCHIVED are the "soft" end of the life | none (A8) | Published text is a record (BR3, BR13); `ARCHIVED` hides it from employees |
| `announcement_recipients`, `announcement_acknowledgements` | never (append-only) | none; final retention is the PRD row `data-protection` (A8) | Proof of who was required and who acknowledged (BR16, S17) |
| `announcement_reminders` | never | none | A small log that keeps the job idempotent |
| `announcement_requests` | hard delete after 90 days (target; no task deletes the rows yet, as `employee_create_requests`) | 90 days | A key older than a day is never replayed |

## Data rules

- A version that left DRAFT never changes its text, flags, or hash: the trigger `announcement_versions_guard` (BR3).
- At most one PUBLISHED and at most one DRAFT or SCHEDULED version per announcement: the two partial unique indexes (BR4).
- The recipient snapshot is written once and never changes: the audience trigger and the append-only trigger (BR9, BR10).
- An acknowledgement names a recipient of the same announcement, a version of the same announcement, and the exact hash of that version: the two composite FKs (BR15, BR16).
- One acknowledgement per recipient and version: `UNIQUE (recipient_id, version_id)` (BR16).
- The company rule of the audience is checked at commit (BR6, BR7).

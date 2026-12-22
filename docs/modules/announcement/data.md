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
| `announcements` | The identity of an announcement, its audience mode, and the time its recipients were fixed (BR6, BR8) | PK `id`; enum `announcement_audience_mode`; `CHECK (NOT (audience_mode = 'employees' AND all_companies))`; `CHECK ((recipients_fixed_at IS NULL) = (recipients_fixed_date IS NULL))`; `created_by_account_id` and `created_by_name` stored with no FK, as `employee_assignments.decided_by_*` (the actor may be deleted later) | `(created_at DESC, id)` for the list | `apps/api/migrations/00027_announcement.sql` (numbers 00025 to 00027 set by the plan, N1) | planned |
| `announcement_audience_companies` | The companies of the audience. Always stored: for the mode `employees` they are the companies of the listed employees, derived at the save (the company of an employee never changes, `employee` BR4) | PK `(announcement_id, company_id)`; FK `announcement_id` RESTRICT and `company_id` → `companies` RESTRICT; a deferred constraint trigger checks `all_companies = (no company row)` at commit (BR7) | the PK; `(company_id)` for the scope filter of the list | same | planned |
| `announcement_audience_employee_types` | Filter: employee types | PK `(announcement_id, employee_type_id)`; constant column `employee_type_kind` with `CHECK = 'employee_type'`; composite FK to `reference_list_items (kind, id)`, as `employee_assignments` | the PK | same | planned |
| `announcement_audience_divisions`, `announcement_audience_positions`, `announcement_audience_locations` | Filters: divisions (with children, BR6), positions, locations | PK `(announcement_id, <x>_id)`; FK to `divisions`, `positions`, `locations` RESTRICT | the PK | same | planned |
| `announcement_audience_employees` | Mode `employees`: the listed employees (BR6, BR27) | PK `(announcement_id, employee_id)`; FK `employee_id` → `employees` RESTRICT | the PK | same | planned |
| `announcement_versions` | One version: text, flags, dates, status, and the content hash (BR1–BR5, BR12) | PK `id`; `UNIQUE (announcement_id, number)`; `UNIQUE (announcement_id, id, content_hash)` (target of the acknowledgement FK); enum `announcement_version_status`; checks below; two partial unique indexes below | `(announcement_id, number DESC)`; `(display_ends_at) WHERE status = 'PUBLISHED'` (expiry job); `(publish_at) WHERE status = 'SCHEDULED'` (schedule job) | same | planned |
| `announcement_recipients` | The recipient snapshot, one row per employee, fixed once (BR8, BR9) | PK `id`; `UNIQUE (announcement_id, employee_id)` (also serves the recipient page by announcement); `UNIQUE (announcement_id, id, employee_id)` (target of the acknowledgement FK); FK `announcement_id` RESTRICT, `employee_id` → `employees` RESTRICT; append-only trigger | the unique key `(announcement_id, employee_id)` for the recipient page and the count; `(employee_id, announcement_id)` for the own list | same | planned |
| `announcement_acknowledgements` | One acknowledgement of one recipient for one version (BR15, BR16) | PK `id`; `UNIQUE (recipient_id, version_id)`; columns `employee_id` and `account_id`, both NOT NULL, stored from the recipient and the token account, so the composite FK below always applies (design review r2b-F1); composite FK `(announcement_id, recipient_id, employee_id)` → recipients; composite FK `(employee_id, account_id)` → `employees (id, account_id)`, so the account is the account of the recipient employee (design review a4-F3); composite FK `(announcement_id, version_id, content_hash)` → versions; `CHECK (content_hash ~ '^[0-9a-f]{64}$')`; append-only trigger | the unique key (recipient lookup); `(version_id, recipient_id)` for the counts, the pending and acknowledged filters, and the reminder anti-join | same | planned |

The composite FK `(employee_id, account_id)` needs `UNIQUE (id, account_id)` on `employees`. The module adds it in two migration steps (r2b-F1):
1. `apps/api/migrations/00025_employees_id_account_id_index.sql`, a goose file with `-- +goose NO TRANSACTION`: `CREATE UNIQUE INDEX CONCURRENTLY employees_id_account_id_key ON employees (id, account_id)`. It does not block writes. Its Down step is `DROP INDEX CONCURRENTLY IF EXISTS employees_id_account_id_key`. `IF EXISTS` makes it work alone and after the Down of step 2.
2. `apps/api/migrations/00026_employees_id_account_id_unique.sql`: `ALTER TABLE employees ADD CONSTRAINT employees_id_account_id_key UNIQUE USING INDEX employees_id_account_id_key`. This step takes a brief ACCESS EXCLUSIVE lock on `employees`. Its Down step is `ALTER TABLE employees DROP CONSTRAINT employees_id_account_id_key`. PostgreSQL drops the backing index when it drops the constraint that owns it, so this Down also removes the index.

`feature/employee-import` also changes `employees` in a separate pipeline. The plan greps its migrations before it fixes the file numbers and must show that the two do not conflict. The change is additive: the primary key `id` is already unique, so no existing row can break it, and `account_id` is `NULL` only for a CANCELLED employee, which has no recipient row, so the FK (MATCH SIMPLE) never applies to it. The plan greps the migrations of the other pipelines (`feature/employee-import`) for a change of `employees` before it fixes the file number (L137, L261).
| `announcement_reminders` | The log of sent reminders; the unique key makes the daily job idempotent (BR22) | PK `(version_id, recipient_id, offset_days)`; FK to versions and recipients RESTRICT; `CHECK (offset_days BETWEEN 0 AND 30)` | the PK | same | planned |
| `announcement_requests` | Idempotency of publish, schedule, expire, and archive (BR14, S11) | PK `(actor_account_id, idempotency_key)`; `request_hash` (BYTEA); `action` (CHECK over `publish`, `schedule`, `expire`, `archive`); `version_id` (the version that the request acted on, so a replay returns the stored result); FK `announcement_id` → `announcements` and `version_id` → `announcement_versions` both `ON DELETE CASCADE`, and `actor_account_id` → `accounts` CASCADE, as `employee_create_requests` [changed 2026-12-23, orchestrator decision after the SQL review: was RESTRICT; a request row is a replay log, not a record, and RESTRICT would block "schedule, cancel the schedule, delete the first DRAFT"] | `(announcement_id)` and `(version_id)` (D02, FK checks); `(created_at)` for a later retention delete | same | planned |

Accepted additions of the migration `00027_announcement.sql` to the table above [2026-12-23, orchestrator decision after the SQL review]:
- FK indexes (D02): `announcement_audience_companies (company_id)`, `announcement_audience_employee_types (employee_type_kind, employee_type_id)`, `announcement_audience_divisions (division_id)`, `announcement_audience_positions (position_id)`, `announcement_audience_locations (location_id)`, `announcement_audience_employees (employee_id)`, `announcement_acknowledgements (employee_id, account_id)`, `announcement_requests (version_id)`.
- Check `announcement_versions_content_hash_format_check` (`content_hash IS NULL OR content_hash ~ '^[0-9a-f]{64}$'`) beside `content_hash_matches_content`.
- Columns `announcement_requests.version_id` and `announcement_requests.action` (with its CHECK) as named in the row above.

### Checks and triggers of `announcement_versions`

| Name | Rule | Source |
|---|---|---|
| `title` and `body` checks | `char_length(title) BETWEEN 1 AND 200`; `char_length(body) BETWEEN 1 AND 20000`; `number > 0` | BR1, BR26 |
| `due_date` check | `due_date IS NULL OR ack_required` | BR1, BR22 |
| status flag checks | DRAFT: `publish_at`, `published_at`, `content_hash`, `ended_at` are null. SCHEDULED: `publish_at` is not null; the others stay null. PUBLISHED, SUPERSEDED, EXPIRED, ARCHIVED: `published_at`, `content_hash`, `display_ends_at`, and `settings_versions` are not null | BR1, BR2, BR12, BR23; L223 (the flag is the status, so old rows need no backfill) |
| `ended_at` check | `ended_at` is not null only for EXPIRED and ARCHIVED, and is the time that the version stopped to accept acknowledgements (the job time or "expire now") | BR12 |
| Partial unique `one_published` | `UNIQUE (announcement_id) WHERE status = 'PUBLISHED'`: one current published version | BR4 |
| Partial unique `one_open_draft` | `UNIQUE (announcement_id) WHERE status IN ('DRAFT','SCHEDULED')`: at most one open version beyond the published one | BR4 |
| Check `content_hash_matches_content` | `content_hash IS NULL OR content_hash = encode(sha256(convert_to(jsonb_build_array(title, body)::text, 'UTF8')), 'hex')`. The stored hash is always the hash of the stored text (design review a4-F1). The precedent is `push_subscriptions.endpoint_hash` (`docs/modules/notification/data.md`) | BR1, BR16, S13 |
| Trigger `announcement_versions_guard` (before update) | Allows only the pairs of BR2 (DRAFT→PUBLISHED, DRAFT→SCHEDULED, SCHEDULED→PUBLISHED, SCHEDULED→DRAFT, PUBLISHED→SUPERSEDED, PUBLISHED→EXPIRED, EXPIRED→ARCHIVED) and the same status (an edit). Per field: `id`, `announcement_id`, `number`, and `created_at` never change. `title`, `body`, `ack_required`, `due_date` change only when `OLD.status` and `NEW.status` are both DRAFT; in every update that moves a version out of DRAFT or out of SCHEDULED they must be equal to the old values. `display_ends_at` changes in DRAFT→DRAFT, or is set from null in a move to PUBLISHED; otherwise equal. `publish_at` is set only in DRAFT→SCHEDULED and cleared only in SCHEDULED→DRAFT. `published_at`, `content_hash`, and `settings_versions` are set from null only in DRAFT→PUBLISHED and SCHEDULED→PUBLISHED, in the same update, and the check above then proves the hash. `ended_at` is set only in PUBLISHED→EXPIRED. Every update from PUBLISHED, SUPERSEDED, EXPIRED, or ARCHIVED changes only `status`, `ended_at`, and `updated_at`. So a publish may carry the publish fields and nothing else | BR2, BR3, D12, D13 |

`content_hash` is NULL while a version is DRAFT or SCHEDULED (the status flag check forces this). The publish UPDATE sets it with the same SQL expression as the check, in the same statement that sets PUBLISHED. The check `content_hash_matches_content` is true for NULL, so it holds for drafts. A draft edit cannot set the hash: the guard trigger and the flag check forbid it. The hash is not a generated column. A generated column would hash every draft save and show a hash that does not prove "published" (BR1; design review r2b-F2).

`content_hash` is the lower-case hex SHA-256 of the JSON array `[title, body]` as `jsonb::text` in UTF-8. A JSON tuple tells an empty value from the text "null" and no delimiter can
appear in the text (L267). The publish `UPDATE` sets it with the same SQL expression as the check, so the Go code never builds the hash. The version response returns it, and the
acknowledgement request sends it back (BR15). The check proves the match on every row, whatever code wrote it.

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
| `ResolveAudienceEmployeeIDs` (platform/placement) | publish, audience count | One statement: ACTIVE employees on the date whose company is in the audience and whose effective assignment (the `GetEffectivePlacement` predicate, `apps/api/internal/platform/placement/queries.sql:84`) matches the filters; division filter with a recursive CTE over `parent_id`; `LIMIT` = the Settings value `announcement.max_recipients` + 1 [changed 2026-12-23: was a code constant] | planned |
| `ClaimRecipientSnapshot` | publish (first publish only) | `UPDATE announcements SET recipients_fixed_at = now(), recipients_fixed_date = @date WHERE id = @id AND recipients_fixed_at IS NULL`; 1 row → this request owns the snapshot; 0 rows → the snapshot exists, the service neither resolves nor inserts (a correction, BR10). It runs under the announcement row lock, so two first publishes cannot both claim (design review a4-F2, AC49) | planned |
| `InsertRecipients` | publish, only after a successful claim | `INSERT … SELECT unnest(@ids)` with no `ON CONFLICT` clause: the claim guarantees an empty set, so a unique violation means a bug and fails the transaction loudly instead of hiding a mismatch. The service checks that the inserted count equals the resolved count and answers 422 `NO_RECIPIENTS` before the insert when the count is zero (the rollback undoes the claim) (BR8) | planned |
| `ListRecipientsForVersion` | recipient table | Join of recipients, employees, and the acknowledgement of the version; filter `pending` (`NOT EXISTS` an acknowledgement for the version) or `acknowledged`; order by `employee_number` (unique index `employees_employee_number_key`) with the recipient id as tie-break; paged (D10). Indexes: `UNIQUE (announcement_id, employee_id)` of the recipients and `(version_id, recipient_id)` of the acknowledgements | planned |
| `CountVersionAcks` | detail, list | `count(*) FILTER` in one statement for a list of version ids; served by `(version_id, recipient_id)`; the recipient count by `UNIQUE (announcement_id, employee_id)` | planned |
| `ListOwnAnnouncements` (platform/announcementread) | `GET /me/announcements`; with `filter=pending` also the landing-page card (BR29) [changed 2026-12-23] | Own recipient rows joined to the visible version (PUBLISHED or EXPIRED) with the own acknowledgement; order `(pending DESC, published_at DESC, id DESC)`; keyset predicate on that key for the cursor; `take` ≤ 20; served by `(employee_id, announcement_id)` | planned |
| `GetOwnAnnouncement`, `LockVersionForShare` | `GET /me/announcements/{id}`, acknowledge | `FOR SHARE` of the version row inside the acknowledge transaction (BR15; L356 pattern) | planned |
| `InsertAcknowledgement` | acknowledge | The service reads the employee by the token account, then the own recipient row by `(announcement_id, employee_id)`, takes the version `FOR SHARE`, and inserts with `employee_id` and `account_id` from those rows. `INSERT … ON CONFLICT (recipient_id, version_id) DO NOTHING RETURNING` is intended here: a repeat is a valid answer (AC28). Before the insert, the service looks for an existing row of this recipient for the requested `version_id`: a row with the same hash is returned with 200, also when the version is no longer current (BR16). Only without such a row does an old version answer 409 (BR15). On no row the service re-reads the existing row and compares its `content_hash` and `account_id` with the request; a difference is an error, never a silent success (L393) | planned |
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

The module registers six catalog entries (owner module `announcement`; they form the announcement category of Settings, as the category view of `docs/modules/settings/README.md` shows parameters per feature module) [changed 2026-12-23: three entries added, user decision Q3]. The delta is in `docs/modules/settings/README.md` → Delta of the announcement job. No other Settings row changes and no generic parameter is added; the user plans a later revision of the Settings module per built module.

| Key | Value type | Schema (limits) | Scope levels | Sensitive | First value | Status |
|---|---|---|---|---|---|---|
| `announcement.ack_required_default` | boolean | `true` or `false` | global | no | `true` [Menebak] | planned |
| `announcement.default_display_days` | integer, unit days | 1 to 365 | global | no | 14 [Menebak] | planned |
| `announcement.reminder_offsets` | object | `{"days": [integer 0 to 30], unique, up to 5 items}` | global | no | `{"days":[1]}` [Menebak] | planned |
| `announcement.max_recipients` | integer, unit employees | 1 to 20,000 (the ceiling is the protection limit of S22; the EXPLAIN check runs at it) | global | no | 5,000 [Menebak] | planned |
| `announcement.max_listed_employees` | integer, unit employees | 1 to 1,000 (the spec `maxItems` of the employee list is 1,000) | global | no | 500 [Menebak] | planned |
| `announcement.reminder_hour` | integer, hour of day in `Asia/Jakarta` | 0 to 23 | global | no | 8 [Menebak] | planned |

The six keys are non-sensitive, so the catalog sync writes the first value once (the `FirstValue` rule of `docs/modules/settings/README.md` → Web Push decision A12).
A reader fails closed on `ErrNoValue`: a publish without a version of `default_display_days` answers 422 and names the key (never a code default, Settings BR7).

## Text format (BR28) [new 2026-12-23]

The column `announcement_versions.body` holds Markdown text in a closed subset. The database checks only the length (`char_length(body) BETWEEN 1 AND 20000`); it does not parse Markdown. Two code places enforce the subset and must agree: the check of the server (`apps/api/internal/modules/announcement/markdown.go`, validation only, at every draft save and at the publish) and the renderer of the web app (`apps/web/src/lib/markdown-lite`, a pure parser plus a React component, no `dangerouslySetInnerHTML`, no new dependency; FS03, simplicity first).

Grammar:
- Block: paragraph (a blank line separates paragraphs; a single newline becomes a line break); bullet list (consecutive lines that start with "- "; one level).
- Inline: bold `**text**` (not nested, not inside a link text); link `[text](target)` where `text` holds no `[` or `]`. The `target` is everything up to the first `)`. A target with a space is a link syntax with an invalid target (the next bullet) [changed 2026-12-23, review d5-F1: was "not a link"].
- Everything else is literal text. The renderer builds React elements only for the five forms above: paragraph, line break, list with items, bold, anchor.
- A valid target: starts with `https://`, has a non-empty host, is at most 2,048 characters [Kemungkinan Besar: the usual URL limit of browsers and sitemaps], and has no space and no control character. The server answers 422 for any `[text](target)` whose target is not valid, and for image syntax `![text](target)`. The renderer makes an anchor only for a valid target and shows the raw text of any other `[text](target)`; so an old row can never produce an unsafe anchor.
- The anchor has `rel="noopener noreferrer nofollow"` and `target="_blank"`.

Test vectors (the server test and the renderer test both use the same list; each side copies it):

| # | Input body | Server | Renderer |
|---|---|---|---|
| V1 | `Halo **tim**` | accepted | one paragraph, bold "tim" |
| V2 | `- satu` newline `- dua` | accepted | one list, two items |
| V3 | `[situs](https://x.id/p?q=1)` | accepted | one anchor with the `rel` and `target` above |
| V4 | `[a](http://x.id)` | 422 | literal text, no anchor |
| V5 | `[a](javascript:alert(1))` | 422 | literal text, no anchor |
| V6 | `[a](data:text/html,x)` | 422 | literal text, no anchor |
| V7 | `![i](https://x.id/i.png)` | 422 | literal text, no element |
| V8 | `<b>x</b>` and `<img src=x onerror=alert(1)>` | accepted | literal text, no element |
| V9 | `# judul` and `*miring*` | accepted | literal text |
| V10 | a link target of 2,049 characters | 422 | literal text, no anchor |
| V11 | `[a](https://x.id/a b)` | 422 (the target holds a space) [changed 2026-12-23, review d5-F1: was accepted] | literal text, no anchor |

The `title` is plain text and never parsed. The `content_hash` covers the raw Markdown text (BR1).

## Normalization

| Table | Determinants | Check | Form |
|---|---|---|---|
| `announcements` | `id` | Each column depends on the announcement. The company name is read by join, not stored. `created_by_name` is stored because the actor may be deleted later | BCNF (one stored derived value, named) |
| `announcement_versions` | `id`; `(announcement_id, number)` | Each column depends on the version. `content_hash` and `settings_versions` are derived and stored on purpose: the proof that the text and the parameters that applied are fixed (BR1, BR23) | BCNF |
| `announcement_audience_*` | the composite PK | Link tables; no other column | BCNF |
| `announcement_recipients` | `id`; `(announcement_id, employee_id)` | The employee name, number, and state are read by join | BCNF |
| `announcement_acknowledgements` | `id`; `(recipient_id, version_id)` | `content_hash` is copied from the version on purpose so that the composite FK proves the text; `announcement_id` repeats the version's and `employee_id` repeats the recipient's, to build the composite FKs that prove the account (a4-F3) | BCNF with three named repeated columns |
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
- The stored `content_hash` is the hash of the stored title and body: the check `content_hash_matches_content` (BR16).
- An acknowledgement account is the account of the recipient employee: the composite FK `(employee_id, account_id)` (BR17).
- Only one request sets `recipients_fixed_at`: the conditional claim under the announcement row lock (BR8).

## Required plan checks

The plan carries each item as a task with a Verification, and the review gate reads the attached output.

| Check | Rule | Detail |
|---|---|---|
| `EXPLAIN (ANALYZE, BUFFERS)` of `ListRecipientsForVersion` at `take = 500`, filters `pending` and `acknowledged`, and of `CountVersionAcks` | ADR 0026; S22 | Run on a version that has the ceiling of recipients (20,000, the schema ceiling of `announcement.max_recipients`) and about half acknowledged [changed 2026-12-23]. Attach the output. No sequential scan of `announcement_recipients` beyond the version's rows, and the sort by `employee_number` does not spill to disk. A plan that fails adds an index before the route is done |
| `EXPLAIN` of `ListOwnAnnouncements` with a cursor | S22 | Uses `(employee_id, announcement_id)`; no sort of the whole feed of an employee |
| Parallel test of the first publish | D14, T07 | AC49: one claim wins |
| DB tests of the guard trigger, the hash check, and the account FK | D13 | AC51 |

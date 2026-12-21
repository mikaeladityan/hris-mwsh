# Soft Delete — Trash, Restore, Clean Trash, Suspend (D11)

Soft delete is not the default. Use it only when users must restore data, or when history still
references the row (divisions, users; target: employees). Posted records are never deleted; they change
status or get a reversal (S13). Everything else uses hard delete with the activity log as history.
Accounts use status (suspend) instead of `deleted_at`. The existing example is the Division
"hide" and "show" pair (`HideDivision`, `ShowDivision` in `apps/api/internal/modules/rbac/queries.sql`).

## Lifecycle

```
active (deleted_at IS NULL)
  │  DELETE /{slug}  → UPDATE ... SET deleted_at = now() AT TIME ZONE 'UTC' WHERE slug = @slug AND deleted_at IS NULL
  ▼
trashed (deleted_at IS NOT NULL)   ← POST /{slug}/restore sets deleted_at = NULL
  │  DELETE /trash/clean → DELETE ... WHERE deleted_at IS NOT NULL   (manual, permissioned)
  │  retention job: deleted_at older than 90 days and no FK reference → <table>_archive
  ▼
archived (<table>_archive)         ← no restore endpoint; the row left the live table
  │  retention job: archived_at older than 365 days → hard delete
  ▼
gone
```

Clean trash is a user action with the module's delete permission and an activity log entry
(`CLEAN`). The rule, the retention limits, and the list of backlog tables: D11
(`backend-dev-flow/references/rules/data.md`). This file holds the how-to.

## 1. Schema

Pattern for the target `employees` table (not existing code):

```sql
CREATE TABLE employees (
    id         TEXT PRIMARY KEY,
    slug       VARCHAR(100) NOT NULL,
    -- ...
    deleted_at TIMESTAMP(3),
    updated_by TEXT
);
CREATE INDEX employees_deleted_at_idx ON employees (deleted_at);
CREATE INDEX employees_active_updated_at_idx ON employees (updated_at) WHERE deleted_at IS NULL;
-- A slug that is reusable after delete needs a partial unique index:
CREATE UNIQUE INDEX employees_slug_active_key ON employees (slug) WHERE deleted_at IS NULL;
```

Checklist:
- [ ] `deleted_at TIMESTAMP(3)`, nullable.
- [ ] NEW table: a partial index on active rows for each list query (above). The `deleted_at`-leading
      indexes are the older shape in existing tables.
- [ ] NEW table: a `<table>_archive` table and a retention job (§6).
- [ ] A unique column that must be reusable after delete uses a partial unique index. Otherwise the create
      and restore paths map the unique violation (`23505`) to a business error.
- [ ] `ON DELETE RESTRICT` on foreign keys from history tables, so clean trash cannot delete a
      referenced row (map `23503` to 409).

## 2. Service reads

Every normal read filters `deleted_at IS NULL`. The trash list uses a query parameter that picks the branch:

```sql
WHERE (sqlc.arg(trash)::bool AND deleted_at IS NOT NULL) OR (NOT sqlc.arg(trash)::bool AND deleted_at IS NULL)
```

A detail lookup treats a trashed row as missing: a `pgx.ErrNoRows` error, or `row.DeletedAt.Valid`, returns the not-found
error (`GetDivision` in `apps/api/internal/modules/rbac/service_division.go`). A worker that must see trashed rows reads
without the filter and says so in a comment.

## 3. Soft delete and restore

Delete is a conditional update on `deleted_at IS NULL` with `:execrows`, so a parallel delete cannot run twice (D12).
A row count of 0 returns the not-found or wrong-state error. See `../../backend-module/templates/04-service.md`.

Restore is the mirror: `WHERE slug = @slug AND deleted_at IS NOT NULL`, `SET deleted_at = NULL`.
Map `23505` on restore when another active row now owns a unique value.

Routes (the spec fixes the paths; a static path like `/trash/clean` is a more specific pattern than `/{slug}`):

| Route | Permission | Activity |
|---|---|---|
| `DELETE /{slug}` | `<module>:delete` | `DELETE` |
| `POST /{slug}/restore` | `<module>:restore` (or `:delete` when the module has no restore key) | `UPDATE` |
| `DELETE /trash/clean` | `<module>:delete` | `CLEAN` |
| `GET /?trash=true` | `<module>:read` | — |

## 4. Status instead of `deleted_at` (accounts)

`accounts` has no `deleted_at`. `status` is `PENDING | ACTIVE | SUSPENDED` (`ENUM "STATUS"`).
- Suspend and unsuspend are conditional status updates; a suspended account fails `Guard.RequireActive` (403).
- Hard delete is allowed only from `SUSPENDED`, re-checked in the write:
  `DELETE FROM accounts WHERE id = @id AND status = 'SUSPENDED'` with `:execrows`; a row count of 0 → 404 (TOCTOU guard).
- An actor cannot suspend or delete their own account, and protected roles stay under system control.

## 5. Tests

- A trashed row is absent from the list and the detail (404), and present in `?trash=true`.
- Delete twice → 400 the second time; restore of an active row → 400.
- Two parallel deletes → one success (T07).
- Clean trash removes only trashed rows; a referenced row returns 409 and stays.
- A unique value of a trashed row: reusable (partial unique) or a clear 400 (full unique), as the module decided.
- NEW table, retention job (§6): an unreferenced row trashed 91 days ago moves to `<table>_archive`;
  a referenced row and a row trashed 89 days ago stay; an archive row 366 days old is deleted.
  Pass `now` into the service function, so the test needs no clock fake.
- NEW table, FK list: a test reads the inbound FKs from `pg_constraint`
  (`contype = 'f' AND confrelid = '<table>'::regclass`) and compares them with the job's
  `NOT EXISTS` list. A new FK then fails the test until the job checks it.

## 6. Retention job (NEW soft-delete tables)

The limits and the backlog tables: `../../backend-dev-flow/references/rules/data.md` → D11.
This section shows the code.

**Archive table.** A migration creates it with the live columns plus `archived_at`:

```sql
CREATE TABLE employees_archive (
    id          TEXT PRIMARY KEY,            -- the live id; no default
    slug        VARCHAR(100) NOT NULL,       -- no unique index: a new active row can reuse the slug
    -- ... every other live column, same types ...
    deleted_at  TIMESTAMP(3) NOT NULL,
    archived_at TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX employees_archive_archived_at_idx ON employees_archive (archived_at);
```

The archive has no foreign keys and no business unique constraints. It holds the row for
audit only. No endpoint restores or lists it unless the module docs decide one.

**Archive step.** One statement in one transaction, one bounded batch per call:

```sql
-- name: ArchiveTrashedEmployees :execrows   (pattern for the target employees table, not existing code)
WITH picked AS (
    SELECT e.id FROM employees e
    WHERE e.deleted_at < @cutoff::timestamp
      AND NOT EXISTS (SELECT 1 FROM employment_contracts c WHERE c.employee_id = e.id)
      AND NOT EXISTS (SELECT 1 FROM leave_requests lr WHERE lr.employee_id = e.id)
    ORDER BY e.deleted_at, e.id
    LIMIT @batch::int
    FOR UPDATE SKIP LOCKED
), moved AS (
    DELETE FROM employees e USING picked
    WHERE e.id = picked.id AND e.deleted_at < @cutoff::timestamp
    RETURNING e.*
)
INSERT INTO employees_archive (id, slug, /* every column */ deleted_at, archived_at)
SELECT id, slug, /* every column */ deleted_at, now() AT TIME ZONE 'UTC' FROM moved;
```

```go
// service.go — cutoff is now minus 90 days; the batch is 500 rows
const retentionBatch = 500

func (s *Service) ArchiveTrashedEmployees(ctx context.Context, now time.Time) (int64, error) {
    cutoff := now.AddDate(0, 0, -90)
    return store.New(s.pool).ArchiveTrashedEmployees(ctx, store.ArchiveTrashedEmployeesParams{Cutoff: cutoff, Batch: retentionBatch})
}
```

The purge step is `DELETE FROM employees_archive WHERE id IN (SELECT id ... WHERE archived_at < @cutoff ORDER BY archived_at LIMIT @batch)`,
with a cutoff of 365 days.

Rules:
- Add one `NOT EXISTS` for **every** inbound FK, including `CASCADE` and `SET NULL` ones. Read the
  inbound FKs from the migrations. In the pattern, they are `employment_contracts.employee_id`
  and `leave_requests.employee_id` (both `RESTRICT`).
- A `RESTRICT` FK is the backstop: a race fails the batch, the transaction rolls back, and the
  next run retries. A `CASCADE` FK has no backstop, so a reference to a soft-delete table uses
  `ON DELETE RESTRICT` (§1).
- Re-check `deleted_at < cutoff` in the `DELETE`, so a row restored during the run stays.
- Write the column list in full. `SELECT *` breaks when a migration adds a column.
- The job and its schedule: `backend-jobs` → `references/schedules.md` → Retention job.

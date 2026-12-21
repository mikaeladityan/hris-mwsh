# Step 3 — `queries.sql` and sqlc (no repository layer)

There is no repository file (A05). The data layer is `queries.sql`, and sqlc generates `store/`. The service calls
`store.New(pool)` or `store.New(tx)`. Copy `apps/api/internal/modules/rbac/queries.sql` and `apps/api/internal/modules/master/queries.sql`.

## `sqlc.yaml` entry

Add one block to `apps/api/sqlc.yaml`. Copy the `master` block and change the two paths:

```yaml
  - engine: postgresql
    schema: migrations
    queries: internal/modules/employee/queries.sql
    gen:
      go:
        package: store
        out: internal/modules/employee/store
        sql_package: pgx/v5
        emit_interface: false
        emit_empty_slices: true
        emit_json_tags: false
```

Then run `go tool sqlc generate` in `apps/api` and commit `store/`. `bun run --cwd apps/api sqlc:diff` must print no diff.

## `queries.sql`

```sql
-- name: ListEmployees :many
SELECT * FROM employees
WHERE ((sqlc.arg(trash)::bool AND deleted_at IS NOT NULL) OR (NOT sqlc.arg(trash)::bool AND deleted_at IS NULL))
  AND (sqlc.narg(search)::text IS NULL OR name ILIKE '%' || sqlc.narg(search)::text || '%')
  AND (sqlc.narg(status)::"STATUS" IS NULL OR status = sqlc.narg(status)::"STATUS")
ORDER BY
  CASE WHEN sqlc.arg(sort)::text = 'name_asc' THEN name END ASC,
  CASE WHEN sqlc.arg(sort)::text = 'updated_desc' THEN updated_at END DESC,
  id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountEmployees :one
SELECT count(*) FROM employees
WHERE ((sqlc.arg(trash)::bool AND deleted_at IS NOT NULL) OR (NOT sqlc.arg(trash)::bool AND deleted_at IS NULL))
  AND (sqlc.narg(search)::text IS NULL OR name ILIKE '%' || sqlc.narg(search)::text || '%');

-- name: GetEmployeeBySlug :one
SELECT * FROM employees WHERE slug = @slug AND deleted_at IS NULL;

-- name: InsertEmployee :one
INSERT INTO employees (id, slug, name, email, updated_at, updated_by)
VALUES (@id, @slug, @name, sqlc.narg(email), now() AT TIME ZONE 'UTC', @updated_by)
RETURNING *;

-- name: UpdateEmployee :one
UPDATE employees
SET name = COALESCE(sqlc.narg(name), name), updated_at = now() AT TIME ZONE 'UTC', updated_by = @updated_by
WHERE slug = @slug AND deleted_at IS NULL
RETURNING *;

-- name: SoftDeleteEmployee :execrows
UPDATE employees SET deleted_at = now() AT TIME ZONE 'UTC', updated_by = @updated_by
WHERE slug = @slug AND deleted_at IS NULL;

-- name: RestoreEmployee :execrows
UPDATE employees SET deleted_at = NULL, updated_by = @updated_by
WHERE slug = @slug AND deleted_at IS NOT NULL;

-- name: CleanEmployeeTrash :execrows
DELETE FROM employees WHERE deleted_at IS NOT NULL;
```

## Rules

- **Optional filters.** `sqlc.narg` with an `IS NULL` branch; the service passes a nil pointer for "no filter" and never an empty string (L049).
- **Sort whitelist (D05).** The spec enum is the contract. The query maps each key to a fixed `CASE` branch. Add the unique `id` last (D10).
- **Pagination (D10).** One `LIMIT/OFFSET` query plus one `count` query. The handler calls `httpx.CheckListWindow(page, take)` first.
- **Search.** Escape `%`, `_`, and `\` in the search text before it enters an `ILIKE` pattern (`likeEscaper` in `apps/api/internal/modules/master/service.go`).
- **No N+1 (D09).** Read many rows with `= ANY(@ids::text[])`, never in a loop.
- **Time.** Write `now() AT TIME ZONE 'UTC'`, never bare `now()` (D04).
- **Atomic writes (D12).** A state change is one conditional `UPDATE ... WHERE <expected state>` with `:execrows`. A count of 0 → 404 or 409.
- **Locks.** A check-then-act reads with `FOR UPDATE` inside `db.InTx` (D14, `../../backend-database/references/queries.md` → Row locks).
- **Bulk writes.** `unnest(...)` arrays or `:copyfrom`, one statement per chunk of 500 (L145).
- SQL lives only in `queries.sql`. No string-built SQL and no `database/sql` (D04, BSEC003).

# Rules D — Data, SQL, and Migrations

How-to details (commands, query syntax, troubleshooting) live in the `backend-database` skill.
This file states the rules and why they exist. Examples that name `Employee`, `LeaveRequest`, or
`LeaveBalance` are patterns for future HRIS modules, not existing code.

The stack: PostgreSQL, `pgx` v5 (`pgxpool`), `sqlc` (reads `apps/api/migrations/` as its schema),
`goose` (migrations, embedded in `cmd/migrate`). SQL lives only in `queries.sql` files.

## D01 — Migrations

- A migration is one file in `apps/api/migrations/`, named with the next 5-digit number
  (`00001_hris_init.sql`). It starts with `-- +goose Up` and ends with `-- +goose Down`.
- Write the `Down` section too: `cmd/migrate down` reverts one goose migration.
- A function or trigger body sits between `-- +goose StatementBegin` and `-- +goose StatementEnd`.
- One logical change per migration, so a review and a revert cover exactly one change.
- Never edit a migration after it ran anywhere outside your machine. A fix is a new migration.
- River tables come from River's own migrator, which `cmd/migrate` runs after the goose files (ADR 0034 item 2). Never write River tables by hand.
- Apply with `bun run --cwd apps/api migrate`. The test database uses `bun run --cwd apps/api test:setup`
  (it sources `.env.test`). Run `migrate down` only on your own development or `_test` database, after the user agrees.
- After a migration, run `go tool sqlc generate` in `apps/api` and commit the `store/` changes (D06).

## D02 — Indexes

Every column in a `WHERE`, `ORDER BY`, or join of a frequent query needs an index before merge.

| Query pattern | Required index |
|---|---|
| `WHERE unique_col = $1` | `UNIQUE` constraint or unique index |
| `WHERE fk_id = $1` | `CREATE INDEX` on the child column; Postgres does not index foreign keys |
| `ORDER BY updated_at DESC` with pagination | index on `updated_at` |
| `WHERE status = $1 ORDER BY updated_at` | composite `(status, updated_at)`: equality columns first, then the sort column |
| `WHERE deleted_at IS NULL` on a soft-delete table | partial index `… WHERE deleted_at IS NULL` |
| `ILIKE '%x%'` search | GIN trigram: `CREATE INDEX <table>_name_trgm_idx ON <table> USING gin (name gin_trgm_ops)` |
| prefix `LIKE 'x%'` | B-tree is enough |

`pg_trgm` is created in the first migration. Name every index and constraint so its name stays
stable. Run `EXPLAIN ANALYZE` on new list and search queries (`backend-database` → `references/performance.md`).

## D03 — Transactions

Two or more writes that must succeed together run in one transaction through `db.InTx`
(`apps/api/internal/platform/db/db.go`). It commits when the function returns nil, rolls back on an error, and rolls back and re-panics on a panic.

```go
err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
    q := store.New(tx)
    if err := q.ApproveLeaveRequest(ctx, args); err != nil { return err }
    return q.InsertLeaveRequestChange(ctx, change)
})
```

- Every call inside the function uses `tx` (through `store.New(tx)`), never the pool. A pool call runs outside the transaction.
- An error returned from the function rolls everything back.
- No network I/O inside the function (object storage, HTTP). Locks stay held while you wait. Do the I/O before, or after the commit.
- Large batches commit per chunk (500 rows), not one huge transaction.
- A job that must commit with the data is inserted with `InsertTx` in the same transaction (J02).
- A map of an error to a business error happens after `InTx` returns, or the function returns the `*httpx.AppError` itself.

## D04 — No string-built SQL (BSEC003)

```sql
-- apps/api/internal/modules/<module>/queries.sql
-- name: GetDivisionBySlug :one
SELECT id, name, slug FROM divisions WHERE slug = sqlc.arg(slug)::text AND deleted_at IS NULL;

-- name: ListDivisionsByIDs :many
SELECT id, name FROM divisions WHERE id = ANY(sqlc.arg(ids)::text[]) ORDER BY id;
```

```go
// ❌ SQL injection, and sqlc cannot check it
rows, err := pool.Query(ctx, fmt.Sprintf("SELECT * FROM divisions WHERE name = '%s'", name))

// ✅ a generated method: every value is a bound parameter
row, err := store.New(pool).GetDivisionBySlug(ctx, slug)
```

- `check:security` (BSEC003) flags `fmt.Sprintf` with SQL. `depguard:no-database-sql` refuses `lib/pq`, `sqlx`, and `gorm`.
- `go tool sqlc diff` fails when `store/` differs from the generated code or a query does not compile against the migrations.
- Use `sqlc.arg(name)::type` for a parameter and `sqlc.narg(name)` for an optional one.
- A SQL fragment that changes the query shape (a sort column) is a `CASE` or a separate named query, never a string (D05).
- Write the reason in a SQL comment when a query uses a lock, `FOR UPDATE`, or an advisory lock.

## D05 — Sort whitelist

Column names cannot be bind parameters. The spec lists the sort keys as an `enum`
(`packages/contract/openapi/components/`). The SQL maps each key to a fixed branch:

```sql
-- name: ListEmployees :many
SELECT … FROM employees
ORDER BY
  CASE WHEN sqlc.arg(sort_by)::text = 'name' AND sqlc.arg(sort_dir)::text = 'asc'  THEN name END ASC,
  CASE WHEN sqlc.arg(sort_by)::text = 'name' AND sqlc.arg(sort_dir)::text = 'desc' THEN name END DESC,
  slug ASC;   -- unique tie-break (D10)
```

The request validator refuses a sort key outside the enum with 422 before the handler runs.
HRIS has no sortable list yet; this is a pattern.

## D06 — Generated code current, enums in parity

- `go tool sqlc diff` (script `sqlc:diff`, part of the gate) passes after every migration or query change.
  A stale `store/` hides or invents columns.
- A SQL `enum` that the wire uses has the same values as its spec `enum`.
  `bun scripts/check-parity.ts --strict` fails on a difference (enum-parity).
- Never hand-edit `store/` or `internal/contract/api.gen.go`.

## D07 — Types

| Data | Postgres type | Why |
|---|---|---|
| Money, price, rate | `numeric(p,s)` (amounts 18,2; unit prices 20,4) | Floats round; `0.1 + 0.2 != 0.3` |
| Fractional quantity (hours, leave days) | `numeric(18,2)` | Same reason |
| Whole-unit count | `integer` | Counts are whole |
| Timestamp | `timestamp(3)` holding the UTC wall clock; write `now() AT TIME ZONE 'UTC'`, never a bare `now()` | The existing schema stores UTC without a zone; a bare `now()` would store the server zone |
| Calendar date | `date` | A date is not a timestamp |
| Internal id | `text` holding a UUID, from `gen_random_uuid()::text` | Follow the neighbor table |
| Status / kind | a Postgres `enum` + the spec `enum` | Invalid values cannot exist (G12) |
| Client IP (new column) | `inet` | Valid by type |
| Free-form metadata | `jsonb` | Only for data with no fixed shape |
| Table name | `snake_case_plural`; columns `snake_case` | Matches the existing schema |

Never do float arithmetic or float rounding on money, a rate, or a fractional quantity. Sum and
round with an exact decimal type, and convert once at the edge. ADR 0031 does not choose the Go
decimal type (`pgtype.Numeric` carries the value; a decimal library such as `shopspring/decimal`
is only an indirect dependency today). Ask the user before the first money module chooses one.
No machine check exists for this rule: review reads every `float64` near money.

## D08 — Atomic counters

```sql
-- name: DeductLeaveBalance :execrows
UPDATE leave_balances SET days = days - sqlc.arg(days)::numeric
WHERE id = sqlc.arg(id)::text AND days >= sqlc.arg(days)::numeric;
```

```go
n, err := q.DeductLeaveBalance(ctx, args)
if err != nil { return err }
if n == 0 { return httpx.BadRequest("Saldo cuti tidak cukup", "LEAVE_BALANCE_INSUFFICIENT") }
```

The database serializes the update; zero affected rows means not enough balance. Never read the
balance, compute in Go, and write it back. A balance with a movement log changes only through one
shared posting function that locks rows in a fixed order and writes the balance and the movement together.

## D09 — No N+1

```go
// ❌ one query per employee
for _, e := range employees { contracts, _ := q.ListContractsByEmployee(ctx, e.ID) }

// ✅ one query for all ids, then group in memory
rows, err := q.ListContractsByEmployees(ctx, ids)   // WHERE employee_id = ANY(@ids::text[])
```

Bulk insert or upsert: one `INSERT … SELECT … FROM unnest(@a::text[], @b::text[]) ON CONFLICT … DO UPDATE`
per chunk, or `pgx.Batch`. Never loop a single-row write per CSV row. Find candidates by reading
each `for` loop in a service for a `store` or `pool` call.

## D10 — Pagination

Lists use offset pagination.

- The spec caps `take` with `maximum` (use the neighbor module's value; a paged list allows up to 500, ADR 0026).
- Every list handler calls `httpx.CheckListWindow(page, take)`
  (`apps/api/internal/platform/httpx/listwindow.go`): `page × take` stays at or below `httpx.MaxListWindow` (10,000, ADR 0013). It returns the 422 on `page`.
- `ORDER BY` ends with a unique column, so equal sort values keep a stable order.
- Run the page query and the count query on the pool; return the paged list shape of
  `packages/contract/openapi/components/common.yaml` (`items`, `total`, `page`, `take`, `query`).
  The echoed `query` lets the frontend restore its filters.
- A non-paginated lookup returns an array of the item type, never an `{ items }` wrapper.

## D11 — Delete strategy

Choose a strategy per table when you create it, and write the choice in the module's
`docs/modules/<module>/data.md`.

| Strategy | Use for | Delete operation |
|---|---|---|
| **Never delete** | Posted records: approved leave, payroll runs, approvals and their changes, attendance events | No delete endpoint. A reversal or correction row (S13) or a status change |
| **Hard delete** | Data with no restore need and no references | `DELETE`; map SQLSTATE `23503` to 409 when children exist |
| **Soft delete (trash)** | Master data that users restore or that history references (divisions, users) | `UPDATE … SET deleted_at = … WHERE id = … AND deleted_at IS NULL`, plus restore and clean-trash endpoints |
| **Status (suspend)** | Accounts: a user must stop working but keep history | `status = 'SUSPENDED'`; hard delete only from `SUSPENDED` |

A soft-delete table MUST have:
1. A `deleted_at timestamp(3)` column.
2. Every normal read filters `deleted_at IS NULL`; only the trash list reads `deleted_at IS NOT NULL`.
3. A partial unique index for each unique column that must be reusable after delete; otherwise the restore path maps `23505` to a business error.
4. A restore endpoint and a clean-trash endpoint, each with an activity log entry.

A NEW soft-delete table MUST also have (user decision 2026-10-20):
5. A partial index on active rows for each list query: `CREATE INDEX <table>_active_<column>_idx ON <table> (<column>) WHERE deleted_at IS NULL`.
6. A `<table>_archive` table and a retention River periodic job (`backend-jobs`). Each run moves rows with `deleted_at` older than **90 days** to the archive in one transaction, skips rows that a foreign key still references, then deletes archive rows with `archived_at` older than **365 days**.
7. A test for the job: an old unreferenced row moves, a referenced row stays, a young row stays, an old archive row is deleted.

**Gap (existing tables).** `divisions` and `users` carry `deleted_at` and follow rules 5–7 in no way:
HRIS has no `<table>_archive` table and no retention job for them. Adding retention is its own planned task.
Until then, clean trash stays a manual, permissioned action.

## Concurrency and integrity (D12–D14)

A service check that reads, decides, and then writes is correct for one request at a time. Two
users, a double click, or a retry run it twice at once, and both reads see the old state.
D12–D14 make the database the final judge. T07 proves each case with parallel calls.

## D12 — Conditional state transitions and optimistic locks

The client sends the `version` it read as `expected_version`. The write states the expected
version or status, and the affected row count decides the outcome.

```sql
-- name: ApproveLeaveRequest :execrows
UPDATE leave_requests SET status = 'APPROVED', version = version + 1
WHERE id = sqlc.arg(id)::text AND version = sqlc.arg(expected_version)::int AND status = 'SUBMITTED';
```

```go
n, err := q.ApproveLeaveRequest(ctx, args)
if err != nil { return err }
if n != 1 { return errStaleVersion() }   // 409 STALE_VERSION
```

- Wrong status → 409 with a specific code; stale version → 409 `STALE_VERSION`. The client reloads.
- The response carries `version` so the next edit can send it.
- Test T07: parallel approvals of one request → exactly one success, the rest 409, one change row.

## D13 — Database constraints back every invariant

The service checks "is this code free?" and two requests both see "yes". A service check alone
loses every race. A constraint never does.

```sql
-- apps/api/migrations/<n>_<name>.sql
CREATE UNIQUE INDEX user_signatures_one_active_per_user ON user_signatures (user_id) WHERE deactivated_at IS NULL;
ALTER TABLE leave_balances ADD CONSTRAINT leave_balances_days_nonnegative_check CHECK (days >= 0);
-- one idempotency key per actor scope (S11)
ALTER TABLE leave_requests ADD CONSTRAINT leave_requests_idem_key UNIQUE (idempotency_scope, idempotency_key);
```

- Name every constraint and partial index.
- Map the violation to a business error by constraint name (`pgErr.ConstraintName`, E03).
- A rule that needs another table's data uses a conditional write (D12) or a locked read (D14).
- Add a `CHECK` for the shape of client text (minimum length, key format).

## D14 — Check-then-act in one transaction with locked rows

Two leave requests use the last day of one balance. Both read `days = 1`, both pass, and the
balance goes to `-1`. Prefer one conditional statement (D08, D12). When the decision needs
several rows, lock them first, in a fixed order, in the same transaction.

```sql
-- name: LockLeaveRequest :one
SELECT id, version, status FROM leave_requests WHERE id = sqlc.arg(id)::text FOR UPDATE;
```

- Global or cross-row decisions use a transaction-scoped advisory lock taken as the first statement:
  `SELECT pg_advisory_xact_lock(@lock_key::bigint)` (see `apps/api/internal/modules/rbac/queries.sql`
  and `apps/api/internal/modules/auth/queries.sql`). Postgres releases it at commit or rollback.
- Take locks in the documented order. RBAC: the account session lock, then `lockDivisionTree` → `lockPositionOrder` → `lockRbacGrant`
  (`apps/api/internal/modules/rbac/helpers.go`). Every writer of the account refresh tokens takes the per-account lock first.
  A module with several lock kinds writes its order in its module docs.
- `FOR UPDATE` on a missing row locks nothing: treat `pgx.ErrNoRows` as `NotFound`, not as zero.
- Never pass a value read in one transaction into a write in another.
- Test T07: a deterministic race. Hold the lock in a test transaction, start the calls, wait until
  they block, release, then assert one success and the final state
  (`apps/api/internal/modules/rbac/lockwait_test.go`).

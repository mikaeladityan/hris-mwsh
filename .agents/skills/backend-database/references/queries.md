# Query Patterns

## Default: sqlc queries

Every query is a named statement in `apps/api/internal/modules/<module>/queries.sql`. `sqlc` turns it into a
typed method of `store.Queries` in `apps/api/internal/modules/<module>/store/`. Do not edit `store/` by hand.

```sql
-- name: GetDivision :one
SELECT * FROM divisions WHERE id = @id;

-- name: InsertDivision :one
INSERT INTO divisions (id, name, slug, parent_id, updated_at)
VALUES (gen_random_uuid()::text, @name, @slug, sqlc.narg(parent_id), now() AT TIME ZONE 'UTC')
RETURNING *;
```

- Annotations: `:one` (one row, `pgx.ErrNoRows` when none), `:many`, `:exec`, `:execrows` (row count).
- `@name` and `sqlc.arg(name)` are required parameters; `sqlc.narg(name)` is nullable.
- A service builds `store.New(pool)` for a read, or `store.New(tx)` inside `db.InTx`.
- Examples: `apps/api/internal/modules/rbac/queries.sql` and `apps/api/internal/modules/user/queries.sql`.
- Run `go tool sqlc generate` in `apps/api` after each edit. `bun run --cwd apps/api sqlc:diff` must print no diff.
- A shared query (liveness, authenticate, act-as) lives in `apps/api/internal/platform/db/queries.sql`.
  A module never imports the store of another module (A02).
- Time: write `now() AT TIME ZONE 'UTC'` in SQL, not bare `now()` (D07).

## Enums

```sql
CREATE TYPE "STATUS" AS ENUM ('PENDING', 'ACTIVE', 'SUSPENDED');
```

sqlc generates a Go string type with constants (`store.STATUSACTIVE`). The OpenAPI spec lists the same
values (`packages/contract/openapi/`). `bun scripts/check-parity.ts --strict` compares the two. Add a value in
its own migration and in the spec in the same change.

## Optional filters

Use `sqlc.narg` with an `IS NULL` branch. Pass a nil pointer for "no filter".

```sql
WHERE (sqlc.narg(parent_id)::text IS NULL OR parent_id = sqlc.narg(parent_id)::text)
  AND (sqlc.narg(search)::text IS NULL OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0)
```

Never pass an empty string for "no filter": it matches nothing or everything (L049). Use a helper such
as `nargNonEmpty` in `apps/api/internal/modules/rbac/helpers.go`. Substring search on a large table needs a
GIN trigram index (D02).

## Sort whitelist (D05)

The sort enum of the spec is the contract. The service maps each key to a fixed query or a fixed
`CASE` branch. It never builds the `ORDER BY` from a string. Add the unique `id` or `slug` last for a stable order (D10).

- Order history rows by a key that cannot tie, never by a random UUID tie-breaker (L140).

## Pagination (D10)

One `LIMIT/OFFSET` query plus one `COUNT` query. Call `httpx.CheckListWindow(page, take)`
(`apps/api/internal/platform/httpx/listwindow.go`) before the query: it refuses `page × take` above the window (ADR 0013).
Example: `ListDivisions` in `apps/api/internal/modules/rbac/service_division.go`. The spec sets the page-size maximum.

## Raw SQL (D04)

There is no raw SQL outside `queries.sql`. Do not use `fmt.Sprintf`, string concatenation, or `database/sql` to build
a statement. When sqlc cannot express a query (a dynamic column list), choose one of these:
a fixed query per case, or a `CASE` on an enum parameter. Ask the user before you add another way.

## Batch reads (D09)

No query inside a loop over rows. Read many rows with `= ANY(@ids::text[])`:

```sql
-- name: ListRolesByIDs :many
SELECT * FROM roles WHERE id = ANY(@ids::text[]);
```

A loop over a bounded set (distinct sign-off units) still batches with one `ANY` query. A bounded probe for a free
slug or code is not "a loop over rows"; the unique violation handles the write race.

- Pass a report-sized id list as one array parameter: `id = ANY(@ids::text[])` (L132).
- Lowercase a UUID before you compare or sort it against a value that PostgreSQL returned (L040).

## Query shape

- Add `OFFSET 0` to a `LATERAL` subquery that must probe an index. Otherwise the planner makes it a join (L199).
- Do not add an `EXISTS` on a table that the same query already joins for the same key (L365).

## Bulk write

Use `INSERT ... SELECT unnest(@a::text[], @b::text[]) ... ON CONFLICT ... DO UPDATE` in one statement per chunk of 500 rows,
or the sqlc `:copyfrom` annotation for an insert-only load. One transaction per chunk. Never loop a per-row query (L145).

## Atomic counters (D08)

```sql
-- name: DebitBalance :execrows
UPDATE leave_balances SET days = days - @days, updated_at = now() AT TIME ZONE 'UTC'
WHERE id = @id AND days >= @days;
```

A row count of 0 means the guard failed. Return 409 (D12). Never read the value, add in Go, and write it back.

## Error mapping (E02, E03)

Map the error code, never the message. Copy `pgCode` and `isNoRows` of `apps/api/internal/modules/rbac/service.go`.

```go
var pgErr *pgconn.PgError
if errors.As(err, &pgErr) && pgErr.Code == "23505" { return conflict(...) }   // unique violation
if errors.Is(err, pgx.ErrNoRows) { return notFound(...) }                      // no row
```

- `23505` is a unique violation. `23503` is a foreign key violation (map it to 409 on delete).
- A `RESTRICT` foreign key fails with `23001`, not `23503`. Map both codes (L395).
- Map only the codes you expect. Return every other error wrapped with `fmt.Errorf("...: %w", err)`.
- Do not pre-check with a read, then insert (TOCTOU). Insert and map the violation, or use an atomic conditional update (E03).
- After `UPDATE ... WHERE <guard>` with `:execrows`, a row count of 0 is the not-found or wrong-state case.

## Row locks

Lock the rows you decide on inside `db.InTx`:

```sql
-- name: LockAccountForUpdate :one
SELECT id, role_id FROM accounts WHERE id = @id FOR UPDATE;
```

- Take locks in one fixed order for a module. Write the order in the module docs (D14).
- Use `FOR UPDATE SKIP LOCKED` for a job that picks a batch. Use `NOWAIT` when a wait is wrong (L460).
- Read the row after the lock, not before (D14).
- After you lock ids from an unlocked read, check that each id came back; else answer 404 (L045).
- Use `FOR UPDATE` for a row you change. Use `FOR SHARE` for a row whose state you rely on.
- A check on a non-key column (`deleted_at`, a status) needs `FOR SHARE` and a re-read in the locked statement. `FOR KEY SHARE` does not wait for a soft delete `UPDATE` (L354).
- Read a mode flag `FOR SHARE` inside the write transaction. Run every chunk of the job in that transaction (L356).

## Advisory locks

A transaction-scoped lock needs no release:

```sql
-- name: TakeAdvisoryLock :exec
SELECT pg_advisory_xact_lock(@lock_key::bigint);
```

Keys and order of the RBAC module: `apps/api/internal/modules/rbac/helpers.go` (account session lock, division tree,
position order, RBAC grant). A new lock key goes into that order, and into the lock list of the module docs (L061).
Postgres releases the lock at commit or rollback. A session-scoped advisory lock is not allowed: the pool reuses the connection.

### Lock namespace registry

Every advisory lock uses its own first key (namespace). One namespace belongs to one lock purpose. Two
features never share a namespace. Register a new namespace in this table in the same commit as its code.
In the code, write a one-line comment that names the namespace and points to this registry. Do not list the
other holders in a code comment.

| Namespace | Holder | Purpose | Second key |
| --- | --- | --- | --- |
| `7_301_001` | `modules/rbac` | Division tree | none |
| `7_301_002` | `modules/rbac` | Position order | none |
| `7_301_003` | `modules/rbac`, `modules/user`, `platform/accountadmin` | RBAC grant | none |
| `7_302_001` | `modules/auth`, `modules/me`, `modules/rbac`, `platform/accountadmin` | Account session (ADR 0010) | account id |
| `7_302_002` | `modules/me` | Web Push device cap per account | account id |
| `7_303_001` | `modules/settings` | Idempotency request | request key |
| `7_303_002` | `modules/settings` | Parameter scope | parameter key and scope target |
| `7_303_003` | `modules/settings` | Workflow process | workflow target key |
| `7_304_001` | `modules/rbac` | Company access request | request key |
| `7_305_001` | `platform/placement` | Company lock of the manager cycle check (lock step 2) | company id |
| `7_306_001` | `modules/organization` | Idempotency request | request key |
| `7_307_001` | `modules/employee` | Idempotency request of the create (lock step 1) | request key |
| `7_308_001` | `modules/calendar` | Calendar entries lock (final approval, expiry, reconcile, deactivation; `FOR SHARE` by an assignment insert; lock step 1) | calendar id |
| `7_308_002` | `modules/calendar` | Idempotency request | request key |
| `7_308_003` | `modules/privacynotice` | Version counter | none |
| `7_308_004` | `modules/privacynotice` | Idempotency request | request key |
| `7_308_005` | `modules/privacynotice`, `platform/privacynotice` | Publish lock: the final approval takes it exclusive, an acknowledgement takes it shared (BR13) | none |
| `7_309_001` | `modules/schedule` | Idempotency request (lock step 1) | request key |
| `7_309_002` | `modules/schedule` | Roster entries of one company, for a shift edit (lock step 2) | company id |
| `7_309_003` | `modules/schedule` | Roster chain of one location and period start | location id, period start |
| `7_310_001` | `modules/announcement` | Announcement idempotency request | request key |
| `7_311_001` | `platform/plannedwork` | Employee lock: shared by attendance, exclusive by a schedule write that changes the plan of the employee (lock step 4, after the chain locks, before the port call) | employee id |
| `7_312_001` | `modules/leave` | Leave employee ledger: every write of entries of one employee (hold, use, release, reverse, adjust, credit, grant, expiry). A multi-employee write locks the ids in ascending order (D12, D14). It comes after the idempotency row of `permohonan` and before any `plannedwork` lock | employee id |
| `7_312_002` | `modules/settings` | Settings threshold pair: a write of `overtime.holiday_work.full_day_min_percent` or `half_day_min_percent` takes it after the scope lock, so `half <= full` holds at every boundary date | constant text |
| `7_312_003` | `modules/permohonan` | Employee request lock: a submit takes it before its checks, so two submits of one employee run in turn (overlap BR15, hold BR16, sick chain BR13; the approval re-uses it for BR13). Taken before the employee lock of `leave` (`7_312_001`) that the ledger port takes | employee id |
| `7_312_004` | `modules/overtime` | Employee orders: the daily sum, the weekly sum, and the insert of an order (flow.md section 2, rule 5) | employee id |
| `7_312_005` | `modules/permohonan` | Command-key lock: a decision takes it first, before any read of the request, so two identical first attempts run in turn and the second replays the stored command (S11, AC29). Taken before the header lock | account id, scope, and idempotency key |
| `7_312_006` | `modules/overtime` | Holiday work job: the cluster lock of the daily propose run, taken with `pg_try_advisory_xact_lock` (flow.md section 8) | none |



`7_308_006` to `7_308_009` stay reserved for the calendar-privacy topic; `modules/schedule` reserves `7_309_001` to `7_309_009`; `modules/announcement` takes `7_310_001`; `platform/plannedwork` takes `7_311_001`; `modules/leave` takes `7_312_001`; `modules/settings` takes `7_312_002` (threshold pair); `modules/permohonan` takes `7_312_003` and `7_312_005`; `modules/overtime` takes `7_312_004` and `7_312_006`. The next free namespace is `7_312_007`. Grep `*.go` and `queries.sql` for `730` before you take one.

## Read-only snapshot for reports

When one report reads several statements over rows that writers change, run them in one transaction:

```go
tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
if err != nil { return err }
defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
q := store.New(tx)
```

Share the options in one named constant per read (L389).

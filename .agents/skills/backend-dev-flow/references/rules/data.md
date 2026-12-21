# Rules D — Data, Prisma, and SQL

How-to details (commands, query syntax, troubleshooting) live in the `backend-database` skill.
This file states the rules and why they exist. Examples that name `Employee`, `LeaveRequest`, or
`LeaveBalance` are patterns for future HRIS modules, not existing code.

## D01 — Migrations

- Change `apps/api/prisma/schema.prisma`, then run `bunx prisma migrate dev --name <snake_name>`
  from `apps/api`. Prisma writes `prisma/migrations/<timestamp>_<name>/migration.sql`.
- For SQL that the schema language cannot express (named `CHECK`, data backfill, special index),
  run `bunx prisma migrate dev --create-only --name <name>`, edit the SQL, then run
  `bunx prisma migrate dev` again.
- One logical change per migration, so a review and a rollback cover exactly one change.
- Prisma migrations are forward-only. There is no down script. A mistake is fixed by a new migration.
- Never edit a migration after it ran anywhere outside your machine. Prisma stores its checksum
  in `_prisma_migrations`, and every other environment then fails with a modified-migration error.
- `prisma migrate reset` and `migrate dev` on a database with drift can drop data. Run them only
  against your own development or `_test` database, after the user agrees.
- Deploys and the test database use `bunx prisma migrate deploy` (`bun run test:setup` for
  `hris_test`). A data migration needs a contract test that runs with `bun run test:migration`
  on a disposable database.

## D02 — Indexes

Every column in a `where`, `orderBy`, or join of a frequent query needs an index before merge.

| Query pattern | Required index |
|---|---|
| `where: { unique_col: x }` | `@unique` |
| `where: { fk_id: x }` | `@@index([fk_id])` on the child model; Postgres does not index FKs |
| `orderBy: { updated_at: "desc" }` with pagination | `@@index([updated_at])` |
| `where: { status: x }` + `orderBy: { updated_at }` | `@@index([status, updated_at])`: equality columns first, then the sort column |
| `where: { deleted_at: null }` on a soft-delete table | `@@index([deleted_at, updated_at])` composites, or a partial index (`where: raw("deleted_at IS NULL")`) |
| `contains` / `ILIKE '%x%'` search | GIN trigram: `@@index([name(ops: raw("gin_trgm_ops"))], type: Gin, map: "<table>_name_trgm_idx")` |
| `startsWith` | B-tree is enough (an anchored prefix can use it) |

Partial indexes use the `partialIndexes` preview feature in the generator block. Name every
partial or GIN index with `map:` so its name stays stable. Run `EXPLAIN ANALYZE` on new list
and search queries (`backend-database` → `references/performance.md`).

## D03 — Transactions (R003)

Two or more writes that must succeed together run in one interactive transaction.

```ts
const result = await prisma.$transaction(async (tx) => {
    const request = await tx.leaveRequest.update({ where: { id }, data: { status: "APPROVED", version: { increment: 1 } } });
    await tx.leaveRequestChange.create({ data: { leave_request_id: id, type: "APPROVED", before, after, created_by: actorEmail } });
    return request;
}, { maxWait: 10_000, timeout: 30_000 });
```

- Every call inside the callback uses `tx`, never the global `prisma`.
- A throw inside the callback rolls everything back.
- No network IO inside the callback (S3, Google Sheets, HTTP, BullMQ `add`). Locks stay held
  while you wait. Do the IO before the transaction, or after the commit.
- Large batches: commit per chunk (500 rows) with an explicit `{ maxWait, timeout }`, not one
  huge transaction. A pool-wait timeout is P2028 (`isPrismaTransactionStartTimeout`).
- A read-only report that needs one snapshot: `SET TRANSACTION READ ONLY` as the first statement
  and `isolationLevel: Prisma.TransactionIsolationLevel.RepeatableRead`.

## D04 — No string-built SQL (BSEC003)

```ts
// ❌ SQL injection
await prisma.$queryRawUnsafe(`SELECT * FROM divisions WHERE name = '${name}'`);

// ✅ tagged template: every ${value} becomes a bound parameter
await prisma.$queryRaw<Array<{ slug: string }>>`SELECT slug FROM divisions WHERE name = ${name}`;

// ✅ composed fragments and lists
const where = Prisma.sql`WHERE slug IN (${Prisma.join(slugs)})`;
await tx.$queryRaw<Array<{ id: string }>>(Prisma.sql`SELECT id FROM divisions ${where}`);
```

- `Prisma.raw` only for a code constant (a table name from a whitelist object), never for input.
- Prefer the ORM. Use raw SQL for bulk upserts (`INSERT … ON CONFLICT DO UPDATE`), row locks,
  advisory locks, and reports the ORM cannot express efficiently. Write the reason in a comment.
- Type every raw result: `$queryRaw<Array<{ id: string; days: Prisma.Decimal }>>` (G01).

## D05 — Sort whitelist

Column names cannot be bind parameters. The Query schema in `@hris/shared` lists the sort keys
(`<NAME>_SORT_KEYS` + `z.enum`). The service maps each key to a fixed column:

```ts
const SORT_KEYS = new Set<string>(EMPLOYEE_SORT_KEYS);   // from @hris/shared, never a local list
const sortKey = SORT_KEYS.has(String(query.sortBy)) ? query.sortBy! : "updated_at";
const orderBy: Prisma.EmployeeOrderByWithRelationInput[] = [{ [sortKey]: sortDir }, { slug: "asc" }];

// raw SQL: a switch that returns Prisma.sql fragments, never the input string
switch (query.sortBy) { case "name": column = Prisma.sql`"row"."name"`; break; /* ... */ }
```

## D06 — Schema valid, client generated, enums in parity

- `bunx prisma validate` passes and `bunx prisma generate` ran after every schema change.
  Typecheck uses the generated client; a stale client hides or invents fields.
- Every Prisma `enum` used on the wire has the same values as its array in
  `packages/shared/src/enums.ts`. `bun scripts/check-parity.ts --strict` fails on a difference
  (enum-parity) and on a frontend feature without a backend module (module-parity).
- Never import an enum from `@prisma/client` into `@hris/shared`; it would pull Prisma into the frontend.

## D07 — Types

| Data | Prisma | Why |
|---|---|---|
| Money, price, rate | `Decimal @db.Decimal(p, s)` (`unit_price` 20,4; amounts 18,2) → `Prisma.Decimal` | Floats round; `0.1 + 0.2 !== 0.3` |
| Fractional quantity (hours, leave days, documents) | `Decimal @db.Decimal(18, 2)` | Same reason |
| Whole-unit count (headcount, whole days) | `Int` | Counts are whole; follow the existing column |
| Timestamp | `DateTime @default(now())`, `updated_at DateTime @updatedAt` | Set by the database or Prisma, never by the client (S10) |
| Calendar date (period, occurred on) | `DateTime @db.Date` | A date is not a timestamp |
| Internal id | `String @id @default(uuid())` (newer tables) or `Int @id @default(autoincrement())` | Follow the neighbor table |
| Public identifier | `slug String @unique`, set once at create, never changed | URLs and sheets use the slug, not the internal id |
| Status / kind | Prisma `enum` + `@hris/shared/enums` | Invalid values cannot exist (G12) |
| Client IP (new column) | `String @db.Inet` | Valid by type; `inet` supports range checks. Existing columns stay `VarChar` |
| Free-form metadata, before/after snapshots | `Json` | Only for data with no fixed shape |
| Table name | `@@map("snake_case_plural")`; fields `snake_case` | Matches the existing schema |

Convert `Decimal` to a number only at the edge where the DTO declares a number, and only when
the precision allows it. Never sum money with JS `number`.

Round money, prices, rates, and fractional quantities only with `Prisma.Decimal` (`ROUND_HALF_UP`),
for example `decimal.toFixed(n)`. Float rounding loses an exact tie: `Math.round(1.005 * 100) / 100`
is `1`, `Decimal("1.005").toFixed(2)` is `1.01`. Sum in `Decimal` and convert once, after the sum.

Exception (ADR 0016): percentages, ratios, and whole-unit counts of an approved formula may round
in float only when its folder is in `R013_EXCLUDED_SCOPES`. The list is empty today. The existing
tests of such a formula are its guard.

Gate: R013 (`check:conventions`) fails `Math.round`, `Math.floor`, `Math.ceil`, `Math.trunc`, and
`Number#toFixed` in `src/modules/application/`, except the folders of `R013_EXCLUDED_SCOPES`
(ADR 0017). An exemption is an `R013_EXEMPT` entry with a file, a member, and a reason (job
progress percent, token time to live); a money reason is a review finding. Split ids with `chunk`
(`src/lib/utils/chunk.ts`), and move between months with `shiftYearMonth` and `yearMonthRange`
(`@hris/shared/lib/period-month`). In the excluded folders, in `src/lib/`, and for float
arithmetic without a rounding call (`Number(decimal) * rate`), D07 stays a review item. R013
reports one setup error when `Prisma.Decimal` does not resolve: run `bunx prisma generate`.

## D08 — Atomic counters

```ts
// ❌ two requests read 5, both write 4
const b = await prisma.leaveBalance.findUnique({ where }); await prisma.leaveBalance.update({ where, data: { days: b.days - 1 } });

// ✅ the database serializes it; count 0 = not enough balance
const r = await tx.leaveBalance.updateMany({ where: { ...where, days: { gte: n } }, data: { days: { decrement: n } } });
if (r.count === 0) throw new BadRequestError("Saldo cuti tidak cukup");
```

A balance with a movement log changes only through one shared posting primitive. It locks the
rows in a fixed order and writes the balance and the movement together. Do not write the balance
table directly.

## D09 — No N+1

```ts
// ❌ one query per employee
for (const employee of employees) { employee.contracts = await prisma.employmentContract.findMany({ where: { employee_id: employee.id } }); }

// ✅ one query
const employees = await prisma.employee.findMany({ where, include: { contracts: true } });
// ✅ or one batch + a Map
const contracts = await prisma.employmentContract.findMany({ where: { employee_id: { in: ids } } });
```

Bulk insert or upsert: one `INSERT … VALUES ${Prisma.join(values)} ON CONFLICT … DO UPDATE` per
chunk (`bulk/bulk.upsert.ts`). Never loop `prisma.x.upsert()` per row. Find N+1 candidates with
`grep -nE "for .*await|map.*async.*await" src/modules/application/<scope>/`.

## D10 — Pagination

Lists use offset pagination through `GetPagination(page, take)` (`src/lib/utils/pagination.ts`),
which clamps both to at least 1. Never compute `skip` by hand.

- The Query schema caps `take`: `zQueryNumber.pipe(z.number().int().positive().max(100))`.
  Use the neighbor module's maximum; a paged list allows up to 500 (ADR 0026).
- Wrap every list Query schema with `withListWindow(z.object({...}))` from
  `@hris/shared/lib/boundary` (ADR 0013): the end row `page × take` stays at or below
  `MAX_LIST_WINDOW` (10,000). When `take` is optional with no schema default, pass the service
  default: `withListWindow(schema, { defaultTake: 25 })`. A caller that needs `.pick`, `.omit`, or
  `.partial` derives from the exported `Query<Name>FieldsSchema`, never from the refined schema.
  `packages/shared/src/lib/list-window.gate.test.ts` fails for any exported schema with `page`
  and `take` that lacks the window.
- `orderBy` ends with a unique column (`{ slug: "asc" }`), so equal sort values keep a stable order.
- Run `findMany` and `count` with `Promise.all` and return
  `PaginatedResponse<T, Q> = { items, total, page, take, query }`. The echoed `query` lets the
  frontend restore its filters.
- A non-paginated lookup returns an array of the shared item DTO, never a `{ items }` wrapper (H01).

## D11 — Delete strategy

Choose a strategy per table when you create it, and write the choice in the module's
`docs/modules/<module>/data.md`.

| Strategy | Use for | Delete operation |
|---|---|---|
| **Never delete** | Posted records: approved leave, payroll runs, approvals and their changes, attendance events | No delete endpoint. A reversal or correction row (S13) or a status change (`CANCELLED`, `REVERSED`) |
| **Hard delete** | Data with no restore need and no references (master rows nobody references, clean trash) | `delete` / `deleteMany` with P2003 mapped to 409 when children exist |
| **Soft delete (trash)** | Master data that users restore or that history references (divisions, users) | `updateMany({ where: { slug, deleted_at: null }, data: { deleted_at: new Date() } })`, plus restore and clean-trash endpoints |
| **Status (suspend)** | Accounts: a user must stop working but keep history | `status: "SUSPENDED"`; hard delete only from `SUSPENDED` |

A soft-delete table MUST have:
1. `deleted_at DateTime?`.
2. Every normal read filters `deleted_at: null`; only the trash list reads `deleted_at: { not: null }`.
3. Unique columns that must be reusable after delete use a partial unique index; otherwise the
   restore path maps P2002 to a business error.
4. A restore endpoint (`<module>:restore` or `:delete` permission) and a clean-trash endpoint
   that hard-deletes trashed rows, each with `logActivity`.

A NEW soft-delete table MUST also have (user decision 2026-10-20):
5. A partial index on active rows for each list query:
   `@@index([<sort column>], where: raw("deleted_at IS NULL"), map: "<table>_active_<column>_idx")`.
   The `partialIndexes` preview feature is on (`apps/api/prisma/schema.prisma` → `generator client`).
6. A `<table>_archive` table and a retention job (BullMQ repeatable job, `backend-jobs` →
   `references/schedules.md` → Retention job). Each run does two steps:
   - Move rows with `deleted_at` older than **90 days** to `<table>_archive`, in one transaction.
     Skip every row that a foreign key still references. Posted records keep their master rows.
   - Hard-delete `<table>_archive` rows with `archived_at` older than **365 days**.
7. A test for the job: an old unreferenced row moves, a referenced row stays, a young row stays,
   and an old archive row is deleted.

Pattern and SQL: `backend-database` → `references/soft-delete.md` → Retention.

**Gap (existing tables).** No table in HRIS follows rules 5–7 yet. HRIS has no `<table>_archive`
table and no retention job. These soft-delete tables are backlog, not compliant: `divisions`,
`users` (`deleted_at` in `apps/api/prisma/schema.prisma`). A change that adds retention to one of
them is its own planned task. Until then, clean trash stays a manual, permissioned action for them.

## Concurrency and integrity (D12–D14)

A service check that reads, decides, and then writes is correct for one request at a time. Two
users, a double click, or a retry run it twice at once, and both reads see the old state.
D12–D14 make the database the final judge. T07 proves each case with parallel calls.

## D12 — Conditional state transitions and optimistic locks

**Why.** Two approvers approve the same leave request at the same moment. Both read
`status = PENDING`, both write `APPROVED`, and the leave balance drops twice. Or two users edit one
employee; the second save erases the first.

**Pattern.** The client sends the `version` it read as `expected_version`. The write states the
expected version or status, and `count` decides the outcome.

```ts
// inside the transaction, after the row lock (D14) and the replay check (S11)
if (original.version !== data.expected_version) throw staleVersion();
if (original.status !== "PENDING") throw new ConflictError("Pengajuan cuti sudah diproses", "LEAVE_REQUEST_DECIDED");
const updated = await tx.leaveRequest.updateMany({
    where: { id: original.id, version: data.expected_version },
    data: { status: "APPROVED", version: { increment: 1 } },
});
if (updated.count !== 1) throw staleVersion(); // 409 STALE_VERSION
```

- Wrong status → 409 with a specific code; stale version → 409 `STALE_VERSION`. The client reloads.
- The response DTO carries `version` so the next edit can send it.

**Test.** T07: parallel approvals of one request → exactly one success, the rest 409, one
change row, the balance reduced once.

## D13 — Database constraints back every invariant

**Why.** The service checks "is this code free?" and two requests both see "yes". A service
check alone loses every race. A constraint never does.

```prisma
model Employee {
  code  String  @unique @db.VarChar(15)
  slug  String  @unique
}

// "one active X per Y": a partial unique index
@@unique([user_id], where: raw("deactivated_at IS NULL"), map: "user_signatures_one_active_per_user")

// one idempotency key per actor scope (S11)
@@unique([idempotency_scope, idempotency_key])
```

```sql
-- migration.sql (created with --create-only): named CHECK constraints
ALTER TABLE "leave_balances" ADD CONSTRAINT "leave_balances_days_nonnegative_check" CHECK ("days" >= 0);
```

- Name every constraint and partial index (`map:` or `ADD CONSTRAINT <name>`).
- Map the violation to a business error by field or constraint (`isPrismaUniqueErrorOn(err, "code")`, E03).
- A rule that needs another table's data uses a conditional write (D12) or a locked read (D14).
- Add a `CHECK` for the shape of client text (minimum length, lower case, key format). The column
  conventions and the normalization check are in `backend-database/references/schema-design.md`.

## D14 — Check-then-act in one transaction with locked rows

**Why.** Two leave requests use the last day of one balance. Both read `days = 1`, both pass, and
the balance goes to `-1`. Or the check runs in one transaction and the write in the next.

**Pattern.** Prefer one conditional statement (D08, D12). When the decision needs several rows,
lock them first, in a fixed order, in the same transaction.

```ts
await prisma.$transaction(async (tx) => {
    const [locked] = await tx.$queryRaw<Array<{ id: string; version: number }>>`
        SELECT id, version FROM leave_requests WHERE slug = ${slug} FOR UPDATE`;
    if (!locked) throw leaveRequestNotFound();
    // decide with the locked values, then write with tx
});
```

- Global or cross-row decisions use a transaction-scoped advisory lock taken as the first
  statement: `takeLock(tx, RBAC_GRANT)` (`src/lib/rbac/locks.ts`, `pg_advisory_xact_lock`).
  Postgres releases it at commit or rollback.
- A long-held advisory lock that wraps other transactions uses `advisoryLockPrisma` (a separate,
  capped pool, `src/config/prisma.ts`) so it cannot starve the main pool.
- Take locks in the documented order. RBAC: `DIVISION_TREE` → `POSITION_ORDER`. A module with
  several lock kinds writes its order in its module docs: domain and document locks, then parent
  rows, then child or balance rows in a fixed sort order.
- `FOR UPDATE` on a missing row locks nothing: treat "no row" as `NotFoundError`, not as zero.
- Never pass a value read in one transaction into a write in another.

**Test.** T07: a deterministic race. Hold the lock in a test transaction, start the calls, wait
until `pg_stat_activity` shows them waiting, release, then assert one success and the final
state (`src/test/rbac/lock-wait.service.test.ts` → `runBehindLock`; `src/test/fixtures/race.ts`).

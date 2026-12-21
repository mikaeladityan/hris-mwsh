# Database — HRIS

Single source for the ER diagram and the table structure. Update it with every new model or large schema migration.

**Prisma schema:** `apps/api/prisma/schema.prisma`
**Baseline migration:** `apps/api/prisma/migrations/20261221000000_hris_init` (one squashed migration; it creates `pg_trgm`).

---

## Enums

| Enum | Values |
|---|---|
| `STATUS` | `PENDING`, `ACTIVE`, `SUSPENDED` |
| `LogActivities` | `CREATE`, `UPDATE`, `DELETE`, `CLEAN`, `LOGIN`, `LOGOUT` |
| `NotificationType` | `GENERAL` |

---

## ER Diagram

```mermaid
erDiagram
    Division ||--o{ Division : "parent_id"
    Division ||--o{ Role : "division_id"
    Position ||--o{ Role : "position_id"
    Role ||--o{ Account : "role_id"
    Account ||--o| User : "account_id"
    Account ||--o{ RefreshToken : "account_id"
    Account ||--o{ ActAsGrantDivision : "account_id"
    Division ||--o{ ActAsGrantDivision : "division_id"
    Account ||--o{ Notification : "account_id"
    User ||--o{ Address : "user_id"
    User ||--o{ UserSignature : "user_id"
```

| Model | Table | Purpose |
|---|---|---|
| `Division` | `divisions` | Organization tree (`parent_id`). Soft delete. |
| `Position` | `positions` | Position with an optional `rank`. |
| `Role` | `roles` | One Division × Position pair with its `permissions` (string array). |
| `Account` | `accounts` | Login identity: email, password hash, `status`, `role_id`, `sessions_revoked_at`. |
| `User` | `users` | Profile of an account. Soft delete. |
| `Address` | `addresses` | Addresses of a user, one default. |
| `UserSignature` | `user_signatures` | Signature files; one active row per user (partial unique index). |
| `RefreshToken` | `refresh_tokens` | Refresh token family and rotation. |
| `ActAsGrantDivision` | `act_as_grant_divisions` | Divisions an account may act as. |
| `Notification` | `notifications` | Generic in-app notification: `title`, `message`, optional `link`. |
| `LoggingActivity` | `logging_activities` | Activity log; GIN trigram indexes on `email` and `description`. |
| `SuspiciousActivity` | `suspicious_activities` | Rate limit and abuse records. |

`accounts.sessions_revoked_at` only grows: the trigger `accounts_sessions_revoked_at_monotonic` keeps the later value.

---

## Soft-Delete Convention

Models with `deleted_at DateTime?`: `Division`, `User`.

`deleted_at = null` is active; `deleted_at = not null` is in the trash.

---

## Index Design Notes

- Setiap kolom dalam `where`/`orderBy`/`join` wajib punya index
- ILIKE fulltext search → GIN trigram (`pg_trgm`) via raw SQL migration
- Soft-delete filter `where: { deleted_at: null }` → `@@index([deleted_at])` wajib ada
- Composite index untuk query `status + updated_at`: `@@index([status, updated_at])`

---

## Timestamps in raw SQL

Prisma maps `DateTime` to `timestamp(3) without time zone` and reads the stored value as UTC.

- Raw SQL writes the current time as `NOW() AT TIME ZONE 'UTC'`. A bare `NOW()`, `CURRENT_TIMESTAMP`, or
  `LOCALTIMESTAMP` returns the time of the database session zone. On a non-UTC session the value is
  wrong by the zone offset (#147). Convention rule R010 rejects these forms in production code.
- Storage stays UTC for every user zone (WIB, WITA, WIT). The web app converts to the browser zone.
- Prisma `create` sends the value of `@default(now())` itself, so Prisma writes are correct on any
  session zone. The column `DEFAULT CURRENT_TIMESTAMP` applies only to a raw `INSERT` that omits the
  column, and that default uses the session zone. A raw `INSERT` therefore lists every timestamp
  column with `NOW() AT TIME ZONE 'UTC'`. R010 cannot see an omitted column; the code review checks it.
- Run manual SQL on production in a UTC session (`SET TIME ZONE 'UTC'`), or use the same form.

---

## Cross-references

- [`docs/CONVENTIONS.md`](CONVENTIONS.md) — response casing, pagination, null rules
- [`docs/ERROR_HANDLING.md`](ERROR_HANDLING.md) — error shape
- [`docs/AUTH.md`](AUTH.md) — auth model (`Account`, `Role`, `permissions`)

---

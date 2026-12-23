# Auth — Data

Source of truth after migration: `apps/api/prisma/schema.prisma` and
`apps/api/prisma/migrations/`. This file shows the model and the decisions, not every column
type. Global ERD: `apps/api/docs/DATABASE.md`.

The refresh token retention change adds no model, no column, no index, and no migration. The
existing `@@index([expires_at])` serves the delete query.

## Model

```mermaid
erDiagram
    ACCOUNT ||--o{ REFRESH_TOKEN : "has sessions"
    REFRESH_TOKEN {
        string id PK
        string jti UK
        string family_id
        string account_id FK
        datetime expires_at
        datetime revoked_at
        string replaced_by_id
        string user_agent
        string ip
    }
```

## Models

| Prisma model (table) | Purpose | Key constraints | Indexes | Status |
|---|---|---|---|---|
| `RefreshToken` (`refresh_tokens`) | One row per issued refresh token. Rows of one login share `family_id`; a rotation links the old row to the new row through `replaced_by_id` | `jti` unique; `account_id` foreign key with `onDelete: Cascade`; `replaced_by_id` has no foreign key | `account_id`, `family_id`, `expires_at` | implemented |

## Normalization

No new model. `RefreshToken` is unchanged.

## Delete strategy (D11)

| Model | Strategy | Archive / retention | Reason |
|---|---|---|---|
| `RefreshToken` | Status (`revoked_at`) while the token can still be presented; hard delete after the retention period | Hard delete when `expires_at` is earlier than the run time minus `REFRESH_TOKEN_RETENTION_DAYS` (default 30 days), by the job in [flow.md](flow.md#jobs-and-cross-module-calls). No archive | Reuse detection needs the row until the token expires (README BR2). After that, auth never reads the row, and UU 27/2022 Article 9(h) asks to delete personal data (IP, user agent) after its retention period. The activity log is the login history without IP and user agent (README → Codebase findings) |

## Data rules

- No row is deleted while `expires_at` is at or after the cutoff, whatever its `revoked_at` and
  `replaced_by_id` (README BR1, BR2). The service enforces it; the database has no rule for it.
- A delete does not break a reference: `replaced_by_id` and `SsoSession.erp_family_id` are plain
  columns without a foreign key (`schema.prisma:279`, `schema.prisma:2212`). A kept row can point
  through `replaced_by_id` to a deleted row only after `REFRESH_TOKEN_TTL_SEC` was lowered, so that
  the newer row expired first. The kept row is then expired too, and auth reads `replaced_by_id`
  only on a row that has not expired (`auth.service.ts:174-193`, `auth.service.ts:296-302`).
- `REFRESH_TOKEN_RETENTION_DAYS` is a positive whole number (README BR3), validated in
  `apps/api/src/config/env.ts` like `STOCK_ATTACHMENT_RETENTION_DAYS`. Status: implemented.

## Session revocation time (change 2026-11-24, implemented (`docs/plans/2026-11-24-auth-credential-hardening.md`))

ADR 0010. Discovery rules BR3, BR4, BR4a, and BR5 are in the plan.

| Prisma model (table) | Change | Constraints | Index | Status |
|---|---|---|---|---|
| `Account` (`accounts`) | New nullable column `sessions_revoked_at` (timestamp with time zone, millisecond precision) | No default; null means "never revoked". No CHECK | None: `authenticate` reads it by primary key | implemented |

Data rules:

- The value only grows. A `BEFORE UPDATE` trigger on `accounts` sets `NEW.sessions_revoked_at` to
  `GREATEST(OLD.sessions_revoked_at, NEW.sessions_revoked_at)` (D13: a CHECK cannot read the old row). Two
  revocations that commit in any order keep the later time. The rule matches the `SET_MAX` script it replaces
  (`lib/auth-revocation.ts:17-26`).
- Clock source: the time is `clock_timestamp()` of Postgres, read after the account lock. Login and refresh take
  `iat` from the same clock under the same lock, as `GREATEST(clock_timestamp(), sessions_revoked_at + 1 ms)`
  (plan BR4b). The API host clock never orders a revocation against a token.
- The writers take the time under the account lock, in the same transaction as their own write (L168):
  - password change (`me`);
  - password reset, role change, and suspend (`user`);
  - role assignment (`rbac/account`).
- The family state needs no new column. A family is live when it has a refresh row with `revoked_at` null and
  `expires_at` in the future. A family is revoked when it has at least one row and no row with `revoked_at`
  null. The existing `@@index([family_id])` serves both reads.
- Migration: one additive `ALTER TABLE ... ADD COLUMN`, with no backfill and no default. It preserves the data.
  Production runs only `migrate deploy`.

---

# Device sessions (change 2026-12-23, proposed)

Source of truth after the migration: `apps/api/migrations/`. Flow: [flow.md](flow.md) → Session persistence. This
change adds **one table** and **one nullable column** to `refresh_tokens`: `rotation_attempt_hash text` (64 hexadecimal characters, CHECK on the length when
not null). A rotation writes `sha256(attemptId)` there, on the **replacement** row. The grace rule (SP-BR6) compares it with the hash of the retry. A login row has null. The
grace rule also reads `revoked_at` and `replaced_by_id`. The column is no secret: it is a hash of a one-time 128-bit value, and the cleanup job deletes it with its row.

## Model

```mermaid
erDiagram
    ACCOUNT ||--o{ AUTH_SESSION : "has device sessions"
    AUTH_SESSION ||--o{ REFRESH_TOKEN : "family_id"
    AUTH_SESSION {
        text id PK
        text account_id FK
        text family_id UK
        timestamptz started_at
        timestamptz last_seen_at
        timestamptz absolute_expires_at
        timestamptz reauth_at
        text device_label
        text user_agent
        text ip
        text last_ip
        timestamptz ended_at
        text end_reason
    }
```

| Table | Purpose | Constraints | Indexes |
|---|---|---|---|
| `auth_sessions` | One row per password sign-in: the device session. Holds the absolute end, the step-up time, and the end reason | `family_id` unique; `account_id` FK `ON DELETE CASCADE`; `end_reason` CHECK in (`LOGOUT`, `IDLE`, `ABSOLUTE`, `REUSE`, `PASSWORD_CHANGED`, `ACCOUNT_INACTIVE`, `ADMIN_RESET`, `REMOTE`); `ended_at` and `end_reason` are both null or both set; `absolute_expires_at` > `started_at`; `device_label` at most 80 characters; `user_agent` at most 500; `ip` and `last_ip` at most 45 | `(account_id, started_at DESC)` for the list; `(ended_at)` for the cleanup; `family_id` is unique |

`refresh_tokens.family_id` stays a plain column without a foreign key (as today, retention BR1). The join is by value.

## Data rules

- A session is **live** when `ended_at` is null, `absolute_expires_at` is in the future, and its family has a refresh row with `revoked_at` null and
  `expires_at` in the future. The idle limit is that last condition: the refresh token expiry is `min(now + idle_days, absolute end)`.
  No separate idle column exists.
- The refresh rows stay the authority for `authenticate` (ADR 0010). `auth_sessions.ended_at` and `end_reason` are written in the same
  transaction as the revoke, so the reason and the state cannot differ. A reader that sees them differ trusts the refresh rows.
- An `IDLE` or `ABSOLUTE` end is written when a refresh finds the limit passed. A session nobody refreshes again is marked by the daily cleanup
  job (same job, one more statement) so the list never shows it.
- `last_seen_at` and `last_ip` change only in a refresh transaction: at most once per access token life (15 minutes) per session. No write per request.
- `reauth_at` is set by the step-up route and read by `RequireRecentAuth`. It only grows. A new family starts with null.
- `device_label` is made once at sign-in from the user agent by a small server function (for example "Chrome di Android", "Safari di iPhone"). Unknown:
  "Perangkat tidak dikenal". No user text enters it. The raw user agent stays in `user_agent`.

## Delete strategy (D11)

| Table | Strategy | Retention | Reason |
|---|---|---|---|
| `auth_sessions` | Status (`ended_at`) while the session is live or in the retention window; hard delete 30 days after `ended_at` | The existing cleanup job deletes rows with `ended_at` older than the refresh-token retention (30 days). A row that is idle- or absolute-expired and unmarked is marked first, then deleted later | Matches `refresh_tokens` (BR1). IP and user agent are personal data (UU 27/2022 Art. 9(h)). The activity log keeps the audit trail |

## Migration

One goose file, additive: `CREATE TABLE auth_sessions`, `ALTER TABLE refresh_tokens ADD COLUMN rotation_attempt_hash` (nullable, no default; rollback `DROP COLUMN`), its indexes, and a backfill that inserts one row per existing live family from
`refresh_tokens` (`started_at` = the earliest row of the family, `absolute_expires_at` = `started_at` + the absolute limit of the day, `last_seen_at` = the
latest row, `device_label` from the stored `user_agent`). A family with no live row gets no row. The migration is additive (a new table and a nullable column), so an old API instance still **runs** against the new schema. It does **not** keep the new guarantees:
an old instance rotates a refresh token without writing `rotation_attempt_hash` and without an `auth_sessions` row update, so a lost refresh answer rotated by an old instance has no grace and
is reuse (the behavior of today, not a new loss). Rollout therefore has a fixed order (plan N1): migration, then **every** API instance replaced before the BFF starts to send `attemptId`; no old and new API
instances serve `/api/auth/refresh` at the same time after the cut-over. Rollback is `DROP COLUMN` and `DROP TABLE` after the new instances are stopped. Production runs only `migrate deploy`.

A session without an `auth_sessions` row (a token issued before the migration that the backfill skipped) is refused at refresh with 401 `SESSION_ENDED`
after the deploy window. The backfill makes this case empty for live families.

## Settings keys (the settings module owns the catalog)

| Key | Type, unit | Default | Limits (code) | Scope | Sensitive |
|---|---|---|---|---|---|
| `auth.session_idle_days` | integer, days | 7 (user answer Q2) | 1 up to the **current** `auth.session_absolute_days`; the save of either key validates against the other key's current value (a pending change is checked again at approval) | global only | yes (maker–checker) |
| `auth.session_absolute_days` | integer, days | 90 | 7–90 (90 is the user's maximum, Q1; a higher value needs a code change and an ADR) | global only | yes (maker–checker) |

Code invariants with no key: access token 15 min (`ACCESS_TOKEN_TTL_SEC`, as built), grace 60 s, step-up window 5 min, refresh and login limits,
cookie flags, 30-day retention. Reason: each is a security control. A business user must not be able to lengthen them in a screen. The two keys are
the only values the user asked about ("jangan sampai terlogout"), so they are the only business values.

# Auth — Data

Source of truth after migration: the goose files in `apps/api/migrations/` (table `refresh_tokens`
in `00001_hris_init.sql`) and the `queries.sql` of the module. This file shows the model and the decisions, not every column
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
  `apps/api/internal/platform/config/config.go:77` (default 30) and `:204` (at least 1). Status: implemented.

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

# Device sessions (change 2026-12-23, implemented)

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
| `auth_sessions` | One row per password sign-in: the device session. Holds the absolute end, the step-up time, and the end reason | `family_id` unique; `account_id` FK `ON DELETE CASCADE`; `end_reason` CHECK in (`LOGOUT`, `IDLE`, `ABSOLUTE`, `REUSE`, `PASSWORD_CHANGED`, `ACCOUNT_INACTIVE`, `ADMIN_RESET`, `REMOTE`, `UNKNOWN`: only the migration reconcile writes `UNKNOWN`); `ended_at` and `end_reason` are both null or both set; `absolute_expires_at` > `started_at`; `device_label` at most 80 characters; `user_agent` at most 500; `ip` and `last_ip` at most 45 | `(account_id, started_at DESC)` for the list; `(ended_at)` for the cleanup; `family_id` is unique |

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
latest row, `device_label` = "Perangkat tidak dikenal": the stored `user_agent` of an old row is the BFF HTTP client, not a browser (api.md → OI3), so no real label exists; the real label starts at the next sign-in. The absolute limit is the literal 90 days: the key is sensitive, has no version at migration time, and 90 is its maximum). A family with no live row gets no row.
Migration file: `apps/api/migrations/00034_auth_sessions.sql` (attendance holds 00037–00040). The migration is additive (a new table and a nullable column), so an old API instance still **runs** against the new schema. It does **not** keep the new guarantees:
an old instance rotates a refresh token without writing `rotation_attempt_hash` and without an `auth_sessions` row update, so a lost refresh answer rotated by an old instance has no grace and
is reuse (the behavior of today, not a new loss). Rollout therefore has a fixed order (plan N1): migration, then **every** API instance replaced before the BFF starts to send `attemptId`; no old and new API
instances serve `/api/auth/refresh` at the same time after the cut-over. Production runs only `migrate deploy`.

### Rollback (review round 3)

**Rule: the schema stays. A rollback never drops `auth_sessions` or `rotation_attempt_hash` while sessions exist.** Why this is safe, from the invariants of this design:

1. **The refresh rows stay the authority** (ADR 0010; `authenticate` reads them and `sessions_revoked_at`). `auth_sessions` never grants access. It holds metadata: the absolute end, `reauth_at`, the label,
   the end reason, `last_seen_at`. An old API does not read it, and it does not need to.
2. **Every end writes both sides in one transaction** (`ended_at` and the revoke of the family, SP-BR5, SP-BR10). So a session that `auth_sessions` shows ended is revoked in `refresh_tokens` too.
   An old API refuses it. No ended session comes back to life.
3. **The absolute limit survives in the token.** A refresh token issued by the new API expires at `min(now + idle, absolute end)` (SP-BR4); the expiry is inside the token and in `refresh_tokens.expires_at`. An old API enforces it as it enforces any expiry.
4. **Rotation by an old API** writes a new refresh row in the same family with the old 30-day expiry. The `auth_sessions` row then goes stale (`last_seen_at`, `last_ip`). A stale row is harmless: the list
   (SP-BR8) shows a session only when its family has a live refresh row, and nothing else reads the row.

Which sessions survive a rollback to the old API and BFF:

| Session | Survives? | Notes |
|---|---|---|
| Live family, refresh token not rotated during the cut-over | **yes** | same token format; the old API refreshes it |
| Family whose refresh answer was lost in the cut-over window (no grace on the old API) | no | reuse; the person signs in again. Seconds-long window, as today |
| Session ended before the rollback (logout, reuse, password change, remote end) | no (stays ended) | rule 2 |
| Session older than its absolute end | no | rule 3 |
| New API's metadata for a surviving session (list, step-up, absolute end) | not enforced while rolled back | the old build has no list and no step-up; the 30-day idle of the old build applies |

**Order.** BFF first, then API, a few minutes apart at most. Reason, per pair:

| Pair that runs during the window | What breaks | How bad |
|---|---|---|
| old BFF + new API | `POST /api/app/me/password` answers `AuthSession` where the old BFF expects the old answer: a password change commits, the old BFF shows an error, the person's next call is 401 and signs in again. The old BFF sends no `attemptId`: no grace (as before) | low, rare action |
| new BFF + old API | the old API may refuse the unknown `attemptId` field with 422: **every refresh fails and everyone is signed out** | high |

So the BFF goes back first. If the incident allows it, take both down for the swap (a maintenance page) and bring them back together: then no mixed pair runs.

**Cleanup is a separate step, later.** Drop `rotation_attempt_hash` and `auth_sessions` only after at least 30 days on the old build (the cleanup horizon of SP-BR21), and only by a new migration, never inside a rollback.
A later roll-forward is safe: the migration is re-runnable (`CREATE TABLE IF NOT EXISTS`, `ADD COLUMN IF NOT EXISTS`, backfill `INSERT ... ON CONFLICT (family_id) DO NOTHING`), and a reconcile statement runs after the
backfill: (a) `UPDATE auth_sessions SET ended_at = now(), end_reason = ... WHERE ended_at IS NULL AND NOT EXISTS (a live refresh row of the family)`, with `IDLE` when no row of the family is revoked and `UNKNOWN` when a revoked row exists (the rows do not say why the family ended; never a guessed `LOGOUT`), and (b) the insert of a row for every live
family that has none. Stale `last_seen_at` values are fine.

**Security rollback (the new build has a security bug).** The soft rollback above leaves the sessions the bug may have affected. The runbook then adds one fixed SQL step in a single transaction. **Mandatory precondition (review d4-F1): no API instance, new or old, serves traffic while the SQL runs.** Order: (1) the BFF is rolled back first as in the soft rollback; (2) **stop every new API instance and confirm that none is running** (the process list and the health check of each host answer "down"; a refresh that is still in flight commits or aborts before its process ends, so wait for the drain); (3) run the SQL below; (4) run the check below; (5) only then start the old API. A refresh cannot commit after the SQL, so no token escapes the revoke and the stamp. The drain is not optional; without it the step does not give the guarantee, and the runbook says so:
`UPDATE refresh_tokens SET revoked_at = (now() AT TIME ZONE 'UTC') WHERE revoked_at IS NULL AND created_at >= '<release time>'` and
`UPDATE accounts SET sessions_revoked_at = GREATEST(sessions_revoked_at, clock_timestamp()) WHERE id IN (SELECT DISTINCT account_id FROM refresh_tokens WHERE created_at >= '<release time>')`.
(`refresh_tokens.created_at` is UTC, `TIMESTAMP(3)`; `00001_hris_init.sql:115-126`.) **Write `<release time>` as a UTC value:** `'2026-12-23 08:00:00'` for `refresh_tokens.created_at`,
and `'2026-12-23 08:00:00+00'` for the `accounts.sessions_revoked_at` comparison (a `timestamptz`; a literal with no offset reads in the time zone of the session). The SQL and both zero-count checks are tested on a database clone in `apps/api/migrations/auth_sessions_test.go`. It signs out every family that the new build created or rotated since the release (all active users, in practice) and
leaves the families that the new build never touched.

Check after the SQL, in the same session, before the old API starts: `SELECT count(*) FROM refresh_tokens WHERE revoked_at IS NULL AND created_at >= '<release time>'` must return **0**, and
`SELECT count(*) FROM accounts a WHERE EXISTS (SELECT 1 FROM refresh_tokens r WHERE r.account_id = a.id AND r.created_at >= '<release time>') AND (a.sessions_revoked_at IS NULL OR a.sessions_revoked_at < '<release time>')` must return **0**.
A non-zero count means an instance still ran: stop it, run the SQL again (it is idempotent), and check again. The access tokens that the new build issued die with the stamp (ADR 0010: `iat` at or before `sessions_revoked_at` answers 401), so a token cannot outlive the step.
The user decides to run the security step; it is not part of the soft rollback. The soft rollback needs no drain, because it keeps the sessions.

A session without an `auth_sessions` row (a token issued before the migration that the backfill skipped) is refused at refresh with 401 `SESSION_ENDED`
after the deploy window. The backfill makes this case empty for live families.

## Settings keys (the settings module owns the catalog)

| Key | Type, unit | Default | Limits (code) | Scope | Sensitive |
|---|---|---|---|---|---|
| `auth.session_idle_days` | integer, days | 7 (user answer Q2). Code default in `platform/authsettings` while the key has no version: a sensitive key cannot carry a first value (settings BR14), as `notification.push_content_mode` | 1 up to the **current** `auth.session_absolute_days`; the save of either key validates against the other key's current value (a pending change is checked again at approval) | global only | yes (maker–checker) |
| `auth.session_absolute_days` | integer, days | 90 (code default in `platform/authsettings`, same reason) | 7–90 (90 is the user's maximum, Q1; a higher value needs a code change and an ADR) | global only | yes (maker–checker) |

Code invariants with no key: access token 15 min (`ACCESS_TOKEN_TTL_SEC`, as built), grace 60 s, step-up window 5 min, refresh and login limits,
cookie flags, 30-day retention. Reason: each is a security control. A business user must not be able to lengthen them in a screen. The two keys are
the only values the user asked about ("jangan sampai terlogout"), so they are the only business values.

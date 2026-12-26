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
- Each stamp moves at least 1 ms: `GREATEST(sessions_revoked_at + 1 ms, clock_timestamp())` (change 2026-12-26, SR-BR1,
  implemented). Without it, a stamp in the same millisecond as an `iat` of stamp + 1 ms stays below that `iat`, and the token
  survives the revocation (retro H3). No schema change: the trigger above still keeps the larger value.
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
`UPDATE accounts SET sessions_revoked_at = GREATEST(sessions_revoked_at + interval '1 millisecond', clock_timestamp()) WHERE id IN (SELECT DISTINCT account_id FROM refresh_tokens WHERE created_at >= '<release time>')` (formula of change 2026-12-26, SR-BR1: the old `GREATEST(sessions_revoked_at, clock_timestamp())` can keep a token whose `iat` is the stamp + 1 ms).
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

---

# Account links (change 2026-12-24, implemented)

Source of truth after the migration: `apps/api/migrations/`. Rules: [README.md](README.md) → AA-BR1 to AA-BR20. Flow: [flow.md](flow.md) → Account links. The change adds **one table**
(`account_links`), **one nullable column** (`accounts.activated_at`), one trigger, and Redis counters. It stops writing the table `employee_import_credentials` (see [employee/data.md](../employee/data.md) → Delta 2026-12-24).
The code of the table lives in a new platform package `internal/platform/accountlink/` (queries, token, hash) so `employee`, `user`, and `auth` call one writer and no module imports another (A02, A08).

## AA Model

```mermaid
erDiagram
    ACCOUNT ||--o{ ACCOUNT_LINK : "has links over time"
    ACCOUNT_LINK {
        text id PK
        text account_id FK
        text purpose
        bytea token_hash UK
        timestamptz created_at
        timestamptz expires_at
        timestamptz used_at
        timestamptz voided_at
        text void_reason
        text issued_by_account_id
        text issued_by_name
    }
```

| Table | Purpose | Constraints | Indexes |
|---|---|---|---|
| `account_links` | One row per link. The row never holds the token, only its SHA-256 | `account_id` FK `ON DELETE CASCADE`; `purpose` CHECK in (`ACTIVATE`, `RESET`); `token_hash` unique, CHECK `octet_length = 32`; CHECK `expires_at > created_at`; CHECK not both `used_at` and `voided_at`; CHECK `void_reason` is set exactly when `voided_at` is set, and is in (`REPLACED`, `CANCELLED`, `ACCOUNT_ENDED`, `PASSWORD_SET`); `issued_by_account_id` FK `ON DELETE SET NULL` (the snapshot `issued_by_name` stays) | unique `token_hash`; **partial unique** `(account_id) WHERE used_at IS NULL AND voided_at IS NULL` (one live link, AA-BR5); `(account_id, created_at DESC)` for the state read and the list; `(COALESCE(used_at, voided_at, expires_at))` for the cleanup |
| `accounts` (existing) | New column `activated_at timestamptz` null: the time the owner first set a password. Null while the account waits | trigger `accounts_activated_at_guard` (below); CHECK `must_change_password OR activated_at IS NOT NULL` | none (the list filter reads it with the link state; see Data rules) |

## AA Normalization

| Entity | Why a table | Alternative refused |
|---|---|---|
| `account_links` | Links come and go over time per account, carry an expiry and a hash, and the audit needs the issuer. | Columns on `accounts` (one live link only): the history of voids and uses would be lost and a replace would overwrite the audit trail. |
| `accounts.activated_at` | One fact about the account itself (the first owner-set password). Used by the state line and by the purpose rule. | Derive it from `activity` rows: the log is wiped on a schedule and is not a source of state. |

## AA Data rules

- **Clock.** The Postgres clock is the only clock. Outside a lock wait (the state read, one statement) it is `now()`. Inside a transaction that waits for the account lock, `now()` is the time of the transaction start, which is
  before the wait. So every decision after `LockAccountSessions` uses `clock_timestamp()`: the expiry check, `used_at`, and `created_at` and `expires_at` of a new link. A wait that crosses `expires_at` then refuses the redeem (AA-AC7; aa-s0-F4, aa-s1-F2).
- **Live link.** A link is live when `used_at` and `voided_at` are null and `expires_at` is later than the Postgres clock: one clock for issue, redeem, and read.
  Expiry is **exclusive**: `expires_at <= clock` is expired (AA-AC7). The partial unique index covers unused and unvoided rows **whatever their expiry**, so the issue statement first voids such a row
  (`void_reason REPLACED`) and then inserts, in the same transaction under the account session lock (`LockAccountSessions`), **also when the caller sent no replace id** (an expired row is not a live link: no 409; aa-s1-F13).
  The cleanup job never voids a row: an expired row stays "expired" in the state read until it is deleted 30 days after `expires_at`; the label does not change when the job runs (aa-s0-F12).
- **Redeem is one statement.** After the account lock: `UPDATE account_links l SET used_at = clock_timestamp() FROM accounts a WHERE l.token_hash = $1 AND a.id = l.account_id AND l.used_at IS NULL AND l.voided_at IS NULL AND l.expires_at > clock_timestamp() AND a.status <> 'SUSPENDED' AND ((l.purpose = 'ACTIVATE' AND a.must_change_password) OR (l.purpose = 'RESET' AND NOT a.must_change_password)) RETURNING l.id, l.account_id, l.purpose`
  (D03: no check-then-act). The purpose condition refuses an ACTIVATE link of an account that already set a password, and a RESET link of an account that is flagged again. The row count 0 gives the uniform answer.
  The password write and the rest of AA-BR7 follow in the same transaction; a failure rolls the `used_at` back with it, so a policy failure cannot happen after the mark (the service checks the policy **before** the update, and the update is the first write).
- **First password change voids ACTIVATE links.** The route `PATCH /api/app/me/password` already holds the account session lock (`me/profile.go:172`). When it clears the flag it also voids the live ACTIVATE link of the account in the same transaction (`void_reason PASSWORD_SET`, through `platform/accountlink`). A later redeem of that link gets the uniform 404 (AA-AC29).
- **Purpose.** `ACTIVATE` when `accounts.must_change_password` is true at issue, else `RESET` (design refinement D-1, see the README → Clarifications). The column is written once at insert and never changes.
- **`activated_at` trigger.** `BEFORE INSERT OR UPDATE` on `accounts`: when `NEW.must_change_password` is false and `NEW.activated_at` is null, set `NEW.activated_at = now()`. This keeps old API
  instances safe during the rollout (the change-password route of an old instance clears the flag and writes no `activated_at`) and makes the CHECK impossible to break. The "created by a typed
  password and flagged" account (`user` UA-BR1) keeps `activated_at` null until it changes the password. An account made by the employee form or import (flag true, unusable hash) is the same.
- **State read** (AA-BR18, API field `account.link_state`): from the latest row of `account_links` of the account by `created_at`: no row or a used/voided latest row → `NONE`; a live row → `LIVE`; an unused,
  unvoided row with `expires_at <= now()` → `EXPIRED`. The list filter `account_state` combines it with `activated_at`: `NOT_ACTIVATED` (null, `NONE`), `LINK_LIVE` (null, `LIVE`), `LINK_EXPIRED` (null, `EXPIRED`), `ACTIVATED` (not null).
  The state read also returns `link_id`, the id of the live row (not a secret), for the replace check of the issue routes.
  The list query reads the latest link with a `LEFT JOIN LATERAL` limited to 1 row per employee, and `token_hash` is not selected (N+1: none, D02). The latest row may be used or voided, which the partial index excludes, so the table has a **history index `(account_id, created_at DESC)`** (not optional; aa-s1-F11).
  A filter `account_state` is a predicate on the lateral result and `accounts.activated_at`. The plan checks with `EXPLAIN` that the page plus the filter reads at most `take` employees after the filter (the filter goes in the `WHERE` before `LIMIT`), The eligibility count does **not** come from this predicate (it cannot know the own account or the scope facts): the dialog gets it from `POST .../account-links/preview`, which applies the bulk skip rules to the exact ids selected (api.md; aa2-s0-F6, aa2-s1-F2).
  The list field `account_state` is a four-value enum with no date. An activated account with a live RESET link stays `ACTIVATED` in the list; only the detail shows the second line (aa2-s0-F7).
- **Token.** 32 bytes from `crypto/rand`, URL-safe base64 without padding (43 characters). `token_hash = SHA-256(raw token bytes)`. SHA-256 is enough because the input has 256 bits of entropy; a slow hash adds cost and no safety here. Compare by the unique index lookup, not by an application loop.
- **No plaintext anywhere.** No column, log, activity line, notification, job argument, or Redis value holds the token (AA-BR2).
- **Unusable password hash.** The accounts that wait for activation hold an argon2id hash of 32 random bytes that nobody keeps (`unusableHash` today in `employee/import_password.go`). The function moves to `platform/auth`
  (`UnusableHash`) so `employee` and `user` share it. One hash may serve many accounts of one run (nobody holds its preimage), as the resign rows do today.
- **Rate limit, redeem.** Redis key `link_redeem:ip:<sha256 of the client IP>`, fixed window 900 s, limit 20, the `countScript` pattern of `auth/service.go` (an `INCR` with `EXPIRE` in one script). The IP is the one the BFF forwards (`middleware.ClientIPFrom`). No per-token key (a per-token counter would leak which tokens exist). Redis down: fail closed, 503 (flow.md → Failure).
- **Rate limit, issue.** Redis key `link_issue:acct:<actor account id>`, fixed window 900 s, limit 60 per actor, the same script. One single-issue or void call counts 1; one bulk call counts 1 (it is bounded by its 200 ids). The check runs before the transaction, so a 429 makes no link. Redis down: fail closed, 503, no link made (an issue is a rare admin action, so the cost of refusing is low). [Guessing on 60 per 900 s: it is a code invariant, as the redeem limit.]

## AA Delete strategy (D11)

| Table | Strategy | Retention | Reason |
|---|---|---|---|
| `account_links` | Status columns (`used_at`, `voided_at`) while the row is live or in the window; hard delete 30 days after the end (`COALESCE(used_at, voided_at, expires_at)`). A live row is never deleted | 30 days after the end | The row has no use after the end; it holds only a hash and the issuer name. The activity log keeps the audit line (D11, BR1 of the retention change) |
| `accounts.activated_at` | Kept with the account | account lifetime | A fact about the account |

The existing cleanup job gets one more statement (batches of 1,000 as today). Cascade: deleting an account deletes its links.

## AA Migration

One goose file (additive): `CREATE TABLE account_links` with its indexes and CHECKs; `ALTER TABLE accounts ADD COLUMN activated_at`; a backfill; the trigger; the CHECK. File number: the next free number at plan time
(the folder ends at `00040_attendance_attempt_work_date.sql` today; other branches may take numbers first). Before the CHECK is added, the backfill sets `activated_at = created_at` (UTC) for every account with
`must_change_password = false`. An account with the flag stays null: it never set a password of its own. No other table is touched. In particular `auth_sessions` and its `end_reason` CHECK (migration `00034`) do not change: the redeem ends sessions with the existing value `ADMIN_RESET` through `accountadmin.ResetSessions`, so **no migration is needed for the session reason** (aa-s0-F1, aa-s3-F4). Production runs only `migrate deploy`.

Checks before design (done): the only CHECK constraints on `accounts` today are `accounts_default_password_since_check` and `accounts_locked_for_default_password_check` (`00035_employee_import.sql:62-66`); the new CHECK
does not conflict with them (they need the flag; the new one allows the flag). No test or script deletes from `accounts` with a Restrict FK from `account_links` (the FK cascades). The scripts and seeds that insert accounts
(`apps/api/internal/seed`, fixtures) set the flag false or true; the trigger fills `activated_at` for the first, so no seed or fixture needs a change (L137).

Rollback: `DROP TRIGGER`, `DROP CONSTRAINT`, `DROP COLUMN activated_at`, `DROP TABLE account_links`. The rollback loses the link rows and the activation times, and nothing else. An old API instance still **runs** against the new
schema (additive), so the rollout order is free for the schema. The contract change is not free (api.md → Rollout).

## AA Settings keys (the settings module owns the catalog)

| Key | Type, unit | Default | Limits (code) | Scope | Sensitive |
|---|---|---|---|---|---|
| `auth.link.activate_days` | integer, days | 7 (code default in `platform/authsettings`: a sensitive key cannot carry a first value, settings BR14) | 1–14 [Guessing on the limits; user accepted A5] | global only | yes (maker–checker) |
| `auth.link.reset_minutes` | integer, minutes | 60 (code default, same reason) | 15–1,440 | global only | yes (maker–checker) |
| `auth.link.default_country_code` | string, 1–3 digits | seed `62` | digits only, 1–3 characters, no leading zero | global only | no |

The lifetime is fixed on the row at issue time (`expires_at`); a later change of a key does not move a live link (AA-BR4). The rate limits (20 per 900 s redeem, 60 per 900 s issue), the token size (256 bits), the 30-day retention, and the
single-use rule are code invariants: each is a security control and no business user may change it in a screen.

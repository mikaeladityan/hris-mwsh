# Auth — Flows

Note: component names such as Prisma, BullMQ, and the SPA client come from the TypeScript stack before ADRs 0031, 0033, and 0034. The current code is in the README `Owner modules` line.

The login, refresh, and logout flows are described in the legacy docs (`apps/api/docs/auth/`,
`apps/api/docs/AUTH.md`). The refresh token retention change does not alter them (README BR8).
This file holds the row lifecycle and the cleanup job.

## Status lifecycle

The lifecycle of one `RefreshToken` row. Only `expires_at` decides the delete (README BR1, BR2).

```mermaid
stateDiagram-v2
    [*] --> live: login or rotation creates the row
    live --> rotated: refresh (replaced_by_id set, revoked_at set)
    live --> revoked: logout, reuse detection, suspend, role change, password reset
    rotated --> revoked: reuse detection revokes the family
    live --> expired: expires_at passes
    rotated --> expired: expires_at passes
    revoked --> expired: expires_at passes
    expired --> deleted: cleanup job, after expires_at + REFRESH_TOKEN_RETENTION_DAYS
    deleted --> [*]
```

| Transition | Who | Guard | Side effects | Status |
|---|---|---|---|---|
| expired → deleted | System (cleanup job) | `expires_at` earlier than the run time minus `REFRESH_TOKEN_RETENTION_DAYS` days; the run holds the cleanup lock | Worker log entry with the deleted count (README BR7); no activity log entry | implemented |

The other transitions exist today and do not change.

## Main flow

```mermaid
sequenceDiagram
    participant S as River periodic job
    participant W as worker process
    participant R as Redis
    participant D as Postgres
    S->>W: repeatable job, daily 04:00 Asia/Jakarta
    W->>W: parse the empty payload (J06)
    W->>R: SET lock token NX EX
    alt lock held by another run
        W-->>S: deleted 0, batches 0, skipped
    else lock taken
        W->>W: cutoff = run time minus REFRESH_TOKEN_RETENTION_DAYS
        loop until a batch is smaller than 1,000
            W->>D: find at most 1,000 ids with expires_at before the cutoff
            W->>D: delete those ids, guarded again by expires_at before the cutoff
        end
        W->>R: release the lock only when it still holds this run's token (finally)
        W-->>S: deleted n, batches b, not skipped (worker log)
    end
```

The cutoff is computed once per run, so every batch uses the same cutoff. The second
`expires_at` guard on the delete keeps the rule true even when a row changed between the two
statements.

## Jobs and cross-module calls

| Name | Queue (`src/config/queue.ts`) | Trigger | Lock / idempotency key | Retry | Status |
|---|---|---|---|---|---|
| Refresh token cleanup | River periodic job, kind `KindRefreshTokenCleanup` (`modules/auth/jobs.go`), daily at 04:00 Asia/Jakarta (ADR 0034). It also deletes ended `auth_sessions` rows after 30 days and marks idle- or absolute-expired sessions (SP-BR21) | cron (README BR4) | fixed periodic job ID (J09), one unique job at a time (README BR5) | River retries with backoff; a retry is safe because a delete of an already deleted row is a no-op | implemented |

No cross-module call. The job reads and deletes only `refresh_tokens`. The producer, the
processor, and the service stay in the auth module and the shared queue location (ADR 0003,
A02). The plan names the exact files.

## Access token check (change 2026-11-24, implemented (`docs/plans/2026-11-24-auth-credential-hardening.md`))

ADR 0010. Postgres holds the revocation state. No Redis entry is read or written for it (BR5).

```mermaid
sequenceDiagram
    participant C as client
    participant A as authenticate
    participant D as Postgres
    participant RA as requireActive
    C->>A: Bearer access token
    A->>A: decrypt (PASETO), else 401
    A->>D: one statement: sessions_revoked_at and status of the token account (actor for act-as), family live (when fid)
    alt iat at or before sessions_revoked_at, or family not live, or no account
        A-->>C: 401 Invalid or expired access token
    else valid
        A->>A: act-as: resolve the session (ADR 0007, Redis)
        A->>RA: user, plus the account status when the request account is the token account
        RA->>RA: reuse the status, or read the target account (act-as)
        RA-->>C: 403 when not ACTIVE, else the route runs
    end
```

| Revocation site | Writes in its transaction | After the commit | Status |
|---|---|---|---|
| Password change (`me`) | password, refresh rows revoked, `sessions_revoked_at` | End job by account (best effort) | implemented |
| Password reset, role change, suspend (`user`) | the change, refresh rows revoked, `sessions_revoked_at` | End job by account (best effort) | implemented |
| Role assignment (`rbac/account`) | role, refresh rows revoked, `sessions_revoked_at` | End job by account (best effort) | implemented |
| Logout, reuse detection, inactive account on refresh (`auth`) | refresh rows of the family revoked | End job by family (best effort) | implemented: Redis write removed |
| OIDC logout (`oidc/logout`) | refresh rows of the family revoked | End job by family (best effort) | implemented: Redis write removed |

Login and refresh read `clock_timestamp()` and `sessions_revoked_at` in their transaction, after the account lock,
and issue `iat` = the larger of the clock and the revocation time + 1 ms (plan BR4b, `auth/data.md`).

A failed enqueue after the commit writes one `error` log entry. The request keeps its success answer (BR5a). The
SSO reconciler ends the sessions later (`docs/modules/sso/flow.md` → SSO session reconciler).

The logout "repair" branch rewrote the Redis entry for a family that was already revoked
(`auth.service.ts:305-321`). With no Redis entry, the branch has nothing to repair. A stale token of a revoked
family returns without any write.

## Logout and Web Push (implemented)

The web `logoutFn` takes an optional `push_endpoint_hash` and deletes the push subscription of that browser before it ends the session.
The push delete is best effort and runs before the session revoke, under a 2-second abort (`AbortSignal.timeout(2000)`). Logout always revokes the session, deletes the Redis session, and clears the session cookie, also when the push
`DELETE` fails, the API cannot be reached, or the browser sends no hash (AC61, AC76 of `docs/modules/notification/README.md`).
The auth API routes and the refresh family logic do not change. Design: `docs/modules/notification/flow.md` → Logout.

## Request log of credential endpoints (change 2026-11-24, implemented (`docs/plans/2026-11-24-auth-credential-hardening.md`))

Discovery rules BR1 and BR2 are in the plan.

- The request logger never logs the body on these paths, for every method and every status. The decision is
  made before the route runs (`omitBody`, `request.logger.ts:16-21`):
  - `/api/auth/*`;
  - `/api/app/me/password`;
  - `/api/app/users/:id/reset-password`;
  - `/api/oidc/*`.
- The log redaction splits each key into words at `_`, `-`, and a lower-to-upper case change. It hides the
  value when one word is on the list of BR2, in any case. Examples: `refreshToken`, `current_password`, and
  `client_secret` are hidden; `author` and `status` stay. The redaction is the second layer for the keys that
  other paths log.

---

# Session persistence (change 2026-12-23, implemented)

Rules: README → `SP-BR1`–`SP-BR23` (Ready 2026-12-23). Numbers: idle 7 days, absolute 90 days, grace 60 s, step-up 5 min. This section
replaces the Redis, Prisma, and BullMQ wording of the sections above where they disagree; the Go code is the truth.

## Session lifecycle

A **device session** is one refresh token family. It starts at a password sign-in. It ends once.

```mermaid
stateDiagram-v2
    [*] --> live: password sign-in (new family, absolute end = now + absolute_days)
    live --> live: refresh (rotate; refresh expiry = min(now + idle_days, absolute end))
    live --> ended: logout (LOGOUT)
    live --> ended: no refresh for idle_days (IDLE)
    live --> ended: absolute end passed (ABSOLUTE)
    live --> ended: rotated token replayed after the grace time (REUSE)
    live --> ended: password changed on another device (PASSWORD_CHANGED)
    live --> ended: suspend, delete, deactivate, admin reset (ACCOUNT_INACTIVE, ADMIN_RESET)
    live --> ended: remote end from "Perangkat aktif" (REMOTE)
    ended --> deleted: cleanup job, 30 days after ended_at
```

A role change does **not** end a session (SP-BR12, user answer Q3). The `ROLE_CHANGED` end reason is not used and is dropped from the CHECK list.

| Transition | Who | Guard | Side effects |
|---|---|---|---|
| sign-in → live | account | password, active status, rate limit (today) | row in `auth_sessions`, first refresh row, activity `LOGIN` |
| refresh | BFF for the session | token live, not idle, not past absolute, account active | rotate, `last_seen_at`, `last_ip`, new access token with `exp` ≤ absolute end |
| IDLE, ABSOLUTE | API on a refresh; cleanup job for sessions nobody touches | time rules SP-BR1, SP-BR2 | `ended_at`, `end_reason`, family revoked |
| REUSE | API on a refresh | token rotated and any grace condition fails: older than 60 s, not the previous token, replacement already rotated, or no matching `attemptId` | family revoked, activity, one notification to the account |
| REMOTE | the account | step-up in the last 5 minutes; own session; not act-as | family revoked, `end_reason REMOTE`, activity |

## Refresh with a grace time

Today a replayed rotated token revokes the family at once (`service.go` → `Refresh`). The new rule keeps that,
but forgives one retry of the **previous** token within 60 s, and only a retry that proves it is the same BFF attempt.
The honest case: the API rotated, but the BFF did not store the answer (L2).

**Attempt binding (review dq1-F1).** Before each refresh call the BFF writes a random `attemptId` (128 bits) into the Redis session record, under the
per-session lock. It sends the `attemptId` in the refresh body. The API stores `sha256(attemptId)` on the **replacement** row
(`refresh_tokens.rotation_attempt_hash`). A retry after a crash, a timeout, or a lost answer reads the same `attemptId` from Redis and resends it with the same
old refresh token. A holder of only the old refresh token (a log line, a memory dump, a copied header) has no `attemptId`, so he gets no grace. After a successful
answer the BFF stores the new tokens and clears `attemptId`.

```mermaid
sequenceDiagram
    participant F as BFF
    participant A as API (Refresh)
    participant D as Postgres
    F->>F: write attemptId X to the Redis session record
    F->>A: refresh token T1 + attemptId X
    A->>D: lock account sessions
    A->>D: load row of T1 and its session
    alt session ended, absolute passed, or row expired
        A-->>F: 401 with a reason code (IDLE, ABSOLUTE, ended)
    else T1 live
        A->>D: rotate: revoke T1, insert T2 with sha256(X) (expiry = min(now + idle, absolute end))
        A->>D: set last_seen_at, last_ip
        A-->>F: access token, T2
    else T1 rotated: now - revoked_at <= 60 s, T2 live and unused, sha256(X) equals the hash on T2
        A-->>F: new access token, T2 again (re-encrypted from the row; no rotation)
    else T1 rotated, older than 60 s, or T2 already rotated, or the attemptId does not match
        A->>D: revoke the family, end_reason REUSE
        A-->>F: 401 SESSION_REUSE
    end
```

- "Previous token" means: `revoked_at` is set, `replaced_by_id` is set, `now - revoked_at <= 60 s` (one rule, **inclusive** at exactly 60.000 s, both times from the
  Postgres clock; a test at 60.000 s and one at 60.001 s, SP-AC7a and SP-AC7), and the row named by `replaced_by_id` has `revoked_at` null, `expires_at` in the future,
  and `rotation_attempt_hash` equal to `sha256(attemptId)` of the request. If T2 was rotated to T3 already, T1 is the second-to-last token: reuse (SP-AC8). A request without
  `attemptId` never gets grace (SP-AC26).
- The grace answer reissues T2 by encrypting its stored `jti`, family, and `expires_at` again. `EncryptRefresh` takes the expiry as a
  parameter for this (`platform/auth/tokens.go`). The answer opens no new row, so two parallel retries cannot fork the family (SP-AB12).
- The whole decision runs in the transaction under `LockAccountSessions` (D14).
- The grace window is a code invariant (60 s). No Settings key: a longer window is a security change, not a business choice.

### Change 2026-12-26: one clock and committed follow-ups (SR-BR2, SR-BR3, SR-BR4, implemented)

- **Decision time.** After `LockAccountSessions`, the refresh reads `clock_timestamp()` once, rounded to the millisecond (the
  precision of `revoked_at`, `TIMESTAMP(3)`). It uses that value for every compare and write of the decision: the grace window
  (`decision time - revoked_at <= 60 s`), the rotation `revoked_at`, the idle end, the absolute end, `last_seen_at`, the new
  refresh row `created_at` (written by the insert, not by the column default) and its expiry, and the `iat` of the new or
  reissued access token as `max(decision time, sessions_revoked_at + 1 ms)` (no second clock read; today `IssuedAt` reads the
  clock again, `service.go:445` and `:481`). Today the refresh takes the API host clock (`service.go:316`). Tests replace the
  read through a clock seam of the service (a function that returns the decision time inside the transaction), so the boundary
  tests (SP-AC3, SP-AC4, SP-AC7, SP-AC7a, SR-AC4a) keep a fixed time. A login keeps its own read
  (`devicesession/queries.sql:36`).
- **Follow-ups of an end.** When the refresh ends the session (`REUSE`, `IDLE`, `ABSOLUTE`, `ACCOUNT_INACTIVE`, or another
  reason found here), the same transaction writes the activity entry (`LogAsTx`) and, for `REUSE`, the in-app notification row
  (`InsertAndPush`). `InsertAndPush` inserts the push job with `InsertManyTx` in the same transaction only when push is on for
  the type; the worker sends the push after the commit. The best-effort `afterEnd` step goes away. If a follow-up write fails,
  the whole transaction rolls back: the answer is 500, and the session and its family stay as before (README A2).
- **401 outcomes.** A readable token with no refresh row (before or after the lock) or no session row answers 401
  `SESSION_ENDED`. No token in the body and none in the cookie, an unreadable token, a row whose account or family differs from
  the claims (`service.go:319-320`; that row is not touched), and a missing or inactive account answer 401 with no session
  code. An ended session keeps its stored reason. T2 missing at a grace check stays `SESSION_REUSE` (SP-BR6).

## Refresh at the BFF

```mermaid
sequenceDiagram
    participant B as Browser (PWA)
    participant F as BFF
    participant R as Redis
    participant A as API
    B->>F: server function (cookie)
    F->>R: read session by sha256(ID)
    alt Redis unreachable
        F-->>B: 503 SESSION_UNAVAILABLE (no API call, cookie stays)
    end
    alt access token has less than 30 s
        F->>R: SET NX refresh lock
        F->>A: refresh
        alt 200
            F->>R: write tokens (TTL = refresh expiry)
        else 401 with reason
            F->>R: delete session
            F-->>B: 401 + cleared cookie + reason
        else timeout, network error, 5xx
            F-->>B: 503 SESSION_BUSY (session and cookie stay; retry uses the grace rule)
        end
    end
    F->>A: call with the access token
    alt 401 and the session is a live own session (not act-as, not just refreshed)
        F->>A: refresh once, store, retry the call once
    end
```

- The 401-then-refresh-once step is new (SP-BR12). Today `settleFailure` ends the session on any 401. A second 401 after a fresh
  refresh ends it. This step also covers the role change and a clock skew.
- **One refresher per session (SP-BR24, review dq1-F2).** The timed refresh and the refresh after a 401 use the same per-session Redis lock (`SET NX`, 10 s TTL). After
  it takes the lock the caller re-reads the session. If the stored access token differs from the token that got 401 (or the stored access token is fresh), another call
  refreshed already: skip the refresh and retry the call with the stored token. A waiter polls at most 10 s, then answers 503 `SESSION_BUSY`. When the first refresher gets
  401, it destroys the key; the waiters read no session and answer 401 with the reason. When it fails on a transient error, the lock is released and the next waiter
  refreshes with the stored `attemptId` and refresh token (the grace rule makes this safe). A refresh never runs without the lock.
- The cookie `Max-Age` equals the time to the absolute end at sign-in (`sessionExpiresIn` of the login answer). The BFF never rewrites it on refresh.
  A session cookie older than the absolute end is dead on the server anyway.
- The BFF refresh call uses a short timeout (5 s) and one retry with the **same** token. The grace rule makes that retry safe.

## Credential and admin events

| Event | Writes in one transaction (under the account lock) | After commit |
|---|---|---|
| Password change by the user (`me`) | new hash; **every** session row ended, this device's included (`PASSWORD_CHANGED`); every refresh row revoked (the old family of this device too); `sessions_revoked_at` stamped; then one **new** session row and a new `family_id` for this device, with `iat` after the stamp. The old and the new row are different rows, so `family_id` stays unique. The caller's absolute end restarts (reauthentication). Result: exactly one live session (SP-AC10) | the answer carries the new session; the BFF stores it and rotates the cookie ID; activity |
| Admin password reset, suspend, delete, deactivate | all sessions ended (`ADMIN_RESET`, `ACCOUNT_INACTIVE`); `sessions_revoked_at` | notification none; activity (existing) |
| Role change or assignment | `sessions_revoked_at` only (SP-BR12). The refresh rows stay live | the next call: 401, BFF refreshes once, the new token has the new role |
| Remote end | the family revoked; `end_reason REMOTE` | activity |
| Reuse | the family revoked; `end_reason REUSE`; from change 2026-12-26 (SR-BR3, implemented) also the activity entry, the in-app notification row, and its push job when push is on | the worker sends the push |

Change 2026-12-26 (SR-BR1, implemented): the events that stamp `sessions_revoked_at` are the password change, the admin password
reset, suspend, delete, and deactivate, and the role change and assignment. Their two SQL writers
(`platform/devicesession/queries.sql:83`, `modules/rbac/queries.sql:394`) stamp `GREATEST(sessions_revoked_at + 1 ms,
clock_timestamp())` at millisecond precision. So a token issued before the stamp has `iat <= stamp` and a token issued after
it has `iat > stamp` ([data.md](data.md)). A remote end and a reuse end revoke one family and write no stamp.

`sessions_revoked_at` keeps ADR 0010 meaning: an access token with `iat` at or before it answers 401. It is a mark on the
account, not on a session. A password change stamps it too, so the access tokens of this device end as well; its new session
has `iat` after the stamp (plan BR4b of the 2026-11-24 change).

## Step-up (recent authentication)

```mermaid
sequenceDiagram
    participant B as Browser
    participant F as BFF
    participant A as API
    B->>F: end another session
    F->>A: DELETE /api/app/me/sessions/{id}
    A-->>F: 403 REAUTH_REQUIRED
    F-->>B: dialog "Masukkan kata sandi"
    B->>F: password
    F->>A: POST /api/app/me/reauth (keepSessionOn401)
    A->>A: verify password, set auth_sessions.reauth_at = now (rate limited)
    A-->>F: 200 valid_until = now + 5 min
    F->>A: DELETE again
    A-->>F: 200
```

- `reauth_at` is a column of the session row of the token's `fid`. The browser sends no proof; the API reads the row.
- The middleware `RequireRecentAuth(5 min)` guards a route. It reads `reauth_at` of the token's session. A session without `fid` fails closed.
- A wrong password answers 401 and keeps the session (the BFF flag `keepSessionOn401` exists for this case, `session-call.server.ts`).
- The window is a code invariant (5 min). The first guarded routes: end another session, end all other sessions, start act-as.
  Change password and settings approval keep their own password entry.

## What the user sees when a session ends

The API answers 401 with a stable `code` on the refresh. The BFF clears the cookie and the web app opens `/login?notice=<code>`. A fixed
list of notices avoids any user text in the URL.

| API code | `notice` | Indonesian text (draft; `ui.md` owns the final wording) |
|---|---|---|
| `SESSION_IDLE_EXPIRED` | `idle` | Sesi Anda berakhir karena lama tidak dipakai. Masuk lagi untuk melanjutkan. |
| `SESSION_ABSOLUTE_EXPIRED` | `expired` | Sesi Anda sudah mencapai batas waktu. Masuk lagi untuk melanjutkan. |
| `SESSION_REMOTE_ENDED` | `ended` | Sesi ini dihentikan dari perangkat lain. Masuk lagi untuk melanjutkan. |
| `SESSION_PASSWORD_CHANGED` | `password_changed` | Kata sandi Anda diubah. Masuk lagi dengan kata sandi baru. |
| `SESSION_REUSE` | `security` | Sesi dihentikan demi keamanan. Masuk lagi. Ganti kata sandi jika bukan Anda yang memakai perangkat ini. |
| existing inactive account | `inactive` | (as built) |
| no reason (Redis key gone) | `expired` | as `expired` |

The final wording and the layout are in [ui.md](ui.md). The card "Perangkat Aktif" is a section of "Profil Saya" (`/me`) on phone and desktop. It shows the device label,
the place (IP), the last use, and the end of the session. It marks "Perangkat ini". It offers "Akhiri Sesi" per row and "Akhiri Semua Sesi Lain". Each action opens a confirm dialog.
The login notice shows no number of days (the sign-in page is public).

## Why reuse detection stays whole

The grace rule changes one case only. These cases still revoke the whole session:

| Presented token | Result | Why it is safe |
|---|---|---|
| The current token (live) | rotate | normal path |
| The previous token, `now - revoked_at <= 60 s`, replacement unused, **and the `attemptId` matches** | the same replacement again, no new row | Only the BFF attempt that lost the answer knows the `attemptId`. No new lifetime, no second branch |
| The previous token with no or another `attemptId`, at any time | revoke the session, `REUSE` | a holder of only the old token is not the BFF that rotated it |
| The previous token after 60 s | revoke the session, `REUSE` | the honest client has refreshed by now; a late replay is a copy |
| The previous token, but the replacement was already rotated | revoke the session, `REUSE` | two live holders exist: one of them is not the owner |
| Any older token (two or more rotations back) | revoke the session, `REUSE` | same |
| Any token of an ended session | 401 with the end reason | nothing is forgiven after an end |

Residual risk R1: an attacker who reads the Redis session record sees the `attemptId` and the tokens. He already holds the live tokens, so the grace gives him nothing more.
A stolen refresh token alone (the common leak) gets no grace and ends the session at its first use after the owner's rotation.

## Redis durability and fail closed (SP-BR18, SP-BR23)

The BFF session store is the only place that holds the raw refresh token (ADR 0033 §3). A lost key is a forced sign-in.

**Deployment requirement (ARC decision O1).** The Redis database of the BFF session runs with:

| Setting | Value | Reason |
|---|---|---|
| `appendonly` | `yes` | a restart keeps the sessions |
| `appendfsync` | `everysec` | worst-case loss is the last second of writes; the grace rule of SP-BR6 absorbs a lost refresh write |
| `maxmemory-policy` | `noeviction` | an eviction would delete a live session key and sign the person out |

The release checklist ([`docs/testing/session-persistence-release.md`](../../testing/session-persistence-release.md)) runs `CONFIG GET` for the three values and records the answer in the QA report (SP-AC21). Managed Redis that forbids `CONFIG` needs the provider setting
shown in its console instead. The web server writes one warning log line at startup when `CONFIG GET maxmemory-policy` answers an evicting policy (a warning, not a block).

**Fail closed.** When Redis cannot be reached, the BFF:
1. answers 503 `SESSION_UNAVAILABLE` to the server function (and to sign-in, which cannot store the session);
2. makes no API call, so no request runs with an unchecked session;
3. keeps the cookie, because the session may be alive (as `SESSION_BUSY` does);
4. never falls back to a cookie-only, in-memory, or Postgres copy of the session.

The browser shows "Layanan sedang tidak tersedia. Coba lagi." with a retry; it does not go to the sign-in page. A fallback that stores an encrypted token
copy in Postgres is **not** proposed: it doubles the token store and moves the secret into backups.

---

# Account links (change 2026-12-24, implemented)

Rules: [README.md](README.md) → AA-BR1 to AA-BR20. Data: [data.md](data.md) → Account links. API: [api.md](api.md). Screens: [ui.md](ui.md). Shared code: `internal/platform/accountlink/`.

## AA Approach

One table, one platform package, three callers. The alternative was a column pair on `accounts` (hash and expiry). It is smaller but cannot hold a history, cannot hold two purposes, and overwrites the audit trail on a replace.
The table costs one migration and one cleanup statement. Both are cheap and reversible (data.md → Rollback). Recommendation: the table.

## AA Link and account states

```mermaid
stateDiagram-v2
    [*] --> Waiting: account made, unusable hash, flag true
    Waiting --> LinkLive: HR issues ACTIVATE
    LinkLive --> LinkLive: HR replaces (old voided)
    LinkLive --> Waiting: HR voids, or the link expires
    LinkLive --> Activated: person redeems
    Activated --> ResetLive: HR issues RESET
    ResetLive --> ResetLive: HR replaces
    ResetLive --> Activated: HR voids, or it expires
    ResetLive --> Activated: person redeems (password changed, sessions ended)
    Waiting --> Suspended: 30 days with no activation (employee BR37)
    Suspended --> Waiting: HR enables again (employee BR39)
```

The account `status` (PENDING, ACTIVE, SUSPENDED) is **not** in this diagram: a redeem never changes it (AA-BR8). PENDING (employee PRE_ONBOARDING) turns ACTIVE by the start job; the link state is independent.
"Waiting" means `activated_at` is null. "Activated" means it is set. The state read (data.md) derives the label of AA-BR18.

## AA Issue (employee account, one link)

```mermaid
sequenceDiagram
    participant HR as HR browser
    participant BFF as BFF server function
    participant API as employee handler
    participant L as platform/accountlink
    participant DB as Postgres
    HR->>BFF: Buat Tautan (replace_link_id?)
    BFF->>API: POST /employee/employees/{id}/account-link
    API->>API: RequirePerm, ForbidActAs, issue rate limit (Redis)
    API->>DB: BEGIN, lock employee row (step 3), lock account sessions (step 4)
    API->>DB: re-read under the locks: scope, employee owns the account, employee eligible, own account, account status
    API->>L: Issue(account, actor, replace_link_id)
    L->>DB: void expired unused rows (REPLACED), void the live row when replace_link_id matches it, else 409
    L->>DB: INSERT link (hash, times from clock_timestamp), activity line, notification when RESET
    API->>DB: COMMIT
    API-->>BFF: 201 token, purpose, expires_at, whatsapp_number
    BFF->>BFF: build link text from APP_ORIGIN
    BFF-->>HR: dialog (memory only)
```

Order of the checks (fixed, as in the credential download): permission 403, rate limit 429, then **under the locks** (not before): scope 404 (an unknown id and a scope miss answer with one body), account missing 404 (`NO_ACCOUNT` in bulk), own account 403 (the scope check comes first, as in `POST /employees/{id}/account/email`), state 409 (suspended, employee inactive, resign date), live link 409 `LINK_ALREADY_LIVE` unless `replace_link_id` names it (409 `LINK_CHANGED` when it names another row).
A target account with the flag and status SUSPENDED by the password deadline is `ACCOUNT_SUSPENDED` (HR enables it first, employee BR39). A PENDING account is allowed (user Q3).
The permission and the rate limit run before the transaction because they read no row that a concurrent change can alter. Every fact that a concurrent change can alter is read **again after both locks**: the company scope of the actor against the employee company, that the employee row still holds this account, the employee status and resign date, the account status, and that the target is not the actor (aa-s1-F1, aa-s3-F1). A check before the lock is only a cheap early refusal and never the decision. The `user` route does the same for its facts (user/flow.md): scope, no employee owner, target protection. The bulk run repeats it for each id.

**Lock order (D14).** Same as the employee module: 1 request lock (none here), 3 the employee row, 4 the account session lock. The issue takes the account lock **before** it touches `account_links`. The redeem does the same (below), so the two never wait on each other in a cycle. `PATCH /me/password` takes the same account lock first (`me/profile.go:172`) before it voids the link.

**Replace check.** The caller sends `replace_link_id`, the id of the live link **that the HR saw in a confirm and approved**, not a boolean and not a fresh read made behind the click. If the live link has another id, or the id names a link that is no longer live, the route answers 409 `LINK_CHANGED` and the UI shows the new state and asks again. So a retry after a lost answer cannot void a link that another HR made in between (aa-s0-F5): the page first loads the state and shows it in the confirm, and only the click on that confirm sends the id it shows (aa2-s0-F3, aa2-s1-F1, aa2-s2-F1).
**Void check.** `DELETE .../account-link` carries the same id as the query parameter `link_id` (the link shown in the "Batalkan tautan?" confirm). Under the account lock the route voids only that row. No live link (never made, used, voided, or **expired**) gives 409 `LINK_NOT_LIVE`; a live link with another id gives 409 `LINK_CHANGED`; both change nothing. An expired L1 is not live, so it gives `LINK_NOT_LIVE`. The same two codes apply on the employee and the user DELETE route (aa2-s2-F2, aa3-s0-F2).

## AA Redeem (public)

```mermaid
sequenceDiagram
    participant P as Person browser
    participant BFF as BFF /aktivasi
    participant API as auth handler
    participant DB as Postgres
    P->>BFF: open link (token in fragment, never sent)
    P->>BFF: Simpan Kata Sandi (token, password in body)
    BFF->>API: POST /api/auth/link/redeem
    API->>API: IP rate limit (Redis, 503 if Redis is down), shape check
    API->>DB: SELECT account_id, account status, flag, and purpose of the live link by token_hash (no lock)
    alt no live row, or the account is SUSPENDED, or the purpose does not match the flag
        API-->>BFF: 404 LINK_INVALID (same body for every dead case, before the password policy)
    else live row
        API->>API: password policy (422 keeps the link), argon2id hash outside the transaction
        API->>DB: BEGIN, lock account sessions
        API->>DB: UPDATE link SET used_at = clock_timestamp() ... WHERE hash AND unused AND unvoided AND not expired AND account not SUSPENDED AND purpose matches the flag RETURNING
        alt zero rows (lost the race, expired during the wait, voided, purpose no longer matches, suspended)
            API->>DB: ROLLBACK
            API-->>BFF: 404 LINK_INVALID
        else one row
            API->>DB: write hash, clear flag and period, activated_at, end every session (ADMIN_RESET), activity, notification (RESET)
            API->>DB: COMMIT
            API-->>BFF: 200 purpose, account_active
        end
    end
    BFF-->>P: /login?notice=link_done or link_done_pending
```

Rules the diagram implies:
- **Cheap pre-check, slow work only for a live token.** An unknown or dead token costs one indexed read and no argon2id hash, so a flood of bad tokens is cheap to refuse and the IP limit bounds it. A live token costs one hash. The time difference exists only for a token that is live,
  and holding a live token is already the whole secret (AA-BR6: no timing signal between unknown, used, expired, and voided).
- **The atomic update is the decision.** The pre-check is a hint; the `UPDATE ... RETURNING` under the account lock decides (D03). Two parallel redeems: the second waits on the lock, then updates zero rows (AA-AC9).
- **A suspended account, or a purpose that no longer matches.** The unlocked pre-read carries the account status, the flag, and the link purpose, so a SUSPENDED account and a link whose purpose does not match the flag (ACTIVATE with the flag false, RESET with the flag true) get the uniform 404 **before** the password policy runs: a weak password cannot show a 422 that tells the caller the link is live (aa-s1-F4, aa2-s0-F5, aa2-s1-F5). The atomic update repeats both checks under the lock. The status is checked again in the atomic `UPDATE` under the lock (AA-AB17). The link stays unused, so HR can enable the account and the person can try again while the link is not expired. The deadline job does not void a link (below).
- **Purpose against the account state.** The atomic `UPDATE` joins `accounts`: an ACTIVATE link works only while the flag is true, a RESET link only while it is false. A person who set a password through `/me/password` first voids the ACTIVATE link in that transaction, and the join is the second guard if the two run at once (aa-s0-F2, aa-s1-F3; AA-AC29, AA-AC30).
- **The time of the decision** is taken after the lock (`clock_timestamp()`), not at the start of the transaction, so a wait for the lock cannot carry an expired link through (aa-s0-F4, aa-s1-F2; AA-AC7).
- **A password change needs the password hash outside the transaction** (the repo rule: a slow hash holds no lock, `accountadmin.CreateInput`).
- **Sessions.** The redeem calls the same revoke as the admin reset (`accountadmin.ResetSessions`, `end_reason ADMIN_RESET`, `accountadmin.go:79`) for every purpose. The value `PASSWORD_RESET` does not exist in the CHECK of `00034_auth_sessions.sql:30` and is not added: no migration (aa-s0-F1, aa-s3-F4). An ACTIVATE redeem may meet live sessions too: an old account that holds the shared default or an import password can log in under the lock (EA-AC6), so the revoke is not a no-op for it (aa2-s1-F8; AA-AC40).
- **Activity actor and transaction.** The public route has no token. The actor is the account email. The line is written **inside the redeem transaction** with `activity.Writer.LogAsTx(ctx, tx, accountEmail, "", Update, description)` (`activity.go:194`) when the target has no company, or `LogAsTxCompanies` (`activity.go:168`) with the **companies of the target account** (its access list, `account_companies`) for every account, with an employee or not. The companies never come from the employee row: a User-menu account with companies A and B and no employee must get one row per company, as the issue and void events do (aa3-s0-F1). `LogFor` is **not** used: it writes through the writer's own pool connection (`activity.go:210`), outside the transaction, so a rollback would leave a line that says the password changed (aa2-s0-F2). The notification is written in the same transaction. A rollback undoes the link mark, the hash, the sessions, the notification, and the audit line together (AA-AC39). The line holds no token.
- **Request log.** The route logs method, path, status, and duration only (S26).

## AA Bulk run

Per selected id, in the request order, each in its own transaction with the issue steps above (both locks, then the re-read) and no replace id: a `LINK_LIVE`, `ALREADY_ACTIVE`, `ACCOUNT_SUSPENDED`, `EMPLOYEE_INACTIVE`, `RESIGN_DATE_SET`, `OWN_ACCOUNT`, `NO_ACCOUNT`, or `OUT_OF_SCOPE` result is a skip.
When several apply, the first of this order is the reason: `OUT_OF_SCOPE`, `NO_ACCOUNT`, `OWN_ACCOUNT`, `RESIGN_DATE_SET`, `EMPLOYEE_INACTIVE`, `ACCOUNT_SUSPENDED`, `ALREADY_ACTIVE`, `LINK_LIVE` (scope first so no fact leaks; `RESIGN_DATE_SET` before `EMPLOYEE_INACTIVE` because a resign date implies INACTIVE and is the more specific cause).
`ALREADY_ACTIVE` means `activated_at` is set (the bulk run makes only ACTIVATE links, AA-BR14; a reset goes through the single action). The run is one HTTP call; the BFF returns the answer to the browser, which keeps it in memory (ui.md → Bulk result).
The one rate-limit count of the call is taken before the first transaction (data.md → Rate limit, issue).
Idempotency: none. A lost answer cannot be replayed (the links are gone), and a second run skips the accounts that now hold a live link: so HR must void or replace each link by hand. The result page therefore says that the list is shown once, and after a lost answer the UI does **not** say "try again": it sends HR to the filter "Status Akun" to find the accounts with a live link whose link HR never saw (ui.md → States; aa-s2-F7).

## AA Why an issue is not replay-safe

The create calls of the repo use an idempotency key and store the first result, so a replay returns it (ADR 0015). That works because the stored result holds no secret. An issue answer **is** a secret and must not be stored in a readable form (AA-BR2).
So the design cannot store it, and it must not try. A lost answer therefore ends in a new link that voids the one that may exist. HR reads the state again (it holds the id of the live link, `link_id`) and sends that id as `replace_link_id`. The cost is one more link and one more audit line.
The id makes the retry safe: if another HR replaced the link in between, the id no longer matches and the route answers 409 `LINK_CHANGED` instead of voiding the link of the other HR (aa-s0-F5). A boolean `replace` would not give this guard.
The same reasoning is why the **create** employee and the **publish** answers never carry a token (AA-BR16): a replay of them returns a stored view.

## AA Cross-module calls and jobs

| Name | Caller → callee | Trigger | Lock / key | Notes |
|---|---|---|---|---|
| Issue, void | `employee` and `user` handlers → `platform/accountlink` | the routes of api.md | account session lock (step 4) | `platform` never imports `modules/` (A08); both modules pass the actor, the account id, and the scope result they already checked |
| Redeem | `auth` handler → `platform/accountlink` | public route | account session lock | the only public write route besides login |
| Unusable hash | `employee` create and import publish, `user` (none: it types a password) → `platform/auth.UnusableHash` | account create | none | one hash per publish, shared by the rows |
| Link cleanup | existing cleanup worker (auth module) | the daily 04:00 WIB job | same Redis lock (BR5 of the retention change) | one more statement, batches of 1,000 (data.md → Delete strategy) |
| Password deadline (employee BR37) | existing River job | daily 00:30 WIB | as today | It suspends an unactivated account whose flag period passed (assumption A8). The period starts when the flagged account becomes ACTIVE (at create for an ACTIVE employee, at the start job for PRE_ONBOARDING), so the job selects it (aa-s0-F3). The query changes: it uses `LEFT JOIN employees` so an account with no employee (User-menu create, UA-BR1) is selected too (assumption A11; `employee/queries.sql:262` has `JOIN employees` today; aa-s3-F2). **The lock path (aa2-s0-F1).** Today `disableOne` locks the employee row first and returns with no change when it finds none (`employee/password_deadline.go:148`), so a new account with no employee would be selected and then skipped for ever. The job query returns a null `employee_id` for such an account, and `disableOne` branches on it: with an employee, the path of today (employee row step 3, then `LockSessions`); with none, it skips the employee lock and takes `accountadmin.LockSessions` (step 4) directly. Both paths then run `LockForDeadline` with the cutoff, `RevokeSessions`, the activity line, and the notice, in one transaction. A null `employee_id` is never read as "employee deleted"; an employee row that is gone between the select and the lock on the employee path still skips. The activity line of the no-employee path holds the account id and the days, no email and no name (BR41): "Akun <id akun> dinonaktifkan karena kata sandi awal tidak diganti dalam <n> hari", written with `LogAsTx` and the system actor. The notice goes to the recipients of user/flow.md → Deadline notice. The job calls `LockForDeadline` and does **not** void the live link (aa-s3-F3): the redeem of such a link answers the uniform 404 while the account is SUSPENDED, and the link works again after HR enables the account, if it is not expired. A manager suspend or a resign (`accountadmin.SetStatus` to SUSPENDED) voids the live link with reason `ACCOUNT_ENDED` |
| Notification | `platform/accountlink` → `notify` | issue (RESET) and redeem (RESET) | same transaction | `GENERAL` type, in-app only; the push list setting decides whether it pushes |

## AA Retirement of the secrets (assumption A9, two steps)

| Step | When | What |
|---|---|---|
| 1 | This change | `employee` create and import publish stop making a password and a credential file. `NEW_ACCOUNT_DEFAULT_PASSWORD` stops being required at start (a set value is ignored). The route `GET /import/batches/{id}/credentials`, the table `employee_import_credentials`, and `IMPORT_CREDENTIAL_KEY` stay, so an uploader can still download a file made before the release. The download deletes the row (as today) and the batch needs no new key. |
| 2 | A later chore, when `SELECT count(*) FROM employee_import_credentials` is 0 on every deployment | A migration drops the table; the route, the spec operation, the service, the web button, and `IMPORT_CREDENTIAL_KEY` go. The plan records this chore as a backlog row; it is not part of this plan. |

Accounts that already hold the shared default password keep the flag, the allowlist lock, and the 30-day deadline (AA-BR17). HR can fix one early with a link. After release, no new account gets that password.

## AA Failure and edge behavior

| Case | Behavior |
|---|---|
| The BFF crashes after the API issued a link | The link exists, the browser never saw it. HR reads the state, then issues again with `replace_link_id`; the first dies. |
| The person saves a password and the answer is lost | The password is stored and the link is used. The page cannot tell this from a dead link, so a 404 after a send whose answer was lost shows "Penyimpanan belum dapat dipastikan" with a way to the sign-in page (ui.md → States). |
| The person opens a link twice | The first redeem wins; the second gets the uniform 404. |
| The person opens a link, waits past the expiry, then submits | The atomic update returns zero rows: uniform 404. |
| HR voids while the person submits | One wins by the account lock; the loser sees the uniform 404 or a 409 `LINK_NOT_LIVE`. |
| The account is deleted | `ON DELETE CASCADE` removes its links. |
| A Settings change lowers the lifetime | Live links keep their `expires_at` (AA-BR4). |
| Redis is down | The redeem answers 503 `SERVICE_UNAVAILABLE` (it cannot count the attempt) and never skips the limit: fail closed, as SP-BR23. The link stays unused and works after Redis is back. The three issue routes and the bulk route also fail closed with 503 and make no link (their limit is in Redis, data.md). |
| The clock | The Postgres clock only (no app-server clock). The state read uses `now()` in one statement. Every decision under the account lock (issue, redeem, void) uses `clock_timestamp()` taken after the lock: data.md → Clock is the one rule (aa2-s0-F8, aa2-s1-F6). |

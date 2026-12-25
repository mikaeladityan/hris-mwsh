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
| Reuse | the family revoked; `end_reason REUSE` | one notification (web push and in-app) and activity |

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

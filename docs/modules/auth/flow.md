# Auth — Flows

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
    participant S as BullMQ scheduler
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
| Refresh token cleanup | `REFRESH_TOKEN_CLEANUP` (new, repeatable daily at 04:00, `tz: Asia/Jakarta`) | cron (README BR4) | fixed `jobId` `refresh-token-cleanup-cron` (J03, J09); Redis `SET NX` lock `refresh-token:cleanup:lock` with a per-run token and a TTL, released in `finally` (README BR5); the worker sets the BullMQ `lockDuration` to 600 s and `concurrency` 1 | 3 attempts, exponential backoff; a retry is safe because a delete of an already deleted row is a no-op | implemented |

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

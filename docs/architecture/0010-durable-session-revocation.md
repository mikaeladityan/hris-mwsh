# 0010 Durable session revocation

Status: Accepted (2026-11-24, branch `bugfix/auth-credential-hardening`; built per plan
`docs/plans/2026-11-24-auth-credential-hardening.md`). Module docs: `docs/modules/auth/`, `docs/modules/sso/`.

## Context

The ERP access token is a stateless PASETO token with a 900-second default TTL. Act-as tokens last longer
(`apps/api/src/lib/paseto.ts`, `config/env.ts:35`). Issue #387 added an early end for these tokens:

- Each revocation site commits its refresh-token rows.
- After the commit, it writes a Redis entry (`lib/auth-revocation.ts`).
- `authenticate` reads that entry.

A security review of `main` 4e966875 found the gap of this order (finding F2):

- A Redis failure or a process crash between the commit and the write leaves the old access token valid until
  it expires.
- The same failure loses the SSO end job, because `enqueueEndSsoSessions` never throws
  (`queues/sso-session.queue.ts:50-55`).

Two systems cannot share one transaction. The known practice is to store the intent in the same local
transaction and deliver it later. Sources:

- AWS Prescriptive Guidance, "Transactional outbox pattern",
  <https://docs.aws.amazon.com/prescriptive-guidance/latest/cloud-design-patterns/transactional-outbox.html>.
- OWASP ASVS 4.0.3 V3.3.3: after a password change, end the sessions across the application and federated login.

## Decision

1. **Postgres is the only authority for access-token revocation.**
   1. `accounts.sessions_revoked_at` holds the revocation time of an account.
   2. The refresh-token rows of a family hold the family state.
   3. Each revocation site writes this state in its own transaction, under the account lock (L168).
   4. Every compared time comes from the Postgres clock (`clock_timestamp()`). Login and refresh issue `iat` at
      least 1 ms after the account's revocation time, so the order never depends on API host clocks. A
      `BEFORE UPDATE` trigger keeps each revocation time from going down.
   5. No Redis entry is written or read for revocation. `lib/auth-revocation.ts` is removed.
2. **`authenticate` reads the state on every request with one SQL statement.** The statement returns the
   account's revocation time, its status, and whether the token's family has a live refresh row. For an act-as
   token, the account is the actor.
   1. A token with `iat` at or before the revocation time answers 401.
   2. A token of a dead family answers 401.
   3. `requireActive` reuses the status from this read when the request account is the token account. An act-as
      request keeps its own target read.
3. **The SSO end is reconciled from the stored state.**
   1. A repeatable job runs every minute and ends the open SSO sessions that the state marks as ended. The
      marks are the account revocation time, a deleted account, the role SSO revocation time
      (`roles.sso_revoked_at`), and a revoked family. It also queues again the back-channel logout of an ended
      session that stayed `PENDING`. One run reads at most 10 batches of 1,000.
   2. The existing end jobs stay as the fast path.
   3. The reconciler is the "polling publisher" variant of the outbox. The stored state is the outbox, so no
      separate table exists.
4. **A code exchange takes `RBAC_GRANT` in shared mode after the account lock.** A role edit holds
   `RBAC_GRANT` exclusively, so it cannot commit between the access check and the session insert. The lock
   order stays account lock → `RBAC_GRANT` (`lib/account-session-lock.ts:5`).

## Consequences

- An authenticated request no longer depends on Redis for revocation. A Redis outage no longer gives 503 on
  `authenticate`. Act-as still needs Redis (ADR 0007).
- A `/api/app` request with a normal token runs one statement instead of the previous Redis round trip plus the
  `requireActive` read. `GET /api/auth/me` gains one indexed statement.
- A password change or reset no longer answers 503 `SESSION_REVOKE_FAILED` after its commit.
- An SSO session stays open at most one reconciler interval after a lost end job, not until its own expiry.
- The first reconciler runs after the deploy end the open sessions of revoked families and deleted accounts
  whose end job was lost before. They are ended in capped batches. A Jabatan edit before the deploy has no stored
  time and is not recovered (Rollout note).
- A code exchange waits while a role edit holds `RBAC_GRANT`. A role edit is a rare admin action.
- Supersedes the Redis revocation part of issue #387 and lessons L209 and L210. The lessons stay as history.

## Revisit triggers

- The `authenticate` statement shows up in the slow-query log, or the API serves more than about 200 requests per
  second per instance. Then consider a short in-process cache with a TTL of a few seconds, and state the window.
- The number of open SSO sessions grows past 100,000. Then the reconciler needs a watermark.

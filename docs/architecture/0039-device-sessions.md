# 0039 Device sessions

Status: Accepted (2026-12-23, user answers Q1, Q2, Q3, Q5; ARC decisions Q4 and O1). Built in PR #104 (merge commit `4677f705`). Plan: `docs/plans/2026-12-23-session-persistence.md`.
Supersedes: the session lifetime rule of [ADR 0033](0033-bff-session.md) §3 (the key TTL equals the refresh token expiry, with no absolute limit). The other rules of ADR 0033 stay.
Number: this file keeps the number 0039 that the plan named. [`0039-employee-shell-minimal.md`](0039-employee-shell-minimal.md) uses the same number, from a parallel branch. The file names differ. A later cleanup may renumber one of them.

## Context

Employees use the installed PWA every day. Before this change, a person could be signed out with no security reason:

1. The cookie ended 30 days after sign-in.
2. A lost refresh answer revoked the whole token family.
3. A Redis loss ended every BFF session.
4. A password change or a role change ended the device in use.

The server also had no absolute limit: a stolen family that refreshes could live forever. Sources: RFC 9700 §4.14.2, ASVS 5.0 V7, NIST 800-63B-4 (README → `SP Practice`).

## Decision

1. **One device session per password sign-in.** Table `auth_sessions` (one row per sign-in, joined to `refresh_tokens` by `family_id`). The refresh rows stay the authority for `authenticate` (ADR 0010). `auth_sessions` holds metadata: the absolute end, the step-up time, the device label, and the end reason.
2. **Absolute limit.** A session ends `auth.session_absolute_days` after its sign-in (default 90, limits 7–90). Only a new password sign-in starts a new session. The refresh token expiry is `min(now + idle, absolute end)`, so an old API build also enforces the limit.
3. **Idle limit.** A session ends when no refresh happens for `auth.session_idle_days` (default 7, from 1 up to the current absolute value). Both keys are Settings keys with maker–checker approval. The pair is checked at save and at approval.
4. **Grace rule.** A rotated refresh token T1 gets one more use only when all three hold: the use is within 60 s of the rotation (inclusive), the replacement row is live and unused, and the request carries the `attemptId` whose hash is stored on the replacement. The BFF makes `attemptId` and writes it to the Redis session record before the call. Every other use of T1 is reuse and ends the whole session (`REUSE`).
5. **Cookie.** The cookie keeps its flags. Its `Max-Age` is the time to the absolute end at sign-in (`sessionExpiresIn`).
6. **Credential events.** A password change keeps the current device with a new session and ends all others. A role change keeps the sessions; the new permissions apply on the next request. Admin reset, suspend, and delete end every session.
7. **Device list and step-up.** The account lists its own live sessions and can end them. Ending another session and starting act-as need a password entry in the last 5 minutes (403 `REAUTH_REQUIRED`).
8. **BFF.** A transient error keeps the session. A 401 refreshes once and retries once. One per-session lock covers all refreshes. When Redis is down, the BFF fails closed: 503 `SESSION_UNAVAILABLE`, no API call, cookie kept.
9. **Deployment requirement for the session Redis (SP-BR18).** AOF `appendonly yes`, `appendfsync everysec`, and `maxmemory-policy noeviction`. A production Redis that does not match blocks the release. The web server logs one warning at startup when the policy evicts.
10. **Retention.** Ended session rows are deleted 30 days after they end, by the existing River cleanup job (ADR 0034).

Code invariants with no Settings key: access token 15 min, grace 60 s, step-up window 5 min, rate limits, cookie flags, 30-day retention. A business user must not lengthen a security control in a screen.

## Accepted risk

R1. A thief who reads the Redis session record sees `attemptId` and the tokens. He already holds the live tokens, so the grace gives him nothing more. A stolen refresh token alone has no `attemptId` and gets no grace. Lowering the 60 s needs no migration.

## Consequences

- One new table and one nullable column (`refresh_tokens.rotation_attempt_hash`), migration `00034_auth_sessions.sql`, additive and re-runnable.
- Rollout and rollback have a fixed order. The release checklist and rollback steps are in [`docs/testing/session-persistence-release.md`](../testing/session-persistence-release.md). The schema stays on a rollback.
- The first release signs in once each person whose session is older than the absolute limit or who was idle for more than 7 days. Announce it.
- Not in scope: MFA, remember-me, new-device alerts, an admin "end all sessions of user X" screen, an offline attendance queue, device-bound keys (DBSC), and a Postgres copy of the BFF session.

## Revisit when

- A limit above 90 days is needed. That needs a code change and a new ADR.
- The product adds MFA. The step-up would then ask for the second factor.
- The 60 s grace shows reuse false positives in the activity log.

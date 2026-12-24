# Security review: session persistence review fixes (be)

Branch: `bugfix/session-persistence-review-fixes`. Plan: `docs/plans/2026-12-24-session-persistence-review-fixes.md` (T1, T2, T3, T8). Reviewed range: `edba91a0..HEAD` for `apps/api` (commits `3c37201c` T1, `dd17186b` T2, `ce2fae69` T3, `3cc69d20` T8).
Reviewer: claude:claude-sonnet-5-5 (the worker that built the track; self-review). The CODE gate is a separate review by another model family.

Scope: apps/api
Skill: backend-security-review
Findings: no must-fix and no should-fix finding; 2 observations (O1, O2), none a security defect
Remediation: none needed.
Re-review (CODE review round 1, 2026-12-24): the idle end now counts from the later of `last_seen_at` and the live row `created_at` (a trusted time, so a stale row never ends a live session early; it never extends a session past the row expiry or the absolute end). `GetRefreshTokenByJTI` selects one more column. Everything else in this round is test code. No new route, permission, or input. Earlier: first review of the track. `bun run check:security` is not run in this launch (verification is CI only, user decision 2026-12-23, temporary deviation). CI runs it on the pushed branch.
Status: PASS

## What changed

- `me`: `recheckCaller` reads the caller session and its step-up time again under the account lock before `endSession` and `endOtherSessions` change a row. A caller whose session ended, or whose step-up passed, gets 401 `SESSION_ENDED` or 403 `REAUTH_REQUIRED` and changes nothing. `SetSessionReauth` needs a live refresh row. The list has no row cap.
- `auth`: the refresh ends an idle session at the earlier of the row expiry and `last_seen_at` plus the current idle limit. A read error of the replacement token rolls the transaction back instead of ending the session with `REUSE`. The cleanup keeps ended sessions for 30 days and deletes them in batches.
- `devicesession`, `authsettings`: `accessTokenExpiresIn` counts from the service clock. A stored `null` limit fails closed.
- No new route, no new permission key, no migration, no contract change, no new dependency.

## Checklist result

1. Authorization and scope (S01, S05): no route changed its chain. Every new query takes the token account and the token family (`GetCallerSessionReauth`: `family_id` and `account_id`). A family of another account never matches.
2. Integrity and races (D03, D14): both end routes run the check after `LockAccountSessions`, in the same transaction as the update. This closes the window where a password change commits first. `SetSessionReauth` keeps its predicate inside the UPDATE.
3. Fail closed: a read error of T2 returns an error and rolls back. A `null` limit returns an error. Neither path lengthens a session.
4. Injection: all SQL is in `queries.sql` with `sqlc.arg`. No string-built SQL.
5. Sensitive data (S26): the new step-up log text names no password and no token. The new tests print no token.
6. Input limits: no new input.

## Observations

- O1: the list of sessions has no cap now (user answer Q1). An account that signs in many times has one row per live session. The absolute limit of 90 days and the rate limit of the login route bound it. OI1 (a cap) stays open in `docs/modules/auth/README.md`.
- O2: the idle check reads `last_seen_at`. A grace answer does not touch it, so a session that only used grace answers is not extended. The next real rotation sets it.

-- name: FindCredentialByIdentifier :one
-- The first read of a login: the password hash and the status of the account that holds the identifier (an
-- email, an employee number, or a username; employee BR43, BR58). A retired username is ignored (BR59). The
-- value is the canonical form (accountadmin.LoginIdentifier). The session row is read again under the lock.
SELECT a.id, a.password, a.status
FROM login_identifiers li
JOIN accounts a ON a.id = li.account_id
WHERE li.identifier = $1 AND li.retired_at IS NULL;

-- name: GetEmployeeIDOfAccount :one
-- schedule BR26: the employee that owns the account. No row means none does; /auth/me answers null.
SELECT id FROM employees WHERE account_id = sqlc.arg(account_id)::text;

-- name: LockAccountSessions :exec
-- One transaction-scoped advisory lock per account for everything that creates or revokes its refresh tokens
-- (D14). Namespace 7302001 is the one of the TypeScript API. Take it first in a transaction, before any row write.
SELECT pg_advisory_xact_lock(7302001, hashtext(sqlc.arg(account_id)::text));

-- name: GetRefreshTokenByJTI :one
-- `rotation_attempt_hash` is sha256(attemptId) of the refresh that made this row (SP-BR6). `created_at` is the time of the
-- rotation that wrote the row, by any API build: it is a trusted last use when `auth_sessions.last_seen_at` is stale (SP-BR3).
SELECT id, jti, account_id, family_id, expires_at, revoked_at, replaced_by_id, rotation_attempt_hash, created_at
FROM refresh_tokens
WHERE jti = $1;

-- name: GetRefreshTokenByID :one
-- The replacement row that `replaced_by_id` names: the grace rule reads its state and its attempt hash.
SELECT id, jti, account_id, family_id, expires_at, revoked_at, replaced_by_id, rotation_attempt_hash
FROM refresh_tokens
WHERE id = $1;

-- name: RevokeCurrentRefreshToken :execrows
-- C2: the atomic rotate. 0 rows means the token was used already: reuse. The time is the clock of the service, so the
-- grace rule compares two times of one clock (SP-BR6).
UPDATE refresh_tokens
SET revoked_at = sqlc.arg(revoked_at)::timestamp
WHERE jti = sqlc.arg(jti) AND revoked_at IS NULL AND replaced_by_id IS NULL;

-- name: SetRefreshTokenReplacedBy :exec
UPDATE refresh_tokens SET replaced_by_id = sqlc.arg(replaced_by_id) WHERE id = sqlc.arg(id);

-- name: RevokeRefreshFamily :execrows
-- Reuse detection, an inactive account, and an idle or absolute end: every live row of the family. A revoked row
-- stays until the cleanup job deletes it, because reuse detection reads it until the token expires (C3).
UPDATE refresh_tokens
SET revoked_at = sqlc.arg(revoked_at)::timestamp
WHERE family_id = sqlc.arg(family_id) AND revoked_at IS NULL;

-- name: RevokeAccountRefreshFamily :execrows
-- Logout: only the family and the account that the authentic token names.
UPDATE refresh_tokens
SET revoked_at = sqlc.arg(revoked_at)::timestamp
WHERE family_id = sqlc.arg(family_id) AND account_id = sqlc.arg(account_id) AND revoked_at IS NULL;

-- name: GetAuthSessionByFamily :one
-- The device session of a family. No row means a family that the backfill skipped (data.md → Rollback).
SELECT id, account_id, started_at, last_seen_at, absolute_expires_at, ended_at, end_reason, device_label
FROM auth_sessions
WHERE family_id = $1;

-- name: EndAuthSession :execrows
-- SP-BR5, SP-BR20: the session row ends in the transaction that revokes its family, so reason and state agree.
UPDATE auth_sessions
SET ended_at = sqlc.arg(ended_at)::timestamptz, end_reason = sqlc.arg(end_reason)
WHERE family_id = sqlc.arg(family_id) AND ended_at IS NULL;

-- name: TouchAuthSession :exec
-- last_seen_at and last_ip change only in a refresh transaction, so at most once per access token life (data.md).
UPDATE auth_sessions
SET last_seen_at = sqlc.arg(last_seen_at)::timestamptz, last_ip = sqlc.narg(last_ip)
WHERE family_id = sqlc.arg(family_id) AND ended_at IS NULL;

-- name: GetAccountEmail :one
SELECT email FROM accounts WHERE id = $1;

-- name: ActiveRefreshRateLimitAccount :one
-- The account that a live refresh token names. A revoked or rotated credential spends no account quota.
SELECT r.account_id
FROM refresh_tokens r
JOIN accounts a ON a.id = r.account_id
WHERE r.jti = sqlc.arg(jti)
  AND r.account_id = sqlc.arg(account_id)
  AND r.family_id = sqlc.arg(family_id)
  AND r.revoked_at IS NULL
  AND r.replaced_by_id IS NULL
  AND r.expires_at > (now() AT TIME ZONE 'UTC')
  AND a.status = 'ACTIVE';

-- name: ListAccountsWithExpiredAuthSessions :many
-- SP-BR21: the accounts that own a session that looks expired at `now`. The list is a hint, read without a lock. The
-- statement below decides, per account, under the account lock (D14, R1 s3-F1).
SELECT DISTINCT s.account_id
FROM auth_sessions s
WHERE s.ended_at IS NULL
  AND (s.absolute_expires_at <= sqlc.arg(now)::timestamptz
       OR NOT EXISTS (
           SELECT 1 FROM refresh_tokens r
           WHERE r.family_id = s.family_id
             AND r.revoked_at IS NULL
             AND r.expires_at > (sqlc.arg(now)::timestamptz AT TIME ZONE 'UTC')));

-- name: EndExpiredAuthSessions :one
-- SP-BR21: marks the sessions of one account that nobody refreshed again, so the list never shows them. A session is
-- expired when its absolute end passed (ABSOLUTE) or its family has no live refresh row (IDLE). The refresh rows of a
-- marked family are revoked in the same statement. It returns the number of sessions that it ended. The caller holds
-- LockAccountSessions of the account, so no refresh renews a family between the read and the update (D14). The run order
-- puts this statement before the delete of expired refresh rows: the family must still have its rows to be read here.
WITH ended AS (
    UPDATE auth_sessions s
    SET ended_at = sqlc.arg(now)::timestamptz,
        end_reason = CASE WHEN s.absolute_expires_at <= sqlc.arg(now)::timestamptz THEN 'ABSOLUTE' ELSE 'IDLE' END
    WHERE s.ended_at IS NULL
      AND s.account_id = sqlc.arg(account_id)::text
      AND (s.absolute_expires_at <= sqlc.arg(now)::timestamptz
           OR NOT EXISTS (
               SELECT 1 FROM refresh_tokens r
               WHERE r.family_id = s.family_id
                 AND r.revoked_at IS NULL
                 AND r.expires_at > (sqlc.arg(now)::timestamptz AT TIME ZONE 'UTC')))
    RETURNING s.family_id
), revoked AS (
    UPDATE refresh_tokens r
    SET revoked_at = (sqlc.arg(now)::timestamptz AT TIME ZONE 'UTC')
    WHERE r.revoked_at IS NULL AND r.family_id IN (SELECT family_id FROM ended)
    RETURNING r.id
)
SELECT count(*)::bigint FROM ended;

-- name: DeleteEndedAuthSessions :execrows
-- SP-BR21, D11: one batch of the cleanup job. A session row is deleted when it ended before the cutoff. A live row never
-- qualifies. The delete repeats the guard, so a row that changed after the select stays.
DELETE FROM auth_sessions
WHERE id IN (
    SELECT t.id FROM auth_sessions t
    WHERE t.ended_at IS NOT NULL AND t.ended_at < sqlc.arg(cutoff)::timestamptz
    LIMIT sqlc.arg(batch_size)::int
)
AND ended_at IS NOT NULL AND ended_at < sqlc.arg(cutoff)::timestamptz;

-- name: DeleteExpiredRefreshTokens :execrows
-- BR14: one batch of the cleanup job. The delete repeats the expires_at guard, so a row that changed after the
-- select stays. Only expires_at decides: a revoked or rotated row stays until it qualifies.
DELETE FROM refresh_tokens
WHERE id IN (
    SELECT t.id FROM refresh_tokens t
    WHERE t.expires_at < sqlc.arg(cutoff)::timestamp
    LIMIT sqlc.arg(batch_size)::int
)
AND expires_at < sqlc.arg(cutoff)::timestamp;

-- name: GetAccountForLinkRedeem :one
-- The actor of the redeem audit line and the status for the answer (PENDING stays PENDING, AA-BR8). The employee number
-- is NULL for an account with no employee; the audit line holds it when it exists (AA-AC17).
SELECT a.email, a.status, e.employee_number
FROM accounts a
LEFT JOIN employees e ON e.account_id = a.id
WHERE a.id = $1;

-- name: SetPasswordFromLink :execrows
-- AA-BR7: the new hash, the flag cleared, and the activation marker set once (ACTIVATE; a RESET keeps the first one).
-- The password period is cleared before this statement (accountadmin.ClearPeriod): the CHECK needs the flag while it runs.
UPDATE accounts
SET password = sqlc.arg(password),
    must_change_password = false,
    activated_at = COALESCE(activated_at, clock_timestamp()),
    updated_at = (now() AT TIME ZONE 'UTC')
WHERE id = sqlc.arg(id);

-- name: ListAccountCompanyIDs :many
-- The companies of the account access list, for one audit row per company (AA-BR11). Never read from the employee row.
SELECT company_id FROM account_companies WHERE account_id = $1 ORDER BY company_id;

-- name: DeleteEndedAccountLinks :execrows
-- AA-BR19: one batch of the cleanup. A link ends at COALESCE(used_at, voided_at, expires_at); the row goes when that is
-- before the cutoff, so a row that ends exactly at the cutoff stays. A live row never matches: its end is in the future.
DELETE FROM account_links
WHERE id IN (
    SELECT l.id FROM account_links l
    WHERE COALESCE(l.used_at, l.voided_at, l.expires_at) < sqlc.arg(cutoff)::timestamptz
      AND NOT (l.used_at IS NULL AND l.voided_at IS NULL AND l.expires_at > clock_timestamp())
    LIMIT sqlc.arg(batch_size)::int
)
AND COALESCE(used_at, voided_at, expires_at) < sqlc.arg(cutoff)::timestamptz;

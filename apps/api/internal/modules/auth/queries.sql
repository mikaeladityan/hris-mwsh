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

-- name: GetSessionAccount :one
-- The account with its Role, Position, Division, and profile: what login, refresh, and me answer. A user row
-- may be absent. The caller reads it under the account session lock when the result mints a token.
SELECT a.id,
       a.email,
       a.password,
       a.status,
       a.created_at,
       r.slug AS role_slug,
       r.permissions,
       p.name AS position_name,
       p.slug AS position_slug,
       p.is_system,
       d.name AS division_name,
       d.slug AS division_slug,
       u.first_name,
       u.last_name,
       u.photo,
       a.must_change_password
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
JOIN divisions d ON d.id = r.division_id
LEFT JOIN users u ON u.account_id = a.id
WHERE a.id = $1;

-- name: LockAccountSessions :exec
-- One transaction-scoped advisory lock per account for everything that creates or revokes its refresh tokens
-- (D14). Namespace 7302001 is the one of the TypeScript API. Take it first in a transaction, before any row write.
SELECT pg_advisory_xact_lock(7302001, hashtext(sqlc.arg(account_id)::text));

-- name: AccountTokenIssuedAt :one
-- BR4b: the `iat` of a token issued now. The Postgres clock, or 1 ms after the account revocation time when
-- that is later, so a revocation in the same millisecond never ends a token issued after it. Epoch milliseconds
-- cross the boundary so the value is the same instant in every session time zone.
SELECT (extract(epoch FROM GREATEST(clock_timestamp(), sessions_revoked_at + interval '1 millisecond')) * 1000)::float8 AS issued_ms
FROM accounts
WHERE id = $1;

-- name: InsertRefreshToken :one
-- `expires_at` is a `timestamp` without time zone and holds the UTC wall clock.
INSERT INTO refresh_tokens (id, jti, family_id, account_id, expires_at, user_agent, ip)
VALUES (gen_random_uuid()::text, $1, $2, $3, $4, $5, $6)
RETURNING id;

-- name: GetRefreshTokenByJTI :one
SELECT id, account_id, family_id, expires_at, revoked_at, replaced_by_id
FROM refresh_tokens
WHERE jti = $1;

-- name: RevokeCurrentRefreshToken :execrows
-- C2: the atomic rotate. 0 rows means the token was used already: reuse.
UPDATE refresh_tokens
SET revoked_at = (now() AT TIME ZONE 'UTC')
WHERE jti = $1 AND revoked_at IS NULL AND replaced_by_id IS NULL;

-- name: SetRefreshTokenReplacedBy :exec
UPDATE refresh_tokens SET replaced_by_id = sqlc.arg(replaced_by_id) WHERE id = sqlc.arg(id);

-- name: RevokeRefreshFamily :execrows
-- Reuse detection and an inactive account: every live row of the family. A revoked row stays until the cleanup
-- job deletes it, because reuse detection reads it until the token expires (C3).
UPDATE refresh_tokens
SET revoked_at = (now() AT TIME ZONE 'UTC')
WHERE family_id = $1 AND revoked_at IS NULL;

-- name: RevokeAccountRefreshFamily :execrows
-- Logout: only the family and the account that the authentic token names.
UPDATE refresh_tokens
SET revoked_at = (now() AT TIME ZONE 'UTC')
WHERE family_id = sqlc.arg(family_id) AND account_id = sqlc.arg(account_id) AND revoked_at IS NULL;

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

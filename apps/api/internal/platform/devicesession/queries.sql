-- Queries of the device session code that the auth and me modules share (docs/modules/auth/data.md → Device sessions).
-- The caller passes the DBTX and takes the account session lock first (D14): this package opens no transaction.
--
-- `refresh_tokens` times are `timestamp` columns that hold the UTC wall clock. `auth_sessions` times are `timestamptz`.

-- name: GetSessionAccount :one
-- The account with its Role, Position, Division, and profile: what login, refresh, password change, and me answer.
-- A user row may be absent. The caller reads it under the account session lock when the result mints a token.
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

-- name: AccountTokenIssuedAt :one
-- BR4b: the `iat` of a token issued now. The Postgres clock, or 1 ms after the account revocation time when
-- that is later, so a revocation in the same millisecond never ends a token issued after it. Epoch milliseconds
-- cross the boundary so the value is the same instant in every session time zone.
SELECT (extract(epoch FROM GREATEST(clock_timestamp(), sessions_revoked_at + interval '1 millisecond')) * 1000)::float8 AS issued_ms
FROM accounts
WHERE id = $1;

-- name: InsertRefreshToken :one
-- `expires_at` holds the UTC wall clock. `rotation_attempt_hash` is sha256(attemptId) of the refresh that made the
-- row (SP-BR6); a login row and a row without an attempt leave it null.
INSERT INTO refresh_tokens (id, jti, family_id, account_id, expires_at, user_agent, ip, rotation_attempt_hash)
VALUES (gen_random_uuid()::text, sqlc.arg(jti), sqlc.arg(family_id), sqlc.arg(account_id), sqlc.arg(expires_at),
        sqlc.arg(user_agent), sqlc.arg(ip), sqlc.narg(rotation_attempt_hash))
RETURNING id;

-- name: InsertAuthSession :exec
-- SP-BR7: one row per password sign-in. `last_ip` starts as `ip`.
INSERT INTO auth_sessions (id, account_id, family_id, started_at, last_seen_at, absolute_expires_at, device_label, user_agent, ip, last_ip)
VALUES (gen_random_uuid()::text, sqlc.arg(account_id), sqlc.arg(family_id), sqlc.arg(now)::timestamptz, sqlc.arg(now)::timestamptz,
        sqlc.arg(absolute_expires_at)::timestamptz, sqlc.arg(device_label), sqlc.narg(user_agent), sqlc.narg(ip), sqlc.narg(ip));

-- name: EndAccountAuthSessions :execrows
-- Ends every live session row of the account with one reason (password change, admin reset, suspend). The caller
-- revokes the refresh rows in the same transaction.
UPDATE auth_sessions
SET ended_at = sqlc.arg(ended_at)::timestamptz, end_reason = sqlc.arg(end_reason)
WHERE account_id = sqlc.arg(account_id) AND ended_at IS NULL;

-- name: EndOtherAuthSessions :many
-- Ends every live session row of the account except the one of the given family (a username change of the owner).
-- It returns the families, so the caller revokes their refresh rows in the same transaction.
UPDATE auth_sessions
SET ended_at = sqlc.arg(ended_at)::timestamptz, end_reason = sqlc.arg(end_reason)
WHERE account_id = sqlc.arg(account_id) AND family_id <> sqlc.arg(keep_family_id)::text AND ended_at IS NULL
RETURNING family_id;

-- name: RevokeRefreshFamilies :exec
UPDATE refresh_tokens
SET revoked_at = sqlc.arg(revoked_at)::timestamp
WHERE account_id = sqlc.arg(account_id) AND family_id = ANY(sqlc.arg(family_ids)::text[]) AND revoked_at IS NULL;

-- name: RevokeAccountRefreshTokens :exec
UPDATE refresh_tokens
SET revoked_at = sqlc.arg(revoked_at)::timestamp
WHERE account_id = sqlc.arg(account_id) AND revoked_at IS NULL;

-- name: StampAccountRevocation :execrows
-- BR3, SR-BR1: the revocation time comes from the Postgres clock, and is at least the previous stamp + 1 ms, so a
-- token issued after the previous stamp (iat = stamp + 1 ms) never survives the new one. Run it in the transaction
-- that holds the account lock, after the write of that transaction (L168).
UPDATE accounts
SET sessions_revoked_at = GREATEST(sessions_revoked_at + interval '1 millisecond', clock_timestamp())
WHERE id = sqlc.arg(id);

-- name: DecisionClock :one
-- SR-BR2: the Postgres clock as epoch milliseconds. A refresh reads it once under the account lock; the caller rounds
-- it to the millisecond. Epoch milliseconds cross the boundary so the value is the same instant in every session time zone.
SELECT (extract(epoch FROM clock_timestamp()) * 1000)::float8 AS decision_ms;

-- name: AccountTokenIssuedAtFrom :one
-- SR-BR2: the `iat` of a token issued at the decision time of a refresh: the later of that time and 1 ms after the
-- account revocation time. It reads no clock. A null revocation time is ignored by GREATEST.
SELECT (extract(epoch FROM GREATEST(sqlc.arg(decision)::timestamptz, sessions_revoked_at + interval '1 millisecond')) * 1000)::float8 AS issued_ms
FROM accounts
WHERE id = sqlc.arg(id);

-- name: InsertRotatedRefreshToken :one
-- SR-BR2: the row that a rotation writes. `created_at` is the decision time of the refresh, not the column default.
-- Both times hold the UTC wall clock.
INSERT INTO refresh_tokens (id, jti, family_id, account_id, expires_at, created_at, user_agent, ip, rotation_attempt_hash)
VALUES (gen_random_uuid()::text, sqlc.arg(jti), sqlc.arg(family_id), sqlc.arg(account_id), sqlc.arg(expires_at),
        sqlc.arg(created_at), sqlc.arg(user_agent), sqlc.arg(ip), sqlc.narg(rotation_attempt_hash))
RETURNING id;

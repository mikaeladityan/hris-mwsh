-- Queries of the account link table (docs/modules/auth/data.md → Account links). The caller passes the DBTX and owns the
-- transaction and the account session lock (D14). The table never holds a token, only its SHA-256.
--
-- The time. `at` is NULL in production: the statement then reads clock_timestamp() itself, so the decision time is the time
-- of the statement and not the start of the transaction (data.md → Clock). A test passes a fixed time.

-- name: VoidExpiredUnused :execrows
-- An unused, unvoided row past its expiry still sits in the partial unique index. The issue voids it before the insert,
-- also when the caller sent no replace id (data.md → Live link).
UPDATE account_links
SET voided_at = COALESCE(sqlc.narg(at)::timestamptz, clock_timestamp()), void_reason = 'REPLACED'
WHERE account_id = sqlc.arg(account_id)::text
  AND used_at IS NULL AND voided_at IS NULL
  AND expires_at <= COALESCE(sqlc.narg(at)::timestamptz, clock_timestamp());

-- name: GetLiveLink :one
SELECT id, purpose, expires_at
FROM account_links
WHERE account_id = sqlc.arg(account_id)::text
  AND used_at IS NULL AND voided_at IS NULL
  AND expires_at > COALESCE(sqlc.narg(at)::timestamptz, clock_timestamp());

-- name: VoidLinkByID :execrows
UPDATE account_links
SET voided_at = COALESCE(sqlc.narg(at)::timestamptz, clock_timestamp()), void_reason = sqlc.arg(reason)::text
WHERE id = sqlc.arg(id)::text AND used_at IS NULL AND voided_at IS NULL;

-- name: VoidLiveLinks :execrows
-- The system voids (PASSWORD_SET, ACCOUNT_ENDED). Only a live row: an expired row stays "expired" (data.md → Live link).
-- A NULL purpose matches both purposes.
UPDATE account_links
SET voided_at = COALESCE(sqlc.narg(at)::timestamptz, clock_timestamp()), void_reason = sqlc.arg(reason)::text
WHERE account_id = sqlc.arg(account_id)::text
  AND used_at IS NULL AND voided_at IS NULL
  AND expires_at > COALESCE(sqlc.narg(at)::timestamptz, clock_timestamp())
  AND (sqlc.narg(purpose)::text IS NULL OR purpose = sqlc.narg(purpose)::text);

-- name: InsertLink :one
-- The purpose follows the flag at the time of the insert (AA-BR3): ACTIVATE while the flag is on, else RESET. The
-- lifetime is fixed on the row (AA-BR4). The unique violation of the one-live-link index is the D03 guard.
-- issued_by_name is the name of the issuer: the employee full name, else the profile name. The passed value (the email)
-- stays as the fallback for an issuer with no name.
INSERT INTO account_links (id, account_id, purpose, token_hash, created_at, expires_at, issued_by_account_id, issued_by_name)
SELECT gen_random_uuid()::text, a.id,
       CASE WHEN a.must_change_password THEN 'ACTIVATE' ELSE 'RESET' END,
       sqlc.arg(token_hash)::bytea, t.at,
       t.at + (CASE WHEN a.must_change_password THEN sqlc.arg(activate_seconds)::float8 ELSE sqlc.arg(reset_seconds)::float8 END) * interval '1 second',
       sqlc.narg(issued_by_account_id)::text,
       COALESCE((SELECT COALESCE(NULLIF(btrim(e.full_name), ''), NULLIF(btrim(COALESCE(u.first_name, '') || ' ' || COALESCE(u.last_name, '')), ''))
                 FROM accounts ia
                 LEFT JOIN employees e ON e.account_id = ia.id
                 LEFT JOIN users u ON u.account_id = ia.id
                 WHERE ia.id = sqlc.narg(issued_by_account_id)::text), sqlc.arg(issued_by_name)::text)
FROM accounts a
CROSS JOIN (SELECT COALESCE(sqlc.narg(at)::timestamptz, clock_timestamp()) AS at) t
WHERE a.id = sqlc.arg(account_id)::text
RETURNING id, purpose, created_at, expires_at;

-- name: PeekRedeemable :one
-- The unlocked pre-read of the redeem: one indexed read, no argon2id. The same predicates as the atomic update below.
SELECT l.id, l.account_id, l.purpose, l.expires_at
FROM account_links l
JOIN accounts a ON a.id = l.account_id
WHERE l.token_hash = sqlc.arg(token_hash)::bytea
  AND l.used_at IS NULL AND l.voided_at IS NULL
  AND l.expires_at > COALESCE(sqlc.narg(at)::timestamptz, clock_timestamp())
  AND a.status <> 'SUSPENDED'
  AND ((l.purpose = 'ACTIVATE' AND a.must_change_password) OR (l.purpose = 'RESET' AND NOT a.must_change_password));

-- name: MarkLinkUsed :one
-- The redeem is one statement (D03). It is the decision; the caller holds the account session lock. Zero rows: the
-- uniform 404.
UPDATE account_links l
SET used_at = COALESCE(sqlc.narg(at)::timestamptz, clock_timestamp())
FROM accounts a
WHERE l.token_hash = sqlc.arg(token_hash)::bytea
  AND a.id = l.account_id
  AND l.used_at IS NULL AND l.voided_at IS NULL
  AND l.expires_at > COALESCE(sqlc.narg(at)::timestamptz, clock_timestamp())
  AND a.status <> 'SUSPENDED'
  AND ((l.purpose = 'ACTIVATE' AND a.must_change_password) OR (l.purpose = 'RESET' AND NOT a.must_change_password))
RETURNING l.id, l.account_id, l.purpose, l.expires_at;

-- name: GetLinkState :one
-- The state read (AA-BR18) from the latest row by created_at; the unused, unvoided row (the only live candidate, by the
-- one-live-link index) wins a tie on created_at. No row, or a used or voided latest row: NONE. A live row:
-- LIVE. An unused, unvoided row past its expiry: EXPIRED. It reads now(): one statement, one clock.
-- No row at all: the caller reads pgx.ErrNoRows as NONE.
SELECT CASE
           WHEN l.used_at IS NOT NULL OR l.voided_at IS NOT NULL THEN 'NONE'
           WHEN l.expires_at > now() THEN 'LIVE'
           ELSE 'EXPIRED'
       END::text AS state,
       l.id, l.purpose, l.expires_at
FROM account_links l
WHERE l.account_id = sqlc.arg(account_id)::text
ORDER BY (l.used_at IS NULL AND l.voided_at IS NULL) DESC, l.created_at DESC, l.id DESC
LIMIT 1;

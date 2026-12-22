-- Queries of the shared account administration code (N3). The caller passes the DBTX, so every query runs in the
-- caller's transaction. Timestamps: `created_at` and `updated_at` hold the UTC wall clock (see the user module).

-- ── locks (the key numbers match lib/rbac/locks.ts and lib/account-session-lock.ts) ──

-- name: LockRbacGrant :exec
-- RBAC_GRANT: the lock that every Role writer takes.
SELECT pg_advisory_xact_lock(7301003::bigint);

-- name: LockAccountSessions :exec
-- D14: one lock per account for everything that creates or revokes its refresh tokens.
SELECT pg_advisory_xact_lock(7302001::int, hashtext(sqlc.arg(account_id)::text));

-- name: LockAccountRow :one
SELECT id FROM accounts WHERE id = sqlc.arg(id)::text FOR UPDATE;

-- ── account reads for the rules ───────────────────────────────────────────────

-- name: GetAccountAccess :one
-- The status and the protection facts of an account: its Role slug, whether its Position is a system one,
-- and the permission keys of its Role (the delegation rule, S2-F2).
SELECT a.id, a.status, r.slug AS role_slug, r.permissions, p.is_system AS position_is_system
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.id = sqlc.arg(id)::text;

-- name: ReadActorAccess :one
-- Spec §8: the actor's access comes from the database, never from the token claims.
SELECT a.status, r.permissions, p.is_system AS position_is_system
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.id = sqlc.arg(id)::text;

-- name: GetRoleForAssignment :one
SELECT r.id, r.slug, r.permissions, d.deleted_at AS division_deleted_at, p.is_system AS position_is_system
FROM roles r
JOIN divisions d ON d.id = r.division_id
JOIN positions p ON p.id = r.position_id
WHERE r.id = sqlc.arg(id)::text;

-- ── writes ────────────────────────────────────────────────────────────────────

-- name: InsertAccount :one
INSERT INTO accounts (id, email, password, status, role_id, must_change_password, created_at, updated_at)
VALUES (gen_random_uuid()::text, sqlc.arg(email), sqlc.arg(password), sqlc.arg(status)::"STATUS", sqlc.arg(role_id),
        sqlc.arg(must_change_password)::boolean, (now() AT TIME ZONE 'UTC'), (now() AT TIME ZONE 'UTC'))
RETURNING id;

-- name: UpdateAccountStatus :execrows
UPDATE accounts SET status = sqlc.arg(status)::"STATUS", updated_at = (now() AT TIME ZONE 'UTC') WHERE id = sqlc.arg(id)::text;

-- name: RevokeRefreshTokens :exec
UPDATE refresh_tokens SET revoked_at = (now() AT TIME ZONE 'UTC') WHERE account_id = sqlc.arg(account_id)::text AND revoked_at IS NULL;

-- name: StampAccountRevocation :execrows
-- BR3: the revocation time comes from the Postgres clock, and the trigger keeps it from going down. Call it in the
-- transaction that holds the account lock, after the write of that transaction (L168).
UPDATE accounts SET sessions_revoked_at = GREATEST(sessions_revoked_at, clock_timestamp()) WHERE id = sqlc.arg(id)::text;

-- name: DeleteAccountInStatus :execrows
-- The status is checked again in the statement: a parallel status change must not purge an account in another
-- status (TOCTOU).
DELETE FROM accounts WHERE id = sqlc.arg(id)::text AND status::text = ANY(sqlc.arg(statuses)::text[]);

-- ── company access list (ADR 0035, plan N3) ───────────────────────────────────

-- name: ListCompanyActiveByIds :many
-- One row per known id, with its active flag. An id with no row is unknown.
SELECT id, active FROM companies WHERE id = ANY(sqlc.arg(ids)::text[]);

-- name: InsertAccountCompanies :exec
-- Adds the ids to the company access list of one account. A link that exists stays once (the primary key
-- is the pair), so the statement never answers 23505.
INSERT INTO account_companies (account_id, company_id)
SELECT sqlc.arg(account_id)::text, c.company_id
FROM unnest(sqlc.arg(company_ids)::text[]) AS c(company_id)
ON CONFLICT (account_id, company_id) DO NOTHING;

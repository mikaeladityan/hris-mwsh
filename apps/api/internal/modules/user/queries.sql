-- Timestamps: `created_at` and `updated_at` are `timestamp` columns that hold the UTC wall clock
-- (Prisma wrote them from JS dates), so a write uses (now() AT TIME ZONE 'UTC').

-- ── list and read ─────────────────────────────────────────────────────────────

-- name: ListUsers :many
-- One page of the user list. The actor and the developer Role are left out. `search` is a LIKE pattern
-- that the caller escaped; NULL means no filter.
SELECT a.id, a.email, a.status, a.created_at, a.updated_at,
       r.id AS role_id, r.slug AS role_slug,
       d.name AS division_name, p.name AS position_name, p.is_system AS position_is_system,
       u.first_name, u.last_name, u.photo, u.phone, u.whatsapp
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN divisions d ON d.id = r.division_id
JOIN positions p ON p.id = r.position_id
LEFT JOIN users u ON u.account_id = a.id
WHERE a.id <> sqlc.arg(actor_id)::text
  AND r.slug <> 'developer'
  AND (sqlc.narg(status)::"STATUS" IS NULL OR a.status = sqlc.narg(status)::"STATUS")
  AND (sqlc.narg(role_id)::text IS NULL OR a.role_id = sqlc.narg(role_id)::text)
  AND (
      sqlc.narg(search)::text IS NULL
      OR u.first_name ILIKE '%' || sqlc.narg(search)::text || '%'
      OR u.last_name ILIKE '%' || sqlc.narg(search)::text || '%'
      OR a.email ILIKE '%' || sqlc.narg(search)::text || '%'
  )
ORDER BY a.created_at DESC, a.email ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountUsers :one
SELECT count(*)::int
FROM accounts a
JOIN roles r ON r.id = a.role_id
LEFT JOIN users u ON u.account_id = a.id
WHERE a.id <> sqlc.arg(actor_id)::text
  AND r.slug <> 'developer'
  AND (sqlc.narg(status)::"STATUS" IS NULL OR a.status = sqlc.narg(status)::"STATUS")
  AND (sqlc.narg(role_id)::text IS NULL OR a.role_id = sqlc.narg(role_id)::text)
  AND (
      sqlc.narg(search)::text IS NULL
      OR u.first_name ILIKE '%' || sqlc.narg(search)::text || '%'
      OR u.last_name ILIKE '%' || sqlc.narg(search)::text || '%'
      OR a.email ILIKE '%' || sqlc.narg(search)::text || '%'
  );

-- name: GetUser :one
-- Same columns, in the same order, as ListUsers: the service converts one row type to the other.
SELECT a.id, a.email, a.status, a.created_at, a.updated_at,
       r.id AS role_id, r.slug AS role_slug,
       d.name AS division_name, p.name AS position_name, p.is_system AS position_is_system,
       u.first_name, u.last_name, u.photo, u.phone, u.whatsapp
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN divisions d ON d.id = r.division_id
JOIN positions p ON p.id = r.position_id
LEFT JOIN users u ON u.account_id = a.id
WHERE a.id = sqlc.arg(id)::text;

-- name: ListRoleOptions :many
-- Roles in a hidden Division are left out (spec §8).
SELECT r.id, r.slug, d.name AS division_name, p.name AS position_name, p.is_system AS position_is_system
FROM roles r
JOIN divisions d ON d.id = r.division_id
JOIN positions p ON p.id = r.position_id
WHERE d.deleted_at IS NULL
ORDER BY d.name ASC, p.name ASC;

-- ── act-as flags of a list page (BR13, BR14) ──────────────────────────────────

-- name: ListActAsEligibleIDs :many
-- The accounts of the page that the actor may act as (BR4, BR5): one batch, never a query per row.
SELECT a.id
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.id = ANY(sqlc.arg(account_ids)::text[])
  AND a.status = 'ACTIVE'
  AND a.id <> sqlc.arg(actor_id)::text
  AND p.is_system = false
  AND (
      sqlc.arg(actor_is_system)::boolean
      OR (r.division_id = ANY(sqlc.arg(division_ids)::text[]) AND p.rank > sqlc.narg(actor_rank)::int)
  );

-- name: ListGrantedAccountIDs :many
SELECT DISTINCT account_id FROM act_as_grant_divisions WHERE account_id = ANY(sqlc.arg(account_ids)::text[]);

-- ── locks (the key numbers match lib/rbac/locks.ts and lib/account-session-lock.ts) ──

-- name: LockRbacGrant :exec
-- RBAC_GRANT: the lock that every Role writer takes.
SELECT pg_advisory_xact_lock(7301003::bigint);

-- name: LockAccountSessions :exec
-- D14: one lock per account for everything that creates or revokes its refresh tokens. Take it FIRST in a
-- transaction, before RBAC_GRANT and before any row write (a reverse order deadlocked with refresh, 40P01).
SELECT pg_advisory_xact_lock(7302001::int, hashtext(sqlc.arg(account_id)::text));

-- name: LockAccountRow :one
SELECT id FROM accounts WHERE id = sqlc.arg(id)::text FOR UPDATE;

-- ── account reads for the rules ───────────────────────────────────────────────

-- name: GetAccountAccess :one
-- The status and the protection facts of an account: its Role slug and whether its Position is a system one.
SELECT a.id, a.status, r.slug AS role_slug, p.is_system AS position_is_system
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
INSERT INTO accounts (id, email, password, status, role_id, created_at, updated_at)
VALUES (gen_random_uuid()::text, sqlc.arg(email), sqlc.arg(password), 'ACTIVE', sqlc.arg(role_id),
        (now() AT TIME ZONE 'UTC'), (now() AT TIME ZONE 'UTC'))
RETURNING id;

-- name: InsertUserProfile :exec
INSERT INTO users (id, account_id, first_name, last_name, created_at, updated_at)
VALUES (gen_random_uuid()::text, sqlc.arg(account_id), sqlc.arg(first_name), sqlc.narg(last_name),
        (now() AT TIME ZONE 'UTC'), (now() AT TIME ZONE 'UTC'));

-- name: UpsertUserProfile :exec
-- An absent first_name keeps the stored one. `set_last_name` says that last_name was sent: NULL then clears it.
INSERT INTO users (id, account_id, first_name, last_name, created_at, updated_at)
VALUES (gen_random_uuid()::text, sqlc.arg(account_id), COALESCE(sqlc.narg(first_name)::text, ''), sqlc.narg(last_name)::text,
        (now() AT TIME ZONE 'UTC'), (now() AT TIME ZONE 'UTC'))
ON CONFLICT (account_id) DO UPDATE SET
    first_name = COALESCE(sqlc.narg(first_name)::text, users.first_name),
    last_name = CASE WHEN sqlc.arg(set_last_name)::boolean THEN sqlc.narg(last_name)::text ELSE users.last_name END,
    updated_at = (now() AT TIME ZONE 'UTC');

-- name: TouchAccount :execrows
UPDATE accounts SET updated_at = (now() AT TIME ZONE 'UTC') WHERE id = sqlc.arg(id)::text;

-- name: UpdateAccountRole :execrows
UPDATE accounts SET role_id = sqlc.arg(role_id), updated_at = (now() AT TIME ZONE 'UTC') WHERE id = sqlc.arg(id)::text;

-- name: UpdateAccountStatus :execrows
UPDATE accounts SET status = sqlc.arg(status)::"STATUS", updated_at = (now() AT TIME ZONE 'UTC') WHERE id = sqlc.arg(id)::text;

-- name: UpdateAccountPassword :execrows
UPDATE accounts SET password = sqlc.arg(password) WHERE id = sqlc.arg(id)::text;

-- name: RevokeRefreshTokens :exec
UPDATE refresh_tokens SET revoked_at = (now() AT TIME ZONE 'UTC') WHERE account_id = sqlc.arg(account_id)::text AND revoked_at IS NULL;

-- name: StampAccountRevocation :execrows
-- BR3: the revocation time comes from the Postgres clock, and the trigger keeps it from going down. Call it in the
-- transaction that holds the account lock, after the write of that transaction (L168).
UPDATE accounts SET sessions_revoked_at = GREATEST(sessions_revoked_at, clock_timestamp()) WHERE id = sqlc.arg(id)::text;

-- name: DeleteSuspendedAccount :execrows
-- The status is checked again in the statement: a parallel unsuspend must not purge an active account (TOCTOU).
DELETE FROM accounts WHERE id = sqlc.arg(id)::text AND status = 'SUSPENDED';

-- ── activity log ──────────────────────────────────────────────────────────────

-- name: InsertActivity :exec
INSERT INTO logging_activities (email, activity, description, created_at)
VALUES (sqlc.arg(email), sqlc.arg(activity)::"LogActivities", sqlc.arg(description), (now() AT TIME ZONE 'UTC'));

-- ── act-as grant ──────────────────────────────────────────────────────────────

-- name: LockGrantee :one
-- D13: lock the grantee row, then read its current Role under the lock.
SELECT a.email, p.is_system AS position_is_system
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.id = sqlc.arg(id)::text
FOR UPDATE OF a;

-- name: ListGrantRows :many
SELECT g.division_id, g.granted_by, g.created_at, d.name AS division_name
FROM act_as_grant_divisions g
JOIN divisions d ON d.id = g.division_id
WHERE g.account_id = sqlc.arg(account_id)::text;

-- name: LockDivisionsShared :many
-- Share-lock the Divisions in id order, so a Division delete waits for this save (and the other way).
SELECT id, deleted_at FROM divisions WHERE id = ANY(sqlc.arg(ids)::text[]) ORDER BY id FOR SHARE;

-- name: DeleteGrantRows :exec
DELETE FROM act_as_grant_divisions WHERE account_id = sqlc.arg(account_id)::text;

-- name: InsertGrantRows :exec
INSERT INTO act_as_grant_divisions (account_id, division_id, granted_by, created_at)
SELECT sqlc.arg(account_id)::text, division_id, sqlc.arg(granted_by)::text, (now() AT TIME ZONE 'UTC')
FROM unnest(sqlc.arg(division_ids)::text[]) AS division_id;

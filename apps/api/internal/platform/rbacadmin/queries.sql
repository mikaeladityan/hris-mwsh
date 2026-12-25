-- Queries of the shared create code of a Position and a Role (employee BR50 item 9). They are copies of the
-- queries of the rbac module (the rule of data.md: a shared package owns its queries). The caller passes the DBTX
-- and holds the locks; this package never opens a transaction. Timestamps hold the UTC wall clock.

-- ── locks (the key numbers match modules/rbac/helpers.go and the registry in backend-database/references/queries.md) ──

-- name: LockDivisionTree :exec
SELECT pg_advisory_xact_lock(7301001::bigint);

-- name: LockPositionOrder :exec
SELECT pg_advisory_xact_lock(7301002::bigint);

-- ── position ──────────────────────────────────────────────────────────────────

-- name: PositionNameTaken :one
SELECT EXISTS (
    SELECT 1 FROM positions WHERE lower(name) = lower(sqlc.arg(name)::text)
) AS taken;

-- name: ListPositionNames :many
-- Every position, a system one too: the key check of employee BR74 compares each stored name in Go.
SELECT id, name FROM positions;

-- name: GetPositionIDByName :one
-- A position that matches without case. A system position is never chosen (employee BR50 item 2).
SELECT id FROM positions WHERE lower(name) = lower(sqlc.arg(name)::text) AND NOT is_system;

-- name: ListPositionSlugsWithPrefix :many
SELECT slug FROM positions WHERE starts_with(slug, sqlc.arg(prefix)::text);

-- name: MaxNonSystemPositionRank :one
SELECT COALESCE(max(rank), 0)::int AS max_rank FROM positions WHERE NOT is_system;

-- name: InsertPosition :one
INSERT INTO positions (id, name, slug, rank, is_cross_division, created_at, updated_at)
VALUES (gen_random_uuid()::text, @name, @slug, @rank, @is_cross_division, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC')
RETURNING id;

-- name: GetPositionBasics :one
SELECT id, slug, is_system FROM positions WHERE id = $1;

-- ── role ──────────────────────────────────────────────────────────────────────

-- name: GetVisibleDivisionForRole :one
SELECT id, slug FROM divisions WHERE id = $1 AND deleted_at IS NULL;

-- name: RoleExistsForPair :one
SELECT EXISTS (SELECT 1 FROM roles WHERE division_id = $1 AND position_id = $2) AS found;

-- name: ListRoleSlugsWithPrefix :many
SELECT slug FROM roles WHERE starts_with(slug, sqlc.arg(prefix)::text);

-- name: InsertRole :one
INSERT INTO roles (id, slug, division_id, position_id, permissions, created_at, updated_at)
VALUES (gen_random_uuid()::text, @slug, @division_id, @position_id, '{}', now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC')
RETURNING id;

-- Queries of the seed program (cmd/seed, ADR 0031 §5). It ports prisma/seed.ts and prisma/seed-data/rbac.ts.
-- Every timestamp column is `timestamp(3)` and holds the UTC wall clock, so writes use `now() AT TIME ZONE 'UTC'`.
-- The ids are uuid text, as Prisma wrote them.

-- name: FindSeedDivision :one
-- A Division matches by slug, or by name (case-insensitive) among the roots. The slug match comes first.
SELECT id, slug
FROM divisions
WHERE slug = sqlc.arg(slug)::text
   OR (parent_id IS NULL AND lower(name) = lower(sqlc.arg(name)::text))
ORDER BY (slug = sqlc.arg(slug)::text) DESC
LIMIT 1;

-- name: InsertSeedDivision :one
INSERT INTO divisions (id, name, slug, updated_at)
VALUES (gen_random_uuid()::text, sqlc.arg(name)::text, sqlc.arg(slug)::text, now() AT TIME ZONE 'UTC')
RETURNING id;

-- name: FindSeedPosition :one
-- A Position matches by slug, or by name (case-insensitive). The slug match comes first.
SELECT id, slug, is_system
FROM positions
WHERE slug = sqlc.arg(slug)::text OR lower(name) = lower(sqlc.arg(name)::text)
ORDER BY (slug = sqlc.arg(slug)::text) DESC
LIMIT 1;

-- name: InsertSeedSystemPosition :one
-- A system Position has no rank.
INSERT INTO positions (id, name, slug, is_system, rank, updated_at)
VALUES (gen_random_uuid()::text, sqlc.arg(name)::text, sqlc.arg(slug)::text, true, NULL, now() AT TIME ZONE 'UTC')
RETURNING id;

-- name: InsertSeedLevelPosition :exec
-- A level Position ranks one after the largest rank of the non-system Positions.
INSERT INTO positions (id, name, slug, is_cross_division, rank, updated_at)
VALUES (
    gen_random_uuid()::text,
    sqlc.arg(name)::text,
    sqlc.arg(slug)::text,
    sqlc.arg(is_cross_division)::boolean,
    (SELECT coalesce(max(rank), 0) + 1 FROM positions WHERE NOT is_system),
    now() AT TIME ZONE 'UTC'
);

-- name: FindSeedRole :one
-- A Role matches by slug, or by its Division and Position pair.
SELECT id
FROM roles
WHERE slug = sqlc.arg(slug)::text
   OR (division_id = sqlc.arg(division_id)::text AND position_id = sqlc.arg(position_id)::text)
LIMIT 1;

-- name: InsertSeedRole :exec
INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at)
VALUES (gen_random_uuid()::text, sqlc.arg(slug)::text, sqlc.arg(division_id)::text, sqlc.arg(position_id)::text, '{}', now() AT TIME ZONE 'UTC');

-- name: GetSeedRoleIDBySlug :one
SELECT id FROM roles WHERE slug = $1;

-- name: UpsertSeedAccount :one
-- Creates the account, or resets its password, status, and Role when the email exists.
INSERT INTO accounts (id, email, password, status, role_id, updated_at)
VALUES (gen_random_uuid()::text, sqlc.arg(email)::text, sqlc.arg(password)::text, 'ACTIVE', sqlc.arg(role_id)::text, now() AT TIME ZONE 'UTC')
ON CONFLICT (email) DO UPDATE
SET password = EXCLUDED.password, status = 'ACTIVE', role_id = EXCLUDED.role_id, updated_at = now() AT TIME ZONE 'UTC'
RETURNING id;

-- name: InsertSeedEmailIdentifier :exec
-- The login reads login_identifiers (employee BR43): the seeded email is an identifier of the account. A rerun
-- keeps the row.
INSERT INTO login_identifiers (identifier, kind, account_id)
VALUES (sqlc.arg(identifier)::text, 'EMAIL', sqlc.arg(account_id)::text)
ON CONFLICT (identifier) DO NOTHING;

-- name: InsertSeedProfile :exec
-- One profile per account. An existing profile stays as it is.
INSERT INTO users (id, account_id, first_name, updated_at)
VALUES (gen_random_uuid()::text, sqlc.arg(account_id)::text, sqlc.arg(first_name)::text, now() AT TIME ZONE 'UTC')
ON CONFLICT (account_id) DO NOTHING;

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

-- Post-sync seed of the time off module (plan T68). It runs in cmd/migrate after the catalog sync.
-- Every statement keeps an existing row as it is, so a second run changes nothing.

-- name: EnsureSeedLeaveTypeKind :exec
-- The list "leave_type" belongs to the leave module: the Data Master screens do not write its items.
INSERT INTO reference_list_kinds (kind, managed_by_module)
VALUES ('leave_type', true)
ON CONFLICT (kind) DO UPDATE SET managed_by_module = true
WHERE reference_list_kinds.managed_by_module = false;

-- name: InsertSeedLeaveTypeItem :one
-- No row comes back when the code exists: an item that HR edited or closed keeps its state.
INSERT INTO reference_list_items (kind, code, name, sort_order, updated_at, updated_by)
VALUES ('leave_type', sqlc.arg(code)::text, sqlc.arg(name)::text, sqlc.arg(sort_order)::int, now(), 'system')
ON CONFLICT (kind, code) DO NOTHING
RETURNING id;

-- name: FindSeedLeaveTypeItem :one
SELECT id FROM reference_list_items WHERE kind = 'leave_type' AND code = sqlc.arg(code)::text;

-- name: InsertSeedLeaveTypeAttributes :execrows
INSERT INTO leave_types (item_id, deducts, paid, document_rule, count_basis, allows_half_day, excuses_attendance,
                         eligible_gender, updated_at, updated_by)
VALUES (sqlc.arg(item_id)::text, sqlc.arg(deducts)::text, sqlc.arg(paid)::boolean, sqlc.arg(document_rule)::text,
        sqlc.arg(count_basis)::text, sqlc.arg(allows_half_day)::boolean, sqlc.arg(excuses_attendance)::boolean,
        sqlc.narg(eligible_gender)::text, now(), 'system')
ON CONFLICT (item_id) DO NOTHING;

-- name: InsertSeedGlobalVersion :execrows
-- The first global value of a parameter. It writes nothing when any live or cancelled version holds the global scope:
-- the seed runs once, as the catalog sync does for a first value. A key that the catalog lacks fails on the foreign key.
INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
SELECT sqlc.arg(parameter_key)::text, 'global', sqlc.arg(value)::jsonb, sqlc.arg(effective_from)::date, now()
WHERE NOT EXISTS (
    SELECT 1 FROM settings_parameter_versions v
    WHERE v.parameter_key = sqlc.arg(parameter_key)::text AND v.scope_key = 'global');

-- name: InsertSeedLeaveTypeVersion :execrows
-- The first value of a parameter for one leave type, with the same rule as InsertSeedGlobalVersion.
INSERT INTO settings_parameter_versions (parameter_key, scope_level, leave_type_id, value, effective_from, updated_at)
SELECT sqlc.arg(parameter_key)::text, 'leave_type', sqlc.arg(leave_type_id)::text, sqlc.arg(value)::jsonb, sqlc.arg(effective_from)::date, now()
WHERE NOT EXISTS (
    SELECT 1 FROM settings_parameter_versions v
    WHERE v.parameter_key = sqlc.arg(parameter_key)::text AND v.scope_key = 'leave_type:' || sqlc.arg(leave_type_id)::text);

-- name: BackfillSeedGlobalHistory :execrows
-- Fills the empty range before the first live global version of a parameter with the value of that version. It fixes a
-- database that an older seed run left with a first version that starts too late. A second run writes nothing: the first
-- version then starts on the date (towire-r2-s3-F1).
INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, effective_to, updated_at)
SELECT first.parameter_key, 'global', first.value, sqlc.arg(held_from)::date, first.effective_from, now()
FROM (
    SELECT v.parameter_key, v.value, v.effective_from FROM settings_parameter_versions v
    WHERE v.parameter_key = sqlc.arg(parameter_key)::text AND v.scope_key = 'global' AND v.cancelled_at IS NULL
    ORDER BY v.effective_from LIMIT 1
) first
WHERE first.effective_from > sqlc.arg(held_from)::date;

-- name: BackfillSeedLeaveTypeHistory :execrows
-- The same fill for the versions of one leave type (towire-r2-s3-F2). The filled range holds the seed value, not the
-- value of the first existing version: a first version that HR wrote later must not apply before its date (towire-r3-s1-F1).
INSERT INTO settings_parameter_versions (parameter_key, scope_level, leave_type_id, value, effective_from, effective_to, updated_at)
SELECT first.parameter_key, 'leave_type', sqlc.arg(leave_type_id)::text, sqlc.arg(value)::jsonb, sqlc.arg(held_from)::date, first.effective_from, now()
FROM (
    SELECT v.parameter_key, v.value, v.effective_from FROM settings_parameter_versions v
    WHERE v.parameter_key = sqlc.arg(parameter_key)::text AND v.scope_key = 'leave_type:' || sqlc.arg(leave_type_id)::text
      AND v.cancelled_at IS NULL
    ORDER BY v.effective_from LIMIT 1
) first
WHERE first.effective_from > sqlc.arg(held_from)::date;

-- name: InsertSeedLeaveCursor :execrows
-- The go-live date of the annual grant job. It never moves after the first insert.
INSERT INTO leave_cursors (name, grant_from)
VALUES ('annual_grant', sqlc.arg(grant_from)::date)
ON CONFLICT (name) DO NOTHING;

-- Seed of the first ATASAN workflow versions (plan T89, command `migrate seed-atasan`).

-- name: GetSeedWorkflowProcess :one
-- No row comes back when the catalog sync has not written the process.
SELECT allows_atasan FROM workflow_processes WHERE key = sqlc.arg(key)::text;

-- name: ListSeedWorkflowVersions :many
-- Every version of the process, cancelled or not: one of them stops the seed.
SELECT id, (cancelled_at IS NOT NULL)::boolean AS cancelled, (company_id IS NULL)::boolean AS all_companies,
       effective_from, effective_to
FROM workflow_versions
WHERE process_key = sqlc.arg(process_key)::text
ORDER BY created_at, id;

-- name: ListSeedWorkflowSteps :many
SELECT step_order, approver_kind, approver_permission, escalation_permission, time_limit_hours
FROM workflow_steps
WHERE version_id = sqlc.arg(version_id)::text
ORDER BY step_order;

-- name: InsertSeedAtasanVersion :one
-- The first version for all companies (`company_id` null), from the business date.
INSERT INTO workflow_versions (process_key, effective_from, updated_at)
VALUES (sqlc.arg(process_key)::text, sqlc.arg(effective_from)::date, now())
RETURNING id;

-- name: InsertSeedAtasanStep :exec
-- `approver_permission` is null for an ATASAN step (the check of migration 00042 ties it to the kind).
INSERT INTO workflow_steps (version_id, step_order, approver_kind, approver_permission, escalation_permission, time_limit_hours)
VALUES (sqlc.arg(version_id)::text, sqlc.arg(step_order)::int, sqlc.arg(approver_kind)::text, sqlc.narg(approver_permission)::text,
        sqlc.arg(escalation_permission)::text, sqlc.arg(time_limit_hours)::int);

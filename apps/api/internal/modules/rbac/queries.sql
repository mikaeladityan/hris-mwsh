-- Queries of the rbac module: division, position, role, and account assignment (ADR 0031 §5).
-- Every timestamp column is `timestamp(3)` and holds the UTC wall clock, so writes use
-- `now() AT TIME ZONE 'UTC'`. A text search is a literal substring match (`strpos`), never a LIKE pattern.

-- name: TakeAdvisoryLock :exec
-- A transaction-scoped advisory lock. Postgres releases it at commit or rollback.
SELECT pg_advisory_xact_lock(@lock_key::bigint);

-- name: LockAccountSessions :exec
-- The per-account session lock (D14). Take it before TakeAdvisoryLock(RBAC_GRANT) and before any row write.
SELECT pg_advisory_xact_lock(@namespace::int, hashtext(@account_id::text));

-- Division ---------------------------------------------------------------------------------------

-- name: ListDivisions :many
-- visibility: active (deleted_at is null), hidden (deleted_at is set), all. division_id narrows to one row.
SELECT id, name, slug, parent_id, created_at, updated_at, deleted_at
FROM divisions
WHERE (sqlc.arg(visibility)::text = 'all'
        OR (sqlc.arg(visibility)::text = 'hidden' AND deleted_at IS NOT NULL)
        OR (sqlc.arg(visibility)::text = 'active' AND deleted_at IS NULL))
  AND (sqlc.narg(division_id)::text IS NULL OR id = sqlc.narg(division_id)::text)
  AND (sqlc.narg(parent_id)::text IS NULL OR parent_id = sqlc.narg(parent_id)::text)
  AND (sqlc.narg(search)::text IS NULL OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0)
ORDER BY name ASC, slug ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountDivisions :one
SELECT count(*)::int AS total
FROM divisions
WHERE (sqlc.arg(visibility)::text = 'all'
        OR (sqlc.arg(visibility)::text = 'hidden' AND deleted_at IS NOT NULL)
        OR (sqlc.arg(visibility)::text = 'active' AND deleted_at IS NULL))
  AND (sqlc.narg(parent_id)::text IS NULL OR parent_id = sqlc.narg(parent_id)::text)
  AND (sqlc.narg(search)::text IS NULL OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0);

-- name: GetDivision :one
-- A Division of any visibility.
SELECT id, name, slug, parent_id, created_at, updated_at, deleted_at FROM divisions WHERE id = $1;

-- name: GetDivisionWithParentState :one
-- parent_deleted_at is null when the Division has no parent or the parent is visible.
SELECT d.slug, d.deleted_at, d.parent_id, p.deleted_at AS parent_deleted_at
FROM divisions d
LEFT JOIN divisions p ON p.id = d.parent_id
WHERE d.id = $1;

-- name: DivisionIsVisible :one
SELECT EXISTS (SELECT 1 FROM divisions WHERE id = $1 AND deleted_at IS NULL) AS visible;

-- name: GetVisibleDivisionForRole :one
SELECT id, slug FROM divisions WHERE id = $1 AND deleted_at IS NULL;

-- name: DivisionSiblingNameTaken :one
-- Unique among siblings of one parent, case-insensitive. A hidden sibling counts.
SELECT EXISTS (
    SELECT 1 FROM divisions
    WHERE parent_id IS NOT DISTINCT FROM sqlc.narg(parent_id)::text
      AND lower(name) = lower(sqlc.arg(name)::text)
      AND (sqlc.narg(exclude_id)::text IS NULL OR id <> sqlc.narg(exclude_id)::text)
) AS taken;

-- name: ListDivisionSlugsWithPrefix :many
SELECT slug FROM divisions WHERE starts_with(slug, sqlc.arg(prefix)::text);

-- name: InsertDivision :one
INSERT INTO divisions (id, name, slug, parent_id, created_at, updated_at)
VALUES (gen_random_uuid()::text, @name, @slug, sqlc.narg(parent_id), now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC')
RETURNING id, name, slug, parent_id, created_at, updated_at, deleted_at;

-- name: ImportAllDivisions :many
-- Every division, also a hidden one, for the review and for a chunk of the import job: one read for the whole tree
-- (D09). A hidden sibling counts for the name check (BR10), so the flag is part of the row.
SELECT id, name, slug, parent_id, (deleted_at IS NOT NULL)::boolean AS hidden FROM divisions;

-- name: ImportAllPositions :many
-- Every position, also a system one: the name is unique without regard to case across all of them (BR10).
SELECT id, name, slug FROM positions;

-- name: ListVisibleDivisionBasics :one
SELECT id, name, slug, parent_id FROM divisions WHERE id = $1 AND deleted_at IS NULL;

-- name: ListAllDivisionParents :many
SELECT id, parent_id FROM divisions;

-- name: UpdateDivision :one
UPDATE divisions
SET name = @name, parent_id = sqlc.narg(parent_id), updated_at = now() AT TIME ZONE 'UTC'
WHERE id = @id
RETURNING id, name, slug, parent_id, created_at, updated_at, deleted_at;

-- name: HideDivision :one
UPDATE divisions
SET deleted_at = now() AT TIME ZONE 'UTC', updated_at = now() AT TIME ZONE 'UTC'
WHERE id = $1
RETURNING id, name, slug, parent_id, created_at, updated_at, deleted_at;

-- name: ShowDivision :one
UPDATE divisions
SET deleted_at = NULL, updated_at = now() AT TIME ZONE 'UTC'
WHERE id = $1
RETURNING id, name, slug, parent_id, created_at, updated_at, deleted_at;

-- name: CountActiveChildDivisions :one
SELECT count(*)::int AS total FROM divisions WHERE parent_id = $1 AND deleted_at IS NULL;

-- name: CountChildDivisions :one
SELECT count(*)::int AS total FROM divisions WHERE parent_id = $1;

-- name: CountAccountsInDivision :one
SELECT count(*)::int AS total
FROM accounts a
JOIN roles r ON r.id = a.role_id
WHERE r.division_id = $1;

-- name: CountRolesInDivision :one
SELECT count(*)::int AS total FROM roles WHERE division_id = $1;

-- name: CountAssignmentsInDivision :one
-- Every row, cancelled rows included: the RESTRICT foreign key keeps the history (D13).
SELECT count(*)::int AS total FROM employee_assignments WHERE division_id = $1;

-- name: CountAssignmentsInPosition :one
SELECT count(*)::int AS total FROM employee_assignments WHERE position_id = $1;

-- name: DeleteDivision :execrows
DELETE FROM divisions WHERE id = $1;

-- name: ListActiveDivisionTreeRows :many
SELECT id, name, slug, parent_id FROM divisions WHERE deleted_at IS NULL ORDER BY name ASC;

-- name: ListTreeRoles :many
-- The Roles of every visible Division, with the Position fields of the tree node.
SELECT r.id, r.slug, r.division_id, d.name AS division_name,
       p.id AS position_id, p.name AS position_name, p.slug AS position_slug,
       p.rank AS position_rank, p.is_system AS position_is_system, p.is_cross_division AS position_is_cross_division
FROM roles r
JOIN divisions d ON d.id = r.division_id
JOIN positions p ON p.id = r.position_id
WHERE d.deleted_at IS NULL;

-- name: CountAccountsPerRole :many
-- Accounts inside the company scope only (rbac BR-R3). scope_all counts every account.
SELECT a.role_id, count(*)::int AS account_count
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE sqlc.arg(scope_all)::boolean
   OR (
       EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id AND ac.company_id = ANY(sqlc.arg(company_ids)::text[]))
       AND NOT (r.permissions @> ARRAY['company:access:all']::text[])
       AND NOT p.is_system
   )
GROUP BY a.role_id;

-- Position ---------------------------------------------------------------------------------------

-- name: ListPositions :many
-- System Positions (rank null) sort last. position_id narrows to one row.
SELECT p.id, p.name, p.slug, p.rank, p.is_cross_division, p.is_system, p.created_at, p.updated_at,
       (SELECT count(*) FROM roles r WHERE r.position_id = p.id)::int AS role_count
FROM positions p
WHERE (sqlc.arg(include_system)::boolean OR NOT p.is_system)
  AND (sqlc.narg(position_id)::text IS NULL OR p.id = sqlc.narg(position_id)::text)
  AND (sqlc.narg(search)::text IS NULL OR strpos(lower(p.name), lower(sqlc.narg(search)::text)) > 0)
ORDER BY p.rank ASC NULLS LAST, p.name ASC;

-- name: PositionNameTaken :one
SELECT EXISTS (
    SELECT 1 FROM positions
    WHERE lower(name) = lower(sqlc.arg(name)::text)
      AND (sqlc.narg(exclude_id)::text IS NULL OR id <> sqlc.narg(exclude_id)::text)
) AS taken;

-- name: ListPositionNames :many
-- Every position, a system one too: the key check of employee BR74 compares each stored name in Go.
SELECT id, name FROM positions;

-- name: ListPositionSlugsWithPrefix :many
SELECT slug FROM positions WHERE starts_with(slug, sqlc.arg(prefix)::text);

-- name: MaxNonSystemPositionRank :one
SELECT COALESCE(max(rank), 0)::int AS max_rank FROM positions WHERE NOT is_system;

-- name: InsertPosition :one
INSERT INTO positions (id, name, slug, rank, is_cross_division, created_at, updated_at)
VALUES (gen_random_uuid()::text, @name, @slug, @rank, @is_cross_division, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC')
RETURNING id;

-- name: ImportInsertPositions :many
-- The positions of one import chunk in one statement (D09). The caller holds the position order lock and has chosen
-- the slugs and the ranks, so there is no conflict clause: a name that the lock did not cover fails the chunk.
INSERT INTO positions (id, name, slug, rank, is_cross_division, created_at, updated_at)
SELECT gen_random_uuid()::text, t.name, t.slug, t.rank, t.is_cross_division, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'
FROM (SELECT unnest(@names::text[]) AS name, unnest(@slugs::text[]) AS slug, unnest(@ranks::int[]) AS rank,
             unnest(@flags::boolean[]) AS is_cross_division) AS t
RETURNING id;

-- name: GetPositionBasics :one
SELECT id, slug, is_system FROM positions WHERE id = $1;

-- name: UpdatePosition :execrows
UPDATE positions
SET name = COALESCE(sqlc.narg(name)::text, name),
    is_cross_division = COALESCE(sqlc.narg(is_cross_division)::boolean, is_cross_division),
    updated_at = now() AT TIME ZONE 'UTC'
WHERE id = @id;

-- name: ListNonSystemPositionIDs :many
SELECT id FROM positions WHERE NOT is_system ORDER BY rank ASC NULLS LAST, name ASC;

-- name: WritePositionRanks :exec
-- One statement rewrites every rank: rank is the 1-based index of the id in the list.
UPDATE positions AS p
SET rank = v.rank, updated_at = now() AT TIME ZONE 'UTC'
FROM (SELECT unnest(@ids::text[]) AS id, unnest(@ranks::int[]) AS rank) AS v
WHERE p.id = v.id;

-- name: DeletePosition :execrows
DELETE FROM positions WHERE id = $1;

-- Role -------------------------------------------------------------------------------------------

-- name: ListRoles :many
-- role_id narrows to one row. The Account count is a count, never the Accounts. It counts the accounts inside the
-- company scope (rbac BR-R3); scope_all counts every account, as the delete guard needs (BR-R5).
SELECT r.id, r.slug, r.permissions, r.created_at, r.updated_at,
       d.id AS division_id, d.name AS division_name, d.slug AS division_slug,
       p.id AS position_id, p.name AS position_name, p.slug AS position_slug,
       p.rank AS position_rank, p.is_system AS position_is_system, p.is_cross_division AS position_is_cross_division,
       (SELECT count(*) FROM accounts a
         WHERE a.role_id = r.id
           AND (
               sqlc.arg(scope_all)::boolean
               OR (
                   EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id AND ac.company_id = ANY(sqlc.arg(company_ids)::text[]))
                   AND NOT (r.permissions @> ARRAY['company:access:all']::text[])
                   AND NOT p.is_system
               )
           ))::int AS account_count
FROM roles r
JOIN divisions d ON d.id = r.division_id
JOIN positions p ON p.id = r.position_id
WHERE (sqlc.narg(role_id)::text IS NULL OR r.id = sqlc.narg(role_id)::text)
  AND (sqlc.narg(division_id)::text IS NULL OR r.division_id = sqlc.narg(division_id)::text)
  AND (sqlc.narg(position_id)::text IS NULL OR r.position_id = sqlc.narg(position_id)::text)
  AND (sqlc.narg(search)::text IS NULL
        OR strpos(lower(r.slug), lower(sqlc.narg(search)::text)) > 0
        OR strpos(lower(d.name), lower(sqlc.narg(search)::text)) > 0
        OR strpos(lower(p.name), lower(sqlc.narg(search)::text)) > 0)
ORDER BY d.name ASC, p.name ASC, r.id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountRoles :one
SELECT count(*)::int AS total
FROM roles r
JOIN divisions d ON d.id = r.division_id
JOIN positions p ON p.id = r.position_id
WHERE (sqlc.narg(division_id)::text IS NULL OR r.division_id = sqlc.narg(division_id)::text)
  AND (sqlc.narg(position_id)::text IS NULL OR r.position_id = sqlc.narg(position_id)::text)
  AND (sqlc.narg(search)::text IS NULL
        OR strpos(lower(r.slug), lower(sqlc.narg(search)::text)) > 0
        OR strpos(lower(d.name), lower(sqlc.narg(search)::text)) > 0
        OR strpos(lower(p.name), lower(sqlc.narg(search)::text)) > 0);

-- name: RoleExistsForPair :one
SELECT EXISTS (SELECT 1 FROM roles WHERE division_id = $1 AND position_id = $2) AS found;

-- name: ListRoleSlugsWithPrefix :many
SELECT slug FROM roles WHERE starts_with(slug, sqlc.arg(prefix)::text);

-- name: InsertRole :one
INSERT INTO roles (id, slug, division_id, position_id, permissions, created_at, updated_at)
VALUES (gen_random_uuid()::text, @slug, @division_id, @position_id, '{}', now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC')
RETURNING id;

-- name: LockRole :one
-- Lock the Role row. Read it in a second statement: a join under FOR UPDATE re-checks the join on the
-- old version of the other rows after a wait, and the row can vanish from the result.
SELECT id FROM roles WHERE id = $1 FOR UPDATE;

-- name: GetRoleForPermissionChange :one
SELECT r.slug, r.permissions, p.is_system
FROM roles r
JOIN positions p ON p.id = r.position_id
WHERE r.id = $1;

-- name: UpdateRolePermissions :execrows
UPDATE roles
SET permissions = @permissions::text[], updated_at = now() AT TIME ZONE 'UTC'
WHERE id = @id;

-- name: DeleteRole :execrows
DELETE FROM roles WHERE id = $1;

-- Account assignment -----------------------------------------------------------------------------

-- name: ListRbacAccounts :many
-- account_id narrows to one row. It returns no password, token, or status (spec §8).
-- Company scope (rbac BR-R2, user BR1): scope_all shows every account. Otherwise the account list touches
-- company_ids, and the account holds no all key and no system Position. A non-system actor never sees a developer
-- account. company_count counts the companies inside the scope only.
SELECT a.id, a.email, u.first_name AS user_first_name, u.last_name AS user_last_name,
       r.id AS role_id, r.slug AS role_slug,
       d.name AS division_name, p.name AS position_name, p.is_system AS position_is_system,
       -- company_access (ADR 0035 §3): the all-companies key, or a system Position, which passes every key check.
       COALESCE(p.is_system OR r.permissions @> ARRAY['company:access:all']::text[], false)::bool AS company_all,
       (SELECT count(*)::int FROM account_companies ac
         WHERE ac.account_id = a.id
           AND (sqlc.arg(scope_all)::boolean OR ac.company_id = ANY(sqlc.arg(company_ids)::text[]))) AS company_count
FROM accounts a
LEFT JOIN users u ON u.account_id = a.id
JOIN roles r ON r.id = a.role_id
JOIN divisions d ON d.id = r.division_id
JOIN positions p ON p.id = r.position_id
WHERE (sqlc.narg(account_id)::text IS NULL OR a.id = sqlc.narg(account_id)::text)
  AND (
      sqlc.arg(scope_all)::boolean
      OR (
          EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id AND ac.company_id = ANY(sqlc.arg(company_ids)::text[]))
          AND NOT (r.permissions @> ARRAY['company:access:all']::text[])
          AND NOT p.is_system
      )
  )
  AND (sqlc.arg(actor_is_system)::boolean OR r.slug <> 'developer')
  AND (sqlc.narg(role_id)::text IS NULL OR a.role_id = sqlc.narg(role_id)::text)
  AND (sqlc.narg(search)::text IS NULL
        OR strpos(lower(a.email), lower(sqlc.narg(search)::text)) > 0
        OR strpos(lower(u.first_name), lower(sqlc.narg(search)::text)) > 0
        OR strpos(lower(u.last_name), lower(sqlc.narg(search)::text)) > 0)
ORDER BY a.email ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountRbacAccounts :one
-- The same WHERE as ListRbacAccounts, so `total` counts visible rows only (BR-R2).
SELECT count(*)::int AS total
FROM accounts a
LEFT JOIN users u ON u.account_id = a.id
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE (
      sqlc.arg(scope_all)::boolean
      OR (
          EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id AND ac.company_id = ANY(sqlc.arg(company_ids)::text[]))
          AND NOT (r.permissions @> ARRAY['company:access:all']::text[])
          AND NOT p.is_system
      )
  )
  AND (sqlc.arg(actor_is_system)::boolean OR r.slug <> 'developer')
  AND (sqlc.narg(role_id)::text IS NULL OR a.role_id = sqlc.narg(role_id)::text)
  AND (sqlc.narg(search)::text IS NULL
        OR strpos(lower(a.email), lower(sqlc.narg(search)::text)) > 0
        OR strpos(lower(u.first_name), lower(sqlc.narg(search)::text)) > 0
        OR strpos(lower(u.last_name), lower(sqlc.narg(search)::text)) > 0);

-- name: GetAssignableRole :one
SELECT r.id, r.slug, r.permissions,
       d.id AS division_id, d.name AS division_name, d.slug AS division_slug, d.deleted_at AS division_deleted_at,
       p.is_system AS position_is_system
FROM roles r
JOIN divisions d ON d.id = r.division_id
JOIN positions p ON p.id = r.position_id
WHERE r.id = $1;

-- name: LockTargetAccount :one
-- Lock the target Account row (rule 4). Read its Role in the next statement, under the lock: a join
-- under FOR UPDATE re-checks the join on the old Role row after a wait, and the row can vanish.
SELECT id FROM accounts WHERE id = $1 FOR UPDATE;

-- name: GetTargetAccountRole :one
SELECT r.slug AS role_slug, r.permissions, p.is_system AS position_is_system
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.id = $1;

-- name: GetActorAccess :one
-- The actor's access comes from the database in the same transaction, never from the token (spec §8).
SELECT a.status, r.permissions, p.is_system
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.id = $1;

-- name: UpdateAccountRole :execrows
UPDATE accounts
SET role_id = @role_id, updated_at = now() AT TIME ZONE 'UTC'
WHERE id = @id;

-- name: StampAccountRevocation :execrows
-- BR3, SR-BR1: the revocation time comes from the Postgres clock, and is at least the previous stamp + 1 ms, in the
-- transaction that holds the account lock. The trigger accounts_sessions_revoked_at_monotonic keeps it from going down.
UPDATE accounts
SET sessions_revoked_at = GREATEST(sessions_revoked_at + interval '1 millisecond', clock_timestamp())
WHERE id = $1;

-- Company access list (ADR 0035 §2) ----------------------------------------------------------------

-- name: GetAccountCompanyAll :one
-- True when the Role of the account holds the all-companies key, or the Position is a system Position.
SELECT COALESCE(p.is_system OR r.permissions @> ARRAY['company:access:all']::text[], false)::bool AS company_all
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.id = $1;

-- name: ListAccountCompanyIds :many
SELECT company_id FROM account_companies WHERE account_id = $1 ORDER BY company_id;

-- name: ListActiveCompanyOptions :many
SELECT id, code, legal_name, active FROM companies WHERE active ORDER BY code, id;

-- name: ListCompanyActiveByIds :many
-- One row per known id, with its active flag. An id with no row is unknown.
SELECT id, active FROM companies WHERE id = ANY(@ids::text[]);

-- name: DeleteAccountCompanies :exec
DELETE FROM account_companies WHERE account_id = $1;

-- name: DeleteAccountCompaniesIn :exec
-- Removes only the links inside the actor scope (ADR 0035 §5). A link outside it stays.
DELETE FROM account_companies WHERE account_id = @account_id AND company_id = ANY(@company_ids::text[]);

-- name: InsertAccountCompanies :exec
INSERT INTO account_companies (account_id, company_id)
SELECT @account_id::text, unnest(@company_ids::text[]);

-- name: TakeCompanyAccessRequestLock :exec
-- Serializes two requests with the same account and idempotency key until the transaction ends (S11).
SELECT pg_advisory_xact_lock(@namespace::int, hashtext(@request_key::text));

-- name: GetCompanyAccessRequest :one
SELECT request_hash, result_type, result_id
FROM settings_requests
WHERE account_id = @account_id AND idempotency_key = @idempotency_key;

-- name: InsertCompanyAccessRequest :exec
INSERT INTO settings_requests (account_id, idempotency_key, request_hash, result_type, result_id)
VALUES (@account_id, @idempotency_key, @request_hash, @result_type, @result_id);

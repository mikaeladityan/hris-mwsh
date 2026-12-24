-- Timestamps: `created_at` and `updated_at` are `timestamp` columns that hold the UTC wall clock
-- (Prisma wrote them from JS dates), so a write uses (now() AT TIME ZONE 'UTC').

-- ── list and read ─────────────────────────────────────────────────────────────

-- Company scope (ADR 0035, user BR1, BR10, BR11). Every read below takes `scope_all` and `company_ids`:
--   scope_all  the actor holds the all-companies scope and sees every account (the developer rule stays).
--   otherwise  an account is visible only when its list holds a company of `company_ids`, its Role holds no
--              `company:access:all`, and its Position is not a system one. An empty `company_ids` sees nothing
--              (fail closed, A1). The scope predicate is the same text in ListUsers, CountUsers, and GetUser.
--   company_all    true for an account whose Role holds the all key or whose Position is a system one.
--   company_count  the companies of the account inside the scope; the all scope counts every company.

-- name: ListUsers :many
-- One page of the user list. The actor and the developer Role are left out. `search` is a LIKE pattern
-- that the caller escaped; NULL means no filter. The employee columns are NULL for an account with no employee
-- (employees.account_id is unique, so the join adds no row). `without_company` (BR11) keeps accounts with an
-- empty list that hold no all key and no system Position; the service never sends it for a non-all actor.
SELECT a.id, a.email, a.status, a.created_at, a.updated_at,
       r.id AS role_id, r.slug AS role_slug,
       d.name AS division_name, p.name AS position_name, p.is_system AS position_is_system,
       u.first_name, u.last_name, u.photo, u.phone, u.whatsapp,
       e.id AS employee_id, e.employee_number,
       COALESCE((SELECT li.identifier FROM login_identifiers li
         WHERE li.account_id = a.id AND li.kind = 'USERNAME' AND li.retired_at IS NULL), '')::text AS username,
       COALESCE(p.is_system OR r.permissions @> ARRAY['company:access:all']::text[], false)::bool AS company_all,
       (SELECT count(*)::int FROM account_companies ac
         WHERE ac.account_id = a.id
           AND (sqlc.arg(scope_all)::boolean OR ac.company_id = ANY(sqlc.arg(company_ids)::text[]))) AS company_count,
       a.activated_at,
       COALESCE(lk.link_state, 'NONE')::text AS link_state, COALESCE(lk.link_id, '')::text AS link_id,
       COALESCE(lk.link_purpose, '')::text AS link_purpose, lk.link_expires_at
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN divisions d ON d.id = r.division_id
JOIN positions p ON p.id = r.position_id
LEFT JOIN users u ON u.account_id = a.id
LEFT JOIN employees e ON e.account_id = a.id
-- The link state (auth AA-BR18) of the latest link row by created_at, the rule of accountlink GetLinkState. A used or
-- voided latest row is NONE. ListUsers and GetUser repeat this block and return the same columns: keep them equal.
LEFT JOIN LATERAL (SELECT l.id AS link_id, l.purpose AS link_purpose, l.expires_at AS link_expires_at,
        CASE WHEN l.used_at IS NOT NULL OR l.voided_at IS NOT NULL THEN 'NONE'
             WHEN l.expires_at > now() THEN 'LIVE'
             ELSE 'EXPIRED' END AS link_state
    FROM account_links l WHERE l.account_id = a.id
        ORDER BY l.created_at DESC, (l.used_at IS NULL AND l.voided_at IS NULL) DESC, l.id DESC LIMIT 1) lk ON true
WHERE a.id <> sqlc.arg(actor_id)::text
  AND r.slug <> 'developer'
  AND (
      sqlc.arg(scope_all)::boolean
      OR (
          EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id AND ac.company_id = ANY(sqlc.arg(company_ids)::text[]))
          AND NOT (r.permissions @> ARRAY['company:access:all']::text[])
          AND NOT p.is_system
      )
  )
  AND (
      NOT sqlc.arg(without_company)::boolean
      OR (
          NOT EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id)
          AND NOT (r.permissions @> ARRAY['company:access:all']::text[])
          AND NOT p.is_system
      )
  )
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
-- The same WHERE as ListUsers, so `total` counts visible rows only (BR1, BR2).
SELECT count(*)::int
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
LEFT JOIN users u ON u.account_id = a.id
WHERE a.id <> sqlc.arg(actor_id)::text
  AND r.slug <> 'developer'
  AND (
      sqlc.arg(scope_all)::boolean
      OR (
          EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id AND ac.company_id = ANY(sqlc.arg(company_ids)::text[]))
          AND NOT (r.permissions @> ARRAY['company:access:all']::text[])
          AND NOT p.is_system
      )
  )
  AND (
      NOT sqlc.arg(without_company)::boolean
      OR (
          NOT EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id)
          AND NOT (r.permissions @> ARRAY['company:access:all']::text[])
          AND NOT p.is_system
      )
  )
  AND (sqlc.narg(status)::"STATUS" IS NULL OR a.status = sqlc.narg(status)::"STATUS")
  AND (sqlc.narg(role_id)::text IS NULL OR a.role_id = sqlc.narg(role_id)::text)
  AND (
      sqlc.narg(search)::text IS NULL
      OR u.first_name ILIKE '%' || sqlc.narg(search)::text || '%'
      OR u.last_name ILIKE '%' || sqlc.narg(search)::text || '%'
      OR a.email ILIKE '%' || sqlc.narg(search)::text || '%'
  );

-- name: GetUser :one
-- Same columns, in the same order, as ListUsers: the service converts one row type to the other. The scope
-- predicate is the one of ListUsers: no row means "not found" for an account outside the scope (BR2).
SELECT a.id, a.email, a.status, a.created_at, a.updated_at,
       r.id AS role_id, r.slug AS role_slug,
       d.name AS division_name, p.name AS position_name, p.is_system AS position_is_system,
       u.first_name, u.last_name, u.photo, u.phone, u.whatsapp,
       e.id AS employee_id, e.employee_number,
       COALESCE((SELECT li.identifier FROM login_identifiers li
         WHERE li.account_id = a.id AND li.kind = 'USERNAME' AND li.retired_at IS NULL), '')::text AS username,
       COALESCE(p.is_system OR r.permissions @> ARRAY['company:access:all']::text[], false)::bool AS company_all,
       (SELECT count(*)::int FROM account_companies ac
         WHERE ac.account_id = a.id
           AND (sqlc.arg(scope_all)::boolean OR ac.company_id = ANY(sqlc.arg(company_ids)::text[]))) AS company_count,
       a.activated_at,
       COALESCE(lk.link_state, 'NONE')::text AS link_state, COALESCE(lk.link_id, '')::text AS link_id,
       COALESCE(lk.link_purpose, '')::text AS link_purpose, lk.link_expires_at
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN divisions d ON d.id = r.division_id
JOIN positions p ON p.id = r.position_id
LEFT JOIN users u ON u.account_id = a.id
LEFT JOIN employees e ON e.account_id = a.id
-- The link state (auth AA-BR18) of the latest link row by created_at, the rule of accountlink GetLinkState. A used or
-- voided latest row is NONE. ListUsers and GetUser repeat this block and return the same columns: keep them equal.
LEFT JOIN LATERAL (SELECT l.id AS link_id, l.purpose AS link_purpose, l.expires_at AS link_expires_at,
        CASE WHEN l.used_at IS NOT NULL OR l.voided_at IS NOT NULL THEN 'NONE'
             WHEN l.expires_at > now() THEN 'LIVE'
             ELSE 'EXPIRED' END AS link_state
    FROM account_links l WHERE l.account_id = a.id
        ORDER BY l.created_at DESC, (l.used_at IS NULL AND l.voided_at IS NULL) DESC, l.id DESC LIMIT 1) lk ON true
WHERE a.id = sqlc.arg(id)::text
  AND (
      sqlc.arg(scope_all)::boolean
      OR (
          EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id AND ac.company_id = ANY(sqlc.arg(company_ids)::text[]))
          AND NOT (r.permissions @> ARRAY['company:access:all']::text[])
          AND NOT p.is_system
      )
  );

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
  )
  -- Company scope (BR5): the same predicate as FindActAsTarget in platform/db.
  AND (
      sqlc.arg(scope_all)::boolean
      OR (
          EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id)
          AND NOT EXISTS (
              SELECT 1 FROM account_companies ac
              WHERE ac.account_id = a.id AND ac.company_id <> ALL(sqlc.arg(company_ids)::text[])
          )
          AND NOT (r.permissions @> ARRAY['company:access:all']::text[])
      )
  );

-- name: ListGrantedAccountIDs :many
SELECT DISTINCT account_id FROM act_as_grant_divisions WHERE account_id = ANY(sqlc.arg(account_ids)::text[]);

-- ── locks (the key numbers match lib/rbac/locks.ts and lib/account-session-lock.ts) ──

-- name: LockRbacGrant :exec
-- RBAC_GRANT: the lock that every Role writer takes.
SELECT pg_advisory_xact_lock(7301003::bigint);

-- ── account reads for the rules ───────────────────────────────────────────────

-- name: LockAccountRow :one
-- Locks the target account row, after the RBAC_GRANT lock (D14). A company list replace takes the same row lock, so
-- the scope check that follows reads a list that no replace is changing (D03).
SELECT id FROM accounts WHERE id = sqlc.arg(id)::text FOR UPDATE;

-- name: GetAccountAccess :one
-- The status and the protection facts of an account: its Role slug, whether its Position is a system one,
-- and the permission keys of its Role (the delegation rule of fetchManageable, S2-F2).
SELECT a.id, a.status, r.slug AS role_slug, r.permissions, p.is_system AS position_is_system
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.id = sqlc.arg(id)::text;

-- name: GetUserPhone :one
-- The phone of the profile for the wa.me number of an account link (UA-BR4). No profile row gives no row.
SELECT phone FROM users WHERE account_id = sqlc.arg(account_id)::text;

-- name: ListAccountCompanyIds :many
-- The companies on the access list of one account, for the activity log rows of a write (activity-log BR-L1):
-- one row per company. It reads every company of the account, not only those in the actor scope.
SELECT company_id FROM account_companies WHERE account_id = sqlc.arg(account_id)::text ORDER BY company_id;

-- name: AccountBelongsToEmployee :one
-- BR13: an account that an employee owns is managed from the employee, not from the User menu.
SELECT EXISTS (SELECT 1 FROM employees WHERE account_id = sqlc.arg(account_id)::text);

-- name: ReadActorAccess :one
-- Spec §8: the actor's access comes from the database, never from the token claims.
SELECT a.status, r.permissions, p.is_system AS position_is_system
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.id = sqlc.arg(id)::text;

-- ── writes ────────────────────────────────────────────────────────────────────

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

-- name: UpdateAccountPassword :execrows
UPDATE accounts SET password = sqlc.arg(password) WHERE id = sqlc.arg(id)::text;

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

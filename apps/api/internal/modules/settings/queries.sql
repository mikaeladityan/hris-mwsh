-- Queries of the settings module (ADR 0036). This part holds master data and lookups (T11); later
-- tasks add the catalog, versions, and changes. A text search is a literal substring match
-- (`strpos`), never a LIKE pattern. Every master data query that reads or writes a company-bound row
-- takes the company scope of the actor (ADR 0035): `scope_all` or the `company_ids` of the access list.
-- A row outside the scope matches nothing, so the service answers 404.

-- Idempotency (S11, AB7) ---------------------------------------------------------------------------

-- name: TakeRequestLock :exec
-- Serializes two requests with the same account and idempotency key until the transaction ends. The
-- first key is a constant namespace, the second the hash of "<account id>:<key>". The lock is per
-- account and key, so no other path waits on it and it joins no wait cycle.
SELECT pg_advisory_xact_lock(@namespace::int, hashtext(@request_key::text));

-- name: LockRequestAccount :exec
-- Takes a key share lock on the account row of the actor before the first insert of the request. The
-- insert into settings_requests needs this same lock for its foreign key. The company access route of
-- rbac locks the account row for update first and inserts into the same table later; both paths now
-- take the account row before the request row, so no wait cycle exists (D14).
SELECT id FROM accounts WHERE id = @account_id FOR KEY SHARE;

-- name: GetSettingsRequest :one
SELECT request_hash, result_type, result_id
FROM settings_requests
WHERE account_id = @account_id AND idempotency_key = @idempotency_key;

-- name: InsertSettingsRequest :exec
INSERT INTO settings_requests (account_id, idempotency_key, request_hash, result_type, result_id)
VALUES (@account_id, @idempotency_key, @request_hash, @result_type, @result_id);

-- Companies ----------------------------------------------------------------------------------------

-- name: ListCompanies :many
SELECT id, code, legal_name, active, created_at, updated_at, updated_by
FROM companies
WHERE (sqlc.arg(scope_all)::boolean OR id = ANY(sqlc.arg(company_ids)::text[]))
  AND (sqlc.narg(active)::boolean IS NULL OR active = sqlc.narg(active)::boolean)
  AND (sqlc.narg(search)::text IS NULL
       OR strpos(lower(legal_name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(code), lower(sqlc.narg(search)::text)) > 0)
ORDER BY code ASC, id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountCompanies :one
SELECT count(*)::int AS total
FROM companies
WHERE (sqlc.arg(scope_all)::boolean OR id = ANY(sqlc.arg(company_ids)::text[]))
  AND (sqlc.narg(active)::boolean IS NULL OR active = sqlc.narg(active)::boolean)
  AND (sqlc.narg(search)::text IS NULL
       OR strpos(lower(legal_name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(code), lower(sqlc.narg(search)::text)) > 0);

-- name: GetCompany :one
-- A company in the scope of the actor, else no row.
SELECT id, code, legal_name, active, created_at, updated_at, updated_by
FROM companies
WHERE id = @id
  AND (sqlc.arg(scope_all)::boolean OR id = ANY(sqlc.arg(company_ids)::text[]));

-- name: InsertCompany :one
INSERT INTO companies (code, legal_name, updated_at, updated_by)
VALUES (@code, @legal_name, now(), @updated_by)
RETURNING id;

-- name: UpdateCompany :execrows
-- An absent field keeps its value. The scope is part of the statement, so a company outside it changes nothing.
UPDATE companies
SET legal_name = COALESCE(sqlc.narg(legal_name)::text, legal_name),
    active = COALESCE(sqlc.narg(active)::boolean, active),
    updated_at = now(),
    updated_by = @updated_by
WHERE id = @id
  AND (sqlc.arg(scope_all)::boolean OR id = ANY(sqlc.arg(company_ids)::text[]));

-- name: DeleteCompany :execrows
-- A company that a location, a version, or an access list uses fails on its RESTRICT foreign key (BR31).
DELETE FROM companies WHERE id = @id;

-- Locations ----------------------------------------------------------------------------------------

-- name: ListLocations :many
SELECT l.id, l.code, l.name, l.time_zone, l.active, l.created_at, l.updated_at, l.updated_by,
       c.id AS company_id, c.code AS company_code, c.legal_name AS company_name,
       t.id AS type_id, t.code AS type_code, t.name AS type_name
FROM locations l
JOIN companies c ON c.id = l.company_id
JOIN reference_list_items t ON t.kind = l.location_type_kind AND t.id = l.location_type_id
WHERE (sqlc.arg(scope_all)::boolean OR l.company_id = ANY(sqlc.arg(company_ids)::text[]))
  AND (sqlc.narg(company_id)::text IS NULL OR l.company_id = sqlc.narg(company_id)::text)
  AND (sqlc.narg(active)::boolean IS NULL OR l.active = sqlc.narg(active)::boolean)
  AND (sqlc.narg(search)::text IS NULL
       OR strpos(lower(l.name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(l.code), lower(sqlc.narg(search)::text)) > 0)
ORDER BY l.code ASC, l.id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountLocations :one
SELECT count(*)::int AS total
FROM locations l
WHERE (sqlc.arg(scope_all)::boolean OR l.company_id = ANY(sqlc.arg(company_ids)::text[]))
  AND (sqlc.narg(company_id)::text IS NULL OR l.company_id = sqlc.narg(company_id)::text)
  AND (sqlc.narg(active)::boolean IS NULL OR l.active = sqlc.narg(active)::boolean)
  AND (sqlc.narg(search)::text IS NULL
       OR strpos(lower(l.name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(l.code), lower(sqlc.narg(search)::text)) > 0);

-- name: GetLocation :one
-- A location of a company in the scope of the actor, else no row.
SELECT l.id, l.code, l.name, l.time_zone, l.active, l.created_at, l.updated_at, l.updated_by,
       c.id AS company_id, c.code AS company_code, c.legal_name AS company_name,
       t.id AS type_id, t.code AS type_code, t.name AS type_name
FROM locations l
JOIN companies c ON c.id = l.company_id
JOIN reference_list_items t ON t.kind = l.location_type_kind AND t.id = l.location_type_id
WHERE l.id = @id
  AND (sqlc.arg(scope_all)::boolean OR l.company_id = ANY(sqlc.arg(company_ids)::text[]));

-- name: InsertLocation :one
INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at, updated_by)
VALUES (@company_id, @code, @name, @location_type_id, @time_zone, now(), @updated_by)
RETURNING id;

-- name: UpdateLocation :execrows
UPDATE locations
SET name = COALESCE(sqlc.narg(name)::text, name),
    location_type_id = COALESCE(sqlc.narg(location_type_id)::text, location_type_id),
    time_zone = COALESCE(sqlc.narg(time_zone)::text, time_zone),
    active = COALESCE(sqlc.narg(active)::boolean, active),
    updated_at = now(),
    updated_by = @updated_by
WHERE id = @id
  AND (sqlc.arg(scope_all)::boolean OR company_id = ANY(sqlc.arg(company_ids)::text[]));

-- name: DeleteLocation :execrows
-- A location that a version uses fails on its RESTRICT foreign key (BR31).
DELETE FROM locations
WHERE id = @id
  AND (sqlc.arg(scope_all)::boolean OR company_id = ANY(sqlc.arg(company_ids)::text[]));

-- Reference lists ----------------------------------------------------------------------------------

-- name: ReferenceKindExists :one
SELECT EXISTS (SELECT 1 FROM reference_list_kinds WHERE kind = @kind) AS found;

-- name: ListReferenceItems :many
SELECT id, kind, code, name, sort_order, active, created_at, updated_at, updated_by
FROM reference_list_items
WHERE kind = @kind
  AND (sqlc.narg(active)::boolean IS NULL OR active = sqlc.narg(active)::boolean)
  AND (sqlc.narg(search)::text IS NULL
       OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(code), lower(sqlc.narg(search)::text)) > 0)
ORDER BY code ASC, id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountReferenceItems :one
SELECT count(*)::int AS total
FROM reference_list_items
WHERE kind = @kind
  AND (sqlc.narg(active)::boolean IS NULL OR active = sqlc.narg(active)::boolean)
  AND (sqlc.narg(search)::text IS NULL
       OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(code), lower(sqlc.narg(search)::text)) > 0);

-- name: GetReferenceItem :one
SELECT id, kind, code, name, sort_order, active, created_at, updated_at, updated_by
FROM reference_list_items
WHERE kind = @kind AND id = @id;

-- name: InsertReferenceItem :one
INSERT INTO reference_list_items (kind, code, name, sort_order, updated_at, updated_by)
VALUES (@kind, @code, @name, @sort_order, now(), @updated_by)
RETURNING id;

-- name: UpdateReferenceItem :execrows
UPDATE reference_list_items
SET name = COALESCE(sqlc.narg(name)::text, name),
    sort_order = COALESCE(sqlc.narg(sort_order)::int, sort_order),
    active = COALESCE(sqlc.narg(active)::boolean, active),
    updated_at = now(),
    updated_by = @updated_by
WHERE kind = @kind AND id = @id;

-- name: DeleteReferenceItem :execrows
-- An item that a location or a version uses fails on its RESTRICT foreign key (BR31).
DELETE FROM reference_list_items WHERE kind = @kind AND id = @id;

-- name: ActiveReferenceItemExists :one
-- The item of a location type or an employee type that a new row may name: it exists in its kind and is active.
SELECT EXISTS (
    SELECT 1 FROM reference_list_items WHERE kind = @kind AND id = @id AND active
) AS found;

-- Data Master import (docs/modules/settings/api.md → Import): one batched read per reference or key kind (D09) ----

-- name: ImportCompaniesByCodes :many
-- The companies of a code list that are in the scope of the actor. A code outside the scope gives no row, so it looks
-- like an unknown code (S05, BR48).
SELECT id, code, legal_name, active
FROM companies
WHERE code = ANY(@codes::text[])
  AND (sqlc.arg(scope_all)::boolean OR id = ANY(sqlc.arg(company_ids)::text[]));

-- name: ImportLocationKeys :many
-- The keys that exist for the companies and codes of the file. The caller matches the pairs.
SELECT company_id, code
FROM locations
WHERE company_id = ANY(@company_ids::text[]) AND code = ANY(@codes::text[]);

-- name: ImportItemsByCodes :many
-- The items of one kind for a code list, with the id and the active flag: the existing keys and the active references.
SELECT id, code, active
FROM reference_list_items
WHERE kind = @kind AND code = ANY(@codes::text[]);

-- Data Master import job: one statement per chunk and table (D09). A new key uses ON CONFLICT DO NOTHING, so a key that
-- another writer made in the meantime returns no row and counts as skipped (BR51). An update keeps a stored value
-- when the cell is empty (BR46), and it never touches a key, the company of a location, or `active` (BR47).

-- name: ImportInsertCompanies :many
INSERT INTO companies (code, legal_name, updated_at, updated_by)
SELECT t.code, t.legal_name, now(), @updated_by::text
FROM (SELECT unnest(@codes::text[]) AS code, unnest(@legal_names::text[]) AS legal_name) AS t
ON CONFLICT (code) DO NOTHING
RETURNING code;

-- name: ImportUpdateCompanies :many
UPDATE companies c
SET legal_name = COALESCE(NULLIF(t.legal_name, ''), c.legal_name), updated_at = now(), updated_by = @updated_by::text
FROM (SELECT unnest(@codes::text[]) AS code, unnest(@legal_names::text[]) AS legal_name) AS t
WHERE c.code = t.code
RETURNING c.code;

-- name: ImportInsertLocations :many
INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at, updated_by)
SELECT t.company_id, t.code, t.name, t.location_type_id, t.time_zone, now(), @updated_by::text
FROM (SELECT unnest(@company_ids::text[]) AS company_id, unnest(@codes::text[]) AS code, unnest(@names::text[]) AS name,
             unnest(@location_type_ids::text[]) AS location_type_id, unnest(@time_zones::text[]) AS time_zone) AS t
ON CONFLICT (company_id, code) DO NOTHING
RETURNING company_id, code;

-- name: ImportUpdateLocations :many
UPDATE locations l
SET name = COALESCE(NULLIF(t.name, ''), l.name),
    location_type_id = COALESCE(NULLIF(t.location_type_id, ''), l.location_type_id),
    time_zone = COALESCE(NULLIF(t.time_zone, ''), l.time_zone),
    updated_at = now(), updated_by = @updated_by::text
FROM (SELECT unnest(@company_ids::text[]) AS company_id, unnest(@codes::text[]) AS code, unnest(@names::text[]) AS name,
             unnest(@location_type_ids::text[]) AS location_type_id, unnest(@time_zones::text[]) AS time_zone) AS t
WHERE l.company_id = t.company_id AND l.code = t.code
RETURNING l.company_id, l.code;

-- name: ImportInsertItems :many
INSERT INTO reference_list_items (kind, code, name, sort_order, updated_at, updated_by)
SELECT @kind::text, t.code, t.name, COALESCE(NULLIF(t.sort_order, '')::int, 0), now(), @updated_by::text
FROM (SELECT unnest(@codes::text[]) AS code, unnest(@names::text[]) AS name, unnest(@sort_orders::text[]) AS sort_order) AS t
ON CONFLICT (kind, code) DO NOTHING
RETURNING code;

-- name: ImportUpdateItems :many
UPDATE reference_list_items i
SET name = COALESCE(NULLIF(t.name, ''), i.name),
    sort_order = COALESCE(NULLIF(t.sort_order, '')::int, i.sort_order),
    updated_at = now(), updated_by = @updated_by::text
FROM (SELECT unnest(@codes::text[]) AS code, unnest(@names::text[]) AS name, unnest(@sort_orders::text[]) AS sort_order) AS t
WHERE i.kind = @kind::text AND i.code = t.code
RETURNING i.code;

-- Lookups (BR32, ADR 0036 decision 8) ----------------------------------------------------------------

-- name: LookupCompanies :many
-- Active companies in the scope of the actor. Only the four lookup fields leave the query.
SELECT id, code, legal_name AS name, active
FROM companies
WHERE active
  AND (sqlc.arg(scope_all)::boolean OR id = ANY(sqlc.arg(company_ids)::text[]))
  AND (sqlc.narg(search)::text IS NULL
       OR strpos(lower(legal_name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(code), lower(sqlc.narg(search)::text)) > 0)
ORDER BY code ASC, id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountLookupCompanies :one
SELECT count(*)::int AS total
FROM companies
WHERE active
  AND (sqlc.arg(scope_all)::boolean OR id = ANY(sqlc.arg(company_ids)::text[]))
  AND (sqlc.narg(search)::text IS NULL
       OR strpos(lower(legal_name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(code), lower(sqlc.narg(search)::text)) > 0);

-- name: LookupLocations :many
SELECT id, code, name, active
FROM locations
WHERE active
  AND (sqlc.arg(scope_all)::boolean OR company_id = ANY(sqlc.arg(company_ids)::text[]))
  AND (sqlc.narg(company_id)::text IS NULL OR company_id = sqlc.narg(company_id)::text)
  AND (sqlc.narg(search)::text IS NULL
       OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(code), lower(sqlc.narg(search)::text)) > 0)
ORDER BY code ASC, id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountLookupLocations :one
SELECT count(*)::int AS total
FROM locations
WHERE active
  AND (sqlc.arg(scope_all)::boolean OR company_id = ANY(sqlc.arg(company_ids)::text[]))
  AND (sqlc.narg(company_id)::text IS NULL OR company_id = sqlc.narg(company_id)::text)
  AND (sqlc.narg(search)::text IS NULL
       OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(code), lower(sqlc.narg(search)::text)) > 0);

-- name: LookupReferenceItems :many
SELECT id, code, name, active
FROM reference_list_items
WHERE kind = @kind AND active
  AND (sqlc.narg(search)::text IS NULL
       OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(code), lower(sqlc.narg(search)::text)) > 0)
ORDER BY sort_order ASC, code ASC, id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountLookupReferenceItems :one
SELECT count(*)::int AS total
FROM reference_list_items
WHERE kind = @kind AND active
  AND (sqlc.narg(search)::text IS NULL
       OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(code), lower(sqlc.narg(search)::text)) > 0);

-- Catalog (BR1, BR2) ---------------------------------------------------------------------------------
-- The catalog is read only here. The catalog sync of cmd/migrate writes it (ADR 0036 §2).

-- name: ListParameters :many
-- `scope_levels` is cast to text[]: pgx cannot scan an array of a custom enum.
SELECT key, owner_module, name, description, value_type, unit, limits, sensitive, scope_levels::text[] AS scope_levels
FROM settings_parameters
WHERE (sqlc.narg(search)::text IS NULL
       OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(key), lower(sqlc.narg(search)::text)) > 0)
  AND (sqlc.narg(owner_module)::text IS NULL OR owner_module = sqlc.narg(owner_module)::text)
  AND (sqlc.narg(sensitive)::boolean IS NULL OR sensitive = sqlc.narg(sensitive)::boolean)
ORDER BY key ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountParameters :one
SELECT count(*)::int AS total
FROM settings_parameters
WHERE (sqlc.narg(search)::text IS NULL
       OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(key), lower(sqlc.narg(search)::text)) > 0)
  AND (sqlc.narg(owner_module)::text IS NULL OR owner_module = sqlc.narg(owner_module)::text)
  AND (sqlc.narg(sensitive)::boolean IS NULL OR sensitive = sqlc.narg(sensitive)::boolean);

-- name: GetParameter :one
SELECT key, owner_module, name, description, value_type, unit, value_schema, limits, sensitive, scope_levels::text[] AS scope_levels
FROM settings_parameters
WHERE key = @key;

-- Business date (BR9, BR11; flow.md → Business dates and time zones) --------------------------------

-- name: MaxLocalToday :one
-- The latest local date over the active locations, each in its own zone. NULL when no location is active:
-- the caller then uses the zone of the environment.
SELECT max((sqlc.arg(now)::timestamptz AT TIME ZONE time_zone)::date)::date AS local_today
FROM locations
WHERE active;

-- Versions (BR8, BR10 to BR12) -----------------------------------------------------------------------

-- name: LockParameterScope :exec
-- D14: the first lock of every writer of a version at one scope. The key joins the parameter key and the
-- scope key. A hash collision only makes two scopes wait for each other; it breaks nothing. It ends with the transaction.
SELECT pg_advisory_xact_lock(@namespace::int, hashtext(@lock_key::text));

-- name: ListVersions :many
-- One query for the version list and for one version by id (`version_id`). `status` is derived from
-- `cancelled_at` and the dates against `today`, the business date (data.md). A version at the company or
-- location scope leaves the list when its company is outside the scope of the actor (BR26).
WITH v AS (
    SELECT ver.id, ver.parameter_key, ver.scope_level, ver.value, ver.effective_from, ver.effective_to,
           ver.created_at, ver.updated_at,
           COALESCE(CASE ver.scope_level
                WHEN 'company' THEN ver.company_id
                WHEN 'location' THEN ver.location_id
                WHEN 'division' THEN ver.division_id
                WHEN 'position' THEN ver.position_id
                WHEN 'employee_type' THEN ver.employee_type_id
                WHEN 'leave_type' THEN ver.leave_type_id
                WHEN 'employee' THEN ver.employee_id
            END, '')::text AS scope_id,
           COALESCE(c.legal_name, l.name, d.name, p.name, e.name, lt.name, emp.full_name, 'Global')::text AS scope_name,
           COALESCE(c.legal_name, lc.legal_name, ec.legal_name, '')::text AS company_name,
           COALESCE(ver.company_id, l.company_id, emp.company_id, '')::text AS row_company_id,
           (CASE
                WHEN ver.cancelled_at IS NOT NULL THEN 'cancelled'
                WHEN ver.effective_from > sqlc.arg(today)::date THEN 'scheduled'
                WHEN ver.effective_to IS NOT NULL AND ver.effective_to <= sqlc.arg(today)::date THEN 'ended'
                ELSE 'effective'
            END)::text AS status,
           COALESCE(h.maker_id, '')::text AS maker_id,
           COALESCE(NULLIF(btrim(mu.first_name || ' ' || COALESCE(mu.last_name, '')), ''), h.maker_email, '')::text AS maker_name,
           -- The open change that targets this version (a correct or a cancel); the unique index allows one per scope.
           COALESCE((SELECT sc.id FROM settings_changes sc
                     WHERE sc.status = 'pending' AND sc.target_type = 'parameter' AND sc.target_version_id = ver.id
                     LIMIT 1), '')::text AS pending_change_id
    FROM settings_parameter_versions ver
    LEFT JOIN companies c ON c.id = ver.company_id
    LEFT JOIN locations l ON l.id = ver.location_id
    LEFT JOIN companies lc ON lc.id = l.company_id
    LEFT JOIN divisions d ON d.id = ver.division_id
    LEFT JOIN positions p ON p.id = ver.position_id
    LEFT JOIN reference_list_items e ON e.kind = ver.employee_type_kind AND e.id = ver.employee_type_id
    LEFT JOIN reference_list_items lt ON lt.kind = ver.leave_type_kind AND lt.id = ver.leave_type_id
    LEFT JOIN employees emp ON emp.id = ver.employee_id
    LEFT JOIN companies ec ON ec.id = emp.company_id
    LEFT JOIN LATERAL (
        SELECT sh.maker_id, sh.maker_email
        FROM settings_history sh
        WHERE sh.version_id = ver.id AND sh.action = 'create'
        ORDER BY sh.created_at ASC, sh.id ASC
        LIMIT 1
    ) h ON true
    LEFT JOIN users mu ON mu.account_id = h.maker_id
    WHERE ver.parameter_key = @parameter_key
      AND (sqlc.narg(version_id)::text IS NULL OR ver.id = sqlc.narg(version_id)::text)
      AND (sqlc.narg(scope_level)::settings_scope_level IS NULL OR ver.scope_level = sqlc.narg(scope_level)::settings_scope_level)
)
SELECT id, parameter_key, scope_level, value, effective_from, effective_to, created_at, updated_at,
       scope_id, scope_name, company_name, status, maker_id, maker_name, pending_change_id, row_company_id
FROM v
WHERE (sqlc.narg(scope_id)::text IS NULL OR scope_id = sqlc.narg(scope_id)::text)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.arg(scope_all)::boolean OR scope_level IN ('global', 'division', 'position', 'employee_type', 'leave_type')
       OR row_company_id = ANY(sqlc.arg(company_ids)::text[]))
ORDER BY effective_from DESC, id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountVersions :one
WITH v AS (
    SELECT ver.scope_level,
           COALESCE(CASE ver.scope_level
                WHEN 'company' THEN ver.company_id
                WHEN 'location' THEN ver.location_id
                WHEN 'division' THEN ver.division_id
                WHEN 'position' THEN ver.position_id
                WHEN 'employee_type' THEN ver.employee_type_id
                WHEN 'leave_type' THEN ver.leave_type_id
                WHEN 'employee' THEN ver.employee_id
            END, '')::text AS scope_id,
           COALESCE(ver.company_id, l.company_id, emp.company_id, '')::text AS row_company_id,
           (CASE
                WHEN ver.cancelled_at IS NOT NULL THEN 'cancelled'
                WHEN ver.effective_from > sqlc.arg(today)::date THEN 'scheduled'
                WHEN ver.effective_to IS NOT NULL AND ver.effective_to <= sqlc.arg(today)::date THEN 'ended'
                ELSE 'effective'
            END)::text AS status
    FROM settings_parameter_versions ver
    LEFT JOIN locations l ON l.id = ver.location_id
    LEFT JOIN employees emp ON emp.id = ver.employee_id
    WHERE ver.parameter_key = @parameter_key
      AND (sqlc.narg(scope_level)::settings_scope_level IS NULL OR ver.scope_level = sqlc.narg(scope_level)::settings_scope_level)
)
SELECT count(*)::int AS total
FROM v
WHERE (sqlc.narg(scope_id)::text IS NULL OR scope_id = sqlc.narg(scope_id)::text)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.arg(scope_all)::boolean OR scope_level IN ('global', 'division', 'position', 'employee_type', 'leave_type')
       OR row_company_id = ANY(sqlc.arg(company_ids)::text[]));

-- name: GetVersionHead :one
-- The facts that a correct or a cancel decides on. `row_company_id` is null for a scope not bound to one company.
SELECT ver.id, ver.scope_level, ver.scope_key, ver.value, ver.effective_from, ver.effective_to,
       (ver.cancelled_at IS NOT NULL)::boolean AS cancelled,
       COALESCE(ver.company_id, l.company_id, emp.company_id, '')::text AS row_company_id,
       COALESCE(CASE ver.scope_level
            WHEN 'company' THEN ver.company_id
            WHEN 'location' THEN ver.location_id
            WHEN 'division' THEN ver.division_id
            WHEN 'position' THEN ver.position_id
            WHEN 'employee_type' THEN ver.employee_type_id
            WHEN 'leave_type' THEN ver.leave_type_id
            WHEN 'employee' THEN ver.employee_id
        END, '')::text AS scope_id
FROM settings_parameter_versions ver
LEFT JOIN locations l ON l.id = ver.location_id
LEFT JOIN employees emp ON emp.id = ver.employee_id
WHERE ver.id = @id AND ver.parameter_key = @parameter_key;

-- name: InsertParameterVersion :one
-- Exactly the column of the level is set; the scope CHECK of the table refuses any other mix.
INSERT INTO settings_parameter_versions (
    parameter_key, scope_level, company_id, location_id, division_id, position_id, employee_type_id, employee_id,
    leave_type_id, value, effective_from, effective_to, updated_at)
VALUES (
    @parameter_key, @scope_level, sqlc.narg(company_id)::text, sqlc.narg(location_id)::text,
    sqlc.narg(division_id)::text, sqlc.narg(position_id)::text, sqlc.narg(employee_type_id)::text,
    sqlc.narg(employee_id)::text, sqlc.narg(leave_type_id)::text,
    @value, @effective_from, NULL, now())
RETURNING id;

-- name: CloseOpenVersion :one
-- BR10: the open-ended version that starts before the new one ends on the new start date. A scope has
-- at most one open-ended live version, because two would overlap (BR8).
UPDATE settings_parameter_versions
SET effective_to = @effective_from, updated_at = now()
WHERE parameter_key = @parameter_key AND scope_key = @scope_key
  AND cancelled_at IS NULL AND effective_to IS NULL AND effective_from < @effective_from
RETURNING id;

-- name: FindPreviousVersion :one
-- The live version at the scope that ends where `boundary` starts: the one that BR10 closed (BR12).
SELECT id, effective_from, effective_to
FROM settings_parameter_versions
WHERE parameter_key = @parameter_key AND scope_key = @scope_key AND id <> @id
  AND cancelled_at IS NULL AND effective_to = @boundary::date
LIMIT 1;

-- name: SetVersionEnd :exec
UPDATE settings_parameter_versions
SET effective_to = sqlc.narg(effective_to)::date, updated_at = now()
WHERE id = @id;

-- name: UpdateVersionBody :exec
UPDATE settings_parameter_versions
SET value = @value, effective_from = @effective_from, updated_at = now()
WHERE id = @id AND cancelled_at IS NULL;

-- name: CancelVersion :exec
UPDATE settings_parameter_versions
SET cancelled_at = now(), updated_at = now()
WHERE id = @id AND cancelled_at IS NULL;

-- name: ListLiveOpenVersions :many
-- Impact preview (BR33): the live open-ended versions at the scope that start before the given date.
SELECT id, value, effective_from, effective_to
FROM settings_parameter_versions
WHERE parameter_key = @parameter_key AND scope_key = @scope_key
  AND cancelled_at IS NULL AND effective_to IS NULL AND effective_from < @effective_from::date
ORDER BY effective_from ASC, id ASC;

-- name: GlobalValueAt :one
-- SP-BR3: the value of a global key on one day: the live version that covers the day. No row means the key has no
-- version on that day, and the caller takes the code default. A cancelled version never applies.
SELECT value
FROM settings_parameter_versions
WHERE parameter_key = @parameter_key AND scope_key = 'global' AND cancelled_at IS NULL
  AND effective_from <= @day::date AND (effective_to IS NULL OR @day::date < effective_to)
ORDER BY effective_from DESC, id DESC
LIMIT 1;

-- name: ListGlobalVersionRanges :many
-- The pair check of the two overtime percent keys: every live global version with its range. A cancelled
-- version never applies. `effective_to` is the exclusive end; null is open-ended.
SELECT id, value, effective_from, effective_to
FROM settings_parameter_versions
WHERE parameter_key = @parameter_key AND scope_key = 'global' AND cancelled_at IS NULL
ORDER BY effective_from ASC, id ASC;

-- Scope targets (BR26) --------------------------------------------------------------------------------

-- name: GetDivisionTarget :one
SELECT id, name FROM divisions WHERE id = @id AND deleted_at IS NULL;

-- name: GetPositionTarget :one
SELECT id, name FROM positions WHERE id = @id;

-- name: ListScopeTargets :many
-- One level per call. Companies and locations follow the company scope of the actor; the other levels
-- are not bound to one company. Divisions that are deleted are left out.
SELECT id, name, company_name
FROM (
    SELECT c.id, c.legal_name AS name, NULL::text AS company_name
    FROM companies c
    WHERE sqlc.arg(level)::text = 'company' AND c.active
      AND (sqlc.arg(scope_all)::boolean OR c.id = ANY(sqlc.arg(company_ids)::text[]))
    UNION ALL
    SELECT l.id, l.name, lc.legal_name
    FROM locations l
    JOIN companies lc ON lc.id = l.company_id
    WHERE sqlc.arg(level)::text = 'location' AND l.active
      AND (sqlc.arg(scope_all)::boolean OR l.company_id = ANY(sqlc.arg(company_ids)::text[]))
    UNION ALL
    SELECT d.id, d.name, NULL::text
    FROM divisions d
    WHERE sqlc.arg(level)::text = 'division' AND d.deleted_at IS NULL
    UNION ALL
    SELECT p.id, p.name, NULL::text
    FROM positions p
    WHERE sqlc.arg(level)::text = 'position'
    UNION ALL
    SELECT i.id, i.name, NULL::text
    FROM reference_list_items i
    WHERE sqlc.arg(level)::text = 'employee_type' AND i.kind = 'employee_type' AND i.active
    UNION ALL
    SELECT i.id, i.name, NULL::text
    FROM reference_list_items i
    WHERE sqlc.arg(level)::text = 'leave_type' AND i.kind = 'leave_type' AND i.active
    UNION ALL
    SELECT emp.id, emp.full_name, ec.legal_name
    FROM employees emp
    JOIN companies ec ON ec.id = emp.company_id
    WHERE sqlc.arg(level)::text = 'employee' AND emp.status <> 'CANCELLED'
      AND (sqlc.arg(scope_all)::boolean OR emp.company_id = ANY(sqlc.arg(company_ids)::text[]))
) t
WHERE (sqlc.narg(search)::text IS NULL OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0)
ORDER BY name ASC, id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountScopeTargets :one
SELECT count(*)::int AS total
FROM (
    SELECT c.id, c.legal_name AS name
    FROM companies c
    WHERE sqlc.arg(level)::text = 'company' AND c.active
      AND (sqlc.arg(scope_all)::boolean OR c.id = ANY(sqlc.arg(company_ids)::text[]))
    UNION ALL
    SELECT l.id, l.name
    FROM locations l
    WHERE sqlc.arg(level)::text = 'location' AND l.active
      AND (sqlc.arg(scope_all)::boolean OR l.company_id = ANY(sqlc.arg(company_ids)::text[]))
    UNION ALL
    SELECT d.id, d.name
    FROM divisions d
    WHERE sqlc.arg(level)::text = 'division' AND d.deleted_at IS NULL
    UNION ALL
    SELECT p.id, p.name
    FROM positions p
    WHERE sqlc.arg(level)::text = 'position'
    UNION ALL
    SELECT i.id, i.name
    FROM reference_list_items i
    WHERE sqlc.arg(level)::text = 'employee_type' AND i.kind = 'employee_type' AND i.active
    UNION ALL
    SELECT i.id, i.name
    FROM reference_list_items i
    WHERE sqlc.arg(level)::text = 'leave_type' AND i.kind = 'leave_type' AND i.active
    UNION ALL
    SELECT emp.id, emp.full_name
    FROM employees emp
    WHERE sqlc.arg(level)::text = 'employee' AND emp.status <> 'CANCELLED'
      AND (sqlc.arg(scope_all)::boolean OR emp.company_id = ANY(sqlc.arg(company_ids)::text[]))
) t
WHERE (sqlc.narg(search)::text IS NULL OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0);

-- name: GetEmployeeTarget :one
-- An employee is bound to its company: outside the company scope of the actor it is not found (BR26).
SELECT id, full_name, company_id
FROM employees
WHERE id = @id AND status <> 'CANCELLED'
  AND (sqlc.arg(scope_all)::boolean OR company_id = ANY(sqlc.arg(company_ids)::text[]));

-- Impact (BR33) ----------------------------------------------------------------------------------------

-- name: CountEmployeesInCompany :one
-- Employees of the company, a CANCELLED one left out (employee BR1).
SELECT count(*)::int AS total
FROM employees
WHERE company_id = @company_id AND status <> 'CANCELLED';

-- name: CountEmployeesAtLocation :one
-- Employees whose effective assignment on the date sits at the location. The effective assignment is
-- the live one with the highest priority, the latest start breaking a tie (placement.GetEffectivePlacement).
SELECT count(*)::int AS total
FROM employees e
WHERE e.status <> 'CANCELLED'
  AND sqlc.arg(location_id)::text = (
      SELECT a.location_id
      FROM employee_assignments a
      WHERE a.employee_id = e.id AND a.cancelled_at IS NULL AND a.period @> sqlc.arg(business_date)::date
      ORDER BY a.priority DESC, lower(a.period) DESC
      LIMIT 1);

-- name: CountEmployeesOfType :one
-- Same rule as CountEmployeesAtLocation, for the employee type of the effective assignment.
SELECT count(*)::int AS total
FROM employees e
WHERE e.status <> 'CANCELLED'
  AND sqlc.arg(employee_type_id)::text = (
      SELECT a.employee_type_id
      FROM employee_assignments a
      WHERE a.employee_id = e.id AND a.cancelled_at IS NULL AND a.period @> sqlc.arg(business_date)::date
      ORDER BY a.priority DESC, lower(a.period) DESC
      LIMIT 1);

-- name: CountAccountsInDivision :one
-- Accounts whose Jabatan sits in the division or in one of its descendants (BR6, Q26).
WITH RECURSIVE tree AS (
    SELECT root.id FROM divisions root WHERE root.id = @division_id
    UNION
    SELECT d.id FROM divisions d JOIN tree t ON d.parent_id = t.id WHERE d.deleted_at IS NULL
)
SELECT count(*)::int AS total
FROM accounts a
JOIN roles r ON r.id = a.role_id
WHERE r.division_id IN (SELECT tree.id FROM tree);

-- name: CountAccountsWithPosition :one
SELECT count(*)::int AS total
FROM accounts a
JOIN roles r ON r.id = a.role_id
WHERE r.position_id = @position_id;

-- History (BR19, BR20) ----------------------------------------------------------------------------------
-- The only statement on `settings_history` besides the insert is the list. The table refuses UPDATE and
-- DELETE by trigger, and no query here names them.

-- name: InsertSettingsHistory :exec
INSERT INTO settings_history (
    change_id, target_type, target_key, version_id, action, scope_level, scope_key, scope_label,
    old_value, new_value, effective_from, effective_to, reason,
    maker_id, maker_email, checker_id, checker_email, actor_email)
VALUES (
    sqlc.narg(change_id)::text, @target_type, @target_key, sqlc.narg(version_id)::text, @action, @scope_level, @scope_key, @scope_label,
    sqlc.narg(old_value)::jsonb, sqlc.narg(new_value)::jsonb, sqlc.narg(effective_from)::date, sqlc.narg(effective_to)::date, @reason,
    @maker_id, @maker_email, sqlc.narg(checker_id)::text, sqlc.narg(checker_email)::text, sqlc.narg(actor_email)::text);

-- name: ListHistory :many
-- A row at the company or location scope leaves the list when its company is outside the scope of the
-- actor. The scope id comes from `scope_key` (`<level>:<id>`); the company of a location by join.
SELECT h.id, h.change_id, h.target_type, h.target_key, h.version_id, h.action, h.scope_level, h.scope_label,
       split_part(h.scope_key, ':', 2)::text AS scope_id,
       COALESCE(c.legal_name, lc.legal_name, hec.legal_name, '')::text AS company_name,
       h.old_value, h.new_value, h.effective_from, h.effective_to, h.reason,
       h.maker_id, h.maker_email,
       COALESCE(NULLIF(btrim(mu.first_name || ' ' || COALESCE(mu.last_name, '')), ''), h.maker_email)::text AS maker_name,
       h.checker_id, h.checker_email,
       COALESCE(NULLIF(btrim(cu.first_name || ' ' || COALESCE(cu.last_name, '')), ''), h.checker_email, '')::text AS checker_name,
       h.created_at
FROM settings_history h
LEFT JOIN companies c ON h.scope_level = 'company' AND c.id = split_part(h.scope_key, ':', 2)
LEFT JOIN locations l ON h.scope_level = 'location' AND l.id = split_part(h.scope_key, ':', 2)
LEFT JOIN companies lc ON lc.id = l.company_id
LEFT JOIN employees he ON h.scope_level = 'employee' AND he.id = split_part(h.scope_key, ':', 2)
LEFT JOIN companies hec ON hec.id = he.company_id
LEFT JOIN users mu ON mu.account_id = h.maker_id
LEFT JOIN users cu ON cu.account_id = h.checker_id
WHERE (sqlc.narg(target_type)::settings_target_type IS NULL OR h.target_type = sqlc.narg(target_type)::settings_target_type)
  AND (sqlc.narg(target_key)::text IS NULL OR h.target_key = sqlc.narg(target_key)::text)
  AND (sqlc.arg(scope_all)::boolean OR h.scope_level IN ('global', 'division', 'position', 'employee_type', 'leave_type')
       OR COALESCE(c.id, l.company_id, he.company_id) = ANY(sqlc.arg(company_ids)::text[]))
ORDER BY h.created_at DESC, h.id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountHistory :one
SELECT count(*)::int AS total
FROM settings_history h
LEFT JOIN companies c ON h.scope_level = 'company' AND c.id = split_part(h.scope_key, ':', 2)
LEFT JOIN locations l ON h.scope_level = 'location' AND l.id = split_part(h.scope_key, ':', 2)
LEFT JOIN employees he ON h.scope_level = 'employee' AND he.id = split_part(h.scope_key, ':', 2)
WHERE (sqlc.narg(target_type)::settings_target_type IS NULL OR h.target_type = sqlc.narg(target_type)::settings_target_type)
  AND (sqlc.narg(target_key)::text IS NULL OR h.target_key = sqlc.narg(target_key)::text)
  AND (sqlc.arg(scope_all)::boolean OR h.scope_level IN ('global', 'division', 'position', 'employee_type', 'leave_type')
       OR COALESCE(c.id, l.company_id, he.company_id) = ANY(sqlc.arg(company_ids)::text[]));

-- Workflows (BR21, BR22) ---------------------------------------------------------------------------------

-- name: GetWorkflowProcess :one
SELECT key, name, approver_permissions, conditions, allows_atasan FROM workflow_processes WHERE key = @key;

-- name: GetEffectiveWorkflowVersion :one
-- BR22: the version of the change's company that is effective on the date, else the all-companies version.
SELECT id, company_id
FROM workflow_versions
WHERE process_key = @process_key AND cancelled_at IS NULL
  AND effective_from <= @on_date::date AND (effective_to IS NULL OR effective_to > @on_date::date)
  AND (company_id IS NULL OR company_id = sqlc.narg(company_id)::text)
ORDER BY (company_id IS NULL) ASC
LIMIT 1;

-- name: ListWorkflowSteps :many
SELECT step_order, approver_kind, approver_permission, escalation_permission, condition, time_limit_hours
FROM workflow_steps
WHERE version_id = @version_id
ORDER BY step_order ASC;

-- name: ListWorkflowProcesses :many
-- `current_*` is the all-companies version that is effective on `today`.
SELECT wp.key, wp.name,
       COALESCE(cv.id, '')::text AS current_version_id,
       cv.effective_from AS current_from,
       COALESCE(cv.step_count, 0)::int AS current_step_count,
       EXISTS (SELECT 1 FROM settings_changes sc
               WHERE sc.target_type = 'workflow' AND sc.target_key = wp.key AND sc.status = 'pending') AS has_pending_change
FROM workflow_processes wp
LEFT JOIN LATERAL (
    SELECT v.id, v.effective_from, (SELECT count(*) FROM workflow_steps s WHERE s.version_id = v.id) AS step_count
    FROM workflow_versions v
    WHERE v.process_key = wp.key AND v.company_id IS NULL AND v.cancelled_at IS NULL
      AND v.effective_from <= sqlc.arg(today)::date AND (v.effective_to IS NULL OR v.effective_to > sqlc.arg(today)::date)
    ORDER BY v.effective_from DESC
    LIMIT 1
) cv ON true
WHERE (sqlc.narg(search)::text IS NULL
       OR strpos(lower(wp.name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(wp.key), lower(sqlc.narg(search)::text)) > 0)
  AND (sqlc.narg(process_key)::text IS NULL OR wp.key = sqlc.narg(process_key)::text)
ORDER BY wp.key ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountWorkflowProcesses :one
SELECT count(*)::int AS total
FROM workflow_processes wp
WHERE (sqlc.narg(search)::text IS NULL
       OR strpos(lower(wp.name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(wp.key), lower(sqlc.narg(search)::text)) > 0);

-- name: ListWorkflowVersions :many
-- One query for the list and for one version by id. A version of a company outside the scope of the actor
-- leaves the list (BR26); an all-companies version stays.
WITH v AS (
    SELECT ver.id, ver.process_key, COALESCE(ver.company_id, '')::text AS company_id,
           COALESCE(c.code, '')::text AS company_code, COALESCE(c.legal_name, '')::text AS company_name,
           ver.effective_from, ver.effective_to,
           (CASE
                WHEN ver.cancelled_at IS NOT NULL THEN 'cancelled'
                WHEN ver.effective_from > sqlc.arg(today)::date THEN 'scheduled'
                WHEN ver.effective_to IS NOT NULL AND ver.effective_to <= sqlc.arg(today)::date THEN 'ended'
                ELSE 'effective'
            END)::text AS status,
           COALESCE(h.maker_id, '')::text AS maker_id,
           COALESCE(NULLIF(btrim(mu.first_name || ' ' || COALESCE(mu.last_name, '')), ''), h.maker_email, '')::text AS maker_name
    FROM workflow_versions ver
    LEFT JOIN companies c ON c.id = ver.company_id
    LEFT JOIN LATERAL (
        SELECT sh.maker_id, sh.maker_email
        FROM settings_history sh
        WHERE sh.version_id = ver.id AND sh.target_type = 'workflow' AND sh.action = 'create'
        ORDER BY sh.created_at ASC, sh.id ASC
        LIMIT 1
    ) h ON true
    LEFT JOIN users mu ON mu.account_id = h.maker_id
    WHERE ver.process_key = @process_key
      AND (sqlc.narg(version_id)::text IS NULL OR ver.id = sqlc.narg(version_id)::text)
      AND (sqlc.narg(company_id)::text IS NULL OR ver.company_id = sqlc.narg(company_id)::text)
      AND (sqlc.arg(scope_all)::boolean OR ver.company_id IS NULL OR ver.company_id = ANY(sqlc.arg(company_ids)::text[]))
)
SELECT id, process_key, company_id, company_code, company_name, effective_from, effective_to, status, maker_id, maker_name
FROM v
ORDER BY effective_from DESC, id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountWorkflowVersions :one
SELECT count(*)::int AS total
FROM workflow_versions ver
WHERE ver.process_key = @process_key
  AND (sqlc.narg(company_id)::text IS NULL OR ver.company_id = sqlc.narg(company_id)::text)
  AND (sqlc.arg(scope_all)::boolean OR ver.company_id IS NULL OR ver.company_id = ANY(sqlc.arg(company_ids)::text[]));

-- name: InsertWorkflowVersion :one
INSERT INTO workflow_versions (process_key, company_id, effective_from, updated_at)
VALUES (@process_key, sqlc.narg(company_id)::text, @effective_from, now())
RETURNING id;

-- name: InsertWorkflowStep :exec
INSERT INTO workflow_steps (version_id, step_order, approver_kind, approver_permission, escalation_permission, condition, time_limit_hours)
VALUES (@version_id, @step_order, @approver_kind, sqlc.narg(approver_permission)::text, @escalation_permission, sqlc.narg(condition)::text, @time_limit_hours);

-- name: CloseOpenWorkflowVersion :exec
-- The open-ended live version of the same company key ends on the new start date (as BR10 does for a value).
UPDATE workflow_versions
SET effective_to = @effective_from, updated_at = now()
WHERE process_key = @process_key AND company_key = @company_key
  AND cancelled_at IS NULL AND effective_to IS NULL AND effective_from < @effective_from;

-- name: GetEffectiveWorkflowSteps :many
-- The steps of the live version of one company key that is effective on `on_date` (the "before" of a workflow change).
SELECT s.step_order, s.approver_kind, s.approver_permission, s.escalation_permission, s.condition, s.time_limit_hours
FROM workflow_versions v
JOIN workflow_steps s ON s.version_id = v.id
WHERE v.process_key = @process_key AND v.company_key = @company_key AND v.cancelled_at IS NULL
  AND v.effective_from <= @on_date::date AND (v.effective_to IS NULL OR v.effective_to > @on_date::date)
ORDER BY s.step_order ASC;

-- Templates (BR24, BR25) ---------------------------------------------------------------------------------

-- name: GetTemplate :one
SELECT key, name, kind, allowed_placeholders FROM templates WHERE key = @key;

-- name: ListTemplates :many
-- `current_*` is the version that is effective on `today`.
SELECT t.key, t.name, t.kind,
       COALESCE(cv.id, '')::text AS current_version_id,
       cv.effective_from AS current_from,
       EXISTS (SELECT 1 FROM settings_changes sc
               WHERE sc.target_type = 'template' AND sc.target_key = t.key AND sc.status = 'pending') AS has_pending_change
FROM templates t
LEFT JOIN LATERAL (
    SELECT v.id, v.effective_from
    FROM template_versions v
    WHERE v.template_key = t.key AND v.cancelled_at IS NULL
      AND v.effective_from <= sqlc.arg(today)::date AND (v.effective_to IS NULL OR v.effective_to > sqlc.arg(today)::date)
    ORDER BY v.effective_from DESC
    LIMIT 1
) cv ON true
WHERE (sqlc.narg(search)::text IS NULL
       OR strpos(lower(t.name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(t.key), lower(sqlc.narg(search)::text)) > 0)
  AND (sqlc.narg(kind)::template_kind IS NULL OR t.kind = sqlc.narg(kind)::template_kind)
  AND (sqlc.narg(template_key)::text IS NULL OR t.key = sqlc.narg(template_key)::text)
ORDER BY t.key ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountTemplates :one
SELECT count(*)::int AS total
FROM templates t
WHERE (sqlc.narg(search)::text IS NULL
       OR strpos(lower(t.name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(t.key), lower(sqlc.narg(search)::text)) > 0)
  AND (sqlc.narg(kind)::template_kind IS NULL OR t.kind = sqlc.narg(kind)::template_kind);

-- name: ListTemplateVersions :many
SELECT ver.id, ver.template_key, ver.title, ver.body, ver.effective_from, ver.effective_to,
       (CASE
            WHEN ver.cancelled_at IS NOT NULL THEN 'cancelled'
            WHEN ver.effective_from > sqlc.arg(today)::date THEN 'scheduled'
            WHEN ver.effective_to IS NOT NULL AND ver.effective_to <= sqlc.arg(today)::date THEN 'ended'
            ELSE 'effective'
        END)::text AS status,
       COALESCE(h.maker_id, '')::text AS maker_id,
       COALESCE(NULLIF(btrim(mu.first_name || ' ' || COALESCE(mu.last_name, '')), ''), h.maker_email, '')::text AS maker_name
FROM template_versions ver
LEFT JOIN LATERAL (
    SELECT sh.maker_id, sh.maker_email
    FROM settings_history sh
    WHERE sh.version_id = ver.id AND sh.target_type = 'template' AND sh.action = 'create'
    ORDER BY sh.created_at ASC, sh.id ASC
    LIMIT 1
) h ON true
LEFT JOIN users mu ON mu.account_id = h.maker_id
WHERE ver.template_key = @template_key
ORDER BY ver.effective_from DESC, ver.id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountTemplateVersions :one
SELECT count(*)::int AS total FROM template_versions WHERE template_key = @template_key;

-- name: CloseOpenTemplateVersion :exec
-- The open-ended live version ends on the new start date (as BR10 does for a value).
UPDATE template_versions
SET effective_to = @effective_from, updated_at = now()
WHERE template_key = @template_key
  AND cancelled_at IS NULL AND effective_to IS NULL AND effective_from < @effective_from;

-- name: InsertTemplateVersion :one
INSERT INTO template_versions (template_key, title, body, effective_from, updated_at)
VALUES (@template_key, @title, @body, @effective_from, now())
RETURNING id;

-- Pending changes (BR14 to BR18, BR25) -------------------------------------------------------------------

-- name: InsertChange :one
INSERT INTO settings_changes (
    target_type, target_key, target_version_id, action, scope_level,
    company_id, location_id, division_id, position_id, employee_type_id, employee_id, leave_type_id,
    effective_from, workflow_version_id, current_step, payload, impact, reason, maker_id, updated_at)
VALUES (
    @target_type, @target_key, sqlc.narg(target_version_id)::text, @action, @scope_level,
    sqlc.narg(company_id)::text, sqlc.narg(location_id)::text, sqlc.narg(division_id)::text,
    sqlc.narg(position_id)::text, sqlc.narg(employee_type_id)::text, sqlc.narg(employee_id)::text,
    sqlc.narg(leave_type_id)::text,
    @effective_from, @workflow_version_id, @current_step, @payload, @impact, @reason, @maker_id, now())
RETURNING id;

-- name: InsertChangeStep :exec
INSERT INTO settings_change_steps (
    change_id, step_order, approver_permission, escalation_permission, condition, time_limit_hours,
    status, maker_id, due_at, updated_at)
VALUES (
    @change_id, @step_order, @approver_permission, @escalation_permission, sqlc.narg(condition)::text, @time_limit_hours,
    @status, @maker_id, sqlc.narg(due_at)::timestamptz, now());

-- name: ListChanges :many
-- One query for the worklist and for one change by id. A change at the company or location scope of a
-- company outside the scope of the actor leaves the list (BR26, AC46). `status_group` is `pending` or
-- `decided`. `assigned_to_me` keeps the changes whose current step the actor may decide.
WITH ch AS (
    SELECT c.id, c.target_type, c.target_key, c.target_version_id, c.action, c.status, c.scope_level,
           c.effective_from, c.workflow_version_id, c.current_step, c.payload, c.impact, c.reason,
           c.maker_id, ma.email AS maker_email, c.submitted_at, c.decided_at,
           COALESCE(c.company_id, l.company_id, emp.company_id, '')::text AS row_company_id,
           COALESCE(CASE c.scope_level
                WHEN 'company' THEN c.company_id
                WHEN 'location' THEN c.location_id
                WHEN 'division' THEN c.division_id
                WHEN 'position' THEN c.position_id
                WHEN 'employee_type' THEN c.employee_type_id
                WHEN 'leave_type' THEN c.leave_type_id
                WHEN 'employee' THEN c.employee_id
            END, '')::text AS scope_id,
           COALESCE(co.legal_name, l.name, d.name, p.name, e.name, lt.name, emp.full_name, 'Global')::text AS scope_name,
           COALESCE(co.legal_name, lc.legal_name, ec.legal_name, '')::text AS company_name,
           COALESCE(sp.name, wp.name, t.name, c.target_key)::text AS target_name,
           COALESCE(NULLIF(btrim(mu.first_name || ' ' || COALESCE(mu.last_name, '')), ''), ma.email)::text AS maker_name,
           (SELECT count(*)::int FROM settings_change_steps s WHERE s.change_id = c.id AND s.status <> 'skipped') AS step_count,
           cs.due_at AS step_due_at,
           (c.status = 'pending' AND cs.status = 'waiting' AND c.maker_id <> sqlc.arg(user_id)::text
            AND (sqlc.arg(is_system)::boolean
                 OR cs.approver_permission = ANY(sqlc.arg(perms)::text[])
                 OR (cs.escalated_at IS NOT NULL AND cs.escalation_permission = ANY(sqlc.arg(perms)::text[])))
            AND (COALESCE(c.company_id, l.company_id, emp.company_id) IS NOT NULL OR sqlc.arg(scope_all)::boolean))::boolean AS assigned
    FROM settings_changes c
    JOIN accounts ma ON ma.id = c.maker_id
    LEFT JOIN users mu ON mu.account_id = c.maker_id
    LEFT JOIN companies co ON co.id = c.company_id
    LEFT JOIN locations l ON l.id = c.location_id
    LEFT JOIN companies lc ON lc.id = l.company_id
    LEFT JOIN divisions d ON d.id = c.division_id
    LEFT JOIN positions p ON p.id = c.position_id
    LEFT JOIN reference_list_items e ON e.kind = c.employee_type_kind AND e.id = c.employee_type_id
    LEFT JOIN reference_list_items lt ON lt.kind = c.leave_type_kind AND lt.id = c.leave_type_id
    LEFT JOIN employees emp ON emp.id = c.employee_id
    LEFT JOIN companies ec ON ec.id = emp.company_id
    LEFT JOIN settings_parameters sp ON c.target_type = 'parameter' AND sp.key = c.target_key
    LEFT JOIN workflow_processes wp ON c.target_type = 'workflow' AND wp.key = c.target_key
    LEFT JOIN templates t ON c.target_type = 'template' AND t.key = c.target_key
    LEFT JOIN settings_change_steps cs ON cs.change_id = c.id AND cs.step_order = c.current_step
    WHERE (sqlc.narg(change_id)::text IS NULL OR c.id = sqlc.narg(change_id)::text)
)
SELECT id, target_type, target_key, target_version_id, action, status, scope_level, effective_from,
       workflow_version_id, current_step, payload, impact, reason, maker_id, maker_email, submitted_at, decided_at,
       row_company_id, scope_id, scope_name, company_name, target_name, maker_name, step_count, step_due_at, assigned
FROM ch
WHERE (sqlc.narg(status_group)::text IS NULL
       OR (sqlc.narg(status_group)::text = 'pending' AND status = 'pending')
       OR (sqlc.narg(status_group)::text = 'decided' AND status <> 'pending'))
  AND (sqlc.narg(made_by_me)::boolean IS NOT TRUE OR maker_id = sqlc.arg(user_id)::text)
  AND (sqlc.narg(assigned_to_me)::boolean IS NOT TRUE OR assigned)
  AND (sqlc.arg(scope_all)::boolean OR row_company_id = '' OR row_company_id = ANY(sqlc.arg(company_ids)::text[]))
ORDER BY submitted_at DESC, id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountChanges :one
WITH ch AS (
    SELECT c.id, c.status, c.maker_id,
           COALESCE(c.company_id, l.company_id, emp.company_id, '')::text AS row_company_id,
           (c.status = 'pending' AND cs.status = 'waiting' AND c.maker_id <> sqlc.arg(user_id)::text
            AND (sqlc.arg(is_system)::boolean
                 OR cs.approver_permission = ANY(sqlc.arg(perms)::text[])
                 OR (cs.escalated_at IS NOT NULL AND cs.escalation_permission = ANY(sqlc.arg(perms)::text[])))
            AND (COALESCE(c.company_id, l.company_id, emp.company_id) IS NOT NULL OR sqlc.arg(scope_all)::boolean))::boolean AS assigned
    FROM settings_changes c
    LEFT JOIN locations l ON l.id = c.location_id
    LEFT JOIN employees emp ON emp.id = c.employee_id
    LEFT JOIN settings_change_steps cs ON cs.change_id = c.id AND cs.step_order = c.current_step
)
SELECT count(*)::int AS total
FROM ch
WHERE (sqlc.narg(status_group)::text IS NULL
       OR (sqlc.narg(status_group)::text = 'pending' AND status = 'pending')
       OR (sqlc.narg(status_group)::text = 'decided' AND status <> 'pending'))
  AND (sqlc.narg(made_by_me)::boolean IS NOT TRUE OR maker_id = sqlc.arg(user_id)::text)
  AND (sqlc.narg(assigned_to_me)::boolean IS NOT TRUE OR assigned)
  AND (sqlc.arg(scope_all)::boolean OR row_company_id = '' OR row_company_id = ANY(sqlc.arg(company_ids)::text[]));

-- name: ListChangeSteps :many
SELECT s.step_order, s.approver_permission, s.escalation_permission, s.condition, s.time_limit_hours, s.status,
       s.decided_by, s.decided_at, s.note, s.due_at, s.escalated_at,
       COALESCE(NULLIF(btrim(du.first_name || ' ' || COALESCE(du.last_name, '')), ''), da.email, '')::text AS decided_by_name
FROM settings_change_steps s
LEFT JOIN accounts da ON da.id = s.decided_by
LEFT JOIN users du ON du.account_id = s.decided_by
WHERE s.change_id = @change_id
ORDER BY s.step_order ASC;

-- name: DecideChangeStep :execrows
-- BR17, D12: one conditional UPDATE decides a step once. 0 rows means another decision won.
UPDATE settings_change_steps
SET status = @status, decided_by = @decided_by, decided_at = now(), note = sqlc.narg(note)::text, updated_at = now()
WHERE change_id = @change_id AND step_order = @step_order AND status = 'waiting';

-- name: FinishChange :execrows
UPDATE settings_changes
SET status = @status, decided_at = now(), updated_at = now()
WHERE id = @id AND status = 'pending';

-- name: AdvanceChange :execrows
UPDATE settings_changes
SET current_step = @current_step, updated_at = now()
WHERE id = @id AND status = 'pending';

-- name: StartChangeStep :one
-- The time limit of the step starts now (`now` is the service clock).
UPDATE settings_change_steps
SET due_at = sqlc.arg(now)::timestamptz + time_limit_hours * interval '1 hour', updated_at = now()
WHERE change_id = @change_id AND step_order = @step_order AND status = 'waiting'
RETURNING due_at;

-- name: EscalateChangeStep :execrows
-- BR23, J03: one conditional UPDATE marks the escalation once. 0 rows means the step was decided, the
-- change is not pending, the step is not the current one, or an earlier run already escalated it.
-- The CTE locks the change row (FOR SHARE), so an expiry or a decision that is in flight finishes first
-- and the status is read again after it (D12): no notice follows an expired change.
WITH pending AS (
    SELECT id, current_step FROM settings_changes
    WHERE id = @change_id AND status = 'pending'
    FOR SHARE
)
UPDATE settings_change_steps cs
SET escalated_at = now(), updated_at = now()
FROM pending c
WHERE c.id = cs.change_id AND cs.step_order = @step_order
  AND c.current_step = cs.step_order
  AND cs.status = 'waiting' AND cs.escalated_at IS NULL;

-- name: GetChangeNotice :one
-- What a job notification needs: the maker, the target name, and the company of the change scope.
SELECT c.maker_id,
       COALESCE(sp.name, wp.name, t.name, c.target_key)::text AS target_name,
       COALESCE(c.company_id, l.company_id, '')::text AS company_id
FROM settings_changes c
LEFT JOIN locations l ON l.id = c.location_id
LEFT JOIN settings_parameters sp ON c.target_type = 'parameter' AND sp.key = c.target_key
LEFT JOIN workflow_processes wp ON c.target_type = 'workflow' AND wp.key = c.target_key
LEFT JOIN templates t ON c.target_type = 'template' AND t.key = c.target_key
WHERE c.id = @id;

-- name: GetChangeStepEscalation :one
SELECT escalation_permission FROM settings_change_steps WHERE change_id = @change_id AND step_order = @step_order;

-- name: ExpireBegunChanges :many
-- BR18: one UPDATE expires up to 500 pending changes whose start date began at an active location.
-- A change that a decide call or a reject finished first is no longer pending, so it is skipped (D12).
WITH due AS (
    SELECT id FROM settings_changes
    WHERE status = 'pending' AND effective_from <= @today::date
    ORDER BY submitted_at ASC, id ASC
    LIMIT 500
    FOR UPDATE SKIP LOCKED
)
UPDATE settings_changes c
SET status = 'expired', decided_at = now(), updated_at = now()
FROM due
WHERE c.id = due.id AND c.status = 'pending'
RETURNING c.id, c.maker_id,
          COALESCE((SELECT sp.name FROM settings_parameters sp WHERE c.target_type = 'parameter' AND sp.key = c.target_key),
                   (SELECT wp.name FROM workflow_processes wp WHERE c.target_type = 'workflow' AND wp.key = c.target_key),
                   (SELECT t.name FROM templates t WHERE c.target_type = 'template' AND t.key = c.target_key),
                   c.target_key)::text AS target_name;

-- name: ListStepHolders :many
-- The active accounts that may decide a step: they hold the key and have the company in scope. With no
-- company the change is at a scope not bound to one company, so they also need `company:access:all`.
SELECT a.id
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.status = 'ACTIVE' AND a.id <> sqlc.arg(exclude_id)::text
  AND (p.is_system OR sqlc.arg(permission)::text = ANY(r.permissions))
  AND (p.is_system OR sqlc.arg(all_key)::text = ANY(r.permissions)
       OR (sqlc.narg(company_id)::text IS NOT NULL
           AND EXISTS (SELECT 1 FROM account_companies ac
                       WHERE ac.account_id = a.id AND ac.company_id = sqlc.narg(company_id)::text)))
ORDER BY a.id ASC;

-- name: GetAccountPassword :one
SELECT password FROM accounts WHERE id = @id;

-- name: GetAccountName :one
SELECT COALESCE(NULLIF(btrim(u.first_name || ' ' || COALESCE(u.last_name, '')), ''), a.email)::text AS name
FROM accounts a
LEFT JOIN users u ON u.account_id = a.id
WHERE a.id = @id;

-- name: InsertNotificationBatch :exec
-- BR25, D09: one statement writes one unread notification for each position of the four arrays. The
-- arrays have the same length. An empty link is stored as no link. It runs in the caller's transaction.
INSERT INTO notifications (id, slug, account_id, title, message, link)
SELECT gen_random_uuid()::text, gen_random_uuid()::text,
       (sqlc.arg(account_ids)::text[])[i], (sqlc.arg(titles)::text[])[i], (sqlc.arg(messages)::text[])[i],
       NULLIF((sqlc.arg(links)::text[])[i], '')
FROM generate_series(1, cardinality(sqlc.arg(account_ids)::text[])) AS i;

-- name: GetEffectiveTemplateVersion :one
SELECT title, body
FROM template_versions
WHERE template_key = @template_key AND cancelled_at IS NULL
  AND effective_from <= @on_date::date AND (effective_to IS NULL OR effective_to > @on_date::date)
LIMIT 1;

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
            END, '')::text AS scope_id,
           COALESCE(c.legal_name, l.name, d.name, p.name, e.name, 'Global')::text AS scope_name,
           COALESCE(c.legal_name, lc.legal_name, '')::text AS company_name,
           COALESCE(ver.company_id, l.company_id, '')::text AS row_company_id,
           (CASE
                WHEN ver.cancelled_at IS NOT NULL THEN 'cancelled'
                WHEN ver.effective_from > sqlc.arg(today)::date THEN 'scheduled'
                WHEN ver.effective_to IS NOT NULL AND ver.effective_to <= sqlc.arg(today)::date THEN 'ended'
                ELSE 'effective'
            END)::text AS status,
           COALESCE(h.maker_id, '')::text AS maker_id,
           COALESCE(NULLIF(btrim(mu.first_name || ' ' || COALESCE(mu.last_name, '')), ''), h.maker_email, '')::text AS maker_name
    FROM settings_parameter_versions ver
    LEFT JOIN companies c ON c.id = ver.company_id
    LEFT JOIN locations l ON l.id = ver.location_id
    LEFT JOIN companies lc ON lc.id = l.company_id
    LEFT JOIN divisions d ON d.id = ver.division_id
    LEFT JOIN positions p ON p.id = ver.position_id
    LEFT JOIN reference_list_items e ON e.kind = ver.employee_type_kind AND e.id = ver.employee_type_id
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
       scope_id, scope_name, company_name, status, maker_id, maker_name
FROM v
WHERE (sqlc.narg(scope_id)::text IS NULL OR scope_id = sqlc.narg(scope_id)::text)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.arg(scope_all)::boolean OR scope_level NOT IN ('company', 'location')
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
            END, '')::text AS scope_id,
           COALESCE(ver.company_id, l.company_id, '')::text AS row_company_id,
           (CASE
                WHEN ver.cancelled_at IS NOT NULL THEN 'cancelled'
                WHEN ver.effective_from > sqlc.arg(today)::date THEN 'scheduled'
                WHEN ver.effective_to IS NOT NULL AND ver.effective_to <= sqlc.arg(today)::date THEN 'ended'
                ELSE 'effective'
            END)::text AS status
    FROM settings_parameter_versions ver
    LEFT JOIN locations l ON l.id = ver.location_id
    WHERE ver.parameter_key = @parameter_key
      AND (sqlc.narg(scope_level)::settings_scope_level IS NULL OR ver.scope_level = sqlc.narg(scope_level)::settings_scope_level)
)
SELECT count(*)::int AS total
FROM v
WHERE (sqlc.narg(scope_id)::text IS NULL OR scope_id = sqlc.narg(scope_id)::text)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.arg(scope_all)::boolean OR scope_level NOT IN ('company', 'location')
       OR row_company_id = ANY(sqlc.arg(company_ids)::text[]));

-- name: GetVersionHead :one
-- The facts that a correct or a cancel decides on. `row_company_id` is null for a scope not bound to one company.
SELECT ver.id, ver.scope_level, ver.scope_key, ver.value, ver.effective_from, ver.effective_to,
       (ver.cancelled_at IS NOT NULL)::boolean AS cancelled,
       COALESCE(ver.company_id, l.company_id, '')::text AS row_company_id,
       COALESCE(CASE ver.scope_level
            WHEN 'company' THEN ver.company_id
            WHEN 'location' THEN ver.location_id
            WHEN 'division' THEN ver.division_id
            WHEN 'position' THEN ver.position_id
            WHEN 'employee_type' THEN ver.employee_type_id
        END, '')::text AS scope_id
FROM settings_parameter_versions ver
LEFT JOIN locations l ON l.id = ver.location_id
WHERE ver.id = @id AND ver.parameter_key = @parameter_key;

-- name: InsertParameterVersion :one
-- Exactly the column of the level is set; the scope CHECK of the table refuses any other mix.
INSERT INTO settings_parameter_versions (
    parameter_key, scope_level, company_id, location_id, division_id, position_id, employee_type_id,
    value, effective_from, effective_to, updated_at)
VALUES (
    @parameter_key, @scope_level, sqlc.narg(company_id)::text, sqlc.narg(location_id)::text,
    sqlc.narg(division_id)::text, sqlc.narg(position_id)::text, sqlc.narg(employee_type_id)::text,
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
) t
WHERE (sqlc.narg(search)::text IS NULL OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0);

-- Impact (BR33) ----------------------------------------------------------------------------------------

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
       COALESCE(c.legal_name, lc.legal_name, '')::text AS company_name,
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
LEFT JOIN users mu ON mu.account_id = h.maker_id
LEFT JOIN users cu ON cu.account_id = h.checker_id
WHERE (sqlc.narg(target_type)::settings_target_type IS NULL OR h.target_type = sqlc.narg(target_type)::settings_target_type)
  AND (sqlc.narg(target_key)::text IS NULL OR h.target_key = sqlc.narg(target_key)::text)
  AND (sqlc.arg(scope_all)::boolean OR h.scope_level NOT IN ('company', 'location')
       OR COALESCE(c.id, l.company_id) = ANY(sqlc.arg(company_ids)::text[]))
ORDER BY h.created_at DESC, h.id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountHistory :one
SELECT count(*)::int AS total
FROM settings_history h
LEFT JOIN companies c ON h.scope_level = 'company' AND c.id = split_part(h.scope_key, ':', 2)
LEFT JOIN locations l ON h.scope_level = 'location' AND l.id = split_part(h.scope_key, ':', 2)
WHERE (sqlc.narg(target_type)::settings_target_type IS NULL OR h.target_type = sqlc.narg(target_type)::settings_target_type)
  AND (sqlc.narg(target_key)::text IS NULL OR h.target_key = sqlc.narg(target_key)::text)
  AND (sqlc.arg(scope_all)::boolean OR h.scope_level NOT IN ('company', 'location')
       OR COALESCE(c.id, l.company_id) = ANY(sqlc.arg(company_ids)::text[]));

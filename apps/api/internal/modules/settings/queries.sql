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

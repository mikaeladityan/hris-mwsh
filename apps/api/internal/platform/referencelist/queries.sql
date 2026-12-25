-- Queries of the shared reference list item writer (plan T20, settings delta-time-off §3). The caller passes the
-- DBTX, so every query runs in the caller's transaction. Every statement names the pair (kind, id): an id of
-- another kind never matches (composite key, as the composite FKs of the tables that point at this one).

-- name: InsertItem :one
-- ON CONFLICT DO NOTHING keeps a duplicate code from aborting the caller's transaction (D03): no row means the
-- code is taken in this kind.
INSERT INTO reference_list_items (kind, code, name, sort_order, updated_at, updated_by)
VALUES (sqlc.arg(kind)::text, sqlc.arg(code)::text, sqlc.arg(name)::text, sqlc.arg(sort_order)::int, now(), sqlc.narg(updated_by)::text)
ON CONFLICT (kind, code) DO NOTHING
RETURNING id, kind, code, name, sort_order, active, created_at, updated_at, updated_by;

-- name: UpdateItem :one
-- The code never changes. A NULL argument keeps the stored value. One atomic statement, no read first.
UPDATE reference_list_items
SET name = COALESCE(sqlc.narg(name)::text, name),
    sort_order = COALESCE(sqlc.narg(sort_order)::int, sort_order),
    updated_at = now(),
    updated_by = sqlc.narg(updated_by)::text
WHERE kind = sqlc.arg(kind)::text AND id = sqlc.arg(id)::text
RETURNING id, kind, code, name, sort_order, active, created_at, updated_at, updated_by;

-- name: SetItemActive :one
UPDATE reference_list_items
SET active = sqlc.arg(active)::boolean,
    updated_at = now(),
    updated_by = sqlc.narg(updated_by)::text
WHERE kind = sqlc.arg(kind)::text AND id = sqlc.arg(id)::text
RETURNING id, kind, code, name, sort_order, active, created_at, updated_at, updated_by;

-- name: ListActivityLogs :many
-- The all-companies reader. Newest first. The order ends with the unique id, so a page boundary never repeats or
-- skips a row with an equal created_at (BR7). The filters are optional: a NULL parameter turns its filter off.
-- The page is cut first and the company code is joined after, so the plan of the page query does not change (D02).
SELECT p.id, p.email, p.activity, p.description, p.created_at, c.code AS company_code
FROM (
    SELECT id, email, activity, description, created_at, company_id
    FROM logging_activities
    WHERE (sqlc.narg('activity')::"LogActivities" IS NULL OR activity = sqlc.narg('activity')::"LogActivities")
      AND (sqlc.narg('email')::text IS NULL OR email ILIKE '%' || sqlc.narg('email')::text || '%' ESCAPE '\')
      AND (sqlc.narg('search')::text IS NULL OR description ILIKE '%' || sqlc.narg('search')::text || '%' ESCAPE '\')
      AND (sqlc.narg('date_from')::timestamp IS NULL OR created_at >= sqlc.narg('date_from')::timestamp)
      AND (sqlc.narg('date_to')::timestamp IS NULL OR created_at < sqlc.narg('date_to')::timestamp)
    ORDER BY created_at DESC, id DESC
    LIMIT sqlc.arg('take')::int OFFSET sqlc.arg('skip')::int
) AS p
LEFT JOIN companies c ON c.id = p.company_id
ORDER BY p.created_at DESC, p.id DESC;

-- name: ListActivityLogsScopedBranch :batchmany
-- A reader without the all-companies scope (BR-L2, BR-L3, N6). One statement per company of the scope, sent in one
-- pgx.Batch inside one read transaction with `plan_cache_mode = force_custom_plan` (data.md, decision D02-A). The
-- constant company id lets the planner read the real selectivity, so an empty or small company takes the index
-- (company_id, created_at DESC, id DESC). `row_window` is skip + take (at most 10,000, ADR 0013). An untagged row has
-- no statement, so it never shows. The service merges the windows in Go by (created_at DESC, id DESC). A branch
-- returns the key columns only, so a deep page of a large scope holds small rows in memory (S22); the page rows
-- come from ListActivityLogsByIDs.
SELECT id, created_at
FROM logging_activities
WHERE company_id = sqlc.arg('company_id')::text
  AND (sqlc.narg('activity')::"LogActivities" IS NULL OR activity = sqlc.narg('activity')::"LogActivities")
  AND (sqlc.narg('email')::text IS NULL OR email ILIKE '%' || sqlc.narg('email')::text || '%' ESCAPE '\')
  AND (sqlc.narg('search')::text IS NULL OR description ILIKE '%' || sqlc.narg('search')::text || '%' ESCAPE '\')
  AND (sqlc.narg('date_from')::timestamp IS NULL OR created_at >= sqlc.narg('date_from')::timestamp)
  AND (sqlc.narg('date_to')::timestamp IS NULL OR created_at < sqlc.narg('date_to')::timestamp)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('row_window')::int;

-- name: ListActivityLogsByIDs :many
-- The rows of one merged page of the scoped list, with the company code. The ids come from the scoped branch
-- statements only, so the read shows no row outside the scope of the reader (at most 500 ids, the page size).
SELECT l.id, l.email, l.activity, l.description, l.created_at, c.code AS company_code
FROM logging_activities l
LEFT JOIN companies c ON c.id = l.company_id
WHERE l.id = ANY(sqlc.arg('ids')::int[]);

-- name: CountActivityLogs :one
-- Exact count of every match. The service uses it when `search` or `email` is set (BR8, BR9).
SELECT count(*)::bigint
FROM logging_activities
WHERE (sqlc.narg('activity')::"LogActivities" IS NULL OR activity = sqlc.narg('activity')::"LogActivities")
  AND (sqlc.narg('email')::text IS NULL OR email ILIKE '%' || sqlc.narg('email')::text || '%' ESCAPE '\')
  AND (sqlc.narg('search')::text IS NULL OR description ILIKE '%' || sqlc.narg('search')::text || '%' ESCAPE '\')
  AND (sqlc.narg('date_from')::timestamp IS NULL OR created_at >= sqlc.narg('date_from')::timestamp)
  AND (sqlc.narg('date_to')::timestamp IS NULL OR created_at < sqlc.narg('date_to')::timestamp);

-- name: CountActivityLogsCapped :one
-- Counts at most `cap` rows: the service passes MAX_LIST_WINDOW + 1, so one extra row tells a capped
-- total from an exact one (BR8, BR9).
SELECT count(*)::bigint
FROM (
    SELECT 1
    FROM logging_activities
    WHERE (sqlc.narg('activity')::"LogActivities" IS NULL OR activity = sqlc.narg('activity')::"LogActivities")
      AND (sqlc.narg('date_from')::timestamp IS NULL OR created_at >= sqlc.narg('date_from')::timestamp)
      AND (sqlc.narg('date_to')::timestamp IS NULL OR created_at < sqlc.narg('date_to')::timestamp)
    LIMIT sqlc.arg('cap')::int
) AS capped;

-- name: CountActivityLogsScoped :one
-- Exact count of the visible matches, for a reader without the all-companies scope. The service uses it when
-- `search` or `email` is set. The count reads only rows of the scope, so it never shows a hidden row (BR-L4).
SELECT count(*)::bigint
FROM logging_activities
WHERE company_id = ANY(sqlc.arg('company_ids')::text[])
  AND (sqlc.narg('activity')::"LogActivities" IS NULL OR activity = sqlc.narg('activity')::"LogActivities")
  AND (sqlc.narg('email')::text IS NULL OR email ILIKE '%' || sqlc.narg('email')::text || '%' ESCAPE '\')
  AND (sqlc.narg('search')::text IS NULL OR description ILIKE '%' || sqlc.narg('search')::text || '%' ESCAPE '\')
  AND (sqlc.narg('date_from')::timestamp IS NULL OR created_at >= sqlc.narg('date_from')::timestamp)
  AND (sqlc.narg('date_to')::timestamp IS NULL OR created_at < sqlc.narg('date_to')::timestamp);

-- name: CountActivityLogsCappedScoped :one
-- Counts at most `cap` visible rows: the service passes MAX_LIST_WINDOW + 1 (BR8, BR-L4, AC-L6).
SELECT count(*)::bigint
FROM (
    SELECT 1
    FROM logging_activities
    WHERE company_id = ANY(sqlc.arg('company_ids')::text[])
      AND (sqlc.narg('activity')::"LogActivities" IS NULL OR activity = sqlc.narg('activity')::"LogActivities")
      AND (sqlc.narg('date_from')::timestamp IS NULL OR created_at >= sqlc.narg('date_from')::timestamp)
      AND (sqlc.narg('date_to')::timestamp IS NULL OR created_at < sqlc.narg('date_to')::timestamp)
    LIMIT sqlc.arg('cap')::int
) AS capped;

-- name: DeleteOldActivityLogBatch :execrows
-- One batch of the cleanup (D11). The delete repeats the cutoff guard, so a row inside the window
-- is never deleted, even when the batch query and the delete see different data.
DELETE FROM logging_activities
WHERE id IN (
    SELECT id FROM logging_activities WHERE created_at < sqlc.arg('cutoff')::timestamp LIMIT sqlc.arg('batch')::int
)
  AND created_at < sqlc.arg('cutoff')::timestamp;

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

-- name: ListActivityLogsScoped :many
-- A reader without the all-companies scope (BR-L2, BR-L3, N6). The rows come from a top-N-per-company lateral read
-- over the company ids of the scope: each branch uses the index (company_id, created_at DESC, id DESC) and stops
-- at `row_window` rows, which is skip + take (at most 10,000, ADR 0013). An untagged row has no branch, so it never
-- shows. The branches merge in one sort of at most (companies x window) rows.
SELECT p.id, p.email, p.activity, p.description, p.created_at, c.code AS company_code
FROM (
    SELECT m.id, m.email, m.activity, m.description, m.created_at, m.company_id
    FROM unnest(sqlc.arg('company_ids')::text[]) AS cid(company_id)
    CROSS JOIN LATERAL (
        SELECT l.id, l.email, l.activity, l.description, l.created_at, l.company_id
        FROM logging_activities l
        WHERE l.company_id = cid.company_id
          AND (sqlc.narg('activity')::"LogActivities" IS NULL OR l.activity = sqlc.narg('activity')::"LogActivities")
          AND (sqlc.narg('email')::text IS NULL OR l.email ILIKE '%' || sqlc.narg('email')::text || '%' ESCAPE '\')
          AND (sqlc.narg('search')::text IS NULL OR l.description ILIKE '%' || sqlc.narg('search')::text || '%' ESCAPE '\')
          AND (sqlc.narg('date_from')::timestamp IS NULL OR l.created_at >= sqlc.narg('date_from')::timestamp)
          AND (sqlc.narg('date_to')::timestamp IS NULL OR l.created_at < sqlc.narg('date_to')::timestamp)
        ORDER BY l.created_at DESC, l.id DESC
        LIMIT sqlc.arg('row_window')::int
    ) AS m
    ORDER BY m.created_at DESC, m.id DESC
    LIMIT sqlc.arg('take')::int OFFSET sqlc.arg('skip')::int
) AS p
LEFT JOIN companies c ON c.id = p.company_id
ORDER BY p.created_at DESC, p.id DESC;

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

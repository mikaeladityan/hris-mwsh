-- name: ListActivityLogs :many
-- Newest first. The order ends with the unique id, so a page boundary never repeats or skips a row
-- with an equal created_at (BR7). The filters are optional: a NULL parameter turns its filter off.
SELECT id, email, activity, description, created_at
FROM logging_activities
WHERE (sqlc.narg('activity')::"LogActivities" IS NULL OR activity = sqlc.narg('activity')::"LogActivities")
  AND (sqlc.narg('email')::text IS NULL OR email ILIKE '%' || sqlc.narg('email')::text || '%' ESCAPE '\')
  AND (sqlc.narg('search')::text IS NULL OR description ILIKE '%' || sqlc.narg('search')::text || '%' ESCAPE '\')
  AND (sqlc.narg('date_from')::timestamp IS NULL OR created_at >= sqlc.narg('date_from')::timestamp)
  AND (sqlc.narg('date_to')::timestamp IS NULL OR created_at < sqlc.narg('date_to')::timestamp)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('take')::int OFFSET sqlc.arg('skip')::int;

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

-- name: DeleteOldActivityLogBatch :execrows
-- One batch of the cleanup (D11). The delete repeats the cutoff guard, so a row inside the window
-- is never deleted, even when the batch query and the delete see different data.
DELETE FROM logging_activities
WHERE id IN (
    SELECT id FROM logging_activities WHERE created_at < sqlc.arg('cutoff')::timestamp LIMIT sqlc.arg('batch')::int
)
  AND created_at < sqlc.arg('cutoff')::timestamp;

-- name: InsertActivityLog :exec
INSERT INTO logging_activities (email, activity, description)
VALUES (sqlc.arg('email'), sqlc.arg('activity')::"LogActivities", sqlc.arg('description'));

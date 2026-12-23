-- Attendance queries (docs/modules/attendance/data.md → Queries). The tasks T10 to T19 add the real queries.
-- Ping is the placeholder that keeps `sqlc diff` green before the first real query.

-- name: Ping :one
SELECT 1::int AS ok;

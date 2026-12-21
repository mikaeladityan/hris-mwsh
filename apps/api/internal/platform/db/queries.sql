-- name: Ping :one
-- Liveness check for the health route. It reads no table.
SELECT 1::int AS alive;

-- name: Ping :one
-- Placeholder: sqlc needs one query per package, so `sqlc diff` passes before the module has its own.
-- Delete it when the module adds its first real query.
SELECT 1::int AS alive;

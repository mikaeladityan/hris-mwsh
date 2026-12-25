-- Keyset reads of the six name columns of BR70 for the read-only report `cmd/nametidy` (BR80).
-- Every query reads `WHERE id > after ORDER BY id LIMIT n`, so no query runs per row and no table is held in memory (D09).

-- name: ScanEmployeeFullNames :many
SELECT id, full_name::text AS value FROM employees
WHERE id > sqlc.arg(after)::text AND full_name IS NOT NULL
ORDER BY id LIMIT sqlc.arg(batch_size)::bigint;

-- name: ScanEmployeePreferredNames :many
SELECT id, preferred_name::text AS value FROM employees
WHERE id > sqlc.arg(after)::text AND preferred_name IS NOT NULL
ORDER BY id LIMIT sqlc.arg(batch_size)::bigint;

-- name: ScanEmployeeBirthPlaces :many
SELECT id, birth_place::text AS value FROM employees
WHERE id > sqlc.arg(after)::text AND birth_place IS NOT NULL
ORDER BY id LIMIT sqlc.arg(batch_size)::bigint;

-- name: ScanUserFirstNames :many
SELECT id, first_name::text AS value FROM users
WHERE id > sqlc.arg(after)::text AND first_name IS NOT NULL
ORDER BY id LIMIT sqlc.arg(batch_size)::bigint;

-- name: ScanUserLastNames :many
SELECT id, last_name::text AS value FROM users
WHERE id > sqlc.arg(after)::text AND last_name IS NOT NULL
ORDER BY id LIMIT sqlc.arg(batch_size)::bigint;

-- name: ScanPositionNames :many
SELECT id, name::text AS value FROM positions
WHERE id > sqlc.arg(after)::text AND name IS NOT NULL
ORDER BY id LIMIT sqlc.arg(batch_size)::bigint;

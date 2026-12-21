-- name: ListMasterUsers :many
-- The thin user list of a form selector: active, non-system, non-developer accounts with a profile.
-- `search` is a LIKE pattern that the caller escaped; NULL means no filter.
SELECT a.id, a.email, u.first_name, u.last_name
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
JOIN users u ON u.account_id = a.id
WHERE a.status = 'ACTIVE'
  AND r.slug <> 'developer'
  AND p.is_system = false
  AND (
      sqlc.narg(search)::text IS NULL
      OR a.email ILIKE '%' || sqlc.narg(search)::text || '%'
      OR u.first_name ILIKE '%' || sqlc.narg(search)::text || '%'
      OR u.last_name ILIKE '%' || sqlc.narg(search)::text || '%'
  )
ORDER BY u.first_name ASC, a.email ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountMasterUsers :one
SELECT count(*)::int
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
JOIN users u ON u.account_id = a.id
WHERE a.status = 'ACTIVE'
  AND r.slug <> 'developer'
  AND p.is_system = false
  AND (
      sqlc.narg(search)::text IS NULL
      OR a.email ILIKE '%' || sqlc.narg(search)::text || '%'
      OR u.first_name ILIKE '%' || sqlc.narg(search)::text || '%'
      OR u.last_name ILIKE '%' || sqlc.narg(search)::text || '%'
  );

-- Employee status on a date (plan T18, N7). The table employee_status_history is append-only.

-- name: ActiveOnDates :many
-- One batch read for all dates. day_ends holds the first instant AFTER each local date, so the status of a date is
-- the to_status of the last row before that instant. When no row exists before it, the status is the from_status of
-- the first later row (the employee was in that status before its first change, even when the current status is
-- different). An employee with no row at all has the current status. An unknown employee is not active.
-- ord is the 1-based position of the date in the input list.
SELECT d.ord::int AS ord,
       COALESCE(
           COALESCE(
               (SELECT h.to_status::text
                FROM employee_status_history h
                WHERE h.employee_id = sqlc.arg(employee_id)::text AND h.created_at < d.day_end
                ORDER BY h.created_at DESC, h.id DESC
                LIMIT 1),
               (SELECT h.from_status::text
                FROM employee_status_history h
                WHERE h.employee_id = sqlc.arg(employee_id)::text
                ORDER BY h.created_at ASC, h.id ASC
                LIMIT 1),
               (SELECT e.status::text FROM employees e WHERE e.id = sqlc.arg(employee_id)::text)
           ) = 'ACTIVE',
           false
       )::boolean AS active
FROM unnest(sqlc.arg(day_ends)::timestamptz[]) WITH ORDINALITY AS d(day_end, ord)
ORDER BY d.ord;

-- Queries of the organization module (plan N3, T22). Lock order (D14, employee/flow.md): request lock
-- (step 1), company advisory lock (step 2, inside placement.Add), employee row (step 3).

-- ── idempotency (S11) ─────────────────────────────────────────────────────────

-- name: TakeRequestLock :exec
-- Lock step 1. The first key is a namespace of this module, the second the hash of "<account id>:<key>".
-- The lock is per account and key, so no other path waits on it.
SELECT pg_advisory_xact_lock(@namespace::int, hashtext(@request_key::text));

-- name: GetOrganizationRequest :one
SELECT request_hash, result_type, result_id
FROM organization_requests
WHERE actor_account_id = @actor_account_id::text AND idempotency_key = @idempotency_key::text;

-- name: InsertOrganizationRequest :exec
INSERT INTO organization_requests (actor_account_id, idempotency_key, request_hash, result_type, result_id)
VALUES (@actor_account_id, @idempotency_key, @request_hash, @result_type, @result_id);

-- ── scope and state ───────────────────────────────────────────────────────────

-- name: GetEmployeeForScope :one
-- A plain read of the employee: the company decides the scope check (BR23), the number goes to the log.
SELECT id, company_id, employee_number
FROM employees
WHERE id = @id::text;

-- name: GetAssignmentOwner :one
-- The employee and company of an assignment row, for the scope check of a cancel.
SELECT a.id, a.employee_id, e.company_id, e.employee_number, (a.cancelled_at IS NOT NULL)::boolean AS cancelled
FROM employee_assignments a
JOIN employees e ON e.id = a.employee_id
WHERE a.id = @id::text;

-- name: LockEmployeeRow :exec
-- Lock step 3 for a cancel (placement.Add takes it itself for an add).
SELECT id FROM employees WHERE id = @id::text FOR UPDATE;

-- ── assignment reads and the cancel (BR8, BR10, BR11) ─────────────────────────

-- name: SelectAssignments :many
-- One query for the list and the single read. The names come from the live masters, the ids from the row (BR11).
-- With as_of, a cancelled row is left out and the period must hold the date (the half-open range [from, to)).
SELECT a.id,
       a.employee_id,
       a.assignment_type_id,
       t.name AS assignment_type_name,
       a.priority,
       lower(a.period)::date AS starts_on,
       upper(a.period)::date AS ends_on,
       a.division_id,
       d.name AS division_name,
       a.position_id,
       p.name AS position_name,
       a.location_id,
       l.name AS location_name,
       a.employee_type_id,
       et.name AS employee_type_name,
       a.work_arrangement_id,
       wa.name AS work_arrangement_name,
       a.manager_id,
       m.employee_number AS manager_number,
       m.full_name AS manager_name,
       a.decided_by_name,
       a.cancelled_at,
       a.cancel_reason,
       a.created_at
FROM employee_assignments a
JOIN reference_list_items t ON t.kind = a.assignment_type_kind AND t.id = a.assignment_type_id
JOIN divisions d ON d.id = a.division_id
JOIN positions p ON p.id = a.position_id
JOIN locations l ON l.id = a.location_id
JOIN reference_list_items et ON et.kind = a.employee_type_kind AND et.id = a.employee_type_id
JOIN reference_list_items wa ON wa.kind = a.work_arrangement_kind AND wa.id = a.work_arrangement_id
LEFT JOIN employees m ON m.id = a.manager_id
WHERE (sqlc.narg(employee_id)::text IS NULL OR a.employee_id = sqlc.narg(employee_id)::text)
  AND (sqlc.narg(id)::text IS NULL OR a.id = sqlc.narg(id)::text)
  AND (sqlc.narg(as_of)::date IS NULL OR (a.cancelled_at IS NULL AND a.period @> sqlc.narg(as_of)::date))
ORDER BY lower(a.period) DESC, a.priority DESC, a.id;

-- name: CancelAssignment :execrows
-- Conditional on cancelled_at IS NULL (D12): the second of two parallel cancels updates no row.
UPDATE employee_assignments
SET cancelled_at = now(),
    cancel_reason = @reason::text,
    cancelled_by_account_id = @cancelled_by_account_id::text,
    updated_at = now()
WHERE id = @id::text AND cancelled_at IS NULL;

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

-- ── lookups of divisions and positions (BR24) ─────────────────────────────────

-- name: LookupDivisions :many
-- Every division. Only id, name, and active leave the query: no parent_id, no slug (BR24, AB7).
-- A soft-deleted division is not active.
SELECT id, name, (deleted_at IS NULL)::boolean AS active
FROM divisions
WHERE sqlc.narg(search)::text IS NULL OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0
ORDER BY lower(name) ASC, id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountLookupDivisions :one
SELECT count(*)::int AS total
FROM divisions
WHERE sqlc.narg(search)::text IS NULL OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0;

-- name: LookupPositionRoles :many
-- One row per position and Role (a position with no Role gives one row with no slug). The service keeps a
-- position unless every Role of it is protected (rbac.IsProtectedRole, BR13), then pages the result. The flags
-- and slugs never leave the service (BR24, AB7). A position has no soft delete, so it is always active.
-- The table holds a few dozen rows, so the query has no limit.
SELECT p.id, p.name, p.is_system, r.slug AS role_slug
FROM positions p
LEFT JOIN roles r ON r.position_id = p.id
WHERE sqlc.narg(search)::text IS NULL OR strpos(lower(p.name), lower(sqlc.narg(search)::text)) > 0
ORDER BY lower(p.name) ASC, p.id ASC, r.slug ASC;

-- ── contract types (BR16, BR24) ───────────────────────────────────────────────

-- name: LookupContractTypes :many
-- All types, active and inactive. Only the five lookup fields leave the query (BR24).
SELECT id, name, category, default_months, active
FROM contract_types
WHERE sqlc.narg(search)::text IS NULL OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0
ORDER BY lower(name) ASC, id ASC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: CountLookupContractTypes :one
SELECT count(*)::int AS total
FROM contract_types
WHERE sqlc.narg(search)::text IS NULL OR strpos(lower(name), lower(sqlc.narg(search)::text)) > 0;

-- name: InsertContractType :one
INSERT INTO contract_types (name, category, default_months, updated_at, updated_by)
VALUES (@name, @category, sqlc.narg(default_months), now(), @updated_by)
RETURNING id, name, category, default_months, active;

-- name: UpdateContractType :one
-- A partial update. default_months may be set to NULL on purpose, so a flag says whether the request sent it.
-- A category change of a used type is refused by the composite foreign key (ON UPDATE RESTRICT, BR16).
UPDATE contract_types
SET name = COALESCE(sqlc.narg(name)::text, name),
    category = COALESCE(sqlc.narg(category)::text, category),
    default_months = CASE WHEN @set_default_months::boolean THEN sqlc.narg(default_months)::int ELSE default_months END,
    active = COALESCE(sqlc.narg(active)::boolean, active),
    updated_at = now(),
    updated_by = @updated_by::text
WHERE id = @id::text
RETURNING id, name, category, default_months, active;

-- ── contracts (BR17 to BR20) ──────────────────────────────────────────────────

-- name: LockEmployeeForContract :one
-- Lock step 3: the employee row. The state decides BR14, and the lock serialises every contract write of the employee.
SELECT id, company_id, employee_number, status::text AS status
FROM employees
WHERE id = @id::text
FOR UPDATE;

-- name: GetContractType :one
-- FOR SHARE keeps a category change or a delete of the type out until this transaction ends.
SELECT id, name, category, default_months, active
FROM contract_types
WHERE id = @id::text
FOR SHARE;

-- name: GetContractOwner :one
SELECT c.employee_id, e.company_id, e.employee_number
FROM employee_contracts c
JOIN employees e ON e.id = c.employee_id
WHERE c.id = @id::text;

-- name: CancelContract :execrows
-- D12: the conditional update decides, so two parallel cancels give one success.
UPDATE employee_contracts
SET cancelled_at = now(), cancel_reason = @reason::text, cancelled_by_account_id = @cancelled_by_account_id::text,
    updated_at = now()
WHERE id = @id::text AND cancelled_at IS NULL;

-- name: CountLiveContracts :one
SELECT count(*)::int AS live
FROM employee_contracts
WHERE employee_id = @employee_id::text AND cancelled_at IS NULL;

-- name: FindOpenContract :one
-- The live contract with no last day: the row that a new contract closes (BR20). The exclusion allows only one.
SELECT id, lower(period)::date AS starts_on
FROM employee_contracts
WHERE employee_id = @employee_id::text AND cancelled_at IS NULL AND upper_inf(period);

-- name: CloseLiveContract :execrows
-- Sets the end of the period to the start of the new row, so the last day is the day before it (D12).
UPDATE employee_contracts
SET period = daterange(lower(period), @ends_on::date, '[)'),
    updated_at = now()
WHERE id = @id::text AND cancelled_at IS NULL AND upper_inf(period);

-- name: SumFixedTermDays :one
-- BR19: the calendar days (first and last day included) of the live FIXED_TERM contracts, and the earliest start.
-- The period is [start, last day + 1), so the length is the upper bound minus the lower bound. It runs after the
-- employee row lock, so no other writer of this employee changes the rows under it (N6).
SELECT COALESCE(sum(upper(period) - lower(period)), 0)::int AS days,
       min(lower(period))::date AS earliest
FROM employee_contracts
WHERE employee_id = @employee_id::text AND category = 'FIXED_TERM' AND cancelled_at IS NULL;

-- name: InsertContract :one
-- The period holds the last day: daterange(start, last day, '[]'), stored as [start, last day + 1). No last day is open.
INSERT INTO employee_contracts (employee_id, contract_type_id, category, contract_number, period, updated_at)
VALUES (@employee_id, @contract_type_id, @category, @contract_number,
        daterange(@starts_on::date, sqlc.narg(last_day)::date, '[]'), now())
RETURNING id;

-- name: SelectContracts :many
-- One query for the list and the single read. last_day is the last day included, NULL when the row has no end.
SELECT c.id,
       c.employee_id,
       c.contract_type_id,
       t.name AS contract_type_name,
       c.category,
       c.contract_number,
       lower(c.period)::date AS starts_on,
       (upper(c.period) - 1)::date AS last_day,
       c.cancelled_at,
       c.cancel_reason,
       c.created_at
FROM employee_contracts c
JOIN contract_types t ON t.id = c.contract_type_id
WHERE (sqlc.narg(employee_id)::text IS NULL OR c.employee_id = sqlc.narg(employee_id)::text)
  AND (sqlc.narg(id)::text IS NULL OR c.id = sqlc.narg(id)::text)
  AND (sqlc.narg(as_of)::date IS NULL OR (c.cancelled_at IS NULL AND c.period @> sqlc.narg(as_of)::date))
ORDER BY lower(c.period) DESC, c.id;

-- name: DeleteContractType :one
-- A type that a contract references is refused by the RESTRICT foreign key (BR16).
DELETE FROM contract_types WHERE id = @id::text RETURNING name;

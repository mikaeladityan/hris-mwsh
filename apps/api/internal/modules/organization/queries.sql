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

-- ── contract type import (BR27 to BR30, docs/modules/organization/api.md → Import) ────────────

-- name: ImportContractTypesByName :many
-- The types of a lower-case name list, with the flag that a contract uses the type. One read for the whole file (D09).
SELECT t.id, lower(t.name)::text AS key, t.category, t.default_months,
       EXISTS (SELECT 1 FROM employee_contracts c WHERE c.contract_type_id = t.id) AS used
FROM contract_types t
WHERE lower(t.name) = ANY(@names::text[]);

-- name: ImportContractTypesByNameForUpdate :many
-- The job reads the types with a row lock inside the chunk transaction. A contract insert takes a key-share lock on
-- the type row, so a contract cannot appear between the used check and the category change (BR29). The used check is
-- a separate statement (ImportUsedContractTypeIDs): it takes its snapshot after the lock is held.
SELECT t.id, lower(t.name)::text AS key, t.category, t.default_months
FROM contract_types t
WHERE lower(t.name) = ANY(@names::text[])
FOR UPDATE OF t;

-- name: ImportUsedContractTypeIDs :many
-- Run after ImportContractTypesByNameForUpdate in the same transaction: the type ids that a contract uses.
SELECT DISTINCT c.contract_type_id
FROM employee_contracts c
WHERE c.contract_type_id = ANY(@ids::text[]);

-- name: ImportInsertContractTypes :many
-- A name that another writer made in the meantime returns no row and counts as skipped (BR51).
INSERT INTO contract_types (name, category, default_months, updated_at, updated_by)
SELECT t.name, t.category, NULLIF(t.default_months, '')::int, now(), @updated_by::text
FROM (SELECT unnest(@names::text[]) AS name, unnest(@categories::text[]) AS category,
             unnest(@default_months::text[]) AS default_months) AS t
ON CONFLICT ((lower(name))) DO NOTHING
RETURNING lower(name)::text AS key;

-- name: ImportUpdateContractTypes :many
-- Only category and default_months change. An empty default_months keeps the stored value (BR29). `active` and the
-- name never change (settings BR47).
UPDATE contract_types c
SET category = t.category, default_months = COALESCE(NULLIF(t.default_months, '')::int, c.default_months),
    updated_at = now(), updated_by = @updated_by::text
FROM (SELECT unnest(@names::text[]) AS name, unnest(@categories::text[]) AS category,
             unnest(@default_months::text[]) AS default_months) AS t
WHERE lower(c.name) = lower(t.name)
RETURNING lower(c.name)::text AS key;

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

-- ── expiring contracts: worklist and job (BR21, BR22, T28) ────────────────────

-- name: ListExpiringContracts :many
-- Live contracts whose last day (included) is between the business date and the date of the window. A contract with
-- no end never matches. company_ids is NULL for the all scope. One page, a fixed order, a hard LIMIT (D10, S22).
SELECT c.id,
       c.employee_id,
       e.employee_number,
       e.full_name,
       e.company_id,
       co.code AS company_code,
       co.legal_name AS company_name,
       c.contract_type_id,
       t.name AS contract_type_name,
       c.contract_number,
       (upper(c.period) - 1)::date AS last_day
FROM employee_contracts c
JOIN employees e ON e.id = c.employee_id
JOIN companies co ON co.id = e.company_id
JOIN contract_types t ON t.id = c.contract_type_id
WHERE c.cancelled_at IS NULL
  AND NOT upper_inf(c.period)
  AND (upper(c.period) - 1) BETWEEN @business_date::date AND @window_end::date
  AND (sqlc.narg(company_ids)::text[] IS NULL OR e.company_id = ANY(sqlc.narg(company_ids)::text[]))
  AND (sqlc.narg(company_id)::text IS NULL OR e.company_id = sqlc.narg(company_id)::text)
ORDER BY (upper(c.period) - 1), c.id
LIMIT @row_limit::int OFFSET @row_offset::int;

-- name: CountExpiringContracts :one
SELECT count(*)::bigint
FROM employee_contracts c
JOIN employees e ON e.id = c.employee_id
WHERE c.cancelled_at IS NULL
  AND NOT upper_inf(c.period)
  AND (upper(c.period) - 1) BETWEEN @business_date::date AND @window_end::date
  AND (sqlc.narg(company_ids)::text[] IS NULL OR e.company_id = ANY(sqlc.narg(company_ids)::text[]))
  AND (sqlc.narg(company_id)::text IS NULL OR e.company_id = sqlc.narg(company_id)::text);

-- name: ListContractsExpiringIn :many
-- The job read: the same rows for the whole window in keyset batches by contract id (D09).
SELECT c.id, e.employee_number, e.company_id, (upper(c.period) - 1)::date AS last_day
FROM employee_contracts c
JOIN employees e ON e.id = c.employee_id
WHERE c.cancelled_at IS NULL
  AND NOT upper_inf(c.period)
  AND (upper(c.period) - 1) BETWEEN @business_date::date AND @window_end::date
  AND c.id > @after_id::text
ORDER BY c.id
LIMIT @batch_size::int;

-- name: ListExpiryRecipients :many
-- The accounts that hold employee:manage in the company scope of the employee (BR22, BR23). A system account holds
-- every key and the all scope.
SELECT a.id
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.status = 'ACTIVE'
  AND (p.is_system OR 'employee:manage' = ANY(r.permissions))
  AND (p.is_system OR 'company:access:all' = ANY(r.permissions)
       OR EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id AND ac.company_id = @company_id::text))
ORDER BY a.id;

-- name: InsertExpiryNotices :many
-- BR22 dedupe: the unique key (contract, last day, recipient) refuses a second row. The result lists only the new
-- rows, so only those accounts get a notification, also when two runs overlap.
INSERT INTO contract_expiry_notices (contract_id, last_day, recipient_account_id)
SELECT @contract_id::text, @last_day::date, r
FROM unnest(@recipient_ids::text[]) AS r
ON CONFLICT (contract_id, last_day, recipient_account_id) DO NOTHING
RETURNING recipient_account_id;

-- ── Jabatan sync job (BR12, BR13, T24) ────────────────────────────────────────

-- name: ListJabatanSyncCandidates :many
-- Employees whose effective primary pair on the business date differs from the Jabatan of the account. A pair
-- with no Jabatan has no role id, so it is a candidate too (the recheck then rejects it). The employee states
-- that never hold an account in use (DRAFT, INACTIVE, CANCELLED) are left out. Keyset by id (D09).
SELECT e.id
FROM employees e
JOIN accounts acc ON acc.id = e.account_id
JOIN LATERAL (
    SELECT x.division_id, x.position_id
    FROM employee_assignments x
    JOIN reference_list_items t ON t.kind = x.assignment_type_kind AND t.id = x.assignment_type_id
    WHERE x.employee_id = e.id
      AND t.code = 'PRIMARY'
      AND x.cancelled_at IS NULL
      AND x.period @> @business_date::date
    ORDER BY x.priority DESC, lower(x.period) DESC
    LIMIT 1
) a ON true
LEFT JOIN roles r ON r.division_id = a.division_id AND r.position_id = a.position_id
WHERE e.id > @after_id::text
  AND e.status NOT IN ('DRAFT', 'INACTIVE', 'CANCELLED')
  AND r.id IS DISTINCT FROM acc.role_id
ORDER BY e.id
LIMIT @batch_size::int;

-- name: LockEmployeeForSync :one
-- Lock step 3 for the job. The state check runs again under the lock.
SELECT id, company_id, employee_number, account_id, status::text AS status
FROM employees
WHERE id = @id::text
FOR UPDATE;

-- name: GetJabatanSyncTarget :one
-- The effective primary row on the business date, read again under the locks, with the Jabatan that the account
-- holds now. No row means that nothing is left to apply.
SELECT x.id AS assignment_id, x.division_id, x.position_id, x.decided_by_account_id, acc.role_id AS current_role_id
FROM employees e
JOIN accounts acc ON acc.id = e.account_id
JOIN LATERAL (
    SELECT y.id, y.division_id, y.position_id, y.decided_by_account_id
    FROM employee_assignments y
    JOIN reference_list_items t ON t.kind = y.assignment_type_kind AND t.id = y.assignment_type_id
    WHERE y.employee_id = e.id
      AND t.code = 'PRIMARY'
      AND y.cancelled_at IS NULL
      AND y.period @> @business_date::date
    ORDER BY y.priority DESC, lower(y.period) DESC
    LIMIT 1
) x ON true
WHERE e.id = @id::text;

-- name: SetAccountJabatan :execrows
-- Timestamps of accounts hold the UTC wall clock, as in the user module.
UPDATE accounts SET role_id = @role_id::text, updated_at = (now() AT TIME ZONE 'UTC') WHERE id = @id::text;

-- name: ListJabatanSyncRecipients :many
-- The accounts that hold employee:manage in the company scope of the employee (BR13). A system account holds
-- every key and the all scope. notified is true when the account already has the notification with this link:
-- the link names the row and the day, so it is the dedupe key (AC41).
SELECT a.id, EXISTS (
    SELECT 1 FROM notifications n WHERE n.account_id = a.id AND n.link = @link::text
)::boolean AS notified
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.status = 'ACTIVE'
  AND (p.is_system OR 'employee:manage' = ANY(r.permissions))
  AND (p.is_system OR 'company:access:all' = ANY(r.permissions)
       OR EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id AND ac.company_id = @company_id::text))
ORDER BY a.id;

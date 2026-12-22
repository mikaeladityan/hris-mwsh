-- Queries of the employee module (docs/modules/employee/data.md). Every query runs in the transaction of
-- the caller. Lock order of a create (D14, employee/flow.md): 1 request lock, 5 RBAC_GRANT, 6 counter row.

-- ── idempotency of the create (S11, BR8) ─────────────────────────────────────────────────────────────

-- name: LockActorAccount :exec
-- A key share lock on the account of the actor before the request row. The insert into
-- employee_create_requests needs the same lock for its foreign key, so the order is the same on every path (D14).
SELECT id FROM accounts WHERE id = @id::text FOR KEY SHARE;

-- name: TakeRequestLock :exec
-- Serializes two requests with the same actor and key until the transaction ends. The first key is the
-- namespace of the registry (backend-database), the second the hash of "<actor id>:<key>".
SELECT pg_advisory_xact_lock(@namespace::int, hashtext(@request_key::text));

-- name: GetCreateRequest :one
SELECT request_hash, employee_id
FROM employee_create_requests
WHERE actor_account_id = @actor_account_id AND idempotency_key = @idempotency_key;

-- name: InsertCreateRequest :exec
INSERT INTO employee_create_requests (actor_account_id, idempotency_key, request_hash, employee_id)
VALUES (@actor_account_id, @idempotency_key, @request_hash, @employee_id);

-- ── reads for the create ─────────────────────────────────────────────────────────────────────────────

-- name: GetCompanyForCreate :one
SELECT id, code, legal_name, active FROM companies WHERE id = @id;

-- name: GetLocationForCreate :one
SELECT company_id, time_zone, active FROM locations WHERE id = @id;

-- name: GetReferenceItemByCode :one
SELECT id, active FROM reference_list_items WHERE kind = @kind AND code = @code;

-- ── the number (BR3) ─────────────────────────────────────────────────────────────────────────────────

-- name: NextEmployeeNumber :one
-- One atomic statement (D03): no read before the write. The row stays locked until COMMIT (lock step 6).
INSERT INTO employee_number_counters (company_id, last_value)
VALUES (@company_id, 1)
ON CONFLICT (company_id) DO UPDATE SET last_value = employee_number_counters.last_value + 1
RETURNING last_value;

-- ── the records of a create ──────────────────────────────────────────────────────────────────────────

-- name: InsertUserProfile :exec
INSERT INTO users (id, account_id, first_name, last_name, phone, updated_at)
VALUES (gen_random_uuid()::text, @account_id, @first_name, sqlc.narg(last_name)::text, sqlc.narg(phone)::text, now());

-- name: InsertAccountCompany :exec
INSERT INTO account_companies (account_id, company_id) VALUES (@account_id, @company_id);

-- name: InsertEmployee :one
INSERT INTO employees (
    employee_number, company_id, account_id, status, full_name, preferred_name,
    birth_date, gender, phone, personal_email, join_date, updated_at)
VALUES (
    @employee_number, @company_id, @account_id, @status::employee_status, @full_name, sqlc.narg(preferred_name)::text,
    sqlc.narg(birth_date)::date, sqlc.narg(gender)::gender, sqlc.narg(phone)::text, sqlc.narg(personal_email)::text,
    @join_date, now())
RETURNING id;

-- name: InsertStatusHistory :exec
-- The first row of an employee: from DRAFT (BR5, BR6). The actor name is stored (data.md).
INSERT INTO employee_status_history (employee_id, from_status, to_status, reason_id, actor_account_id, actor_name)
VALUES (@employee_id, @from_status::employee_status, @to_status::employee_status, @reason_id, sqlc.narg(actor_account_id)::text, @actor_name);

-- ── the result of a create ───────────────────────────────────────────────────────────────────────────

-- name: GetEmployeeView :one
SELECT e.id, e.employee_number, e.status, e.full_name, e.preferred_name, e.birth_date, e.gender,
       e.phone, e.personal_email, e.join_date, e.created_at, e.updated_at,
       c.id AS company_id, c.code AS company_code, c.legal_name AS company_name,
       COALESCE(a.id, '')::text AS account_id, COALESCE(a.email, '')::text AS account_email,
       COALESCE(a.status::text, '')::text AS account_status
FROM employees e
JOIN companies c ON c.id = e.company_id
LEFT JOIN accounts a ON a.id = e.account_id
WHERE e.id = @id;

-- name: GetFirstPrimaryAssignment :one
-- The first primary row of the employee, with the names of its references.
SELECT a.id, lower(a.period)::date AS starts_on, upper(a.period)::date AS ends_on,
       d.id AS division_id, d.name AS division_name,
       p.id AS position_id, p.name AS position_name,
       l.id AS location_id, l.name AS location_name,
       et.id AS employee_type_id, et.name AS employee_type_name,
       wa.id AS work_arrangement_id, wa.name AS work_arrangement_name,
       COALESCE(m.id, '')::text AS manager_id, COALESCE(m.employee_number, '')::text AS manager_number,
       COALESCE(m.full_name, '')::text AS manager_name
FROM employee_assignments a
JOIN reference_list_items t ON t.kind = a.assignment_type_kind AND t.id = a.assignment_type_id
JOIN divisions d ON d.id = a.division_id
JOIN positions p ON p.id = a.position_id
JOIN locations l ON l.id = a.location_id
JOIN reference_list_items et ON et.kind = a.employee_type_kind AND et.id = a.employee_type_id
JOIN reference_list_items wa ON wa.kind = a.work_arrangement_kind AND wa.id = a.work_arrangement_id
LEFT JOIN employees m ON m.id = a.manager_id
WHERE a.employee_id = @employee_id AND a.cancelled_at IS NULL AND t.code = @type_code
ORDER BY lower(a.period) ASC
LIMIT 1;

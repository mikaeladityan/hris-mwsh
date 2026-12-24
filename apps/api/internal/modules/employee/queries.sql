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
    birth_date, gender, phone, personal_email, join_date,
    birth_place, religion, marital_status, blood_type, nik, address_id_card, address_residential,
    grade, employee_class, job_level, resign_date, updated_at)
VALUES (
    @employee_number, @company_id, @account_id, @status::employee_status, @full_name, sqlc.narg(preferred_name)::text,
    sqlc.narg(birth_date)::date, sqlc.narg(gender)::gender, sqlc.narg(phone)::text, sqlc.narg(personal_email)::text,
    @join_date,
    sqlc.narg(birth_place)::text, sqlc.narg(religion)::religion, sqlc.narg(marital_status)::marital_status,
    sqlc.narg(blood_type)::blood_type, sqlc.narg(nik)::text, sqlc.narg(address_id_card)::text,
    sqlc.narg(address_residential)::text, sqlc.narg(grade)::text, sqlc.narg(employee_class)::text,
    sqlc.narg(job_level)::text, sqlc.narg(resign_date)::date, now())
RETURNING id;

-- name: FinishResignedEmployee :execrows
-- BR46: the first assignment is written while the row is ACTIVE (placement refuses a final employee), then this
-- statement moves the row to INACTIVE with its resign date. The status guard keeps it from touching another row.
UPDATE employees SET status = 'INACTIVE', resign_date = @resign_date::date, updated_at = now()
WHERE id = @id AND status = 'ACTIVE';

-- name: EmployeeNumberExists :one
-- The generator skip (BR42 item 4): a formatted number that an employee already holds is not used.
SELECT EXISTS (SELECT 1 FROM employees WHERE employee_number = @employee_number) AS found;

-- name: ListCompanyCodes :many
-- Every company code, active or not: a file number must not have the shape of a generated number (BR42 item 3).
SELECT code FROM companies;

-- name: InsertStatusHistory :exec
-- One history row (BR5, BR6): the first row of an employee comes from DRAFT. The actor name is stored (data.md).
INSERT INTO employee_status_history (employee_id, from_status, to_status, reason_id, note, actor_account_id, actor_name)
VALUES (@employee_id, @from_status::employee_status, @to_status::employee_status, @reason_id, sqlc.narg(note)::text,
        sqlc.narg(actor_account_id)::text, @actor_name);

-- ── the result of a create ───────────────────────────────────────────────────────────────────────────

-- name: GetEmployeeView :one
SELECT e.id, e.employee_number, e.status, e.full_name, e.preferred_name, e.birth_date, e.gender,
       e.phone, e.personal_email, e.join_date, e.created_at, e.updated_at,
       e.birth_place, e.religion, e.marital_status, e.blood_type, e.nik, e.grade, e.employee_class, e.job_level,
       e.resign_date,
       c.id AS company_id, c.code AS company_code, c.legal_name AS company_name,
       COALESCE(a.id, '')::text AS account_id, COALESCE(a.email, '')::text AS account_email,
       COALESCE(a.status::text, '')::text AS account_status,
       a.default_password_since AS account_password_since, a.activated_at AS account_activated_at,
       (a.locked_for_default_password_at IS NOT NULL)::boolean AS account_locked_for_default_password
FROM employees e
JOIN companies c ON c.id = e.company_id
LEFT JOIN accounts a ON a.id = e.account_id
WHERE e.id = @id;

-- name: GetPrimaryAssignment :one
-- The first primary row of the employee (a null on_date), or the one in force on on_date, with the names of
-- its references. The detail asks for today; the create asks for the first row.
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
  AND (sqlc.narg(on_date)::date IS NULL OR a.period @> sqlc.narg(on_date)::date)
ORDER BY lower(a.period) ASC
LIMIT 1;

-- ── the list (BR14, BR22, D10) ───────────────────────────────────────────────────────────────────────
-- Both queries take the company scope of the actor (ADR 0035): scope_all or the company_ids of the access list.
-- The division, position, and location come from the primary assignment in force on today (organization BR4).
-- A search is a substring match of the name (ILIKE, the trigram index) or a prefix match of the number; the
-- caller escapes LIKE wildcards. The sort keys are fixed CASE branches (D05); id breaks every tie (D10).

-- name: ListEmployees :many
SELECT e.id, e.employee_number, e.full_name, e.preferred_name, e.status, e.join_date,
       c.id AS company_id, c.code AS company_code, c.legal_name AS company_name,
       COALESCE(d.id, '')::text AS division_id, COALESCE(d.name, '')::text AS division_name,
       COALESCE(p.id, '')::text AS position_id, COALESCE(p.name, '')::text AS position_name,
       COALESCE(l.id, '')::text AS location_id, COALESCE(l.name, '')::text AS location_name,
       COALESCE(st.account_state, '')::text AS account_state
FROM employees e
JOIN companies c ON c.id = e.company_id
LEFT JOIN accounts a ON a.id = e.account_id
-- The account state (AA-BR18, data.md → State read): the latest link row of the account by created_at, read through
-- the index (account_id, created_at DESC). It is NULL when the employee has no account. The state sits in WHERE, so
-- the filter runs before LIMIT. ListEmployees, CountEmployees, and SelectEmployeeIds repeat this block: keep them equal.
CROSS JOIN LATERAL (SELECT CASE
        WHEN a.id IS NULL THEN NULL
        WHEN a.activated_at IS NOT NULL THEN 'ACTIVATED'
        ELSE COALESCE((SELECT CASE
                  WHEN l2.used_at IS NOT NULL OR l2.voided_at IS NOT NULL THEN 'NOT_ACTIVATED'
                  WHEN l2.expires_at > now() THEN 'LINK_LIVE'
                  ELSE 'LINK_EXPIRED'
              END FROM account_links l2 WHERE l2.account_id = a.id
              ORDER BY l2.created_at DESC, (l2.used_at IS NULL AND l2.voided_at IS NULL) DESC, l2.id DESC LIMIT 1), 'NOT_ACTIVATED')
    END::text AS account_state) st
LEFT JOIN employee_assignments pa ON pa.id = (
    SELECT x.id FROM employee_assignments x
    JOIN reference_list_items t ON t.kind = x.assignment_type_kind AND t.id = x.assignment_type_id
    WHERE x.employee_id = e.id AND x.cancelled_at IS NULL AND t.code = @type_code AND x.period @> @today::date
    ORDER BY lower(x.period) DESC LIMIT 1)
LEFT JOIN divisions d ON d.id = pa.division_id
LEFT JOIN positions p ON p.id = pa.position_id
LEFT JOIN locations l ON l.id = pa.location_id
WHERE (@scope_all::boolean OR e.company_id = ANY(@company_ids::text[]))
  AND (sqlc.narg(company_id)::text IS NULL OR e.company_id = sqlc.narg(company_id)::text)
  AND (sqlc.narg(status)::text IS NULL OR e.status::text = sqlc.narg(status)::text)
  AND (sqlc.narg(division_id)::text IS NULL OR pa.division_id = sqlc.narg(division_id)::text)
  AND (sqlc.narg(location_id)::text IS NULL OR pa.location_id = sqlc.narg(location_id)::text)
  AND (sqlc.narg(account_state)::text IS NULL OR st.account_state = sqlc.narg(account_state)::text)
  AND (sqlc.narg(name_pattern)::text IS NULL
       OR e.full_name ILIKE sqlc.narg(name_pattern)::text
       OR e.employee_number ILIKE sqlc.narg(number_pattern)::text)
ORDER BY
  CASE WHEN @sort_by::text = 'employee_number' AND @sort_order::text = 'asc' THEN e.employee_number END ASC,
  CASE WHEN @sort_by::text = 'employee_number' AND @sort_order::text = 'desc' THEN e.employee_number END DESC,
  CASE WHEN @sort_by::text = 'full_name' AND @sort_order::text = 'asc' THEN e.full_name END ASC,
  CASE WHEN @sort_by::text = 'full_name' AND @sort_order::text = 'desc' THEN e.full_name END DESC,
  CASE WHEN @sort_by::text = 'join_date' AND @sort_order::text = 'asc' THEN e.join_date END ASC,
  CASE WHEN @sort_by::text = 'join_date' AND @sort_order::text = 'desc' THEN e.join_date END DESC,
  CASE WHEN @sort_by::text = 'status' AND @sort_order::text = 'asc' THEN e.status::text END ASC,
  CASE WHEN @sort_by::text = 'status' AND @sort_order::text = 'desc' THEN e.status::text END DESC,
  e.id ASC
LIMIT @row_limit OFFSET @row_offset;

-- name: CountEmployees :one
SELECT count(*)
FROM employees e
LEFT JOIN accounts a ON a.id = e.account_id
CROSS JOIN LATERAL (SELECT CASE
        WHEN a.id IS NULL THEN NULL
        WHEN a.activated_at IS NOT NULL THEN 'ACTIVATED'
        ELSE COALESCE((SELECT CASE
                  WHEN l2.used_at IS NOT NULL OR l2.voided_at IS NOT NULL THEN 'NOT_ACTIVATED'
                  WHEN l2.expires_at > now() THEN 'LINK_LIVE'
                  ELSE 'LINK_EXPIRED'
              END FROM account_links l2 WHERE l2.account_id = a.id
              ORDER BY l2.created_at DESC, (l2.used_at IS NULL AND l2.voided_at IS NULL) DESC, l2.id DESC LIMIT 1), 'NOT_ACTIVATED')
    END::text AS account_state) st
LEFT JOIN employee_assignments pa ON pa.id = (
    SELECT x.id FROM employee_assignments x
    JOIN reference_list_items t ON t.kind = x.assignment_type_kind AND t.id = x.assignment_type_id
    WHERE x.employee_id = e.id AND x.cancelled_at IS NULL AND t.code = @type_code AND x.period @> @today::date
    ORDER BY lower(x.period) DESC LIMIT 1)
WHERE (@scope_all::boolean OR e.company_id = ANY(@company_ids::text[]))
  AND (sqlc.narg(company_id)::text IS NULL OR e.company_id = sqlc.narg(company_id)::text)
  AND (sqlc.narg(status)::text IS NULL OR e.status::text = sqlc.narg(status)::text)
  AND (sqlc.narg(division_id)::text IS NULL OR pa.division_id = sqlc.narg(division_id)::text)
  AND (sqlc.narg(location_id)::text IS NULL OR pa.location_id = sqlc.narg(location_id)::text)
  AND (sqlc.narg(account_state)::text IS NULL OR st.account_state = sqlc.narg(account_state)::text)
  AND (sqlc.narg(name_pattern)::text IS NULL
       OR e.full_name ILIKE sqlc.narg(name_pattern)::text
       OR e.employee_number ILIKE sqlc.narg(number_pattern)::text);

-- name: SelectEmployeeIds :many
-- "Pilih semua hasil filter" (AA-AC19): the ids of the list filters inside the company scope, in the list order, at
-- most row_limit. `total` is the count of all matches, taken in the same statement by a window count, so the ids and
-- the total come from one snapshot. The block of joins is the one of ListEmployees.
SELECT e.id, (count(*) OVER ())::bigint AS total
FROM employees e
LEFT JOIN accounts a ON a.id = e.account_id
CROSS JOIN LATERAL (SELECT CASE
        WHEN a.id IS NULL THEN NULL
        WHEN a.activated_at IS NOT NULL THEN 'ACTIVATED'
        ELSE COALESCE((SELECT CASE
                  WHEN l2.used_at IS NOT NULL OR l2.voided_at IS NOT NULL THEN 'NOT_ACTIVATED'
                  WHEN l2.expires_at > now() THEN 'LINK_LIVE'
                  ELSE 'LINK_EXPIRED'
              END FROM account_links l2 WHERE l2.account_id = a.id
              ORDER BY l2.created_at DESC, (l2.used_at IS NULL AND l2.voided_at IS NULL) DESC, l2.id DESC LIMIT 1), 'NOT_ACTIVATED')
    END::text AS account_state) st
LEFT JOIN employee_assignments pa ON pa.id = (
    SELECT x.id FROM employee_assignments x
    JOIN reference_list_items t ON t.kind = x.assignment_type_kind AND t.id = x.assignment_type_id
    WHERE x.employee_id = e.id AND x.cancelled_at IS NULL AND t.code = @type_code AND x.period @> @today::date
    ORDER BY lower(x.period) DESC LIMIT 1)
WHERE (@scope_all::boolean OR e.company_id = ANY(@company_ids::text[]))
  AND (sqlc.narg(company_id)::text IS NULL OR e.company_id = sqlc.narg(company_id)::text)
  AND (sqlc.narg(status)::text IS NULL OR e.status::text = sqlc.narg(status)::text)
  AND (sqlc.narg(division_id)::text IS NULL OR pa.division_id = sqlc.narg(division_id)::text)
  AND (sqlc.narg(location_id)::text IS NULL OR pa.location_id = sqlc.narg(location_id)::text)
  AND (sqlc.narg(account_state)::text IS NULL OR st.account_state = sqlc.narg(account_state)::text)
  AND (sqlc.narg(name_pattern)::text IS NULL
       OR e.full_name ILIKE sqlc.narg(name_pattern)::text
       OR e.employee_number ILIKE sqlc.narg(number_pattern)::text)
ORDER BY
  CASE WHEN @sort_by::text = 'employee_number' AND @sort_order::text = 'asc' THEN e.employee_number END ASC,
  CASE WHEN @sort_by::text = 'employee_number' AND @sort_order::text = 'desc' THEN e.employee_number END DESC,
  CASE WHEN @sort_by::text = 'full_name' AND @sort_order::text = 'asc' THEN e.full_name END ASC,
  CASE WHEN @sort_by::text = 'full_name' AND @sort_order::text = 'desc' THEN e.full_name END DESC,
  CASE WHEN @sort_by::text = 'join_date' AND @sort_order::text = 'asc' THEN e.join_date END ASC,
  CASE WHEN @sort_by::text = 'join_date' AND @sort_order::text = 'desc' THEN e.join_date END DESC,
  CASE WHEN @sort_by::text = 'status' AND @sort_order::text = 'asc' THEN e.status::text END ASC,
  CASE WHEN @sort_by::text = 'status' AND @sort_order::text = 'desc' THEN e.status::text END DESC,
  e.id ASC
LIMIT @row_limit;

-- ── the edit of personal data (BR21) ─────────────────────────────────────────────────────────────────

-- name: LockEmployee :one
-- Lock step 3 (D14). The company never changes (BR4), so the scope check can read it from the locked row.
SELECT id, employee_number, company_id, account_id, status FROM employees WHERE id = @id FOR UPDATE;

-- name: LockEmployeeForLink :one
-- Lock step 3 (D14) of an account link issue or void (AA-BR10). It adds the resign date and the phone to LockEmployee.
SELECT id, employee_number, company_id, account_id, status, resign_date, phone
FROM employees WHERE id = @id FOR UPDATE;

-- name: GetAccountForLink :one
-- Read after the account session lock (step 4): the status decides the 409 of AA-BR10. `activated` is the
-- ALREADY_ACTIVE fact of the bulk run (AA-BR14).
SELECT id, status, (activated_at IS NOT NULL)::boolean AS activated FROM accounts WHERE id = @id;

-- name: ListLinkPreviewFacts :many
-- The facts of the preview (AA-AC38): one read for all ids, no lock, no write. `link_live` follows the rule of
-- accountlink GetLinkState: the latest link row is unused, unvoided, and not expired. An employee with no account has
-- an empty account_status.
SELECT e.id, e.company_id, e.status, e.resign_date, e.account_id,
       COALESCE(a.status::text, '')::text AS account_status,
       COALESCE(a.activated_at IS NOT NULL, false)::boolean AS activated,
       COALESCE((SELECT l.used_at IS NULL AND l.voided_at IS NULL AND l.expires_at > now()
                 FROM account_links l WHERE l.account_id = e.account_id
                 ORDER BY l.created_at DESC, (l.used_at IS NULL AND l.voided_at IS NULL) DESC, l.id DESC LIMIT 1), false)::boolean AS link_live
FROM employees e
LEFT JOIN accounts a ON a.id = e.account_id
WHERE e.id = ANY(@ids::text[]);

-- name: ListLinkRunNames :many
-- The personal columns of the bulk items, in one read for all ids (D09). The division comes from the primary
-- assignment in force on today, as the list does (organization BR4). The caller uses a row only for an id that
-- the company scope of the actor allows (S09).
SELECT e.id, e.company_id, e.employee_number, e.full_name, e.phone, COALESCE(d.name, '')::text AS division_name
FROM employees e
LEFT JOIN employee_assignments pa ON pa.id = (
    SELECT x.id FROM employee_assignments x
    JOIN reference_list_items t ON t.kind = x.assignment_type_kind AND t.id = x.assignment_type_id
    WHERE x.employee_id = e.id AND x.cancelled_at IS NULL AND t.code = @type_code AND x.period @> @today::date
    ORDER BY lower(x.period) DESC LIMIT 1)
LEFT JOIN divisions d ON d.id = pa.division_id
WHERE e.id = ANY(@ids::text[]);

-- name: ListAccountCompanyIDs :many
-- The companies of the account access list: one audit row per company with the same link id (AA-BR11, AA-AC17).
SELECT company_id FROM account_companies WHERE account_id = @account_id ORDER BY company_id;

-- name: UpdateEmployeePersonal :exec
-- One statement for the six personal fields: a set_* flag keeps the stored value when it is false.
UPDATE employees SET
    full_name = CASE WHEN @set_full_name::boolean THEN @full_name::text ELSE full_name END,
    preferred_name = CASE WHEN @set_preferred_name::boolean THEN sqlc.narg(preferred_name)::text ELSE preferred_name END,
    birth_date = CASE WHEN @set_birth_date::boolean THEN sqlc.narg(birth_date)::date ELSE birth_date END,
    gender = CASE WHEN @set_gender::boolean THEN sqlc.narg(gender)::gender ELSE gender END,
    phone = CASE WHEN @set_phone::boolean THEN sqlc.narg(phone)::text ELSE phone END,
    personal_email = CASE WHEN @set_personal_email::boolean THEN sqlc.narg(personal_email)::text ELSE personal_email END,
    birth_place = CASE WHEN @set_birth_place::boolean THEN sqlc.narg(birth_place)::text ELSE birth_place END,
    religion = CASE WHEN @set_religion::boolean THEN sqlc.narg(religion)::religion ELSE religion END,
    marital_status = CASE WHEN @set_marital_status::boolean THEN sqlc.narg(marital_status)::marital_status ELSE marital_status END,
    blood_type = CASE WHEN @set_blood_type::boolean THEN sqlc.narg(blood_type)::blood_type ELSE blood_type END,
    grade = CASE WHEN @set_grade::boolean THEN sqlc.narg(grade)::text ELSE grade END,
    employee_class = CASE WHEN @set_employee_class::boolean THEN sqlc.narg(employee_class)::text ELSE employee_class END,
    job_level = CASE WHEN @set_job_level::boolean THEN sqlc.narg(job_level)::text ELSE job_level END,
    nik = CASE WHEN @set_nik::boolean THEN sqlc.narg(nik)::text ELSE nik END,
    address_id_card = CASE WHEN @set_address_id_card::boolean THEN sqlc.narg(address_id_card)::text ELSE address_id_card END,
    address_residential = CASE WHEN @set_address_residential::boolean THEN sqlc.narg(address_residential)::text ELSE address_residential END,
    updated_at = now()
WHERE id = @id;

-- name: GetEmployeeSensitive :one
-- The reveal (BR44). The caller checks the permission and the company scope.
SELECT id, employee_number, company_id, nik, address_id_card, address_residential FROM employees WHERE id = @id;

-- name: UpdateProfileName :exec
-- Keeps the profile name of the login account in step with the full name (create splits it the same way).
UPDATE users SET first_name = @first_name, last_name = sqlc.narg(last_name)::text, updated_at = now()
WHERE account_id = @account_id;

-- ── the state change (BR5, BR6, BR12, D12) ───────────────────────────────────────────────────────────

-- name: GetEmployeeState :one
-- A read without a lock. The state change reads the state here, checks the transition, then takes the row
-- lock and compares: another request that moved the employee in between answers 409 (E-AC8).
SELECT id, employee_number, company_id, account_id, status FROM employees WHERE id = @id;

-- name: GetReasonForMove :one
SELECT id, active FROM reference_list_items WHERE kind = 'status_change_reason' AND id = @id;

-- name: UpdateEmployeeStatus :execrows
-- The conditional update (D12): it matches only while the state is still the one that the caller checked.
-- A CANCELLED employee has no account any more, so the same statement clears the link (BR12).
UPDATE employees SET
    status = @to_status::employee_status,
    account_id = CASE WHEN @clear_account::boolean THEN NULL ELSE account_id END,
    updated_at = now()
WHERE id = @id AND status = @from_status::employee_status;

-- name: ListDueStarts :many
-- The employees that the daily start job looks at (flow.md → Jobs): PRE_ONBOARDING with a join date that came.
-- Keyset order by id, so a row that stays (a failed required-field check) is not read again in the same run.
SELECT id FROM employees
WHERE status = 'PRE_ONBOARDING' AND join_date <= @today::date AND id > @after_id::text
ORDER BY id
LIMIT @row_limit;

-- ── the password deadline job (flow.md → Password deadline; plan T20; BR37, BR38) ───────────────────

-- name: ListAccountsPastDeadline :many
-- The accounts that the daily deadline job looks at: ACTIVE with the flag and a period that began at or before the
-- cutoff (now minus the deadline days). A SUSPENDED account (resign, state change, or already locked) never matches.
-- Keyset order by account id, so a row that fails or is skipped is not read again in the same run.
-- LEFT JOIN: an account with no employee (User-menu create, UA-BR1, A11) is selected too. Its employee columns are
-- null; `has_employee` tells the job which lock path to take, so a null id is never read as "employee deleted".
SELECT a.id AS account_id, (e.id IS NOT NULL)::boolean AS has_employee,
       COALESCE(e.id, '')::text AS employee_id, COALESCE(e.employee_number, '')::text AS employee_number,
       COALESCE(e.company_id, '')::text AS company_id
FROM accounts a
LEFT JOIN employees e ON e.account_id = a.id
WHERE a.status = 'ACTIVE' AND a.must_change_password AND a.default_password_since <= @cutoff::timestamptz
  AND a.id > @after_id::text
ORDER BY a.id
LIMIT @row_limit;

-- name: ListEmployeeManageHolders :many
-- The active accounts that hold `employee:manage` and have the company in scope (BR38): the access list names it, or
-- the role holds `company:access:all`. A system position holds every key.
SELECT a.id
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.status = 'ACTIVE'
  AND (p.is_system OR @permission::text = ANY(r.permissions))
  AND (p.is_system OR @all_key::text = ANY(r.permissions)
       OR EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id AND ac.company_id = @company_id::text))
ORDER BY a.id ASC;

-- name: ListUserUpdateHolders :many
-- The notice of an account with no employee (A11, user BR1): the active accounts that hold `user:update` and see the
-- target account. An all-scope holder (the all key, or a system Position) always sees it. A holder with a company access
-- list sees it only when the target is not a system Position, not the developer Role, holds no all key, and its list
-- shares a company with the holder list. An empty list on the target reaches the all-scope holders only.
SELECT a.id
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.status = 'ACTIVE'
  AND (p.is_system OR @permission::text = ANY(r.permissions))
  AND (
      p.is_system OR @all_key::text = ANY(r.permissions)
      OR EXISTS (
          SELECT 1
          FROM accounts t
          JOIN roles tr ON tr.id = t.role_id
          JOIN positions tp ON tp.id = tr.position_id
          WHERE t.id = @target_account_id::text
            AND NOT tp.is_system
            AND tr.slug <> 'developer'
            AND NOT (@all_key::text = ANY(tr.permissions))
            AND EXISTS (
                SELECT 1 FROM account_companies hc
                JOIN account_companies tc ON tc.company_id = hc.company_id
                WHERE hc.account_id = a.id AND tc.account_id = t.id)
      )
  )
ORDER BY a.id ASC;

-- ── import: the publish worker (flow.md → Import batch; plan T9) ─────────────────────────────────────

-- name: SetImportTimeouts :exec
-- flow.md rule 7: the hard limits of the publish transaction. set_config with is_local true is SET LOCAL,
-- so the values end with the transaction. The values are text such as '10000ms'.
SELECT set_config('lock_timeout', @lock_timeout::text, true), set_config('statement_timeout', @statement_timeout::text, true);

-- name: GetImportBatch :one
-- A plain read. The worker uses it before the transaction to stop early; the write calls use LockImportBatch.
SELECT id, status, uploader_account_id, uploader_name, content_hash, approved_content_hash, total_rows, ready_rows,
       duplicate_rows, created_count
FROM employee_import_batches
WHERE id = @id;

-- name: LockImportBatch :one
-- Lock step 0 of the import: the batch row, FOR UPDATE, before every other lock (flow.md → Lock order of the import).
SELECT id, status, uploader_account_id, uploader_name, content_hash, approved_content_hash, total_rows, ready_rows,
       duplicate_rows, created_count
FROM employee_import_batches
WHERE id = @id
FOR UPDATE;

-- name: TransitionImportBatch :execrows
-- One conditional move of the state (D12); the caller checks the row count. created_count, failed_code, and
-- failed_row_number change only when given. The time columns follow the target state. PUBLISHED and FAILED stamp
-- rows_purged_at: the caller deletes the staged rows in the same transaction (BR36).
UPDATE employee_import_batches SET
    status = @to_status::employee_import_status,
    created_count = COALESCE(sqlc.narg(created_count)::int, created_count),
    failed_code = COALESCE(sqlc.narg(failed_code)::text, failed_code),
    failed_row_number = COALESCE(sqlc.narg(failed_row_number)::int, failed_row_number),
    publish_started_at = CASE WHEN @to_status::employee_import_status = 'PUBLISHING' THEN now() ELSE publish_started_at END,
    publish_finished_at = CASE WHEN @to_status::employee_import_status IN ('PUBLISHED', 'FAILED') THEN now() ELSE publish_finished_at END,
    rows_purged_at = CASE WHEN @to_status::employee_import_status IN ('PUBLISHED', 'FAILED') THEN now() ELSE rows_purged_at END,
    updated_at = now()
WHERE id = @id AND status = @from_status::employee_import_status;

-- name: ListImportRowsForPublish :many
-- The READY rows of the batch in the order of the publish: (company_id, row_number), so the counter rows are
-- taken in ascending company id and the numbers of one company follow the file order (BR32, AC66).
-- The publish writes the tidied values (BR47) and the mapped values (BR45); the raw cell is the fallback of a
-- row that has no tidied value.
SELECT id, row_number, company_id, division_id, position_id, location_id, employee_type_id, work_arrangement_id,
       manager_id,
       COALESCE(full_name_tidy, full_name) AS full_name, COALESCE(preferred_name_tidy, preferred_name) AS preferred_name,
       email, join_date, birth_date, COALESCE(gender_value::text, '')::text AS gender, phone, personal_email,
       employee_number_value, resign_date, is_resigned,
       COALESCE(birth_place_tidy, birth_place) AS birth_place,
       religion_value, marital_status_value, blood_type_value,
       nik, address_id_card, address_residential, grade, employee_class, job_level,
       creates_position, creates_jabatan, COALESCE(position_tidy, position_name) AS position_text
FROM employee_import_rows
WHERE batch_id = @batch_id AND state = 'READY'
ORDER BY company_id, row_number;

-- name: CountImportAccountRows :one
-- The READY rows of the batch by kind: a row without a resign date makes an account that can log in and needs a
-- random password (BR53); a resign row gets an unusable hash.
SELECT (count(*) FILTER (WHERE NOT is_resigned))::int AS login_rows,
       (count(*) FILTER (WHERE is_resigned))::int AS resign_rows
FROM employee_import_rows WHERE batch_id = @batch_id AND state = 'READY';

-- name: ListBatchesToExpire :many
-- The cleanup job (BR36): the STAGED and SUBMITTED batches whose last update is at or before the cutoff (the run time minus expiry_days).
-- Oldest first, so a capped page makes progress and the next run takes the rest.
SELECT id FROM employee_import_batches
WHERE status IN ('STAGED', 'SUBMITTED')
  AND updated_at <= @cutoff::timestamptz
ORDER BY updated_at, id
LIMIT @row_limit;

-- name: ExpireImportBatch :execrows
-- One conditional move to EXPIRED (D12): the caller holds the batch row lock and checks the row count. The state and
-- the age are checked again, so a decision that won the lock first is not overwritten.
UPDATE employee_import_batches SET status = 'EXPIRED', rows_purged_at = now(), updated_at = now()
WHERE id = @id AND status IN ('STAGED', 'SUBMITTED')
  AND updated_at <= @cutoff::timestamptz;

-- name: DeleteStaleImportCredentials :execrows
-- BR55: the credential files that nobody downloaded within credential_ttl_hours. One statement that reads no ciphertext.
DELETE FROM employee_import_credentials WHERE created_at <= @cutoff::timestamptz;

-- name: LockImportCredentials :one
-- The one-time download (BR55): the stored file of the batch, FOR UPDATE, so two parallel calls serialize on the row
-- and only the first one reads it. Lock order: the batch row (step 0) comes first.
SELECT ciphertext, account_count FROM employee_import_credentials WHERE batch_id = @batch_id FOR UPDATE;

-- name: DeleteImportCredentials :execrows
-- The download deletes the file in the transaction that decrypted it (BR55).
DELETE FROM employee_import_credentials WHERE batch_id = @batch_id;

-- name: InsertImportCredentials :exec
-- The encrypted credential file (BR55): AES-256-GCM output, one row for each batch, in the publish transaction.
INSERT INTO employee_import_credentials (batch_id, ciphertext, account_count)
VALUES (@batch_id, @ciphertext, @account_count);

-- name: ListCredentialEntryInfo :many
-- The values of the credential file that the create does not return: the generated username of each new account.
SELECT x.id, x.employee_number, x.full_name, to_char(x.join_date, 'YYYY-MM-DD')::text AS active_from,
       COALESCE(l.identifier, '')::text AS username
FROM employees x
LEFT JOIN login_identifiers l ON l.account_id = x.account_id AND l.kind = 'USERNAME' AND l.retired_at IS NULL
WHERE x.id = ANY(@ids::text[]);

-- name: DeleteImportRowsOfBatch :execrows
-- Rule 12 and 13 (r2): the staged rows hold personal data of people who may never become employees, so they go
-- when the batch reaches its final state, in the same transaction as the state change (BR36).
DELETE FROM employee_import_rows WHERE batch_id = @batch_id;

-- name: ListTakenEmployeeNumbers :many
-- One batched read for the BR33 re-check: the file numbers that an employee holds now.
SELECT employee_number FROM employees WHERE employee_number = ANY(@numbers::text[]);

-- name: ListImportRowCells :many
-- Every row of the batch with its 27 raw cells in the order of the spec enum EmployeeImportColumn, as one JSON
-- array (a SQL NULL is a JSON null). The content hash is computed from these (api.md); DUPLICATE rows are part of it.
SELECT row_number,
       jsonb_build_array(company_code, employee_number, full_name, preferred_name, email, join_date, resign_date,
                         birth_date, birth_place, gender, religion, marital_status, blood_type, nik, phone,
                         personal_email, address_id_card, address_residential, division_name, position_name,
                         location_code, employee_type, work_arrangement, manager_number, grade, employee_class,
                         job_level)::jsonb AS cells
FROM employee_import_rows
WHERE batch_id = @batch_id
ORDER BY row_number;

-- name: SetImportRowEmployee :execrows
-- The partial unique index on employee_id refuses a second row for the same employee (BR35).
UPDATE employee_import_rows SET employee_id = @employee_id WHERE id = @id AND employee_id IS NULL;

-- name: ListTakenAccountEmails :many
-- One batched read for the BR33 re-check: the login emails that an account already holds.
SELECT email FROM accounts WHERE email = ANY(@emails::text[]);

-- name: GetImportUploaderAccess :one
-- The access of the uploader from the database, never from a token (BR33; the same read as accountadmin.ReadActorAccess).
SELECT a.id, a.email, a.status::text AS status, r.permissions, p.is_system AS position_is_system
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.id = @id;

-- ── import: the upload service (flow.md → Upload and staging sequence; plan T12) ─────────────────────

-- name: InsertImportBatch :one
-- The batch row of a new upload, STAGED. A taken reference inserts nothing (no row): the caller makes a new one and
-- tries again, so a unique violation never aborts the transaction (D03).
INSERT INTO employee_import_batches (
    reference, status, uploader_account_id, uploader_name, template_version, source_format, batch_company_id,
    default_work_arrangement_id, content_hash, total_rows, ready_rows, duplicate_rows, warning_rows, error_rows,
    new_position_count, new_jabatan_count, resign_count, file_number_count, auto_number_count, updated_at)
VALUES (
    @reference, 'STAGED', @uploader_account_id, @uploader_name, @template_version, @source_format::employee_import_source,
    sqlc.narg(batch_company_id)::text, sqlc.narg(default_work_arrangement_id)::text, @content_hash,
    @total_rows, @ready_rows, @duplicate_rows, @warning_rows, @error_rows,
    @new_position_count, @new_jabatan_count, @resign_count, @file_number_count, @auto_number_count, now())
ON CONFLICT (reference) DO NOTHING
RETURNING id, created_at, updated_at;

-- name: InsertImportRows :exec
-- Every staged row of the batch in one statement (D09): the rows come as one JSON array whose keys are the column
-- names, so the statement has no parameter per cell. The caller sets id and batch_id on each element.
INSERT INTO employee_import_rows
SELECT (jsonb_populate_recordset(NULL::employee_import_rows, @rows::jsonb)).*;

-- name: ResolveImportMasterData :many
-- The master data that the rows name, in one read (BR28, D09): the companies by code, the visible divisions by
-- name, the locations of those companies by code or name, and the employee types and work arrangements by code or
-- name. Every key is lower case (the company code is upper case). The caller keeps the match that it needs.
SELECT 'COMPANY'::text AS kind, c.id, c.id AS company_id, c.code, c.legal_name AS name
FROM companies c
WHERE c.active AND c.code = ANY(@company_codes::text[])
UNION ALL
SELECT 'DIVISION'::text, d.id, ''::text, ''::text, d.name
FROM divisions d
WHERE d.deleted_at IS NULL AND lower(btrim(d.name)) = ANY(@division_names::text[])
UNION ALL
SELECT 'LOCATION'::text, l.id, l.company_id, l.code, l.name
FROM locations l
WHERE l.active AND l.company_id IN (SELECT id FROM companies WHERE code = ANY(@company_codes::text[]))
  AND (lower(l.code) = ANY(@location_keys::text[]) OR lower(btrim(l.name)) = ANY(@location_keys::text[]))
UNION ALL
SELECT 'EMPLOYEE_TYPE'::text, r.id, ''::text, r.code, r.name
FROM reference_list_items r
WHERE r.kind = 'employee_type' AND r.active
  AND (lower(r.code) = ANY(@employee_type_keys::text[]) OR lower(btrim(r.name)) = ANY(@employee_type_keys::text[]))
UNION ALL
SELECT 'WORK_ARRANGEMENT'::text, r.id, ''::text, r.code, r.name
FROM reference_list_items r
WHERE r.kind = 'work_arrangement' AND r.active
  AND (lower(r.code) = ANY(@work_arrangement_keys::text[]) OR lower(btrim(r.name)) = ANY(@work_arrangement_keys::text[]));

-- name: ResolvePositionsAndJabatan :many
-- The positions that the rows name (by name, without case) and the Jabatan of each in the divisions of the rows
-- (BR50). A position with no Jabatan in those divisions comes once with an empty role id.
SELECT p.id AS position_id, p.name AS position_name, p.is_system,
       COALESCE(r.id, '')::text AS role_id, COALESCE(r.division_id, '')::text AS division_id,
       COALESCE(r.slug, '')::text AS role_slug, COALESCE(r.permissions, '{}')::text[] AS permissions
FROM positions p
LEFT JOIN roles r ON r.position_id = p.id AND r.division_id = ANY(@division_ids::text[])
WHERE lower(btrim(p.name)) = ANY(@names::text[]);

-- name: FindNameBirthMatches :many
-- BR34: the employees that have the same full name (without case) and birth date as a row of the same company.
SELECT DISTINCT e.company_id, lower(btrim(e.full_name))::text AS name, e.birth_date::date AS birth_date
FROM employees e
WHERE e.birth_date IS NOT NULL AND e.company_id = ANY(@company_ids::text[])
  AND lower(btrim(e.full_name)) = ANY(@names::text[]);

-- name: FindImportManagers :many
-- BR51: the employees that a manager cell can name, by employee number or, for a Talenta file, by full name.
-- The caller keeps the ones of the row company.
SELECT e.id, e.company_id, e.employee_number, lower(btrim(e.full_name))::text AS name
FROM employees e
WHERE e.employee_number = ANY(@numbers::text[]) OR lower(btrim(e.full_name)) = ANY(@names::text[]);

-- name: ListStatusHistory :many
SELECT h.id, h.from_status, h.to_status, h.reason_id, r.name AS reason_name, h.note, h.actor_name, h.created_at
FROM employee_status_history h
JOIN reference_list_items r ON r.kind = h.reason_kind AND r.id = h.reason_id
WHERE h.employee_id = @employee_id
ORDER BY h.created_at DESC, h.id DESC;

-- ── import: the batch company set and the readers (flow.md → Upload and staging sequence; plan T12, T13) ────────

-- name: InsertImportBatchCompanies :exec
-- The stored company set of a batch (BR25, r11): the distinct companies that its rows resolved to, written in the
-- transaction of the rows. It stays after the rows are deleted (BR36) and is the one source of the batch scope.
INSERT INTO employee_import_batch_companies (batch_id, company_id)
SELECT @batch_id::text, c FROM unnest(@company_ids::text[]) AS c
ON CONFLICT DO NOTHING;

-- name: ListImportBatches :many
-- The batch list (BR40). The scope clause is the same for every reader (BR25, D-G): the uploader reads its own
-- batch; any other reader needs a non-empty stored set whose companies are all in its list (or the all scope).
-- `uploader_me` only narrows. Stable order with an id tie-break (D10).
SELECT b.*
FROM employee_import_batches b
WHERE (b.uploader_account_id = @me::text
       OR (EXISTS (SELECT 1 FROM employee_import_batch_companies bc WHERE bc.batch_id = b.id)
           AND (@scope_all::boolean
                OR NOT EXISTS (SELECT 1 FROM employee_import_batch_companies bc
                               WHERE bc.batch_id = b.id AND bc.company_id <> ALL(@company_ids::text[])))))
  AND (sqlc.narg(status)::text IS NULL OR b.status::text = sqlc.narg(status)::text)
  AND (NOT @uploader_me::boolean OR b.uploader_account_id = @me::text)
ORDER BY
  CASE WHEN @sort_by::text = 'created_at' AND @sort_order::text = 'asc' THEN b.created_at END ASC,
  CASE WHEN @sort_by::text = 'created_at' AND @sort_order::text = 'desc' THEN b.created_at END DESC,
  CASE WHEN @sort_by::text = 'status' AND @sort_order::text = 'asc' THEN b.status::text END ASC,
  CASE WHEN @sort_by::text = 'status' AND @sort_order::text = 'desc' THEN b.status::text END DESC,
  CASE WHEN @sort_by::text = 'total_rows' AND @sort_order::text = 'asc' THEN b.total_rows END ASC,
  CASE WHEN @sort_by::text = 'total_rows' AND @sort_order::text = 'desc' THEN b.total_rows END DESC,
  b.id ASC
LIMIT @row_limit OFFSET @row_offset;

-- name: CountImportBatches :one
SELECT count(*)
FROM employee_import_batches b
WHERE (b.uploader_account_id = @me::text
       OR (EXISTS (SELECT 1 FROM employee_import_batch_companies bc WHERE bc.batch_id = b.id)
           AND (@scope_all::boolean
                OR NOT EXISTS (SELECT 1 FROM employee_import_batch_companies bc
                               WHERE bc.batch_id = b.id AND bc.company_id <> ALL(@company_ids::text[])))))
  AND (sqlc.narg(status)::text IS NULL OR b.status::text = sqlc.narg(status)::text)
  AND (NOT @uploader_me::boolean OR b.uploader_account_id = @me::text);

-- name: ReadImportBatch :one
-- One batch for a reader: the same scope clause. A batch outside the scope is "no row", which the caller answers as 404.
SELECT b.*
FROM employee_import_batches b
WHERE b.id = @id
  AND (b.uploader_account_id = @me::text
       OR (EXISTS (SELECT 1 FROM employee_import_batch_companies bc WHERE bc.batch_id = b.id)
           AND (@scope_all::boolean
                OR NOT EXISTS (SELECT 1 FROM employee_import_batch_companies bc
                               WHERE bc.batch_id = b.id AND bc.company_id <> ALL(@company_ids::text[])))));

-- name: ListImportBatchCompanies :many
-- The stored company sets of a page of batches, in one statement (D09).
SELECT bc.batch_id, c.id AS company_id, c.code AS company_code, c.legal_name AS company_name
FROM employee_import_batch_companies bc
JOIN companies c ON c.id = bc.company_id
WHERE bc.batch_id = ANY(@batch_ids::text[])
ORDER BY bc.batch_id, c.code;

-- name: ListImportNewObjects :many
-- BR50: the positions and Jabatan that the publish creates, one line per name and division, for a page of batches.
-- Only a batch that still holds rows has any (the rows go at the final state).
SELECT r.batch_id, 'POSITION'::text AS kind, COALESCE(r.position_tidy, r.position_name, '')::text AS name,
       d.name AS division_name, count(*)::int AS row_count
FROM employee_import_rows r
JOIN divisions d ON d.id = r.division_id
WHERE r.batch_id = ANY(@batch_ids::text[]) AND r.state = 'READY' AND r.creates_position
GROUP BY r.batch_id, COALESCE(r.position_tidy, r.position_name, ''), d.name, r.division_id
UNION ALL
SELECT r.batch_id, 'JABATAN'::text, COALESCE(r.position_tidy, r.position_name, '')::text, d.name, count(*)::int
FROM employee_import_rows r
JOIN divisions d ON d.id = r.division_id
WHERE r.batch_id = ANY(@batch_ids::text[]) AND r.state = 'READY' AND r.creates_jabatan
GROUP BY r.batch_id, COALESCE(r.position_tidy, r.position_name, ''), d.name, r.division_id
ORDER BY 1, 2, 3, 4;

-- name: ListImportCredentialBatches :many
-- The batches of a page whose credential file exists and is younger than credential_ttl_hours (BR55). The row time
-- is the database time, so the age is measured by the database clock too. It reads no ciphertext.
SELECT batch_id FROM employee_import_credentials
WHERE batch_id = ANY(@batch_ids::text[]) AND created_at > now() - make_interval(hours => @ttl_hours::int);

-- name: ListImportRows :many
-- The staged rows of one batch for a reader (BR28, BR44): the tidied and mapped values, the NIK masked in SQL so the
-- full value never leaves the database, and no address. One status tab at a time.
SELECT r.row_number, r.state::text AS state, r.has_warning, r.issues::text AS issues,
       r.company_code, COALESCE(r.full_name_tidy, r.full_name) AS full_name,
       COALESCE(r.preferred_name_tidy, r.preferred_name) AS preferred_name, r.email, r.join_date, r.birth_date,
       COALESCE(r.gender_value::text, r.gender) AS gender, r.phone, r.personal_email, r.division_name,
       COALESCE(r.position_tidy, r.position_name) AS position_name, r.location_code, r.employee_type,
       r.work_arrangement, r.manager_number, r.employee_number_value, r.resign_date,
       COALESCE(r.birth_place_tidy, r.birth_place) AS birth_place,
       COALESCE(r.religion_value::text, r.religion) AS religion,
       COALESCE(r.marital_status_value::text, r.marital_status) AS marital_status,
       COALESCE(r.blood_type_value::text, r.blood_type) AS blood_type,
       (CASE WHEN r.nik IS NULL THEN ''
             WHEN char_length(r.nik) <= 4 THEN repeat('*', char_length(r.nik))
             ELSE repeat('*', char_length(r.nik) - 4) || right(r.nik, 4) END)::text AS nik_masked,
       r.grade, r.employee_class, r.job_level
FROM employee_import_rows r
WHERE r.batch_id = @batch_id
  AND (@tab::text = 'all'
       OR (@tab::text = 'error' AND r.state = 'ERROR')
       OR (@tab::text = 'duplicate' AND r.state = 'DUPLICATE')
       OR (@tab::text = 'ready' AND r.state = 'READY')
       OR (@tab::text = 'warning' AND r.has_warning))
ORDER BY
  CASE WHEN @sort_order::text = 'asc' THEN r.row_number END ASC,
  CASE WHEN @sort_order::text = 'desc' THEN r.row_number END DESC
LIMIT @row_limit OFFSET @row_offset;

-- name: CountImportRows :one
SELECT count(*)
FROM employee_import_rows r
WHERE r.batch_id = @batch_id
  AND (@tab::text = 'all'
       OR (@tab::text = 'error' AND r.state = 'ERROR')
       OR (@tab::text = 'duplicate' AND r.state = 'DUPLICATE')
       OR (@tab::text = 'ready' AND r.state = 'READY')
       OR (@tab::text = 'warning' AND r.has_warning));

-- ── import: submit, approve, reject, and cancel (flow.md → Batch state machine; plan T14) ────────────

-- name: LockImportBatchForDecision :one
-- Lock step 0 of the import (flow.md → Lock order of the import): the whole batch row, FOR UPDATE, so a decision
-- reads the counts and the hashes of the state that it then moves (D12, D14).
SELECT * FROM employee_import_batches WHERE id = @id FOR UPDATE;

-- name: UpdateImportDecision :execrows
-- One conditional move of a decision (D12); the caller checks the row count. The columns that belong to the target
-- state change only for that state: submit stores the actor, the time, and the acknowledgement of the warnings;
-- approve and reject store the decider, the time, and the reason; approve stores the approved hash; reject and
-- cancel stamp the purge time of the rows that the same transaction deletes (BR36).
UPDATE employee_import_batches SET
    status = @to_status::employee_import_status,
    submitted_at = CASE WHEN @to_status::employee_import_status = 'SUBMITTED' THEN now() ELSE submitted_at END,
    submitted_by = CASE WHEN @to_status::employee_import_status = 'SUBMITTED' THEN @actor_id::text ELSE submitted_by END,
    warnings_ack_at = CASE WHEN @to_status::employee_import_status = 'SUBMITTED' AND @acknowledged::boolean THEN now() ELSE warnings_ack_at END,
    warnings_ack_by = CASE WHEN @to_status::employee_import_status = 'SUBMITTED' AND @acknowledged::boolean THEN @actor_id::text ELSE warnings_ack_by END,
    decided_by_account_id = CASE WHEN @to_status::employee_import_status IN ('APPROVED', 'REJECTED') THEN @actor_id::text ELSE decided_by_account_id END,
    decided_by_name = CASE WHEN @to_status::employee_import_status IN ('APPROVED', 'REJECTED') THEN @actor_name::text ELSE decided_by_name END,
    decided_at = CASE WHEN @to_status::employee_import_status IN ('APPROVED', 'REJECTED') THEN now() ELSE decided_at END,
    decision_reason = CASE WHEN @to_status::employee_import_status = 'REJECTED' THEN sqlc.narg(reason)::text ELSE decision_reason END,
    approved_content_hash = CASE WHEN @to_status::employee_import_status = 'APPROVED' THEN @content_hash::text ELSE approved_content_hash END,
    rows_purged_at = CASE WHEN @to_status::employee_import_status IN ('REJECTED', 'CANCELLED') THEN now() ELSE rows_purged_at END,
    updated_at = now()
WHERE id = @id AND status::text = ANY(@from_statuses::text[]);

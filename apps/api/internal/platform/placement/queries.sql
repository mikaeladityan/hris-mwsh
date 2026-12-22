-- Queries of the shared assignment write code (plan N3, T13). The caller passes the DBTX, so every query runs
-- in the caller's transaction. Lock order (D14, employee/flow.md): company advisory lock (step 2), then the
-- employee row (step 3).

-- ── locks ─────────────────────────────────────────────────────────────────────

-- name: LockCompany :exec
-- Lock step 2: one advisory lock per company serialises the manager cycle check (BR6). Namespace 7305001 is
-- private to placement. Holders of the other namespaces: rbac 7301001-7301003, 7302001 (account sessions), and
-- 7304001; settings 7303001-7303003; organization (branch be-organization) 7306001.
SELECT pg_advisory_xact_lock(7305001::int, hashtext(sqlc.arg(company_id)::text));

-- name: GetEmployeeCompany :one
-- A plain read of the company, to take step 2 before step 3. The company of an employee never changes (no transfer).
SELECT company_id FROM employees WHERE id = sqlc.arg(id)::text;

-- name: LockEmployee :one
-- Lock step 3: the employee row.
SELECT id, company_id, status::text AS status
FROM employees
WHERE id = sqlc.arg(id)::text
FOR UPDATE;

-- ── reference checks (BR5, BR7) ───────────────────────────────────────────────

-- name: GetReferenceItem :one
SELECT id, code, active
FROM reference_list_items
WHERE id = sqlc.arg(id)::text AND kind = sqlc.arg(kind)::text;

-- name: GetDivision :one
SELECT id, (deleted_at IS NULL)::boolean AS active
FROM divisions
WHERE id = sqlc.arg(id)::text;

-- name: GetPosition :one
SELECT id FROM positions WHERE id = sqlc.arg(id)::text;

-- name: GetLocation :one
SELECT id, company_id, active, time_zone
FROM locations
WHERE id = sqlc.arg(id)::text;

-- name: GetManager :one
SELECT id, company_id FROM employees WHERE id = sqlc.arg(id)::text;

-- ── history reads ─────────────────────────────────────────────────────────────

-- name: CountLiveAssignments :one
SELECT count(*)::int AS live
FROM employee_assignments
WHERE employee_id = sqlc.arg(employee_id)::text AND cancelled_at IS NULL;

-- name: FindOpenAssignmentOfType :one
-- The live row of the type that has no end date: the row that a new row of the same type closes (BR8).
SELECT id, lower(period)::date AS starts_on
FROM employee_assignments
WHERE employee_id = sqlc.arg(employee_id)::text
  AND assignment_type_kind = 'assignment_type'
  AND assignment_type_id = sqlc.arg(assignment_type_id)::text
  AND cancelled_at IS NULL
  AND upper_inf(period);

-- name: ManagerChainCycle :one
-- BR6: walk up the manager chain from the new manager. A hop counts only when its row overlaps the dates that all
-- earlier hops and the new row share, so the check is true when one date exists on which the chain loops back.
-- The depth bound stops a loop in old data.
WITH RECURSIVE chain(manager_id, span, depth) AS (
    SELECT sqlc.arg(manager_id)::text,
           daterange(sqlc.arg(starts_on)::date, sqlc.narg(ends_on)::date, '[)'),
           1
    UNION ALL
    SELECT a.manager_id, c.span * a.period, c.depth + 1
    FROM chain c
    JOIN employee_assignments a ON a.employee_id = c.manager_id
    WHERE a.cancelled_at IS NULL
      AND a.manager_id IS NOT NULL
      AND a.period && c.span
      AND c.depth < 100
)
SELECT EXISTS (SELECT 1 FROM chain WHERE manager_id = sqlc.arg(employee_id)::text)::boolean AS cycle;

-- ── Jabatan (BR12, T14) ───────────────────────────────────────────────────────

-- name: GetJabatanOfPair :one
-- A Jabatan (role) is the unique pair of a division and a position (roles_division_id_position_id_key).
SELECT id FROM roles WHERE division_id = sqlc.arg(division_id)::text AND position_id = sqlc.arg(position_id)::text;

-- name: GetEmployeeAccountID :one
SELECT account_id FROM employees WHERE id = sqlc.arg(id)::text;

-- name: GetAccountRoleID :one
SELECT role_id FROM accounts WHERE id = sqlc.arg(id)::text;

-- name: SetAccountRole :execrows
-- Timestamps of accounts hold the UTC wall clock, as in the user module.
UPDATE accounts SET role_id = sqlc.arg(role_id)::text, updated_at = (now() AT TIME ZONE 'UTC') WHERE id = sqlc.arg(id)::text;

-- ── writes ────────────────────────────────────────────────────────────────────

-- name: CloseLiveAssignment :execrows
-- D12: a conditional UPDATE. It closes the row only while the row is still live and open. The end date is the
-- start of the new row (BR8). This is the only change to a live row.
UPDATE employee_assignments
SET period = daterange(lower(period), sqlc.arg(ends_on)::date, '[)'),
    updated_at = now()
WHERE id = sqlc.arg(id)::text
  AND cancelled_at IS NULL
  AND upper_inf(period)
  AND lower(period) < sqlc.arg(ends_on)::date;

-- name: InsertAssignment :one
-- The exclusion constraint employee_assignments_no_overlap refuses a second live row with the same priority (BR3).
INSERT INTO employee_assignments (
    employee_id, assignment_type_id, division_id, position_id, location_id, employee_type_id,
    work_arrangement_id, manager_id, priority, period, decided_by_account_id, decided_by_name, updated_at
) VALUES (
    sqlc.arg(employee_id)::text, sqlc.arg(assignment_type_id)::text, sqlc.arg(division_id)::text,
    sqlc.arg(position_id)::text, sqlc.arg(location_id)::text, sqlc.arg(employee_type_id)::text,
    sqlc.arg(work_arrangement_id)::text, sqlc.narg(manager_id)::text, sqlc.arg(priority)::int,
    daterange(sqlc.arg(starts_on)::date, sqlc.narg(ends_on)::date, '[)'),
    sqlc.arg(decided_by_account_id)::text, sqlc.arg(decided_by_name)::text, now()
)
RETURNING id;

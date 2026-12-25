-- Queries of the shared assignment write code (plan N3, T13). The caller passes the DBTX, so every query runs
-- in the caller's transaction. Lock order (D14, employee/flow.md): company advisory lock (step 2), then the
-- employee row (step 3).

-- ── locks ─────────────────────────────────────────────────────────────────────

-- name: LockCompany :exec
-- Lock step 2: the company lock of the manager cycle check (BR6).
-- Advisory lock namespace 7_305_001: see the lock namespace registry (backend-database).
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

-- ── effective placement (BR4, BR26, T15) ──────────────────────────────────────

-- name: GetEffectivePlacement :one
-- The company of the employee and the live assignment that applies on the date. The highest priority wins (BR4);
-- the latest start breaks a tie. The assignment columns are empty strings when no row applies on the date.
SELECT e.company_id,
       COALESCE(a.location_id, '')::text AS location_id,
       COALESCE(a.division_id, '')::text AS division_id,
       COALESCE(a.position_id, '')::text AS position_id,
       COALESCE(a.employee_type_id, '')::text AS employee_type_id,
       COALESCE(a.work_arrangement_id, '')::text AS work_arrangement_id
FROM employees e
LEFT JOIN LATERAL (
    SELECT location_id, division_id, position_id, employee_type_id, work_arrangement_id
    FROM employee_assignments
    WHERE employee_id = e.id
      AND cancelled_at IS NULL
      AND period @> sqlc.arg(business_date)::date
    ORDER BY priority DESC, lower(period) DESC
    LIMIT 1
) a ON true
WHERE e.id = sqlc.arg(id)::text;

-- name: GetManagerOfOnDate :one
-- T18: the manager of the effective assignment on the date. The rule is the one of GetEffectivePlacement: the highest
-- priority wins, the latest start breaks a tie, a cancelled row never applies. The effective row decides even when
-- its manager is empty. One statement; no row means that no assignment applies on the date.
SELECT manager_id
FROM employee_assignments
WHERE employee_id = sqlc.arg(employee_id)::text
  AND cancelled_at IS NULL
  AND period @> sqlc.arg(business_date)::date
ORDER BY priority DESC, lower(period) DESC
LIMIT 1;

-- name: SubordinateTree :many
-- T18: every direct and indirect report of the manager on the date, to the leaf. The effective row of each employee
-- on the date gives its manager (the rule of GetManagerOfOnDate). There is no depth cap of any kind (user decision
-- Q12): the path check ends a cycle in old data, and each level adds an employee that is not on the path yet, so the
-- recursion ends. The root is on its own path, so it never appears in its own tree. A module copies this CTE
-- (sqlc has no shared fragment) and joins `tree` to its own tables.
-- O8: each level reads only the candidates of the manager being walked, through the partial index
-- (manager_id, employee_id) WHERE cancelled_at IS NULL. A candidate row counts only when no other live row of the same
-- employee outranks it on the date (the rule of GetManagerOfOnDate; the no-overlap constraint makes priority unique
-- on a date, so the order is total). A row whose employee is already on the path is the closing edge of a cycle: it
-- is returned with is_cycle = true and the walk stops there. The caller logs it and drops it from the tree.
WITH RECURSIVE tree(employee_id, depth, path, is_cycle) AS (
    SELECT c.employee_id, 1, ARRAY[sqlc.arg(manager_id)::text, c.employee_id], c.employee_id = sqlc.arg(manager_id)::text
    FROM employee_assignments c
    WHERE c.manager_id = sqlc.arg(manager_id)::text
      AND c.cancelled_at IS NULL
      AND c.period @> sqlc.arg(business_date)::date
      AND NOT EXISTS (
          SELECT 1 FROM employee_assignments o
          WHERE o.employee_id = c.employee_id
            AND o.cancelled_at IS NULL
            AND o.period @> sqlc.arg(business_date)::date
            AND (o.priority, lower(o.period)) > (c.priority, lower(c.period))
      )
    UNION ALL
    SELECT c.employee_id, t.depth + 1, t.path || c.employee_id, c.employee_id = ANY(t.path)
    FROM tree t
    JOIN employee_assignments c ON c.manager_id = t.employee_id
    WHERE NOT t.is_cycle
      AND c.cancelled_at IS NULL
      AND c.period @> sqlc.arg(business_date)::date
      AND NOT EXISTS (
          SELECT 1 FROM employee_assignments o
          WHERE o.employee_id = c.employee_id
            AND o.cancelled_at IS NULL
            AND o.period @> sqlc.arg(business_date)::date
            AND (o.priority, lower(o.period)) > (c.priority, lower(c.period))
      )
)
SELECT employee_id::text AS employee_id, depth::int AS depth, is_cycle::bool AS is_cycle
FROM tree
ORDER BY depth, employee_id;

-- name: ResolveAudienceEmployeeIDs :many
-- Announcement audience (announcement BR6, BR8, D09): the ACTIVE employees that match, in one statement. The mode
-- 'employees' keeps the listed ids and ignores the filters; the mode 'filters' needs the company (empty list = every
-- company) and the effective assignment of the date (the GetEffectivePlacement predicate) to match each non-empty
-- dimension. OR inside one list, AND between lists. The division filter takes the listed divisions and every
-- descendant. An employee with no live row on the date has '' in each assignment column, so it matches only an empty
-- dimension. The caller passes the safety limit + 1 as row_limit.
WITH RECURSIVE division_tree(id) AS (
    SELECT d::text FROM unnest(sqlc.arg(division_ids)::text[]) AS d
    UNION
    SELECT c.id FROM divisions c JOIN division_tree t ON c.parent_id = t.id
)
SELECT e.id
FROM employees e
LEFT JOIN LATERAL (
    SELECT location_id, division_id, position_id, employee_type_id
    FROM employee_assignments
    WHERE employee_id = e.id
      AND cancelled_at IS NULL
      AND period @> sqlc.arg(business_date)::date
    ORDER BY priority DESC, lower(period) DESC
    LIMIT 1
) a ON true
WHERE e.status = 'ACTIVE'
  AND CASE sqlc.arg(mode)::text
    WHEN 'employees' THEN e.id = ANY(sqlc.arg(employee_ids)::text[])
    ELSE (cardinality(sqlc.arg(company_ids)::text[]) = 0 OR e.company_id = ANY(sqlc.arg(company_ids)::text[]))
      AND (cardinality(sqlc.arg(employee_type_ids)::text[]) = 0
           OR COALESCE(a.employee_type_id, '') = ANY(sqlc.arg(employee_type_ids)::text[]))
      AND (cardinality(sqlc.arg(position_ids)::text[]) = 0
           OR COALESCE(a.position_id, '') = ANY(sqlc.arg(position_ids)::text[]))
      AND (cardinality(sqlc.arg(location_ids)::text[]) = 0
           OR COALESCE(a.location_id, '') = ANY(sqlc.arg(location_ids)::text[]))
      AND (cardinality(sqlc.arg(division_ids)::text[]) = 0
           OR COALESCE(a.division_id, '') IN (SELECT id FROM division_tree))
  END
ORDER BY e.id
LIMIT sqlc.arg(row_limit)::int;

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

-- Overtime queries (plan T54). Tables: apps/api/migrations/00048_overtime.sql. Rules: docs/modules/overtime/data.md → Queries.
-- Only the service layer calls these (A04). Every list is N+1 free: names come by join (D09).
-- A time value the service owns (the clock, the zone) comes in as a parameter. No query reads now() for a business rule.

-- ===== Locks =====

-- name: LockEmployeeOrders :exec
-- The per-employee lock of the daily sum, the weekly sum, and the insert (flow.md section 2, rule 5; AC21).
-- Namespace 7_312_004 "overtime employee orders" (registry: .agents/skills/backend-database/references/queries.md → Lock namespace registry).
SELECT pg_advisory_xact_lock(7312004, hashtext(sqlc.arg(employee_id)::text));

-- name: LockOrder :one
SELECT * FROM overtime_orders WHERE id = sqlc.arg(id)::text FOR UPDATE;

-- name: LockRealization :one
-- The verification takes max(revision_no) + 1 under this lock (data.md → overtime_verifications).
SELECT * FROM overtime_realizations WHERE id = sqlc.arg(id)::text FOR UPDATE;

-- name: LockHolidayWork :one
-- The decision and the recompute lock the record row first (flow.md section 6, rule 6).
SELECT * FROM overtime_holiday_work WHERE id = sqlc.arg(id)::text FOR UPDATE;

-- name: LockHolidayWorkInScope :one
-- The decision locks only a record that the company access list can see, so a record outside the list never makes the call wait
-- on a lock of another company (tobo-r2-r2-s8-F1). The company is read again under FOR SHARE after the lock (HolidayWorkCompany),
-- because the employee can move while the call waits.
SELECT h.* FROM overtime_holiday_work h JOIN employees e ON e.id = h.employee_id
WHERE h.id = sqlc.arg(id)::text AND (sqlc.arg(scope_all)::boolean OR e.company_id = ANY (sqlc.arg(company_ids)::text[]))
FOR UPDATE OF h;

-- ===== Orders =====

-- name: InsertOrder :one
-- A new order is PENDING and points at the step that decides now (overtime_orders_pending_current_step_check).
-- The exclusion constraint overtime_orders_no_overlap answers a window that overlaps a live order (BR7, AC9).
INSERT INTO overtime_orders (
    reference, employee_id, company_id, created_by_employee_id, created_by_account_id, work_date, window_start, window_end,
    day_type, compensation, reason, status, current_step_order, workflow_version_id, idempotency_key, request_hash, updated_at
) VALUES (
    sqlc.arg(reference)::text, sqlc.arg(employee_id)::text, sqlc.arg(company_id)::text, sqlc.arg(created_by_employee_id)::text,
    sqlc.arg(created_by_account_id)::text, sqlc.arg(work_date)::date, sqlc.arg(window_start)::timestamptz, sqlc.arg(window_end)::timestamptz,
    sqlc.arg(day_type)::text, sqlc.arg(compensation)::text, sqlc.arg(reason)::text, 'PENDING', sqlc.arg(current_step_order)::int,
    sqlc.arg(workflow_version_id)::text, sqlc.arg(idempotency_key)::text, sqlc.arg(request_hash)::text, sqlc.arg(now)::timestamptz
)
RETURNING *;

-- name: GetOrder :one
SELECT * FROM overtime_orders WHERE id = sqlc.arg(id)::text;

-- name: GetOrderByCreateKey :one
-- The replay of a create (S11): one key per account.
SELECT * FROM overtime_orders
WHERE created_by_account_id = sqlc.arg(created_by_account_id)::text AND idempotency_key = sqlc.arg(idempotency_key)::text;

-- name: SetOrderCurrentStep :execrows
-- A step approval moves the pointer. The status and the version stay (row_version counts status changes only).
UPDATE overtime_orders
SET current_step_order = sqlc.arg(current_step_order)::int, updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)::text AND status = 'PENDING';

-- name: ApproveOrder :execrows
-- The last step approved. The window start must still be in the future, so an EXPIRED order never returns (AC27).
UPDATE overtime_orders
SET status = 'APPROVED', current_step_order = NULL, decided_at = sqlc.arg(now)::timestamptz,
    row_version = row_version + 1, updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)::text AND status = 'PENDING' AND window_start > sqlc.arg(now)::timestamptz;

-- name: RejectOrder :execrows
UPDATE overtime_orders
SET status = 'REJECTED', current_step_order = NULL, decided_at = sqlc.arg(now)::timestamptz,
    row_version = row_version + 1, updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)::text AND status = 'PENDING' AND window_start > sqlc.arg(now)::timestamptz;

-- name: AcceptOrder :execrows
-- Only the stored version, an APPROVED order, and a future window start pass. Zero rows: the service re-reads and answers 409.
UPDATE overtime_orders
SET status = 'ACTIVE', accepted_at = sqlc.arg(now)::timestamptz, accepted_by_account_id = sqlc.arg(account_id)::text,
    row_version = row_version + 1, updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)::text AND status = 'APPROVED' AND row_version = sqlc.arg(expected_version)::int
  AND window_start > sqlc.arg(now)::timestamptz;

-- name: DeclineOrder :execrows
-- The note is NULL when the employee gives none (amendment A8). The CHECK allows a note only on a DECLINED row.
UPDATE overtime_orders
SET status = 'DECLINED', decline_note = sqlc.narg(decline_note)::text,
    row_version = row_version + 1, updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)::text AND status = 'APPROVED' AND row_version = sqlc.arg(expected_version)::int
  AND window_start > sqlc.arg(now)::timestamptz;

-- name: CancelOrder :execrows
-- PENDING, APPROVED, or ACTIVE, before the window start. The accepted columns of an ACTIVE order stay (data.md → As built).
UPDATE overtime_orders
SET status = 'CANCELLED', current_step_order = NULL, cancelled_at = sqlc.arg(now)::timestamptz,
    row_version = row_version + 1, updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)::text AND status IN ('PENDING', 'APPROVED', 'ACTIVE') AND row_version = sqlc.arg(expected_version)::int
  AND window_start > sqlc.arg(now)::timestamptz;

-- name: ExpireOrder :execrows
-- The expiry job. An ACTIVE order never expires: it goes to realization.
UPDATE overtime_orders
SET status = 'EXPIRED', current_step_order = NULL, expired_at = sqlc.arg(now)::timestamptz,
    row_version = row_version + 1, updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)::text AND status IN ('PENDING', 'APPROVED') AND window_start <= sqlc.arg(now)::timestamptz;

-- name: ExpireOrders :many
-- The batch form of ExpireOrder (D09): one conditional UPDATE for the whole batch. It returns only the rows that moved, so
-- the steps and the notices follow those rows alone.
UPDATE overtime_orders
SET status = 'EXPIRED', current_step_order = NULL, expired_at = sqlc.arg(now)::timestamptz,
    row_version = row_version + 1, updated_at = sqlc.arg(now)::timestamptz
WHERE id = ANY (sqlc.arg(ids)::text[]) AND status IN ('PENDING', 'APPROVED') AND window_start <= sqlc.arg(now)::timestamptz
RETURNING id, reference, employee_id, created_by_account_id;

-- name: PlacementLocations :many
-- The work location of each (employee, date) pair in one read (D09). The rule is the one of GetEffectivePlacement in
-- platform/placement: the live assignment with the highest priority wins, the latest start breaks a tie. The location is
-- an empty string when no assignment applies on the date. An unknown employee has no row. The two arrays line up. The
-- zone of the location comes in the same read; it is empty when there is no location (the caller reads UTC, tobo-r2-r2-s5-F1).
SELECT p.employee_id::text AS employee_id, p.work_date::date AS work_date, COALESCE(a.location_id, '')::text AS location_id,
       COALESCE(l.time_zone, '')::text AS time_zone
FROM (
    SELECT unnest(sqlc.arg(employee_ids)::text[]) AS employee_id, unnest(sqlc.arg(work_dates)::date[]) AS work_date
) AS p
JOIN employees e ON e.id = p.employee_id
LEFT JOIN LATERAL (
    SELECT location_id
    FROM employee_assignments
    WHERE employee_id = p.employee_id AND cancelled_at IS NULL AND period @> p.work_date
    ORDER BY priority DESC, lower(period) DESC
    LIMIT 1
) a ON true
LEFT JOIN locations l ON l.id = a.location_id;

-- name: DueExpiry :many
-- PENDING and APPROVED orders whose window has started. A batch, locked with SKIP LOCKED (J01 to J03).
SELECT * FROM overtime_orders
WHERE status IN ('PENDING', 'APPROVED') AND window_start <= sqlc.arg(now)::timestamptz
ORDER BY window_start, id
LIMIT sqlc.arg(batch_size)::int
FOR UPDATE SKIP LOCKED;

-- name: DayWeekMinutes :one
-- BR5, BR6: the minutes of the live WORKDAY orders of one employee, for the local date and for the local week. A rest-day
-- order adds to no cap. The order being checked is left out (exclude_order_id). The week is a date range from the service (A8).
SELECT
    COALESCE(SUM(o.window_minutes) FILTER (WHERE o.work_date = sqlc.arg(work_date)::date), 0)::int AS day_minutes,
    COALESCE(SUM(o.window_minutes) FILTER (WHERE o.work_date BETWEEN sqlc.arg(week_from)::date AND sqlc.arg(week_to)::date), 0)::int AS week_minutes
FROM overtime_orders o
WHERE o.employee_id = sqlc.arg(employee_id)::text
  AND o.day_type = 'WORKDAY'
  AND o.status IN ('PENDING', 'APPROVED', 'ACTIVE')
  AND o.work_date BETWEEN sqlc.arg(week_from)::date AND sqlc.arg(week_to)::date
  AND (sqlc.narg(exclude_order_id)::text IS NULL OR o.id <> sqlc.narg(exclude_order_id)::text);

-- name: HasOverlappingOrder :one
-- The preview check of BR7: a live order of the employee whose window overlaps [window_start, window_end). The create call
-- does not need it: the exclusion constraint overtime_orders_no_overlap is the guard under the employee lock (D03).
-- The range is half open, like the constraint, so a window that starts where another ends does not overlap (AC9).
SELECT EXISTS (
    SELECT 1 FROM overtime_orders o
    WHERE o.employee_id = sqlc.arg(employee_id)::text
      AND o.status IN ('PENDING', 'APPROVED', 'ACTIVE')
      AND tstzrange(o.window_start, o.window_end) && tstzrange(sqlc.arg(window_start)::timestamptz, sqlc.arg(window_end)::timestamptz)
)::boolean AS overlaps;

-- name: LocationTimeZone :one
-- The IANA zone of a work location (data rule 1a). The work date of an order is the local date in this zone.
SELECT time_zone FROM locations WHERE id = sqlc.arg(id)::text;

-- name: ActiveOrderWindows :many
-- The OvertimeOrderReader answer (BR10): the windows of every ACTIVE order of the employee on the date, by start.
SELECT id, window_start, window_end
FROM overtime_orders
WHERE employee_id = sqlc.arg(employee_id)::text AND work_date = sqlc.arg(work_date)::date AND status = 'ACTIVE'
ORDER BY window_start, id;

-- name: ListOrders :many
-- The order list for the union of the rights of the caller (BR15, AC28). Each access path is its own SELECT and carries the
-- company access list itself. UNION removes a duplicate, so an order that two paths reach appears once. The count and the
-- paging run on the combined set. A path the caller does not hold is switched off by its parameter: has_hr_path, a null
-- tree_manager_id, or an empty step list. A hidden row never changes the count.
-- The tree path is the SubordinateTree CTE of platform/placement (sqlc has no shared fragment, so a module copies it).
-- The step path reads the stored step rows (the snapshot), not the tree on the read date.
-- sort_by is work_date or created_at and sort_order is asc or desc (D05): both come from an enum, never from the client text.
WITH RECURSIVE tree(employee_id, depth, path, is_cycle) AS (
    SELECT c.employee_id, 1, ARRAY[sqlc.narg(tree_manager_id)::text, c.employee_id], c.employee_id = sqlc.narg(tree_manager_id)::text
    FROM employee_assignments c
    WHERE c.manager_id = sqlc.narg(tree_manager_id)::text
      AND c.cancelled_at IS NULL
      AND c.period @> sqlc.arg(tree_date)::date
      AND NOT EXISTS (
          SELECT 1 FROM employee_assignments o
          WHERE o.employee_id = c.employee_id
            AND o.cancelled_at IS NULL
            AND o.period @> sqlc.arg(tree_date)::date
            AND (o.priority, lower(o.period)) > (c.priority, lower(c.period))
      )
    UNION ALL
    SELECT c.employee_id, t.depth + 1, t.path || c.employee_id, c.employee_id = ANY(t.path)
    FROM tree t
    JOIN employee_assignments c ON c.manager_id = t.employee_id
    WHERE NOT t.is_cycle
      AND c.cancelled_at IS NULL
      AND c.period @> sqlc.arg(tree_date)::date
      AND NOT EXISTS (
          SELECT 1 FROM employee_assignments o
          WHERE o.employee_id = c.employee_id
            AND o.cancelled_at IS NULL
            AND o.period @> sqlc.arg(tree_date)::date
            AND (o.priority, lower(o.period)) > (c.priority, lower(c.period))
      )
),
visible AS (
    SELECT o.id
    FROM overtime_orders o
    WHERE sqlc.arg(has_hr_path)::boolean
      AND (sqlc.arg(scope_all)::boolean OR o.company_id = ANY (sqlc.arg(company_ids)::text[]))
    UNION
    SELECT o.id
    FROM overtime_orders o
    JOIN tree t ON t.employee_id = o.employee_id AND NOT t.is_cycle
    WHERE (sqlc.arg(scope_all)::boolean OR o.company_id = ANY (sqlc.arg(company_ids)::text[]))
    UNION
    SELECT o.id
    FROM overtime_orders o
    JOIN overtime_order_steps s ON s.order_id = o.id
    WHERE (s.approver_employee_id = sqlc.narg(step_employee_id)::text OR s.permission_key = ANY (sqlc.arg(step_permission_keys)::text[]))
      AND (sqlc.arg(scope_all)::boolean OR o.company_id = ANY (sqlc.arg(company_ids)::text[]))
)
SELECT o.*, e.full_name AS employee_name, e.employee_number AS employee_number, (count(*) OVER ())::bigint AS total
FROM visible v
JOIN overtime_orders o ON o.id = v.id
JOIN employees e ON e.id = o.employee_id
WHERE (sqlc.narg(status)::text IS NULL OR o.status = sqlc.narg(status)::text)
  AND (sqlc.narg(employee_id)::text IS NULL OR o.employee_id = sqlc.narg(employee_id)::text)
  AND (sqlc.narg(order_id)::text IS NULL OR o.id = sqlc.narg(order_id)::text)
  AND (sqlc.narg(from_date)::date IS NULL OR o.work_date >= sqlc.narg(from_date)::date)
  AND (sqlc.narg(to_date)::date IS NULL OR o.work_date <= sqlc.narg(to_date)::date)
  AND (sqlc.narg(day_type)::text IS NULL OR o.day_type = sqlc.narg(day_type)::text)
  AND (sqlc.narg(search)::text IS NULL
       OR strpos(lower(e.full_name), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(e.employee_number), lower(sqlc.narg(search)::text)) > 0)
ORDER BY
    CASE WHEN sqlc.arg(sort_by)::text = 'work_date' AND sqlc.arg(sort_order)::text = 'asc' THEN o.work_date END ASC,
    CASE WHEN sqlc.arg(sort_by)::text = 'work_date' AND sqlc.arg(sort_order)::text = 'desc' THEN o.work_date END DESC,
    CASE WHEN sqlc.arg(sort_by)::text = 'created_at' AND sqlc.arg(sort_order)::text = 'asc' THEN o.created_at END ASC,
    CASE WHEN sqlc.arg(sort_by)::text = 'created_at' AND sqlc.arg(sort_order)::text = 'desc' THEN o.created_at END DESC,
    o.id ASC
LIMIT sqlc.arg(page_limit)::int OFFSET sqlc.arg(page_offset)::bigint;

-- ===== Steps =====

-- name: InsertOrderStep :one
-- One row per workflow step (BR2). The service sets the first status: PENDING with its due time for the step that decides
-- now, WAITING for a later one, SKIPPED (with decided_at) for an ATASAN step with no Atasan or one that resolves to the creator.
INSERT INTO overtime_order_steps (
    order_id, step_order, approver_kind, approver_employee_id, permission_key, status, due_at, activated_at, decided_at, updated_at
) VALUES (
    sqlc.arg(order_id)::text, sqlc.arg(step_order)::int, sqlc.arg(approver_kind)::text, sqlc.narg(approver_employee_id)::text,
    sqlc.narg(permission_key)::text, sqlc.arg(status)::text, sqlc.narg(due_at)::timestamptz, sqlc.narg(activated_at)::timestamptz,
    sqlc.narg(decided_at)::timestamptz, sqlc.arg(now)::timestamptz
)
RETURNING *;

-- name: InsertOrderSteps :many
-- The batch form of InsertOrderStep (D09): every step of one order in one statement. The arrays hold one element per step.
-- An empty text means NULL (a text array cannot hold NULL in the generated type). The rows come back in no fixed order.
INSERT INTO overtime_order_steps (
    order_id, step_order, approver_kind, approver_employee_id, permission_key, status, due_at, activated_at, decided_at, updated_at
)
SELECT t.order_id, t.step_order, t.approver_kind, NULLIF(t.approver_employee_id, ''), NULLIF(t.permission_key, ''),
       t.status, t.due_at, t.activated_at, t.decided_at, t.updated_at
FROM (
    SELECT sqlc.arg(order_id)::text AS order_id, sqlc.arg(now)::timestamptz AS updated_at,
           unnest(sqlc.arg(step_orders)::int[]) AS step_order, unnest(sqlc.arg(approver_kinds)::text[]) AS approver_kind,
           unnest(sqlc.arg(approver_employee_ids)::text[]) AS approver_employee_id, unnest(sqlc.arg(permission_keys)::text[]) AS permission_key,
           unnest(sqlc.arg(statuses)::text[]) AS status, unnest(sqlc.arg(due_ats)::timestamptz[]) AS due_at,
           unnest(sqlc.arg(activated_ats)::timestamptz[]) AS activated_at, unnest(sqlc.arg(decided_ats)::timestamptz[]) AS decided_at
) AS t
RETURNING *;

-- name: ListOrderSteps :many
SELECT * FROM overtime_order_steps WHERE order_id = sqlc.arg(order_id)::text ORDER BY step_order;

-- name: ListStepsOfOrders :many
-- The steps of a page of orders in one read (D09).
SELECT * FROM overtime_order_steps WHERE order_id = ANY (sqlc.arg(order_ids)::text[]) ORDER BY order_id, step_order;

-- name: ActivateStep :execrows
-- WAITING to PENDING. due_at is set now, not at submit, so a later step never escalates before its turn (data.md).
UPDATE overtime_order_steps
SET status = 'PENDING', due_at = sqlc.arg(due_at)::timestamptz, activated_at = sqlc.arg(now)::timestamptz, updated_at = sqlc.arg(now)::timestamptz
WHERE order_id = sqlc.arg(order_id)::text AND step_order = sqlc.arg(step_order)::int AND status = 'WAITING';

-- name: DecideStep :execrows
-- APPROVED or REJECTED by a user. Only a PENDING step can be decided (AB9: the row lock of the order gives one winner).
UPDATE overtime_order_steps
SET status = sqlc.arg(status)::text, decided_by_account_id = sqlc.arg(account_id)::text, decided_at = sqlc.arg(now)::timestamptz,
    note = sqlc.narg(note)::text, updated_at = sqlc.arg(now)::timestamptz
WHERE order_id = sqlc.arg(order_id)::text AND step_order = sqlc.arg(step_order)::int AND status = 'PENDING'
  AND sqlc.arg(status)::text IN ('APPROVED', 'REJECTED');

-- name: SkipStep :execrows
-- A system action: no account. A step that waits or decides now can be skipped.
UPDATE overtime_order_steps
SET status = 'SKIPPED', decided_at = sqlc.arg(now)::timestamptz, updated_at = sqlc.arg(now)::timestamptz
WHERE order_id = sqlc.arg(order_id)::text AND step_order = sqlc.arg(step_order)::int AND status IN ('WAITING', 'PENDING');

-- name: SkipOpenSteps :execrows
-- A cancel, a decline, or an expiry closes every step that still waits (flow.md sections 3 and 4).
UPDATE overtime_order_steps
SET status = 'SKIPPED', decided_at = sqlc.arg(now)::timestamptz, updated_at = sqlc.arg(now)::timestamptz
WHERE order_id = sqlc.arg(order_id)::text AND status IN ('WAITING', 'PENDING');

-- name: SkipOpenStepsOfOrders :execrows
-- The batch form of SkipOpenSteps (D09): the open steps of many orders in one statement.
UPDATE overtime_order_steps
SET status = 'SKIPPED', decided_at = sqlc.arg(now)::timestamptz, updated_at = sqlc.arg(now)::timestamptz
WHERE order_id = ANY (sqlc.arg(order_ids)::text[]) AND status IN ('WAITING', 'PENDING');

-- name: DueEscalation :many
-- PENDING steps whose due time has passed and that were not escalated (job overtime_order_escalate). A batch with SKIP LOCKED.
-- The order must be PENDING and not started yet: the approval queue hides a started order (ListWaitingForCaller), and the
-- expiry job closes it, so the escalation never sends a notice for it (tobo-r1-s19-F1). Only the step row is locked.
SELECT s.* FROM overtime_order_steps s
JOIN overtime_orders o ON o.id = s.order_id
WHERE s.status = 'PENDING' AND s.escalated_at IS NULL AND s.due_at <= sqlc.arg(now)::timestamptz
  AND o.status = 'PENDING' AND o.window_start > sqlc.arg(now)::timestamptz
ORDER BY s.due_at, s.id
LIMIT sqlc.arg(batch_size)::int
FOR UPDATE OF s SKIP LOCKED;

-- name: MarkStepEscalated :execrows
-- A repeat run adds no second notification: only a step with no mark passes.
UPDATE overtime_order_steps
SET escalated_at = sqlc.arg(now)::timestamptz, updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)::text AND status = 'PENDING' AND escalated_at IS NULL;

-- name: MarkStepsEscalated :many
-- The batch form of MarkStepEscalated (D09): marks every listed due step and returns the ids that moved. A step that
-- another writer decided or marked first is not returned, so it gets no notice.
UPDATE overtime_order_steps
SET escalated_at = sqlc.arg(now)::timestamptz, updated_at = sqlc.arg(now)::timestamptz
WHERE id = ANY (sqlc.arg(ids)::text[]) AND status = 'PENDING' AND escalated_at IS NULL
RETURNING id;

-- name: WorkflowEscalationKeys :many
-- The escalation key of every step of the listed workflow versions, read once for a batch of steps (D09).
SELECT version_id, step_order, escalation_permission FROM workflow_steps WHERE version_id = ANY (sqlc.arg(version_ids)::text[]);

-- name: OrdersByIDs :many
-- The orders of a batch of steps, read once (D09).
SELECT * FROM overtime_orders WHERE id = ANY (sqlc.arg(ids)::text[]);

-- name: ListWaitingForCaller :many
-- The queue source (plan T56): PENDING orders whose current step the caller can decide, in the queue order (created_at
-- descending, then id; the source name is the same for every row). The step is either the stored Atasan of the caller or
-- a step whose key the caller holds. The caller never sees an order that the caller created (SELF_DECISION). The company
-- access list cuts the rows. after_created_at and after_id are the cursor: rows strictly after it.
SELECT o.*, s.due_at AS step_due_at
FROM overtime_orders o
JOIN overtime_order_steps s ON s.order_id = o.id AND s.step_order = o.current_step_order AND s.status = 'PENDING'
WHERE o.status = 'PENDING'
  AND o.window_start > sqlc.arg(now)::timestamptz
  AND (sqlc.arg(scope_all)::boolean OR o.company_id = ANY (sqlc.arg(company_ids)::text[]))
  AND (sqlc.narg(caller_employee_id)::text IS NULL OR o.created_by_employee_id <> sqlc.narg(caller_employee_id)::text)
  AND o.created_by_account_id <> sqlc.arg(caller_account_id)::text
  AND (s.approver_employee_id = sqlc.narg(caller_employee_id)::text OR s.permission_key = ANY (sqlc.arg(permission_keys)::text[]))
  AND (sqlc.narg(after_created_at)::timestamptz IS NULL
       OR o.created_at < sqlc.narg(after_created_at)::timestamptz
       OR (o.created_at = sqlc.narg(after_created_at)::timestamptz AND o.id > sqlc.narg(after_id)::text))
ORDER BY o.created_at DESC, o.id ASC
LIMIT sqlc.arg(page_limit)::int;

-- name: CountWaitingForCaller :one
-- The same rows as ListWaitingForCaller, counted.
SELECT count(*)::int AS waiting
FROM overtime_orders o
JOIN overtime_order_steps s ON s.order_id = o.id AND s.step_order = o.current_step_order AND s.status = 'PENDING'
WHERE o.status = 'PENDING'
  AND o.window_start > sqlc.arg(now)::timestamptz
  AND (sqlc.arg(scope_all)::boolean OR o.company_id = ANY (sqlc.arg(company_ids)::text[]))
  AND (sqlc.narg(caller_employee_id)::text IS NULL OR o.created_by_employee_id <> sqlc.narg(caller_employee_id)::text)
  AND o.created_by_account_id <> sqlc.arg(caller_account_id)::text
  AND (s.approver_employee_id = sqlc.narg(caller_employee_id)::text OR s.permission_key = ANY (sqlc.arg(permission_keys)::text[]));

-- name: EmployeeAccounts :many
-- The accounts of employees, for a notification. An employee with no account has no row (the notice is skipped).
SELECT id AS employee_id, account_id
FROM employees
WHERE id = ANY (sqlc.arg(employee_ids)::text[]) AND account_id IS NOT NULL;

-- ===== Realizations and verifications =====

-- name: DueRealization :many
-- ACTIVE orders whose window end plus the delay has passed and that have no realization (BR8, flow.md section 5).
-- window_start <= now narrows the read to the (status, window_start) index. A batch with SKIP LOCKED.
SELECT o.* FROM overtime_orders o
WHERE o.status = 'ACTIVE'
  AND o.window_start <= sqlc.arg(now)::timestamptz
  AND o.window_end + (sqlc.arg(delay_minutes)::int * interval '1 minute') <= sqlc.arg(now)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM overtime_realizations r WHERE r.order_id = o.id)
ORDER BY o.window_end, o.id
LIMIT sqlc.arg(batch_size)::int
FOR UPDATE OF o SKIP LOCKED;

-- name: InsertRealization :one
-- One per order. A second run finds the row and gets pgx.ErrNoRows, which is a no-op (flow.md section 10).
INSERT INTO overtime_realizations (order_id, proposed_minutes, worked_intervals, updated_at)
VALUES (sqlc.arg(order_id)::text, sqlc.arg(proposed_minutes)::int, sqlc.arg(worked_intervals)::jsonb, sqlc.arg(now)::timestamptz)
ON CONFLICT (order_id) DO NOTHING
RETURNING *;

-- name: InsertRealizations :many
-- The batch form of InsertRealization (D09): one statement for the batch. A row that exists is not returned, so only the
-- orders that this run made get a notice. The arrays line up, one element per order.
INSERT INTO overtime_realizations (order_id, proposed_minutes, worked_intervals, updated_at)
SELECT t.order_id, t.proposed_minutes, t.worked_intervals::jsonb, sqlc.arg(now)::timestamptz
FROM (
    SELECT unnest(sqlc.arg(order_ids)::text[]) AS order_id, unnest(sqlc.arg(proposed_minutes)::int[]) AS proposed_minutes,
           unnest(sqlc.arg(worked_intervals)::text[]) AS worked_intervals
) AS t
ON CONFLICT (order_id) DO NOTHING
RETURNING *;

-- name: GetRealization :one
SELECT * FROM overtime_realizations WHERE id = sqlc.arg(id)::text;

-- name: GetRealizationOfOrder :one
SELECT * FROM overtime_realizations WHERE order_id = sqlc.arg(order_id)::text;

-- name: ListRealizations :many
-- The HR list. status is PROPOSED (tab pending) or VERIFIED (tab done). The company access list cuts the rows (BR15).
SELECT r.*, o.employee_id AS employee_id, o.company_id AS company_id, o.work_date AS work_date,
       o.window_start AS window_start, o.window_end AS window_end, o.window_minutes AS window_minutes,
       o.day_type AS day_type, o.compensation AS compensation, o.reference AS order_reference,
       e.full_name AS employee_name, e.employee_number AS employee_number, (count(*) OVER ())::bigint AS total
FROM overtime_realizations r
JOIN overtime_orders o ON o.id = r.order_id
JOIN employees e ON e.id = o.employee_id
WHERE r.status = sqlc.arg(status)::text
  AND (sqlc.arg(scope_all)::boolean OR o.company_id = ANY (sqlc.arg(company_ids)::text[]))
ORDER BY r.created_at, r.id
LIMIT sqlc.arg(page_limit)::int OFFSET sqlc.arg(page_offset)::bigint;

-- name: SetRealizationVerified :execrows
UPDATE overtime_realizations
SET status = 'VERIFIED', updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)::text;

-- name: CurrentRevisionNo :one
-- The largest revision_no of a realization, 0 when there is none. Read under LockRealization (S13).
SELECT COALESCE(MAX(revision_no), 0)::int AS revision_no
FROM overtime_verifications
WHERE realization_id = sqlc.arg(realization_id)::text;

-- name: InsertVerification :one
-- Append-only (a trigger refuses UPDATE and DELETE). revision_no is the current maximum plus 1, from CurrentRevisionNo.
INSERT INTO overtime_verifications (
    realization_id, revision_no, verified_minutes, reason, verified_by_account_id, idempotency_key, request_hash
) VALUES (
    sqlc.arg(realization_id)::text, sqlc.arg(revision_no)::int, sqlc.arg(verified_minutes)::int, sqlc.arg(reason)::text,
    sqlc.arg(verified_by_account_id)::text, sqlc.arg(idempotency_key)::text, sqlc.arg(request_hash)::text
)
RETURNING *;

-- name: GetVerificationByKey :one
-- The replay of a verification (S11): one key per account.
SELECT * FROM overtime_verifications
WHERE verified_by_account_id = sqlc.arg(verified_by_account_id)::text AND idempotency_key = sqlc.arg(idempotency_key)::text;

-- name: GetRealizationWithCurrent :one
-- The realization of an order with its current verification (the largest revision_no), in one statement, so the status, the
-- revision, and the minutes come from one snapshot (BR8, tobo-r1-s31-F3). Before the first verification the revision is 0
-- (a stored revision starts at 1) and the minutes are 0.
SELECT r.*, COALESCE(v.revision_no, 0)::int AS current_revision_no, COALESCE(v.verified_minutes, 0)::int AS current_verified_minutes
FROM overtime_realizations r
LEFT JOIN LATERAL (
    SELECT revision_no, verified_minutes FROM overtime_verifications
    WHERE realization_id = r.id ORDER BY revision_no DESC LIMIT 1
) v ON true
WHERE r.order_id = sqlc.arg(order_id)::text;

-- name: CurrentVerifications :many
-- The row with the largest revision_no of each realization of a page, in one read (BR14).
SELECT DISTINCT ON (realization_id) *
FROM overtime_verifications
WHERE realization_id = ANY (sqlc.arg(realization_ids)::text[])
ORDER BY realization_id, revision_no DESC;

-- name: ListVerifications :many
-- The history of one realization, the newest first.
SELECT * FROM overtime_verifications
WHERE realization_id = sqlc.arg(realization_id)::text
ORDER BY revision_no DESC;

-- ===== Commands (idempotency of the other mutations, S11) =====

-- name: GetCommand :one
SELECT * FROM overtime_commands
WHERE actor_account_id = sqlc.arg(actor_account_id)::text AND operation = sqlc.arg(operation)::text AND idempotency_key = sqlc.arg(idempotency_key)::text;

-- name: InsertCommand :one
-- target_id holds an order id or a holiday work id, by operation (no FK). The unique key maps a parallel replay to 23505.
INSERT INTO overtime_commands (actor_account_id, operation, idempotency_key, request_hash, target_id, result_ref)
VALUES (
    sqlc.arg(actor_account_id)::text, sqlc.arg(operation)::text, sqlc.arg(idempotency_key)::text,
    sqlc.arg(request_hash)::bytea, sqlc.arg(target_id)::text, sqlc.narg(result_ref)::text
)
RETURNING *;

-- ===== Holiday work =====

-- name: GetHolidayWork :one
SELECT * FROM overtime_holiday_work WHERE id = sqlc.arg(id)::text;

-- name: HolidayWorkCompany :one
-- The record has no company_id: the company of its employee cuts the access list and names the activity line (BR15).
-- Call it after LockHolidayWork. FOR SHARE on the employee row keeps the company from changing until the transaction
-- ends, so the scope check and the activity line use the same company (tobo-r1-s21-F1).
SELECT e.company_id FROM overtime_holiday_work h JOIN employees e ON e.id = h.employee_id WHERE h.id = sqlc.arg(id)::text
FOR SHARE OF e;

-- name: InsertHolidayWork :one
-- One record per employee and date (AB5, AC15). A record that exists makes this a no-op: pgx.ErrNoRows.
INSERT INTO overtime_holiday_work (employee_id, work_date, source, reference_minutes, worked_minutes, proposed_units, updated_at)
VALUES (
    sqlc.arg(employee_id)::text, sqlc.arg(work_date)::date, sqlc.arg(source)::text, sqlc.arg(reference_minutes)::int,
    sqlc.arg(worked_minutes)::int, sqlc.arg(proposed_units)::int, sqlc.arg(now)::timestamptz
)
ON CONFLICT (employee_id, work_date) DO NOTHING
RETURNING *;

-- name: InsertHolidayWorkLink :exec
-- The composite FKs bind the link to the employee and the date of the record and of the order (D13).
INSERT INTO overtime_holiday_work_orders (holiday_work_id, order_id, employee_id, work_date)
VALUES (sqlc.arg(holiday_work_id)::text, sqlc.arg(order_id)::text, sqlc.arg(employee_id)::text, sqlc.arg(work_date)::date);

-- name: InsertHolidayWorkBatch :many
-- The batch form of InsertHolidayWork (D09). The arrays have one entry for each record and the same length. A record that
-- exists is left alone and is not returned: the caller reads that as "another run made it first".
INSERT INTO overtime_holiday_work (employee_id, work_date, source, reference_minutes, worked_minutes, proposed_units, updated_at)
SELECT t.employee_id, t.work_date, sqlc.arg(source)::text, t.reference_minutes, t.worked_minutes, t.proposed_units, sqlc.arg(now)::timestamptz
FROM (
    SELECT unnest(sqlc.arg(employee_ids)::text[]) AS employee_id, unnest(sqlc.arg(work_dates)::date[]) AS work_date,
           unnest(sqlc.arg(reference_minutes)::int[]) AS reference_minutes, unnest(sqlc.arg(worked_minutes)::int[]) AS worked_minutes,
           unnest(sqlc.arg(proposed_units)::int[]) AS proposed_units
) AS t
ON CONFLICT (employee_id, work_date) DO NOTHING
RETURNING id, employee_id, work_date;

-- name: InsertHolidayWorkLinks :exec
-- The batch form of InsertHolidayWorkLink (D09). The arrays have one entry for each link and the same length.
INSERT INTO overtime_holiday_work_orders (holiday_work_id, order_id, employee_id, work_date)
SELECT t.holiday_work_id, t.order_id, t.employee_id, t.work_date
FROM (
    SELECT unnest(sqlc.arg(holiday_work_ids)::text[]) AS holiday_work_id, unnest(sqlc.arg(order_ids)::text[]) AS order_id,
           unnest(sqlc.arg(employee_ids)::text[]) AS employee_id, unnest(sqlc.arg(work_dates)::date[]) AS work_date
) AS t;

-- name: ListHolidayWorkOrderIDs :many
SELECT order_id FROM overtime_holiday_work_orders WHERE holiday_work_id = sqlc.arg(holiday_work_id)::text ORDER BY order_id;

-- name: LockHolidayWorkBatch :many
-- The batch form of LockHolidayWork (D09). The rows lock in id order, so two batches never wait on each other in a cycle.
SELECT * FROM overtime_holiday_work WHERE id = ANY (sqlc.arg(ids)::text[]) ORDER BY id FOR UPDATE;

-- name: ListHolidayWorkLinksBatch :many
-- The batch form of ListHolidayWorkOrderIDs (D09): the linked orders of many records.
SELECT holiday_work_id, order_id FROM overtime_holiday_work_orders WHERE holiday_work_id = ANY (sqlc.arg(holiday_work_ids)::text[]);

-- name: RecomputeHolidayWorkBatch :many
-- The batch form of RecomputeHolidayWork (D09). The arrays have one entry for each record and the same length. It returns
-- the ids of the records that changed. Call it under LockHolidayWorkBatch.
UPDATE overtime_holiday_work h
SET reference_minutes = t.reference_minutes, worked_minutes = t.worked_minutes, proposed_units = t.proposed_units,
    proposal_revision = h.proposal_revision + 1, updated_at = sqlc.arg(now)::timestamptz
FROM (
    SELECT unnest(sqlc.arg(ids)::text[]) AS id, unnest(sqlc.arg(reference_minutes)::int[]) AS reference_minutes,
           unnest(sqlc.arg(worked_minutes)::int[]) AS worked_minutes, unnest(sqlc.arg(proposed_units)::int[]) AS proposed_units
) AS t
WHERE h.id = t.id AND h.source = 'ORDER' AND h.status = 'PROPOSED'
  AND (h.reference_minutes, h.worked_minutes, h.proposed_units)
      IS DISTINCT FROM (t.reference_minutes, t.worked_minutes, t.proposed_units)
RETURNING h.id;

-- name: RecomputeHolidayWork :execrows
-- Only a PROPOSED ORDER record is recomputed. proposal_revision goes up by 1 in the same statement, and only when the
-- units or a minute value change (to3-s0-F5). A ROSTER record is never touched. Call it under LockHolidayWork.
UPDATE overtime_holiday_work
SET reference_minutes = sqlc.arg(reference_minutes)::int, worked_minutes = sqlc.arg(worked_minutes)::int,
    proposed_units = sqlc.arg(proposed_units)::int, proposal_revision = proposal_revision + 1, updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)::text AND source = 'ORDER' AND status = 'PROPOSED'
  AND (reference_minutes, worked_minutes, proposed_units)
      IS DISTINCT FROM (sqlc.arg(reference_minutes)::int, sqlc.arg(worked_minutes)::int, sqlc.arg(proposed_units)::int);

-- name: DecideHolidayWork :execrows
-- APPROVED or REFUSED. The proposal revision the HR user saw must still be current (409 STALE_PROPOSAL otherwise).
UPDATE overtime_holiday_work
SET status = sqlc.arg(status)::text, decided_by_account_id = sqlc.arg(account_id)::text, decided_at = sqlc.arg(now)::timestamptz,
    decision_note = sqlc.narg(note)::text, updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)::text AND status = 'PROPOSED' AND proposal_revision = sqlc.arg(expected_proposal_revision)::int
  AND sqlc.arg(status)::text IN ('APPROVED', 'REFUSED');

-- name: ListHolidayWork :many
-- The HR list. tab is pending (PROPOSED) or done (APPROVED and REFUSED). The record has no company_id: the company access
-- list cuts through the employee, for ROSTER too (BR15).
SELECT h.*, e.company_id AS company_id, e.full_name AS employee_name, e.employee_number AS employee_number,
       (count(*) OVER ())::bigint AS total
FROM overtime_holiday_work h
JOIN employees e ON e.id = h.employee_id
WHERE (CASE WHEN sqlc.arg(tab)::text = 'pending' THEN h.status = 'PROPOSED' ELSE h.status <> 'PROPOSED' END)
  AND (sqlc.arg(scope_all)::boolean OR e.company_id = ANY (sqlc.arg(company_ids)::text[]))
ORDER BY h.work_date DESC, h.id
LIMIT sqlc.arg(page_limit)::int OFFSET sqlc.arg(page_offset)::bigint;

-- name: HolidayWorkReady :many
-- ready of a record (flow.md section 6, rule 5). It starts from the orders, not from the realizations: it reads every ACTIVE
-- rest-day COMP_LEAVE order of the employee and the date of the record, left joins the realization and the link row of this
-- record, and is false when one such order lacks either. A ROSTER record is always ready. The list rows (batch by ids) and the
-- decision (under the record row lock) use this one statement.
SELECT h.id AS holiday_work_id,
       (h.source = 'ROSTER' OR NOT EXISTS (
           SELECT 1
           FROM overtime_orders o
           LEFT JOIN overtime_realizations r ON r.order_id = o.id
           LEFT JOIN overtime_holiday_work_orders l ON l.order_id = o.id AND l.holiday_work_id = h.id
           WHERE o.employee_id = h.employee_id
             AND o.work_date = h.work_date
             AND o.status = 'ACTIVE'
             AND o.day_type IN ('WEEKLY_REST', 'PUBLIC_HOLIDAY')
             AND o.compensation = 'COMP_LEAVE'
             AND (r.id IS NULL OR l.order_id IS NULL)
       ))::boolean AS ready
FROM overtime_holiday_work h
WHERE h.id = ANY (sqlc.arg(ids)::text[]);

-- name: OrderHolidayCandidates :many
-- The realizations of ACTIVE rest-day COMP_LEAVE orders of any date, grouped by (employee, date) (flow.md section 6, rule 2).
-- A group comes back when it has no record, or when its record is an ORDER record, PROPOSED, and an order of the group has
-- no link row to it. A ROSTER record and a decided record never come back. This query does not compute ready: HolidayWorkReady
-- does, from the orders. The live orders of one employee never overlap (exclusion constraint), so the sum of the window
-- minutes is the length of their union. holiday_work_id is empty for a group with no record yet. The page starts after the
-- cursor (after_date, after_employee_id) in (work_date, employee_id) order, so a page that the caller drops whole (the
-- roster source owns its groups) never hides the next page (tobo-r2-r2-s10-F1).
SELECT o.employee_id AS employee_id, o.work_date AS work_date, h.id AS holiday_work_id,
       SUM(o.window_minutes)::int AS reference_minutes, SUM(r.proposed_minutes)::int AS worked_minutes,
       ARRAY_AGG(o.id ORDER BY o.window_start, o.id)::text[] AS order_ids
FROM overtime_orders o
JOIN overtime_realizations r ON r.order_id = o.id
LEFT JOIN overtime_holiday_work h ON h.employee_id = o.employee_id AND h.work_date = o.work_date
LEFT JOIN overtime_holiday_work_orders l ON l.order_id = o.id AND l.holiday_work_id = h.id
WHERE o.status = 'ACTIVE'
  AND o.day_type IN ('WEEKLY_REST', 'PUBLIC_HOLIDAY')
  AND o.compensation = 'COMP_LEAVE'
  AND (o.work_date, o.employee_id) > (sqlc.arg(after_date)::date, sqlc.arg(after_employee_id)::text)
GROUP BY o.employee_id, o.work_date, h.id, h.source, h.status
HAVING h.id IS NULL OR (h.source = 'ORDER' AND h.status = 'PROPOSED' AND bool_or(l.order_id IS NULL))
ORDER BY o.work_date, o.employee_id
LIMIT sqlc.arg(batch_size)::int;

-- name: TryLockHolidayPropose :one
-- The cluster lock of the daily holiday work proposal (flow.md section 8). A run that does not get it leaves the work to the
-- run that holds it. Namespace 7_312_006 "overtime holiday job" (registry: .agents/skills/backend-database/references/queries.md → Lock namespace registry).
SELECT pg_try_advisory_xact_lock(7312006, 0)::boolean AS locked;

-- name: RosterWorkEmployees :many
-- The employees with a roster work entry on one date and no holiday work record for it yet, after a cursor, in id order
-- (flow.md section 6, rule 1). Same entry visibility as the planned-work reader: a current LOCKED revision, or an APPROVED
-- revision of a chain with no current row. The planned-work reader then says which of them work a calendar OFF date.
SELECT DISTINCT e.employee_id
FROM schedule_roster_entries e
JOIN schedule_rosters r ON r.id = e.roster_id
WHERE e.work_date = sqlc.arg(work_date)::date
  AND NOT e.is_day_off
  AND e.employee_id > sqlc.arg(after_id)::text
  AND (
      r.is_current
      OR (
          r.status = 'APPROVED'
          AND NOT EXISTS (
              SELECT 1 FROM schedule_rosters c
              WHERE c.location_id = r.location_id AND c.period_start = r.period_start AND c.is_current
          )
      )
  )
  AND NOT EXISTS (
      SELECT 1 FROM overtime_holiday_work h WHERE h.employee_id = e.employee_id AND h.work_date = e.work_date
  )
ORDER BY e.employee_id
LIMIT sqlc.arg(batch_size)::int;

-- name: RosterWorkAmong :many
-- Which of the employees have a roster work entry on one date. The entry visibility is the one of RosterWorkEmployees. It
-- does not leave out the employees that have a record: the order source asks it to see which pairs the roster source owns.
SELECT DISTINCT e.employee_id
FROM schedule_roster_entries e
JOIN schedule_rosters r ON r.id = e.roster_id
WHERE e.work_date = sqlc.arg(work_date)::date
  AND NOT e.is_day_off
  AND e.employee_id = ANY (sqlc.arg(employee_ids)::text[])
  AND (
      r.is_current
      OR (
          r.status = 'APPROVED'
          AND NOT EXISTS (
              SELECT 1 FROM schedule_rosters c
              WHERE c.location_id = r.location_id AND c.period_start = r.period_start AND c.is_current
          )
      )
  )
ORDER BY e.employee_id;

-- name: AccountsWithCompanyAccess :many
-- Which of the accounts are active and have the company in scope: a system position, the all-company key, or the company in
-- account_companies (ADR 0035). The notice of an Atasan step goes only to such an account (S05, tobo-r1-s26-F2).
SELECT a.id
FROM accounts a
JOIN roles r ON r.id = a.role_id
JOIN positions p ON p.id = r.position_id
WHERE a.id = ANY (sqlc.arg(account_ids)::text[])
  AND a.status = 'ACTIVE'
  AND (p.is_system OR sqlc.arg(all_key)::text = ANY (r.permissions)
       OR EXISTS (SELECT 1 FROM account_companies ac WHERE ac.account_id = a.id AND ac.company_id = sqlc.arg(company_id)::text))
ORDER BY a.id;

-- name: EmployeeCompanies :many
-- The company of each employee, in one read (D09). The holiday work notice counts the records for each company with it.
SELECT id AS employee_id, company_id FROM employees WHERE id = ANY (sqlc.arg(employee_ids)::text[]);

-- ===== Reads of the routes (plan T61) =====

-- name: EmployeeOfAccount :one
-- The employee of the token account (self-service routes read the employee from the token, never from the request, S05).
SELECT id, company_id FROM employees WHERE account_id = sqlc.arg(account_id)::text;

-- name: WorkZones :many
-- The IANA zone of the work location of each (employee, date) pair, in one read (D09, amendment A1). The effective
-- assignment is the live row that covers the date with the highest (priority, period start), the rule of the placement
-- reader. A pair with no location has a NULL zone: the service reads it as UTC, as the order service does.
SELECT p.employee_id::text AS employee_id, p.work_date::date AS work_date, l.time_zone AS time_zone
FROM (
    SELECT unnest(sqlc.arg(employee_ids)::text[]) AS employee_id, unnest(sqlc.arg(work_dates)::date[]) AS work_date
) p
LEFT JOIN LATERAL (
    SELECT a.location_id
    FROM employee_assignments a
    WHERE a.employee_id = p.employee_id AND a.cancelled_at IS NULL AND a.period @> p.work_date
    ORDER BY a.priority DESC, lower(a.period) DESC
    LIMIT 1
) eff ON true
LEFT JOIN locations l ON l.id = eff.location_id;

-- name: GetOrderView :one
-- One order with the names of its employee and of its creator.
SELECT o.*, e.full_name AS employee_name, e.employee_number AS employee_number, c.full_name AS created_by_name
FROM overtime_orders o
JOIN employees e ON e.id = o.employee_id
JOIN employees c ON c.id = o.created_by_employee_id
WHERE o.id = sqlc.arg(id)::text;

-- name: ListStepViews :many
-- The steps of a set of orders with the approver name (the stored Atasan, or the account that decided), in one read (D09).
SELECT s.*, ae.full_name AS stored_approver_name, de.full_name AS decider_name
FROM overtime_order_steps s
LEFT JOIN employees ae ON ae.id = s.approver_employee_id
LEFT JOIN employees de ON de.account_id = s.decided_by_account_id
WHERE s.order_id = ANY (sqlc.arg(order_ids)::text[])
ORDER BY s.order_id, s.step_order;

-- name: ListOwnOrders :many
-- The own list (api.md, ui.md chips). sort_rank 0 is an APPROVED order that waits for the employee, so it sorts first inside
-- "all". The order is sort_rank, window_start descending, id. The cursor is the last row of the previous page: rows strictly
-- after it. chip is all, to_accept, active, or done. The server clock comes in as now.
WITH own AS (
    SELECT o.*, (CASE WHEN o.status = 'APPROVED' AND o.window_start > sqlc.arg(now)::timestamptz THEN 0 ELSE 1 END)::int AS sort_rank
    FROM overtime_orders o
    WHERE o.employee_id = sqlc.arg(employee_id)::text
)
SELECT *
FROM own
WHERE (CASE sqlc.arg(chip)::text
        WHEN 'to_accept' THEN status = 'APPROVED' AND window_start > sqlc.arg(now)::timestamptz
        WHEN 'active' THEN status = 'ACTIVE' AND window_end > sqlc.arg(now)::timestamptz
        WHEN 'done' THEN NOT (status = 'APPROVED' AND window_start > sqlc.arg(now)::timestamptz)
                     AND NOT (status = 'PENDING' AND window_start > sqlc.arg(now)::timestamptz)
                     AND NOT (status = 'ACTIVE' AND window_end > sqlc.arg(now)::timestamptz)
        ELSE true
      END)
  AND (sqlc.narg(after_id)::text IS NULL
       OR sort_rank > sqlc.narg(after_rank)::int
       OR (sort_rank = sqlc.narg(after_rank)::int AND window_start < sqlc.narg(after_start)::timestamptz)
       OR (sort_rank = sqlc.narg(after_rank)::int AND window_start = sqlc.narg(after_start)::timestamptz AND id > sqlc.narg(after_id)::text))
ORDER BY sort_rank, window_start DESC, id
LIMIT sqlc.arg(page_limit)::int;

-- name: GetRealizationView :one
-- One realization with its order and employee.
SELECT r.*, o.reference AS order_reference, o.employee_id AS employee_id, o.company_id AS company_id, o.work_date AS work_date,
       o.window_start AS window_start, o.window_end AS window_end, o.day_type AS day_type, o.compensation AS compensation,
       e.full_name AS employee_name
FROM overtime_realizations r
JOIN overtime_orders o ON o.id = r.order_id
JOIN employees e ON e.id = o.employee_id
WHERE r.id = sqlc.arg(id)::text;

-- name: ListVerificationViews :many
-- The history of one realization, the oldest first, with the name of the verifier (the employee of the account, else the
-- account email).
SELECT v.*, e.full_name AS verifier_name, a.email AS verifier_email
FROM overtime_verifications v
LEFT JOIN employees e ON e.account_id = v.verified_by_account_id
LEFT JOIN accounts a ON a.id = v.verified_by_account_id
WHERE v.realization_id = sqlc.arg(realization_id)::text
ORDER BY v.revision_no;

-- name: EmployeeNames :many
-- Id, number, and name of a set of employees (the lookup of direct reports).
SELECT id, employee_number, full_name FROM employees WHERE id = ANY (sqlc.arg(ids)::text[]) ORDER BY full_name, id;

-- name: HasLaterLocatedPlacement :one
-- Whether the employee has a live assignment with a location that starts after the date (tobo-r3-r3-s1-F1). A start
-- before the first placement is not covered by it, however far before the placement it lies.
SELECT EXISTS (
    SELECT 1 FROM employee_assignments a
    WHERE a.employee_id = sqlc.arg(employee_id)::text AND a.cancelled_at IS NULL AND a.location_id IS NOT NULL
      AND lower(a.period) > sqlc.arg(after_date)::date
) AS later_placement;

-- name: HasAssignmentOn :one
-- Whether a live assignment covers the date, with or without a location (tobo-r4-r4-s0-F1). The placement read answers for
-- every employee that exists, so it cannot tell an assignment with no location from a date that no assignment covers.
SELECT EXISTS (
    SELECT 1 FROM employee_assignments a
    WHERE a.employee_id = sqlc.arg(employee_id)::text AND a.cancelled_at IS NULL
      AND a.period @> sqlc.arg(on_date)::date
) AS covered;

-- name: GetHolidayWorkView :one
-- One holiday work record with its employee, for the answer of a decision.
SELECT h.*, e.company_id AS company_id, e.full_name AS employee_name, e.employee_number AS employee_number
FROM overtime_holiday_work h
JOIN employees e ON e.id = h.employee_id
WHERE h.id = sqlc.arg(id)::text;

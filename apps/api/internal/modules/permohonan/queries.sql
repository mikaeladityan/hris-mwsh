-- Permohonan store queries (docs/modules/permohonan/data.md → Queries; plan T43).
-- This file replaces the placeholder of T79. The list, inbox, job, and port readers are added by the tasks that
-- own those routes and jobs. Every statement here touches one table, or one status transition with its side
-- column (D03, D13).

-- name: InsertRequest :one
-- The header of a request. The status is PENDING and "submitted_at" is now() by the column defaults.
INSERT INTO permohonan_requests (
    reference, employee_id, company_id, kind, current_step_order, workflow_version_id, submit_date, reason,
    previous_request_id, cancels_request_id, created_by_account_id, created_on_behalf_by, on_behalf_reason,
    idempotency_key, request_hash, updated_at
) VALUES (
    @reference, @employee_id, @company_id, @kind, @current_step_order, @workflow_version_id, @submit_date, @reason,
    @previous_request_id, @cancels_request_id, @created_by_account_id, @created_on_behalf_by, @on_behalf_reason,
    @idempotency_key, @request_hash, now()
)
-- A taken reference is not an error: no row comes back (pgx.ErrNoRows) and the service retries with a new one (D03).
-- A taken create key still fails with a unique violation. A failed statement would abort the transaction, so the
-- retry on the reference cannot use an error.
ON CONFLICT (reference) DO NOTHING
RETURNING *;

-- name: GetRequest :one
SELECT * FROM permohonan_requests WHERE id = @id;

-- name: GetOwnRequest :one
-- BR9: the resubmit parent is looked up inside the rows of the requester. A request of another employee gives no row,
-- the same as an unknown id, so the submit never reads a foreign header.
SELECT * FROM permohonan_requests WHERE id = @id AND employee_id = @employee_id;

-- name: GetRequestByCreateKey :one
-- The replay lookup of the create route (S11).
SELECT * FROM permohonan_requests
WHERE created_by_account_id = @created_by_account_id AND idempotency_key = @idempotency_key;

-- name: LockPendingRequest :one
-- BR24: the header lock that a decision, a cancel, and an expire take before any step or claim write.
-- No row means the request is missing or is no longer PENDING; the caller answers 409.
SELECT * FROM permohonan_requests
WHERE id = @id AND status = 'PENDING'
FOR UPDATE;

-- name: LockApprovedTarget :one
-- The approval of a CANCELLATION: the target header, after the cancellation header (LockPendingRequest).
SELECT * FROM permohonan_requests
WHERE id = @id AND status = 'APPROVED'
FOR UPDATE;

-- name: LockCancellationClaims :many
-- The chosen claims of a CANCELLATION, after the target header. Ordered by id so two approvals lock in one order.
SELECT c.*
FROM permohonan_day_claims c
WHERE c.id IN (SELECT d.claim_id FROM permohonan_cancellation_days d WHERE d.request_id = @request_id)
ORDER BY c.id
FOR UPDATE OF c;

-- name: SetCurrentStepOrder :one
-- AdvanceRequest for an intermediate step: the next step becomes the current one. Only a PENDING request moves.
UPDATE permohonan_requests
SET current_step_order = @current_step_order, updated_at = now()
WHERE id = @id AND status = 'PENDING'
RETURNING *;

-- name: FinishRequest :one
-- AdvanceRequest for a final status. One statement sets the status, its one timestamp, and clears the current step
-- (the CHECK of 00046 holds). The same statement closes the attendance detail, so "open" never lags the status.
-- A status other than APPROVED, REJECTED, CANCELLED, or EXPIRED matches no timestamp and fails the CHECK.
WITH moved AS (
    UPDATE permohonan_requests
    SET status = @status::permohonan_status,
        current_step_order = NULL,
        decided_at = CASE WHEN @status::permohonan_status IN ('APPROVED', 'REJECTED') THEN now() END,
        cancelled_at = CASE WHEN @status::permohonan_status = 'CANCELLED' THEN now() END,
        expired_at = CASE WHEN @status::permohonan_status = 'EXPIRED' THEN now() END,
        updated_at = now()
    WHERE id = @id AND status = 'PENDING'
    RETURNING *
), closed AS (
    UPDATE permohonan_attendance a
    SET open = false
    FROM moved
    WHERE a.request_id = moved.id
)
SELECT * FROM moved;

-- name: InsertTimeOff :one
INSERT INTO permohonan_time_off (request_id, leave_type_id, type_snapshot, start_date, end_date, day_part, units)
VALUES (@request_id, @leave_type_id, @type_snapshot, @start_date, @end_date, @day_part, @units)
RETURNING *;

-- name: GetTimeOff :one
SELECT * FROM permohonan_time_off WHERE request_id = @request_id;

-- name: InsertDayChange :one
INSERT INTO permohonan_day_change (request_id, work_date, change_kind, custom_start, custom_end)
VALUES (@request_id, @work_date, @change_kind, @custom_start, @custom_end)
RETURNING *;

-- name: GetDayChange :one
SELECT * FROM permohonan_day_change WHERE request_id = @request_id;

-- name: InsertAttendance :one
-- "open" is true by its default. The employee equals the employee of the header (composite FK, D13).
INSERT INTO permohonan_attendance (request_id, employee_id, work_date, occurrence_no, attendance_kind, proposed_in, proposed_out, punch_id)
VALUES (@request_id, @employee_id, @work_date, @occurrence_no, @attendance_kind, @proposed_in, @proposed_out, @punch_id)
RETURNING *;

-- name: GetAttendance :one
SELECT * FROM permohonan_attendance WHERE request_id = @request_id;

-- name: SetAttendanceCorrection :one
-- The approval writes the correction id once.
UPDATE permohonan_attendance
SET correction_id = @correction_id
WHERE request_id = @request_id AND correction_id IS NULL
RETURNING *;

-- name: InsertStep :one
-- A step of the pinned workflow version. An ATASAN step with no Atasan is inserted as SKIPPED (BR4).
INSERT INTO permohonan_steps (
    request_id, step_order, approver_kind, approver_permission, resolved_approver_employee_id, status, decided_at, updated_at
) VALUES (
    @request_id, @step_order, @approver_kind, @approver_permission, @resolved_approver_employee_id, @status,
    CASE WHEN @status::permohonan_step_status = 'SKIPPED' THEN now() END, now()
)
RETURNING *;

-- name: InsertSteps :exec
-- All steps of one request in one statement (D09, tobp2-r1-r1-s26-F1). The arrays have one element per step.
INSERT INTO permohonan_steps (
    request_id, step_order, approver_kind, approver_permission, resolved_approver_employee_id, status, decided_at, updated_at
)
SELECT @request_id::text, o.v, k.v::permohonan_approver_kind, NULLIF(pm.v, ''), NULLIF(e.v, ''),
       st.v::permohonan_step_status, CASE WHEN st.v = 'SKIPPED' THEN now() END, now()
FROM unnest(@step_orders::int[]) WITH ORDINALITY AS o(v, n)
JOIN unnest(@approver_kinds::text[]) WITH ORDINALITY AS k(v, n) ON k.n = o.n
JOIN unnest(@approver_permissions::text[]) WITH ORDINALITY AS pm(v, n) ON pm.n = o.n
JOIN unnest(@resolved_approver_employee_ids::text[]) WITH ORDINALITY AS e(v, n) ON e.n = o.n
JOIN unnest(@statuses::text[]) WITH ORDINALITY AS st(v, n) ON st.n = o.n;

-- name: ListSteps :many
SELECT * FROM permohonan_steps WHERE request_id = @request_id ORDER BY step_order;

-- name: DecideCurrentStep :one
-- BR6: one conditional UPDATE. It matches only the WAITING step that is also the current step of the header.
-- 0 rows means a stale step (409). The caller checks the approver and the company access list.
UPDATE permohonan_steps s
SET status = @status::permohonan_step_status,
    decided_by_account_id = @decided_by_account_id,
    decided_at = now(),
    decided_step_order = @step_order,
    note = @note,
    updated_at = now()
WHERE s.request_id = @request_id
  AND s.step_order = @step_order
  AND s.status = 'WAITING'
  AND s.step_order = (SELECT r.current_step_order FROM permohonan_requests r WHERE r.id = @request_id)
RETURNING *;

-- name: CloseWaitingSteps :many
-- Cancel and expire: every WAITING step of the request gets the closing status (CANCELLED or EXPIRED).
UPDATE permohonan_steps
SET status = @status::permohonan_step_status, decided_at = now(), updated_at = now()
WHERE request_id = @request_id AND status = 'WAITING'
RETURNING *;

-- name: ActivateStep :one
-- Only the new current step gets "activated_at" and "due_at". The caller computes both from one moment, so the gap is
-- the limit of the workflow even when the transaction waited for a lock (BR21).
UPDATE permohonan_steps
SET activated_at = @moment::timestamptz,
    due_at = @due_at::timestamptz,
    updated_at = now()
WHERE request_id = @request_id AND step_order = @step_order AND status = 'WAITING'
RETURNING *;

-- name: InsertDayClaim :one
-- BR15: the exclusion constraint refuses an overlap of two live claims (SQLSTATE 23P01).
INSERT INTO permohonan_day_claims (request_id, employee_id, work_date, slot)
VALUES (@request_id, @employee_id, @work_date, @slot)
RETURNING *;

-- name: InsertDayClaims :exec
-- All claims of one request in one statement (D09, tobp2-r1-r1-s26-F1). The exclusion constraint still refuses an overlap (23P01).
-- A slot is the half-open range [lower, upper): full [0,2), morning [0,1), afternoon [1,2).
INSERT INTO permohonan_day_claims (request_id, employee_id, work_date, slot)
SELECT @request_id::text, @employee_id::text, d.v, int4range(lo.v, up.v, '[)')
FROM unnest(@work_dates::date[]) WITH ORDINALITY AS d(v, n)
JOIN unnest(@slot_lowers::int[]) WITH ORDINALITY AS lo(v, n) ON lo.n = d.n
JOIN unnest(@slot_uppers::int[]) WITH ORDINALITY AS up(v, n) ON up.n = d.n;

-- name: ListDayClaims :many
SELECT * FROM permohonan_day_claims WHERE request_id = @request_id ORDER BY work_date, lower(slot);

-- name: ReleaseDayClaims :many
-- Cancel, reject, expire: every live claim of the request.
UPDATE permohonan_day_claims
SET released_at = now()
WHERE request_id = @request_id AND released_at IS NULL
RETURNING *;

-- name: ReleaseDayClaimsByID :many
-- Approval of a CANCELLATION: exactly the claims that the approver saw, in one statement.
UPDATE permohonan_day_claims
SET released_at = now()
WHERE id = ANY(@ids::text[]) AND released_at IS NULL
RETURNING *;

-- name: InsertCancellationDay :one
-- The composite FKs of 00046 check that the claim belongs to the target and the target to the header.
INSERT INTO permohonan_cancellation_days (request_id, claim_id, target_request_id)
VALUES (@request_id, @claim_id, @target_request_id)
RETURNING *;

-- name: InsertCancellationDays :exec
-- The chosen claims of one cancellation in one statement (D09, tobp2-r1-r1-s22-F1). The composite FKs still apply.
INSERT INTO permohonan_cancellation_days (request_id, claim_id, target_request_id)
SELECT @request_id::text, c, @target_request_id::text
FROM unnest(@claim_ids::text[]) AS c;

-- name: ListCancellationDays :many
SELECT * FROM permohonan_cancellation_days WHERE request_id = @request_id ORDER BY claim_id;

-- name: InsertAttachment :one
INSERT INTO permohonan_attachments (request_id, position, storage_key, name, mime, size_bytes)
VALUES (@request_id, @position, @storage_key, @name, @mime, @size_bytes)
RETURNING *;

-- name: InsertAttachments :exec
-- All attachment rows of one request in one statement (D09, tobp2-r1-r1-s26-F1). The arrays have one element per file.
INSERT INTO permohonan_attachments (request_id, position, storage_key, name, mime, size_bytes)
SELECT @request_id::text, po.v, k.v, nm.v, mi.v, sz.v
FROM unnest(@positions::smallint[]) WITH ORDINALITY AS po(v, n)
JOIN unnest(@storage_keys::text[]) WITH ORDINALITY AS k(v, n) ON k.n = po.n
JOIN unnest(@names::text[]) WITH ORDINALITY AS nm(v, n) ON nm.n = po.n
JOIN unnest(@mimes::text[]) WITH ORDINALITY AS mi(v, n) ON mi.n = po.n
JOIN unnest(@sizes::int[]) WITH ORDINALITY AS sz(v, n) ON sz.n = po.n;

-- name: ListReferencedAttachmentKeys :many
-- The keys of a set that a row points to. After an unknown commit result, an object with a row stays (tobp2-r1-r1-s25-F1).
SELECT storage_key FROM permohonan_attachments WHERE storage_key = ANY(@storage_keys::text[]);

-- name: ListAttachments :many
SELECT * FROM permohonan_attachments WHERE request_id = @request_id ORDER BY position;

-- name: InsertCommand :one
-- The last write of a command transaction: it stores the result (flow.md lock order).
INSERT INTO permohonan_commands (account_id, scope, idempotency_key, request_id, request_hash, response_snapshot)
VALUES (@account_id, @scope, @idempotency_key, @request_id, @request_hash, @response_snapshot)
RETURNING *;

-- name: GetCommand :one
SELECT * FROM permohonan_commands
WHERE account_id = @account_id AND scope = @scope AND idempotency_key = @idempotency_key;

-- name: LockEmployeeRequests :exec
-- The employee lock of permohonan (plan T84). A submit takes it before any read of its checks, so two submits of one
-- employee run one after the other (overlap BR15, hold BR16, sick chain BR13). Lock order: after the idempotency
-- check of the route, before the lock of leave (7_312_001) that Hold takes.
-- Advisory lock namespace 7_312_003: see the lock namespace registry (backend-database).
SELECT pg_advisory_xact_lock(7312003::int, hashtext(sqlc.arg(employee_id)::text));

-- name: LockCommandKey :exec
-- The command-key lock of a decision (plan T45): the first statement of the transaction, before any read of the
-- request, so two identical first attempts run one after the other and the second finds the stored command (S11).
-- Advisory lock namespace 7_312_005: see the lock namespace registry (backend-database).
SELECT pg_advisory_xact_lock(7312005::int, hashtext(sqlc.arg(command_key)::text));

-- name: ListWorkflowStepLimits :many
-- The time limit of each step of the pinned workflow version. The next step gets its due time from it (BR21).
-- The HR fallback step is not in the version: the caller uses the limit of the last step.
SELECT step_order, time_limit_hours FROM workflow_steps WHERE version_id = @version_id ORDER BY step_order;

-- name: GetEmployeeAccount :one
-- The account and the name of an employee. account_id is null only for a CANCELLED employee.
SELECT account_id, full_name FROM employees WHERE id = @id;

-- name: GetEmployeeIDByAccount :one
-- The employee of an account, for the creator of a request. An account with no employee (an admin) has no row.
SELECT id FROM employees WHERE account_id = @account_id;

-- The reads of the validation and the preview (plan T44). None of them writes.

-- name: ReadEmployeeFacts :one
-- The subject employee of a request: the company, the status, and the gender (leave BR13).
SELECT id, company_id, status, gender FROM employees WHERE id = @id;

-- name: GetLocationTimeZone :one
SELECT time_zone FROM locations WHERE id = @id;

-- name: ListLiveClaimSlots :many
-- BR15: the live day claims of an employee in a date range, with the half-day slot. The exclusion constraint of
-- 00046 is the authority at write time; this read gives the preview the same answer (422 OVERLAP).
SELECT work_date, lower(slot)::int4 AS slot_from, upper(slot)::int4 AS slot_to
FROM permohonan_day_claims
WHERE employee_id = @employee_id
  AND work_date BETWEEN @from_date AND @to_date
  AND released_at IS NULL
ORDER BY work_date, lower(slot);

-- name: HasOpenAttendanceRequest :one
-- BR10: one open request per employee, work date, and attendance sub-kind.
SELECT EXISTS (
    SELECT 1 FROM permohonan_attendance
    WHERE employee_id = @employee_id AND work_date = @work_date AND attendance_kind = @attendance_kind AND open
) AS found;

-- name: ListApprovedClaimDatesOfType :many
-- BR13: the dates of the approved requests of one leave type, used to measure a chain of consecutive days.
SELECT DISTINCT c.work_date
FROM permohonan_day_claims c
JOIN permohonan_requests r ON r.id = c.request_id
JOIN permohonan_time_off t ON t.request_id = r.id
WHERE c.employee_id = @employee_id
  AND r.status = 'APPROVED'
  AND r.kind = 'TIME_OFF'
  AND t.leave_type_id = @leave_type_id
  AND c.released_at IS NULL
  AND c.work_date BETWEEN @from_date AND @to_date
ORDER BY c.work_date;

-- name: GetApprovedClaimBoundsOfType :one
-- BR13: the first and the last approved date of one leave type of an employee. Both are null with no such claim. The
-- chain walk stops at these dates, so no fixed number of days can cut a chain short (tobp2-r2-r2-s14-F1).
SELECT min(c.work_date)::date AS first_date, max(c.work_date)::date AS last_date
FROM permohonan_day_claims c
JOIN permohonan_requests r ON r.id = c.request_id
JOIN permohonan_time_off t ON t.request_id = r.id
WHERE c.employee_id = @employee_id
  AND r.status = 'APPROVED'
  AND r.kind = 'TIME_OFF'
  AND t.leave_type_id = @leave_type_id
  AND c.released_at IS NULL;

-- The queue of the approver (plan T48; flow.md → queue merge). Both tabs read one source: the requests of this
-- module. Every list statement has a LIMIT and the order submitted_at DESC, id ASC, so the merge in the service is
-- a merge of sorted lists (S22). The parameter "tie" says how rows of the same instant compare with the cursor after
-- Go compared the source names: ALL keeps them, NONE drops them, AFTER_ID keeps the ones with a greater id.

-- name: ListInboxWaiting :many
-- Tab "waiting": the current WAITING step names the caller (ATASAN: the stored employee and the queue key; KEY: a
-- key of the caller). The requester and the creator never see their own request here (BR5).
SELECT r.id, r.reference, r.employee_id, e.full_name AS employee_name, r.kind, r.status, r.submitted_at,
       s.due_at,
       COALESCE(t.type_snapshot ->> 'name', '')::text AS type_name,
       COALESCE(t.start_date, dc.work_date, a.work_date) AS start_date,
       COALESCE(t.end_date, dc.work_date, a.work_date) AS end_date
FROM permohonan_requests r
JOIN permohonan_steps s
  ON s.request_id = r.id AND s.step_order = r.current_step_order AND s.status = 'WAITING'
JOIN employees e ON e.id = r.employee_id
LEFT JOIN permohonan_time_off t ON t.request_id = r.id
LEFT JOIN permohonan_day_change dc ON dc.request_id = r.id
LEFT JOIN permohonan_attendance a ON a.request_id = r.id
WHERE r.status = 'PENDING'
  AND (@all_companies::boolean OR r.company_id = ANY (@company_ids::text[]))
  AND ((s.approver_kind = 'ATASAN' AND @holds_approve::boolean AND s.resolved_approver_employee_id = @caller_employee::text)
    OR (s.approver_kind = 'KEY' AND s.approver_permission = ANY (@step_keys::text[])))
  AND r.employee_id <> @caller_employee::text
  AND r.created_by_account_id <> @caller_account::text
  AND (sqlc.narg('kind')::permohonan_kind IS NULL OR r.kind = sqlc.narg('kind')::permohonan_kind)
  AND (sqlc.narg('filter_employee_id')::text IS NULL OR r.employee_id = sqlc.narg('filter_employee_id')::text)
  AND (sqlc.narg('from_date')::date IS NULL OR COALESCE(t.end_date, dc.work_date, a.work_date, r.submit_date) >= sqlc.narg('from_date')::date)
  AND (sqlc.narg('to_date')::date IS NULL OR COALESCE(t.start_date, dc.work_date, a.work_date, r.submit_date) <= sqlc.narg('to_date')::date)
  AND (sqlc.narg('after_time')::timestamptz IS NULL
       OR r.submitted_at < sqlc.narg('after_time')::timestamptz
       OR (r.submitted_at = sqlc.narg('after_time')::timestamptz
           AND (@tie::text = 'ALL' OR (@tie::text = 'AFTER_ID' AND r.id > @after_id::text))))
ORDER BY r.submitted_at DESC, r.id ASC
LIMIT @row_limit;

-- name: CountInboxWaiting :one
-- The same rows as ListInboxWaiting without the cursor and the page.
SELECT count(*)::int AS total
FROM permohonan_requests r
JOIN permohonan_steps s
  ON s.request_id = r.id AND s.step_order = r.current_step_order AND s.status = 'WAITING'
LEFT JOIN permohonan_time_off t ON t.request_id = r.id
LEFT JOIN permohonan_day_change dc ON dc.request_id = r.id
LEFT JOIN permohonan_attendance a ON a.request_id = r.id
WHERE r.status = 'PENDING'
  AND (@all_companies::boolean OR r.company_id = ANY (@company_ids::text[]))
  AND ((s.approver_kind = 'ATASAN' AND @holds_approve::boolean AND s.resolved_approver_employee_id = @caller_employee::text)
    OR (s.approver_kind = 'KEY' AND s.approver_permission = ANY (@step_keys::text[])))
  AND r.employee_id <> @caller_employee::text
  AND r.created_by_account_id <> @caller_account::text
  AND (sqlc.narg('kind')::permohonan_kind IS NULL OR r.kind = sqlc.narg('kind')::permohonan_kind)
  AND (sqlc.narg('filter_employee_id')::text IS NULL OR r.employee_id = sqlc.narg('filter_employee_id')::text)
  AND (sqlc.narg('from_date')::date IS NULL OR COALESCE(t.end_date, dc.work_date, a.work_date, r.submit_date) >= sqlc.narg('from_date')::date)
  AND (sqlc.narg('to_date')::date IS NULL OR COALESCE(t.start_date, dc.work_date, a.work_date, r.submit_date) <= sqlc.narg('to_date')::date);

-- name: ListInboxTeam :many
-- Tab "team": the requests of the employees in @employee_ids (the whole subordinate tree, read in one statement by
-- the caller), inside the company access list now (BR20). Read only: no step condition.
SELECT r.id, r.reference, r.employee_id, e.full_name AS employee_name, r.kind, r.status, r.submitted_at,
       s.due_at,
       COALESCE(t.type_snapshot ->> 'name', '')::text AS type_name,
       COALESCE(t.start_date, dc.work_date, a.work_date) AS start_date,
       COALESCE(t.end_date, dc.work_date, a.work_date) AS end_date
FROM permohonan_requests r
JOIN employees e ON e.id = r.employee_id
LEFT JOIN permohonan_steps s
  ON s.request_id = r.id AND s.step_order = r.current_step_order AND s.status = 'WAITING'
LEFT JOIN permohonan_time_off t ON t.request_id = r.id
LEFT JOIN permohonan_day_change dc ON dc.request_id = r.id
LEFT JOIN permohonan_attendance a ON a.request_id = r.id
WHERE r.employee_id = ANY (@employee_ids::text[])
  AND (@all_companies::boolean OR r.company_id = ANY (@company_ids::text[]))
  AND (sqlc.narg('status')::permohonan_status IS NULL OR r.status = sqlc.narg('status')::permohonan_status)
  AND (sqlc.narg('kind')::permohonan_kind IS NULL OR r.kind = sqlc.narg('kind')::permohonan_kind)
  AND (sqlc.narg('filter_employee_id')::text IS NULL OR r.employee_id = sqlc.narg('filter_employee_id')::text)
  AND (sqlc.narg('from_date')::date IS NULL OR COALESCE(t.end_date, dc.work_date, a.work_date, r.submit_date) >= sqlc.narg('from_date')::date)
  AND (sqlc.narg('to_date')::date IS NULL OR COALESCE(t.start_date, dc.work_date, a.work_date, r.submit_date) <= sqlc.narg('to_date')::date)
  AND (sqlc.narg('after_time')::timestamptz IS NULL
       OR r.submitted_at < sqlc.narg('after_time')::timestamptz
       OR (r.submitted_at = sqlc.narg('after_time')::timestamptz
           AND (@tie::text = 'ALL' OR (@tie::text = 'AFTER_ID' AND r.id > @after_id::text))))
ORDER BY r.submitted_at DESC, r.id ASC
LIMIT @row_limit;

-- name: CountInboxTeam :one
-- The same rows as ListInboxTeam without the cursor and the page.
SELECT count(*)::int AS total
FROM permohonan_requests r
LEFT JOIN permohonan_time_off t ON t.request_id = r.id
LEFT JOIN permohonan_day_change dc ON dc.request_id = r.id
LEFT JOIN permohonan_attendance a ON a.request_id = r.id
WHERE r.employee_id = ANY (@employee_ids::text[])
  AND (@all_companies::boolean OR r.company_id = ANY (@company_ids::text[]))
  AND (sqlc.narg('status')::permohonan_status IS NULL OR r.status = sqlc.narg('status')::permohonan_status)
  AND (sqlc.narg('kind')::permohonan_kind IS NULL OR r.kind = sqlc.narg('kind')::permohonan_kind)
  AND (sqlc.narg('filter_employee_id')::text IS NULL OR r.employee_id = sqlc.narg('filter_employee_id')::text)
  AND (sqlc.narg('from_date')::date IS NULL OR COALESCE(t.end_date, dc.work_date, a.work_date, r.submit_date) >= sqlc.narg('from_date')::date)
  AND (sqlc.narg('to_date')::date IS NULL OR COALESCE(t.start_date, dc.work_date, a.work_date, r.submit_date) <= sqlc.narg('to_date')::date);

-- name: ListEmployeeNames :many
-- The names of the employees of the rows that other sources returned (one statement for the page).
SELECT id, full_name FROM employees WHERE id = ANY (@ids::text[]);

-- The reads and writes of the two River jobs (plan T49; flow.md → Jobs). The job lists candidates without a lock. Each
-- item then takes the header lock of LockPendingRequestSkipLocked in its own transaction, as decide and cancel do (BR24).
-- A row lock on a batch of steps or headers would invert the lock order of a decision (header, then step).

-- name: ListExpirable :many
-- BR18: the PENDING TIME_OFF and DAY_CHANGE requests whose first date is before "before_date", the latest local date on
-- Earth. ATTENDANCE and CANCELLATION never match. The service decides each request with the zone of its work location
-- and its own window. Keyset order by id: one run reads each page once.
SELECT r.id, r.employee_id, r.submit_date, COALESCE(t.start_date, dc.work_date)::date AS first_date
FROM permohonan_requests r
LEFT JOIN permohonan_time_off t ON t.request_id = r.id
LEFT JOIN permohonan_day_change dc ON dc.request_id = r.id
WHERE r.status = 'PENDING'
  AND r.kind IN ('TIME_OFF', 'DAY_CHANGE')
  AND COALESCE(t.start_date, dc.work_date) < @before_date::date
  AND r.id > @after_id::text
ORDER BY r.id
LIMIT @row_limit;

-- name: ListEscalatable :many
-- BR21: the current WAITING step of a PENDING request whose due_at has passed and that has not escalated. Only the
-- current step has a due_at, so a closed or a later step never matches. Keyset order by step id.
SELECT s.id, s.request_id, s.step_order
FROM permohonan_steps s
JOIN permohonan_requests r ON r.id = s.request_id
WHERE s.status = 'WAITING'
  AND s.escalated_at IS NULL
  AND s.due_at <= @now::timestamptz
  AND r.status = 'PENDING'
  AND r.current_step_order = s.step_order
  AND s.id > @after_id::text
ORDER BY s.id
LIMIT @row_limit;

-- name: LockPendingRequestSkipLocked :one
-- The header lock of a job item. A header that a decision, a cancel, or another job run holds is skipped: the next run
-- reads it again. No row also means that the request is no longer PENDING.
SELECT * FROM permohonan_requests
WHERE id = @id AND status = 'PENDING'
FOR UPDATE SKIP LOCKED;

-- name: MarkStepEscalated :one
-- BR21: one conditional UPDATE sets escalated_at once. It matches only the WAITING current step that is due and has not
-- escalated, so a second run and a retry get no row and send no notice (D12). The caller holds the header lock.
UPDATE permohonan_steps s
SET escalated_at = @now::timestamptz, updated_at = now()
WHERE s.id = @id
  AND s.status = 'WAITING'
  AND s.escalated_at IS NULL
  AND s.due_at <= @now::timestamptz
  AND s.step_order = (SELECT r.current_step_order FROM permohonan_requests r WHERE r.id = s.request_id)
RETURNING *;

-- name: GetStepEscalationPermission :one
-- The escalation key of a step in the pinned workflow version. The HR fallback step is not in the version: it takes
-- the key of the last step, as it takes the limit of the last step (stepLimitHours).
SELECT escalation_permission
FROM workflow_steps
WHERE version_id = @version_id AND step_order <= @step_order
ORDER BY step_order DESC
LIMIT 1;

-- The reads of the own routes and of the request detail (plan T50). None of them writes.

-- name: GetEmployeeCard :one
-- The number and the name of the subject employee, for the detail of a request.
SELECT employee_number, full_name FROM employees WHERE id = @id;

-- name: GetAccountEmployeeName :one
-- The name of the employee of an account, for "created on behalf by". An account with no employee has no row.
SELECT full_name FROM employees WHERE account_id = @account_id;

-- name: ListOwnRequests :many
-- Own requests of one employee, newest first (D05 tie-break: id). The current step comes with the name of the Atasan
-- stored on the step. A CANCELLATION shows its first chosen day as the start date.
SELECT r.id, r.reference, r.employee_id, e.full_name AS employee_name, r.kind, r.status, r.submitted_at,
       COALESCE(t.type_snapshot ->> 'name', '')::text AS type_name,
       COALESCE(t.start_date, dc.work_date, a.work_date,
                (SELECT c.work_date
                 FROM permohonan_cancellation_days cd
                 JOIN permohonan_day_claims c ON c.id = cd.claim_id
                 WHERE cd.request_id = r.id
                 ORDER BY c.work_date
                 LIMIT 1)) AS start_date,
       COALESCE(t.end_date, dc.work_date, a.work_date) AS end_date,
       t.units AS units,
       s.step_order AS step_order,
       s.approver_kind AS step_kind,
       ae.full_name AS step_approver_name
FROM permohonan_requests r
JOIN employees e ON e.id = r.employee_id
LEFT JOIN permohonan_time_off t ON t.request_id = r.id
LEFT JOIN permohonan_day_change dc ON dc.request_id = r.id
LEFT JOIN permohonan_attendance a ON a.request_id = r.id
LEFT JOIN permohonan_steps s
  ON s.request_id = r.id AND s.step_order = r.current_step_order AND s.status = 'WAITING'
LEFT JOIN employees ae ON ae.id = s.resolved_approver_employee_id
WHERE r.employee_id = @employee_id
  AND (sqlc.narg('status')::permohonan_status IS NULL OR r.status = sqlc.narg('status')::permohonan_status)
ORDER BY r.submitted_at DESC, r.id ASC
LIMIT @row_limit OFFSET @row_offset;

-- name: CountOwnRequests :one
SELECT count(*)::int AS total
FROM permohonan_requests r
WHERE r.employee_id = @employee_id
  AND (sqlc.narg('status')::permohonan_status IS NULL OR r.status = sqlc.narg('status')::permohonan_status);

-- name: ListStepViews :many
-- The decision trail of a request. The name is the stored Atasan of an ATASAN step, or the employee of the account that
-- decided a KEY step (an account with no employee gives no name).
SELECT s.step_order, s.approver_kind, s.status, s.decided_at, s.due_at, s.note,
       ae.full_name AS atasan_name,
       de.full_name AS decider_name
FROM permohonan_steps s
LEFT JOIN employees ae ON ae.id = s.resolved_approver_employee_id
LEFT JOIN employees de ON de.account_id = s.decided_by_account_id
WHERE s.request_id = @request_id
ORDER BY s.step_order;

-- name: GetAttachmentOfRequest :one
-- One attachment of one request. Another request gives no row, so a foreign id is a 404 like a missing one.
SELECT * FROM permohonan_attachments WHERE id = @id AND request_id = @request_id;

-- name: GetCancellationTarget :one
-- The target request of a cancellation, with its reference (the detail of a CANCELLATION).
SELECT cd.target_request_id, tr.reference AS target_reference
FROM permohonan_cancellation_days cd
JOIN permohonan_requests tr ON tr.id = cd.target_request_id
WHERE cd.request_id = @request_id
LIMIT 1;

-- name: ListCancellationClaims :many
-- The claims that a cancellation names, as the approver sees them.
SELECT c.work_date, c.slot, c.released_at
FROM permohonan_cancellation_days cd
JOIN permohonan_day_claims c ON c.id = cd.claim_id
WHERE cd.request_id = @request_id
ORDER BY c.work_date, lower(c.slot);

-- name: HasResubmit :one
-- True when a request already names this one as its parent (BR9).
SELECT EXISTS (SELECT 1 FROM permohonan_requests WHERE previous_request_id = @id) AS has_resubmit;

-- The reads of the HR routes (plan T51). None of them writes. Every statement cuts by the company access list now.

-- name: ListRequestsHR :many
-- The HR list inside the company access list. The sort key and the order come from two closed lists of the contract and
-- pick a fixed ORDER BY branch (D05); the tie-break is the id. The dates filter as the queue does: a request overlaps
-- the range when it ends on or after "from" and starts on or before "to".
SELECT q.id, q.reference, q.employee_id, q.employee_name, q.kind, q.status, q.submitted_at, q.type_name,
       q.start_date, q.end_date, q.units, q.step_order, q.step_kind, q.step_approver_name
FROM (
    SELECT r.id, r.reference, r.employee_id, e.full_name AS employee_name, r.kind, r.status, r.submitted_at,
           COALESCE(t.type_snapshot ->> 'name', '')::text AS type_name,
           COALESCE(t.start_date, dc.work_date, a.work_date, cx.first_date) AS start_date,
           COALESCE(t.end_date, dc.work_date, a.work_date) AS end_date,
           t.units AS units,
           s.step_order AS step_order,
           s.approver_kind AS step_kind,
           ae.full_name AS step_approver_name,
           r.submit_date AS submit_date
    FROM permohonan_requests r
    JOIN employees e ON e.id = r.employee_id
    LEFT JOIN permohonan_time_off t ON t.request_id = r.id
    LEFT JOIN permohonan_day_change dc ON dc.request_id = r.id
    LEFT JOIN permohonan_attendance a ON a.request_id = r.id
    LEFT JOIN LATERAL (
        SELECT min(c.work_date) AS first_date, max(c.work_date) AS last_date
        FROM permohonan_cancellation_days cd
        JOIN permohonan_day_claims c ON c.id = cd.claim_id
        WHERE cd.request_id = r.id AND r.kind = 'CANCELLATION'
    ) cx ON true
    LEFT JOIN permohonan_steps s
      ON s.request_id = r.id AND s.step_order = r.current_step_order AND s.status = 'WAITING'
    LEFT JOIN employees ae ON ae.id = s.resolved_approver_employee_id
    WHERE (@all_companies::boolean OR r.company_id = ANY (@company_ids::text[]))
      AND (sqlc.narg('status')::permohonan_status IS NULL OR r.status = sqlc.narg('status')::permohonan_status)
      AND (sqlc.narg('kind')::permohonan_kind IS NULL OR r.kind = sqlc.narg('kind')::permohonan_kind)
      AND (sqlc.narg('filter_employee_id')::text IS NULL OR r.employee_id = sqlc.narg('filter_employee_id')::text)
      AND (
          (sqlc.narg('from_date')::date IS NULL AND sqlc.narg('to_date')::date IS NULL)
          OR CASE WHEN r.kind = 'CANCELLATION' THEN
              -- BR17: a cancellation matches when one chosen day lies in the range. The two bounds test the same claim row.
              EXISTS (
                  SELECT 1
                  FROM permohonan_cancellation_days cd
                  JOIN permohonan_day_claims c ON c.id = cd.claim_id
                  WHERE cd.request_id = r.id
                    AND (sqlc.narg('from_date')::date IS NULL OR c.work_date >= sqlc.narg('from_date')::date)
                    AND (sqlc.narg('to_date')::date IS NULL OR c.work_date <= sqlc.narg('to_date')::date)
              )
          ELSE
              (sqlc.narg('from_date')::date IS NULL OR COALESCE(t.end_date, dc.work_date, a.work_date, r.submit_date) >= sqlc.narg('from_date')::date)
              AND (sqlc.narg('to_date')::date IS NULL OR COALESCE(t.start_date, dc.work_date, a.work_date, r.submit_date) <= sqlc.narg('to_date')::date)
          END
      )
) q
ORDER BY
    CASE WHEN @sort_by::text = 'submitted_at' AND @sort_order::text = 'asc' THEN q.submitted_at END ASC,
    CASE WHEN @sort_by::text = 'submitted_at' AND @sort_order::text = 'desc' THEN q.submitted_at END DESC,
    CASE WHEN @sort_by::text = 'start_date' AND @sort_order::text = 'asc' THEN COALESCE(q.start_date, q.submit_date) END ASC,
    CASE WHEN @sort_by::text = 'start_date' AND @sort_order::text = 'desc' THEN COALESCE(q.start_date, q.submit_date) END DESC,
    q.id ASC
LIMIT @row_limit OFFSET @row_offset;

-- name: CountRequestsHR :one
-- The same rows as ListRequestsHR without the page.
SELECT count(*)::int AS total
FROM permohonan_requests r
LEFT JOIN permohonan_time_off t ON t.request_id = r.id
LEFT JOIN permohonan_day_change dc ON dc.request_id = r.id
LEFT JOIN permohonan_attendance a ON a.request_id = r.id
WHERE (@all_companies::boolean OR r.company_id = ANY (@company_ids::text[]))
  AND (sqlc.narg('status')::permohonan_status IS NULL OR r.status = sqlc.narg('status')::permohonan_status)
  AND (sqlc.narg('kind')::permohonan_kind IS NULL OR r.kind = sqlc.narg('kind')::permohonan_kind)
  AND (sqlc.narg('filter_employee_id')::text IS NULL OR r.employee_id = sqlc.narg('filter_employee_id')::text)
  AND (
      (sqlc.narg('from_date')::date IS NULL AND sqlc.narg('to_date')::date IS NULL)
      OR CASE WHEN r.kind = 'CANCELLATION' THEN
          -- BR17: the same rule as ListRequestsHR. The two bounds test the same claim row.
          EXISTS (
              SELECT 1
              FROM permohonan_cancellation_days cd
              JOIN permohonan_day_claims c ON c.id = cd.claim_id
              WHERE cd.request_id = r.id
                AND (sqlc.narg('from_date')::date IS NULL OR c.work_date >= sqlc.narg('from_date')::date)
                AND (sqlc.narg('to_date')::date IS NULL OR c.work_date <= sqlc.narg('to_date')::date)
          )
      ELSE
          (sqlc.narg('from_date')::date IS NULL OR COALESCE(t.end_date, dc.work_date, a.work_date, r.submit_date) >= sqlc.narg('from_date')::date)
          AND (sqlc.narg('to_date')::date IS NULL OR COALESCE(t.start_date, dc.work_date, a.work_date, r.submit_date) <= sqlc.narg('to_date')::date)
      END
  );

-- name: ListLookupEmployees :many
-- The employee picker of the HR create form: the id, the number, and the name of ACTIVE employees inside the company
-- access list. The search matches the name or the number. It is not a global lookup.
SELECT e.id, e.employee_number, e.full_name
FROM employees e
WHERE e.status = 'ACTIVE'
  AND (@all_companies::boolean OR e.company_id = ANY (@company_ids::text[]))
  AND (sqlc.narg('search')::text IS NULL
       OR e.full_name ILIKE '%' || sqlc.narg('search')::text || '%'
       OR e.employee_number ILIKE '%' || sqlc.narg('search')::text || '%')
ORDER BY e.full_name, e.id
LIMIT @row_limit;

-- The port readers and the zone review opener (plan T85). Reads, except the one insert that the opener reuses.

-- name: ReadTimeOffForDates :many
-- TimeOffReader: the live claims of APPROVED TIME_OFF requests for a batch of employees and dates, in one statement.
-- The two arrays are parallel: element i of each one is one asked (employee, date) pair, so no other combination is read.
-- A PENDING request never matches (BR14, AC14). Two half-day claims on one date give two rows. The slot comes back as
-- its two bounds: [0,2) FULL, [0,1) MORNING, [1,2) AFTERNOON. The code and the name come from the snapshot of the
-- request, so a later rename of the leave type does not change an approved claim (BR14). A row with no such snapshot
-- key falls back to the master. excuses_attendance follows the same rule: the snapshot holds it since the leave
-- TypeReader fills it, and a request with an older snapshot falls back to the master.
SELECT c.employee_id, c.work_date,
       COALESCE(t.type_snapshot ->> 'code', ri.code)::text AS type_code,
       COALESCE(t.type_snapshot ->> 'name', ri.name)::text AS type_name,
       lower(c.slot)::int4 AS slot_from, upper(c.slot)::int4 AS slot_to,
       COALESCE((t.type_snapshot ->> 'excuses_attendance')::boolean, lt.excuses_attendance)::boolean AS excuses_attendance
FROM unnest(@employee_ids::text[]) WITH ORDINALITY AS pe(employee_id, n)
JOIN unnest(@work_dates::date[]) WITH ORDINALITY AS pd(work_date, n) ON pd.n = pe.n
JOIN permohonan_day_claims c ON c.employee_id = pe.employee_id AND c.work_date = pd.work_date
JOIN permohonan_requests r ON r.id = c.request_id
JOIN permohonan_time_off t ON t.request_id = r.id
JOIN reference_list_items ri ON ri.kind = t.leave_type_kind AND ri.id = t.leave_type_id
JOIN leave_types lt ON lt.item_id = t.leave_type_id
WHERE r.status = 'APPROVED'
  AND r.kind = 'TIME_OFF'
  AND c.released_at IS NULL
ORDER BY c.employee_id, c.work_date, lower(c.slot);

-- name: ListOpenAttendancePunchIDs :many
-- OpenRequestReader: the punches that an open ATTENDANCE request names (BR25).
SELECT punch_id::text AS punch_id
FROM permohonan_attendance
WHERE punch_id = ANY (@punch_ids::text[]) AND open;

-- name: GetPunchWorkDate :one
-- RequestOpener: the work date and the occurrence of a punch of the employee. Another employee's punch gives no row.
SELECT r.work_date, r.occurrence_no
FROM attendance_punches p
JOIN attendance_records r ON r.id = p.record_id
WHERE p.id = @punch_id AND p.employee_id = @employee_id;

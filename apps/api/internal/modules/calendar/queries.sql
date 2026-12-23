-- Calendar module queries (docs/modules/calendar/data.md). sqlc turns each `-- name:` block into a Go function.
-- A list takes the company scope as `all` and `company_ids` (ADR 0035): `all` true reads every company.

-- Locks ---------------------------------------------------------------------------------------------------

-- name: TakeCalendarLock :exec
-- Transaction-scoped advisory lock of one calendar (namespace 7_308_001 of the registry). It is lock step 1 of
-- every path that takes it (data.md → Locks).
SELECT pg_advisory_xact_lock(@namespace::int, hashtext(@calendar_id::text));

-- Calendars -----------------------------------------------------------------------------------------------

-- name: GetCompanyID :one
SELECT id FROM companies WHERE id = @id;

-- name: InsertCalendar :one
INSERT INTO calendars (company_id, name, is_default, follows_source, updated_at)
VALUES (@company_id, @name, @is_default, @follows_source, now())
RETURNING id, company_id, name, is_default, follows_source, active, created_at, updated_at;

-- name: GetCalendarRow :one
SELECT id, company_id, name, is_default, follows_source, active FROM calendars WHERE id = @id;

-- name: LockCalendarForUpdate :one
-- The row lock of a deactivation. It conflicts with the `FOR SHARE` of an assignment insert (BR19).
SELECT id, company_id, name, is_default, follows_source, active FROM calendars WHERE id = @id FOR UPDATE;

-- name: LockCalendarForShare :one
-- The row lock of an assignment insert (BR19): a deactivation waits for it, and it waits for a deactivation.
SELECT id, company_id, name, is_default, follows_source, active FROM calendars WHERE id = @id FOR SHARE;

-- name: UpdateCalendar :one
UPDATE calendars
SET name = @name, is_default = @is_default, follows_source = @follows_source, active = @active, updated_at = now()
WHERE id = @id
RETURNING id, company_id, name, is_default, follows_source, active, created_at, updated_at;

-- name: CountOpenAssignmentsOfCalendar :one
-- BR19: an assignment is live or future when its period has no end or ends after `today`.
SELECT count(*) FROM calendar_location_assignments
WHERE calendar_id = @calendar_id AND (upper_inf(period) OR upper(period) > @today::date);

-- name: ListCalendars :many
-- One row per calendar of the scope. `location_count` is the number of locations whose assignment covers `today`.
SELECT c.id, c.company_id, co.legal_name AS company_name, c.name, c.is_default, c.follows_source, c.active,
       (SELECT count(*) FROM calendar_location_assignments a
         WHERE a.calendar_id = c.id AND a.period @> @today::date)::int AS location_count
FROM calendars c
JOIN companies co ON co.id = c.company_id
WHERE (@scope_all::boolean OR c.company_id = ANY(@scope_company_ids::text[]))
  AND (sqlc.narg(company_id)::text IS NULL OR c.company_id = sqlc.narg(company_id)::text)
  AND (sqlc.narg(active)::boolean IS NULL OR c.active = sqlc.narg(active)::boolean)
  AND (sqlc.narg(search)::text IS NULL OR c.name ILIKE '%' || sqlc.narg(search)::text || '%')
ORDER BY lower(c.name) ASC, c.id ASC
LIMIT @page_size OFFSET @page_offset;

-- name: CountCalendars :one
SELECT count(*)
FROM calendars c
WHERE (@scope_all::boolean OR c.company_id = ANY(@scope_company_ids::text[]))
  AND (sqlc.narg(company_id)::text IS NULL OR c.company_id = sqlc.narg(company_id)::text)
  AND (sqlc.narg(active)::boolean IS NULL OR c.active = sqlc.narg(active)::boolean)
  AND (sqlc.narg(search)::text IS NULL OR c.name ILIKE '%' || sqlc.narg(search)::text || '%');

-- name: GetCalendarDetailRow :one
-- `last_sync_at` is the finish time of the latest SUCCEEDED run (BR24); it is the same for every calendar.
SELECT c.id, c.company_id, co.legal_name AS company_name, c.name, c.is_default, c.follows_source, c.active,
       (SELECT count(*) FROM calendar_location_assignments a
         WHERE a.calendar_id = c.id AND a.period @> @today::date)::int AS location_count,
       (SELECT max(r.finished_at) FROM calendar_source_runs r WHERE r.status = 'SUCCEEDED')::timestamptz AS last_sync_at
FROM calendars c
JOIN companies co ON co.id = c.company_id
WHERE c.id = @id;

-- Assignments ---------------------------------------------------------------------------------------------

-- name: GetLocationRow :one
SELECT id, company_id, name, time_zone FROM locations WHERE id = @id;

-- name: CloseOpenAssignmentAt :execrows
-- BR11: the assignment of the location that covers `start_date` and began before it ends on `start_date`. An
-- assignment that begins on `start_date` is left alone: the insert then fails the overlap rule (BR21).
UPDATE calendar_location_assignments
SET period = daterange(lower(period), @start_date::date, '[)'), updated_at = now()
WHERE location_id = @location_id AND period @> @start_date::date AND lower(period) < @start_date::date;

-- name: InsertAssignment :one
INSERT INTO calendar_location_assignments (location_id, calendar_id, company_id, period, created_by, updated_at)
VALUES (@location_id, @calendar_id, @company_id, daterange(@start_date::date, NULL, '[)'), @created_by, now())
RETURNING id, location_id, calendar_id, lower(period)::date AS start_date, upper(period)::date AS end_date;

-- name: ListAssignmentsOfCalendar :many
-- `status` is ACTIVE when the period covers `today`, UPCOMING when it starts after, and CLOSED when it ended.
SELECT a.id, a.location_id, l.name AS location_name, l.time_zone AS location_time_zone,
       lower(a.period)::date AS start_date, upper(a.period)::date AS end_date,
       (CASE WHEN a.period @> @today::date THEN 'ACTIVE'
             WHEN lower(a.period) > @today::date THEN 'UPCOMING'
             ELSE 'CLOSED' END)::text AS status
FROM calendar_location_assignments a
JOIN locations l ON l.id = a.location_id
WHERE a.calendar_id = @calendar_id
ORDER BY lower(a.period) DESC, a.id ASC;

-- Entries -------------------------------------------------------------------------------------------------

-- name: ListEntriesOfCalendar :many
SELECT e.id, e.entry_date, e.effect, e.work_from, e.work_until,
       i.id AS day_type_id, i.code AS day_type_code, i.name AS day_type_name,
       e.name, e.status, e.origin, e.moved_from_entry_id, e.replaces_entry_id,
       e.created_by_change_id, e.cancelled_by_change_id
FROM calendar_entries e
JOIN reference_list_items i ON i.kind = e.day_type_kind AND i.id = e.day_type_id
WHERE e.calendar_id = @calendar_id
  AND e.entry_date >= @from_date::date AND e.entry_date <= @to_date::date
  AND (@include_cancelled::boolean OR e.status = 'LIVE')
ORDER BY e.entry_date ASC, e.created_at ASC, e.id ASC;

-- name: ListScopeKeysOfEntries :many
-- The employee types of a set of entries in one query (D09), with the name of the list item. A row with `*`
-- means every type. A key with no list item keeps the key as its name.
SELECT s.entry_id, s.scope_key, COALESCE(i.name, s.scope_key)::text AS type_name
FROM calendar_entry_scopes s
LEFT JOIN reference_list_items i ON i.kind = 'employee_type' AND i.id = s.scope_key
WHERE s.entry_id = ANY(@entry_ids::text[])
ORDER BY s.entry_id ASC, COALESCE(i.name, s.scope_key) ASC, s.scope_key ASC;

-- Change submit (api.md endpoint 9) -----------------------------------------------------------------------

-- name: LockAccountForRequest :one
-- The first lock of a submit (D14): the foreign key of `calendar_requests` needs the account row, so the row
-- is locked before any advisory lock. `FOR KEY SHARE` does not block another submit of the same account.
SELECT id FROM accounts WHERE id = @id FOR KEY SHARE;

-- name: TakeRequestLock :exec
-- Transaction-scoped advisory lock of one (account, key) pair (namespace 7_308_002 of the registry).
SELECT pg_advisory_xact_lock(@namespace::int, hashtext(@request_key::text));

-- name: GetCalendarRequest :one
SELECT request_hash, change_id FROM calendar_requests WHERE account_id = @account_id AND idempotency_key = @idempotency_key;

-- name: InsertCalendarRequest :exec
INSERT INTO calendar_requests (account_id, idempotency_key, request_hash, change_id)
VALUES (@account_id, @idempotency_key, @request_hash, @change_id);

-- name: ListActiveLocationZones :many
-- The time zones of the active locations of a company (BR8): a date has begun when it has begun in any of them.
SELECT DISTINCT time_zone FROM locations WHERE company_id = @company_id AND active ORDER BY time_zone ASC;

-- name: ListLiveEntryScopes :many
-- One row per live scope of the live entries of a calendar that are on one of the dates or are one of the ids.
-- The service groups the rows by entry. An id of a cancelled entry, or of another calendar, returns no row.
SELECT e.id AS entry_id, e.entry_date, s.scope_key
FROM calendar_entries e
JOIN calendar_entry_scopes s ON s.entry_id = e.id AND s.live
WHERE e.calendar_id = @calendar_id AND e.status = 'LIVE'
  AND (e.entry_date = ANY(@dates::date[]) OR e.id = ANY(@entry_ids::text[]))
ORDER BY e.entry_date ASC, e.id ASC, s.scope_key ASC;

-- name: ListActiveListItemIDs :many
-- The ids among `ids` that are active items of the reference list kind (BR3).
SELECT id FROM reference_list_items WHERE kind = @kind AND active AND id = ANY(@ids::text[]) ORDER BY id ASC;

-- name: InsertChange :one
INSERT INTO calendar_changes (calendar_id, status, origin, maker_account_id, reason, workflow_version_id, submitted_at, updated_at)
VALUES (@calendar_id, 'PENDING', 'MANUAL', @maker_account_id, @reason, @workflow_version_id, @submitted_at, now())
RETURNING id, calendar_id, status, origin, reason, workflow_version_id, submitted_at;

-- name: InsertChangeItem :exec
INSERT INTO calendar_change_items (change_id, seq, action, entry_id, entry_date, effect, work_from, work_until,
                                   day_type_id, name, employee_type_ids)
VALUES (@change_id, @seq, @action::calendar_change_action, sqlc.narg(entry_id)::text, sqlc.narg(entry_date)::date,
        sqlc.narg(effect)::calendar_effect, sqlc.narg(work_from)::time, sqlc.narg(work_until)::time,
        sqlc.narg(day_type_id)::text, sqlc.narg(name)::text, @employee_type_ids::text[]);

-- name: InsertChangeStep :exec
-- Every step starts WAITING; only the first one has a due time (the next one gets it when it becomes current).
INSERT INTO calendar_change_steps (change_id, step_order, approver_permission, escalation_permission, time_limit_hours,
                                   status, due_at, maker_account_id, updated_at)
VALUES (@change_id, @step_order, @approver_permission, sqlc.narg(escalation_permission)::text, sqlc.narg(time_limit_hours)::int,
        'WAITING', sqlc.narg(due_at)::timestamptz, @maker_account_id, now());

-- name: GetChangeHeader :one
SELECT id, calendar_id, status, origin, reason, workflow_version_id, submitted_at,
       (SELECT count(*) FROM calendar_change_items i WHERE i.change_id = c.id)::int AS item_count
FROM calendar_changes c WHERE c.id = @id;

-- name: ListChangeSteps :many
SELECT step_order, approver_permission, escalation_permission, time_limit_hours, status, due_at
FROM calendar_change_steps WHERE change_id = @change_id ORDER BY step_order ASC;

-- Change decision and apply (api.md endpoints 11 to 13) ----------------------------------------------------

-- name: GetChangeForDecision :one
-- The request with the company of its calendar (the scope check) and its maker. A SYNC request has no maker.
SELECT c.id, c.calendar_id, cal.company_id, cal.name AS calendar_name, c.status, c.origin, c.maker_account_id
FROM calendar_changes c
JOIN calendars cal ON cal.id = c.calendar_id
WHERE c.id = @id;

-- name: LockChangeForUpdate :one
-- The request row lock (BR39). It comes after the calendar lock when both are taken.
SELECT status FROM calendar_changes WHERE id = @id FOR UPDATE;

-- name: LockChangeSteps :many
-- The step row locks, in step order (BR39), after the request row.
SELECT step_order, status FROM calendar_change_steps WHERE change_id = @change_id ORDER BY step_order ASC FOR UPDATE;

-- name: DecideChangeStep :execrows
-- The conditional update of one decision (D12): it succeeds only when the step is WAITING, no earlier step is
-- WAITING, and the request is PENDING. Two parallel decisions of one step have one winner.
UPDATE calendar_change_steps s
SET status = @status::calendar_step_status, decided_by = @decided_by, decided_at = @decided_at,
    reason = sqlc.narg(reason)::text, updated_at = now()
WHERE s.change_id = @change_id AND s.step_order = @step_order AND s.status = 'WAITING'
  AND NOT EXISTS (SELECT 1 FROM calendar_change_steps e WHERE e.change_id = s.change_id AND e.step_order < s.step_order AND e.status = 'WAITING')
  AND EXISTS (SELECT 1 FROM calendar_changes c WHERE c.id = s.change_id AND c.status = 'PENDING');

-- name: OpenChangeStep :exec
-- The step that becomes current gets its due time (BR6); a step with no time limit has none.
UPDATE calendar_change_steps
SET due_at = sqlc.narg(due_at)::timestamptz, updated_at = now()
WHERE change_id = @change_id AND step_order = @step_order AND status = 'WAITING';

-- name: CloseOpenChangeSteps :exec
-- The steps that still wait end with no decider: SKIPPED after a reject or a cancel, EXPIRED after an expiry.
UPDATE calendar_change_steps SET status = @status::calendar_step_status, updated_at = now()
WHERE change_id = @change_id AND status = 'WAITING';

-- name: EndChange :execrows
-- The conditional end of a request (D12, BR39): 0 rows means it was not PENDING any more.
UPDATE calendar_changes SET status = @status::calendar_change_status, decided_at = @decided_at, updated_at = now()
WHERE id = @id AND status = 'PENDING';

-- name: ListChangeItemsForApply :many
-- Every item with the entry that it names (the old entry of a MOVE, REMOVE, or CHANGE). The entry columns are null
-- for an ADD. The calendar lock is held, so the entries cannot change under the read.
SELECT i.seq, i.action, i.entry_id, i.entry_date, i.effect, i.work_from, i.work_until, i.day_type_id, i.name, i.employee_type_ids,
       e.entry_date AS old_date, e.effect AS old_effect, e.work_from AS old_work_from, e.work_until AS old_work_until,
       e.day_type_id AS old_day_type_id, e.name AS old_name, e.status AS old_status, e.source_date AS old_source_date,
       e.source_name AS old_source_name, e.source_day_kind AS old_source_day_kind, e.calendar_id AS old_calendar_id,
       dt.code AS day_type_code
FROM calendar_change_items i
LEFT JOIN calendar_entries e ON e.id = i.entry_id
LEFT JOIN reference_list_items dt ON dt.kind = i.day_type_kind AND dt.id = i.day_type_id
WHERE i.change_id = @change_id
ORDER BY i.seq ASC;

-- name: CancelEntry :execrows
-- A removal, a move, or a change ends the old entry. 0 rows means it is not LIVE any more.
UPDATE calendar_entries
SET status = 'CANCELLED', cancelled_by_change_id = @change_id, cancelled_at = @cancelled_at, updated_at = now()
WHERE id = @id AND calendar_id = @calendar_id AND status = 'LIVE';

-- name: EndEntryScopes :exec
UPDATE calendar_entry_scopes SET live = false WHERE entry_id = @entry_id AND live;

-- name: InsertEntry :one
INSERT INTO calendar_entries (calendar_id, entry_date, effect, work_from, work_until, day_type_id, name, status, origin,
                              source_date, source_name, source_day_kind, moved_from_entry_id, replaces_entry_id,
                              created_by_change_id, updated_at)
VALUES (@calendar_id, @entry_date, @effect::calendar_effect, sqlc.narg(work_from)::time, sqlc.narg(work_until)::time,
        @day_type_id, @name, 'LIVE', @origin::calendar_entry_origin,
        sqlc.narg(source_date)::date, sqlc.narg(source_name)::text, sqlc.narg(source_day_kind)::calendar_source_day_kind,
        sqlc.narg(moved_from_entry_id)::text, sqlc.narg(replaces_entry_id)::text, @created_by_change_id, now())
RETURNING id;

-- name: InsertEntryScopes :exec
-- One row per scope key of a new live entry, in one statement (D09).
INSERT INTO calendar_entry_scopes (entry_id, calendar_id, entry_date, scope_key, live)
SELECT @entry_id::text, @calendar_id::text, @entry_date::date, k, true FROM unnest(@scope_keys::text[]) AS k;

-- Jobs and notifications (BR17, BR18, BR39) ------------------------------------------------------------------

-- name: GetEffectiveTemplateVersion :one
-- The notification template text that is in force on the business day (Settings BR24, BR25).
SELECT title, body
FROM template_versions
WHERE template_key = @template_key AND cancelled_at IS NULL
  AND effective_from <= @on_date::date AND (effective_to IS NULL OR effective_to > @on_date::date)
LIMIT 1;

-- name: GetAccountDisplayName :one
-- The name of an account for a notification text: the user name, else the email.
SELECT COALESCE(NULLIF(btrim(u.first_name || ' ' || COALESCE(u.last_name, '')), ''), a.email)::text AS name
FROM accounts a
LEFT JOIN users u ON u.account_id = a.id AND u.deleted_at IS NULL
WHERE a.id = @id;

-- name: EscalateChangeStep :execrows
-- The conditional update of the escalation (D12, J03): it touches a row only when the step is the current WAITING step
-- of a PENDING request, has an escalation key, is past its due time, and was not escalated before. A rerun touches 0 rows.
UPDATE calendar_change_steps s
SET escalated_at = @escalated_at, updated_at = now()
WHERE s.change_id = @change_id AND s.step_order = @step_order AND s.status = 'WAITING'
  AND s.escalated_at IS NULL AND s.escalation_permission IS NOT NULL
  AND s.due_at IS NOT NULL AND s.due_at <= @escalated_at::timestamptz
  AND NOT EXISTS (SELECT 1 FROM calendar_change_steps e WHERE e.change_id = s.change_id AND e.step_order < s.step_order AND e.status = 'WAITING')
  AND EXISTS (SELECT 1 FROM calendar_changes c WHERE c.id = s.change_id AND c.status = 'PENDING');

-- name: ListExpiryCandidates :many
-- The PENDING requests, in id order after `after_id`, that have an item date on or before the horizon. The horizon is
-- the day after the UTC date, the latest local date of any zone, so the list holds every request that may have begun
-- in some zone. The job checks the real zones under the locks.
SELECT c.id, c.calendar_id, cal.company_id
FROM calendar_changes c
JOIN calendars cal ON cal.id = c.calendar_id
WHERE c.status = 'PENDING' AND c.id > @after_id::text
  AND EXISTS (
      SELECT 1 FROM calendar_change_items i
      LEFT JOIN calendar_entries e ON e.id = i.entry_id
      WHERE i.change_id = c.id AND (i.entry_date <= @horizon::date OR e.entry_date <= @horizon::date))
ORDER BY c.id ASC
LIMIT @batch_size;

-- Source snapshot and reconcile (BR24, BR25, BR34, BR35, BR37) ----------------------------------------------------

-- name: ListDayTypeIDsByCode :many
-- The active day types that the sync maps its kinds to (BR23).
SELECT code, id FROM reference_list_items WHERE kind = 'day_type' AND active AND code = ANY(@codes::text[]) ORDER BY code ASC;

-- name: ListFollowingCalendars :many
-- The calendars that receive the requests of a run (BR32), in id order: the order of the calendar locks.
SELECT id, company_id, name FROM calendars WHERE follows_source AND active ORDER BY id ASC;

-- name: InsertRunningSourceRun :one
-- A CSV upload creates its run inside the promotion transaction. The partial unique index allows one active run (BR33).
INSERT INTO calendar_source_runs (trigger, kind, status, started_by, started_at, updated_at)
VALUES (@trigger::calendar_source_trigger, @kind::calendar_source_kind, 'RUNNING', sqlc.narg(started_by)::text, @started_at, now())
RETURNING id;

-- name: FinishSourceRun :execrows
-- The conditional end of a run (D12): 0 rows means the run is not RUNNING.
UPDATE calendar_source_runs
SET status = 'SUCCEEDED', finished_at = @finished_at, rows_fetched = @rows_fetched, requests_created = @requests_created,
    skipped_overrides = @skipped_overrides, skipped_past = @skipped_past, updated_at = now()
WHERE id = @id AND status = 'RUNNING';

-- name: InsertSourceDays :exec
-- The snapshot rows of a run in one statement (D09).
INSERT INTO calendar_source_days (run_id, source_date, day_kind, name, fetched_at)
SELECT @run_id::text, (@dates::date[])[i], (@kinds::text[])[i]::calendar_source_day_kind, (@names::text[])[i], @fetched_at::timestamptz
FROM generate_subscripts(@dates::date[], 1) AS i;

-- name: InsertSourceRunYears :exec
INSERT INTO calendar_source_run_years (run_id, year)
SELECT @run_id::text, y::smallint FROM unnest(@years::int[]) AS y;

-- name: ListLiveSourceEntries :many
-- The live entries of the origin SOURCE of a calendar inside a date range: what the diff compares with the snapshot.
SELECT id, entry_date, name, source_day_kind
FROM calendar_entries
WHERE calendar_id = @calendar_id AND status = 'LIVE' AND origin = 'SOURCE'
  AND entry_date >= @from_date::date AND entry_date <= @to_date::date
ORDER BY entry_date ASC, id ASC;

-- name: ListProtectedSourceDates :many
-- The protected dates of BR35 inside a range: a live MANUAL entry on the date, a MANUAL entry whose source date it is
-- (live or cancelled), or a SOURCE entry on it that a MANUAL request cancelled.
SELECT p.protected_date::date AS protected_date FROM (
    SELECT e.entry_date AS protected_date FROM calendar_entries e
    WHERE e.calendar_id = @calendar_id AND e.origin = 'MANUAL' AND e.status = 'LIVE'
      AND e.entry_date >= @from_date::date AND e.entry_date <= @to_date::date
    UNION
    SELECT e.source_date FROM calendar_entries e
    WHERE e.calendar_id = @calendar_id AND e.origin = 'MANUAL' AND e.source_date IS NOT NULL
      AND e.source_date >= @from_date::date AND e.source_date <= @to_date::date
    UNION
    SELECT e.entry_date FROM calendar_entries e
    JOIN calendar_changes c ON c.id = e.cancelled_by_change_id
    WHERE e.calendar_id = @calendar_id AND e.origin = 'SOURCE' AND e.status = 'CANCELLED' AND c.origin = 'MANUAL'
      AND e.entry_date >= @from_date::date AND e.entry_date <= @to_date::date
) p
ORDER BY p.protected_date ASC;

-- name: LockPendingSyncChange :one
-- The pending SYNC request of a calendar, locked after the calendar lock (BR39 order). At most one exists (BR34).
SELECT id FROM calendar_changes WHERE calendar_id = @calendar_id AND origin = 'SYNC' AND status = 'PENDING' FOR UPDATE;

-- name: InsertSyncChange :one
-- A SYNC request has no maker and names its run (BR36).
INSERT INTO calendar_changes (calendar_id, status, origin, source_run_id, maker_account_id, reason, workflow_version_id, submitted_at, updated_at)
VALUES (@calendar_id, 'PENDING', 'SYNC', @source_run_id, NULL, @reason, @workflow_version_id, @submitted_at, now())
RETURNING id;

-- Source runs: the worker, the manual start, and the status screen (BR24, BR29, BR33) ------------------------------

-- name: InsertSourceRun :one
-- A run of the API source: QUEUED for the worker, or SKIPPED (already finished) when the kill switch or the missing
-- source configuration stops it. The partial unique index allows one QUEUED or RUNNING run (BR33).
INSERT INTO calendar_source_runs (trigger, kind, status, started_by, started_at, finished_at, updated_at)
VALUES (@trigger::calendar_source_trigger, 'API', @status::calendar_run_status, sqlc.narg(started_by)::text, @started_at,
        sqlc.narg(finished_at)::timestamptz, now())
RETURNING id;

-- name: ClaimSourceRun :execrows
-- The worker takes a QUEUED run. A RUNNING run is taken again, so a retry of the job after a crash goes on (D12).
UPDATE calendar_source_runs SET status = 'RUNNING', updated_at = now() WHERE id = @id AND status IN ('QUEUED', 'RUNNING');

-- name: StopSourceRun :execrows
-- The conditional end of a run that did not succeed: FAILED with a code, or SKIPPED (D12).
UPDATE calendar_source_runs
SET status = @status::calendar_run_status, finished_at = @finished_at, error_code = sqlc.narg(error_code)::text, updated_at = now()
WHERE id = @id AND status IN ('QUEUED', 'RUNNING');

-- name: GetSourceRun :one
SELECT id, trigger, kind, status, started_at, finished_at, error_code, rows_fetched, requests_created, skipped_overrides, skipped_past
FROM calendar_source_runs WHERE id = @id;

-- name: ListSourceRuns :many
-- The last 20 runs, newest first (api.md endpoint: no paging).
SELECT id, trigger, kind, status, started_at, finished_at, error_code, rows_fetched, requests_created, skipped_overrides, skipped_past
FROM calendar_source_runs ORDER BY started_at DESC, id DESC LIMIT 20;

-- name: ListSourceDaysOfYear :many
-- The days of the latest SUCCEEDED run that covers the year (a year with no holiday is covered too, BR37).
SELECT d.source_date, d.day_kind, d.name, r.finished_at AS run_finished_at
FROM calendar_source_days d
JOIN calendar_source_runs r ON r.id = d.run_id
WHERE d.run_id = (
        SELECT y.run_id FROM calendar_source_run_years y
        JOIN calendar_source_runs ry ON ry.id = y.run_id
        WHERE y.year = @year::smallint AND ry.status = 'SUCCEEDED'
        ORDER BY ry.finished_at DESC, ry.id DESC LIMIT 1)
  AND d.source_date >= make_date(@year::int, 1, 1) AND d.source_date <= make_date(@year::int, 12, 31)
ORDER BY d.source_date ASC;

-- name: GetLastSourceSuccess :one
SELECT finished_at FROM calendar_source_runs WHERE status = 'SUCCEEDED' ORDER BY finished_at DESC, id DESC LIMIT 1;

-- name: GetLastSourceFailure :one
SELECT finished_at, error_code FROM calendar_source_runs WHERE status = 'FAILED' ORDER BY finished_at DESC, id DESC LIMIT 1;

-- Worklist and detail (api.md endpoints 8 and 10) -----------------------------------------------------------

-- name: ListChangeWorklist :many
-- One page of a worklist scope (BR11). The CTE marks, for every request inside the company scope, whether it waits
-- for the account (the current step key is held, or its escalation key after the due time, and the account is not the
-- maker), whether the account made it, and whether the account decided one of its steps.
WITH scoped AS (
    SELECT c.id, c.calendar_id, cal.name AS calendar_name, c.maker_account_id, c.origin, c.submitted_at, c.status,
           (c.status = 'PENDING' AND (c.maker_account_id IS NULL OR c.maker_account_id <> @account_id::text) AND EXISTS (
                SELECT 1 FROM calendar_change_steps s
                WHERE s.change_id = c.id AND s.status = 'WAITING'
                  AND s.step_order = (SELECT min(m.step_order) FROM calendar_change_steps m WHERE m.change_id = c.id AND m.status = 'WAITING')
                  AND (@is_system::boolean OR s.approver_permission = ANY(@perms::text[])
                       OR (s.escalation_permission = ANY(@perms::text[]) AND s.due_at IS NOT NULL AND s.due_at <= @now::timestamptz))
           )) AS is_waiting_me,
           (c.maker_account_id = @account_id::text) AS is_mine,
           EXISTS (SELECT 1 FROM calendar_change_steps d WHERE d.change_id = c.id AND d.decided_by = @account_id::text) AS is_decided
    FROM calendar_changes c
    JOIN calendars cal ON cal.id = c.calendar_id
    WHERE (@all_companies::boolean OR cal.company_id = ANY(@company_ids::text[]))
)
SELECT s.id, s.calendar_id, s.calendar_name, s.maker_account_id,
       COALESCE(NULLIF(btrim(u.first_name || ' ' || COALESCE(u.last_name, '')), ''), a.email, '')::text AS maker_name,
       s.origin, s.submitted_at, s.status,
       (SELECT count(*) FROM calendar_change_items i WHERE i.change_id = s.id)::int AS item_count,
       COALESCE((SELECT min(m.step_order) FROM calendar_change_steps m WHERE m.change_id = s.id AND m.status = 'WAITING'), 0)::int AS current_step
FROM scoped s
LEFT JOIN accounts a ON a.id = s.maker_account_id
LEFT JOIN users u ON u.account_id = s.maker_account_id AND u.deleted_at IS NULL
WHERE (@scope::text = 'waiting_me' AND s.is_waiting_me)
   OR (@scope::text = 'mine' AND s.is_mine)
   OR (@scope::text = 'decided' AND s.is_decided)
ORDER BY s.submitted_at DESC, s.id ASC
LIMIT @take_rows OFFSET @skip_rows;

-- name: CountChangeWorklist :one
-- The three counts of the tabs, on the same marks as the list. The count of the chosen scope is the total of the page.
WITH scoped AS (
    SELECT c.id, c.maker_account_id,
           (c.status = 'PENDING' AND (c.maker_account_id IS NULL OR c.maker_account_id <> @account_id::text) AND EXISTS (
                SELECT 1 FROM calendar_change_steps s
                WHERE s.change_id = c.id AND s.status = 'WAITING'
                  AND s.step_order = (SELECT min(m.step_order) FROM calendar_change_steps m WHERE m.change_id = c.id AND m.status = 'WAITING')
                  AND (@is_system::boolean OR s.approver_permission = ANY(@perms::text[])
                       OR (s.escalation_permission = ANY(@perms::text[]) AND s.due_at IS NOT NULL AND s.due_at <= @now::timestamptz))
           )) AS is_waiting_me,
           (c.maker_account_id = @account_id::text) AS is_mine,
           EXISTS (SELECT 1 FROM calendar_change_steps d WHERE d.change_id = c.id AND d.decided_by = @account_id::text) AS is_decided
    FROM calendar_changes c
    JOIN calendars cal ON cal.id = c.calendar_id
    WHERE (@all_companies::boolean OR cal.company_id = ANY(@company_ids::text[]))
)
SELECT (count(*) FILTER (WHERE is_waiting_me))::int AS waiting_me,
       (count(*) FILTER (WHERE is_mine))::int AS mine,
       (count(*) FILTER (WHERE is_decided))::int AS decided
FROM scoped;

-- name: GetChangeDetailHeader :one
SELECT c.id, c.calendar_id, cal.name AS calendar_name, c.status, c.origin, c.reason, c.submitted_at, c.decided_at,
       c.maker_account_id,
       COALESCE(NULLIF(btrim(u.first_name || ' ' || COALESCE(u.last_name, '')), ''), a.email, '')::text AS maker_name,
       c.source_run_id, r.finished_at AS run_finished_at,
       (SELECT count(*) FROM calendar_change_items i WHERE i.change_id = c.id)::int AS item_count
FROM calendar_changes c
JOIN calendars cal ON cal.id = c.calendar_id
LEFT JOIN accounts a ON a.id = c.maker_account_id
LEFT JOIN users u ON u.account_id = c.maker_account_id AND u.deleted_at IS NULL
LEFT JOIN calendar_source_runs r ON r.id = c.source_run_id
WHERE c.id = @id;

-- name: ListChangeStepsDetail :many
SELECT s.step_order, s.approver_permission, s.status, s.due_at, s.decided_by, s.decided_at, s.reason,
       COALESCE(NULLIF(btrim(u.first_name || ' ' || COALESCE(u.last_name, '')), ''), a.email, s.decided_by, '')::text AS decider_name
FROM calendar_change_steps s
LEFT JOIN accounts a ON a.id = s.decided_by
LEFT JOIN users u ON u.account_id = s.decided_by AND u.deleted_at IS NULL
WHERE s.change_id = @change_id
ORDER BY s.step_order ASC;

-- name: ListChangeItemsDetail :many
-- Every item with the day type of the item and the current state of the entry that it names, with the source value.
SELECT i.seq, i.action, i.entry_id, i.entry_date, i.effect, i.work_from, i.work_until, i.name, i.employee_type_ids,
       di.id AS day_type_id, di.code AS day_type_code, di.name AS day_type_name,
       e.entry_date AS e_date, e.effect AS e_effect, e.work_from AS e_work_from, e.work_until AS e_work_until,
       e.name AS e_name, e.status AS e_status, e.origin AS e_origin,
       e.source_date AS e_source_date, e.source_name AS e_source_name, e.source_day_kind AS e_source_day_kind,
       ei.id AS e_day_type_id, ei.code AS e_day_type_code, ei.name AS e_day_type_name
FROM calendar_change_items i
LEFT JOIN reference_list_items di ON di.kind = i.day_type_kind AND di.id = i.day_type_id
LEFT JOIN calendar_entries e ON e.id = i.entry_id
LEFT JOIN reference_list_items ei ON ei.kind = e.day_type_kind AND ei.id = e.day_type_id
WHERE i.change_id = @change_id
ORDER BY i.seq ASC;

-- Entry import (api.md endpoints 20 to 24; BR41, BR43). Each query reads a whole file in one round trip (D09) ----

-- name: HasActiveSourceRun :one
-- True while a source run is QUEUED or RUNNING (BR33): the source CSV execute answers 409 SYNC_RUNNING then.
SELECT EXISTS (SELECT 1 FROM calendar_source_runs WHERE status IN ('QUEUED', 'RUNNING'));

-- name: GetLatestUploadRun :one
-- The CSV run that an import job made for its owner after the import started: a retry after the commit reads the
-- counts from it (BR37, AC89).
SELECT id, rows_fetched, requests_created, skipped_overrides, skipped_past
FROM calendar_source_runs
WHERE kind = 'CSV' AND trigger = 'UPLOAD' AND status = 'SUCCEEDED' AND started_by = @started_by AND started_at >= @since
ORDER BY started_at DESC
LIMIT 1;

-- name: GetAccountEmail :one
-- The name of the actor in the activity log of a job that has no request user.
SELECT email FROM accounts WHERE id = @id;

-- name: ListChangeItemKeys :many
-- The date, the name, and the effect of the items of a request: the job matches them with the rows of its payload
-- when a retry finds a request that an earlier attempt made.
SELECT entry_date, name, effect FROM calendar_change_items WHERE change_id = @change_id ORDER BY seq ASC;

-- name: ListCompaniesByCode :many
-- The companies named by the file. The codes are upper case (companies_code_format_check); the caller sends them in
-- upper case. The access list is applied in the service (ADR 0035).
SELECT id, code FROM companies WHERE code = ANY(@codes::text[]);

-- name: ListActiveCalendarsOfCompanies :many
SELECT id, company_id, name, is_default FROM calendars WHERE active AND company_id = ANY(@company_ids::text[]) ORDER BY company_id ASC, id ASC;

-- name: ListLocationsOfCompanies :many
SELECT id, company_id, code FROM locations WHERE company_id = ANY(@company_ids::text[]) ORDER BY company_id ASC, id ASC;

-- name: ListOpenAssignmentsOfCompanies :many
-- The assignments that still apply on or after `from_date`: the period is unbounded or ends after it. The service
-- picks the one that covers the date of a row (BR12) and counts the locations that a calendar serves.
SELECT location_id, calendar_id, company_id, lower(period)::date AS start_date, upper(period)::date AS end_date
FROM calendar_location_assignments
WHERE company_id = ANY(@company_ids::text[]) AND (upper_inf(period) OR upper(period) > @from_date::date)
ORDER BY location_id ASC, lower(period) ASC;

-- name: ListActiveListItemsByCode :many
-- The active items of one reference list kind that have one of the codes.
SELECT code, id FROM reference_list_items WHERE kind = @kind AND active AND code = ANY(@codes::text[]) ORDER BY code ASC;

-- name: ListActiveLocationZonesOfCompanies :many
-- The time zones of the active locations of the companies (BR8), one row for each company and zone.
SELECT DISTINCT company_id, time_zone FROM locations WHERE active AND company_id = ANY(@company_ids::text[]) ORDER BY company_id ASC, time_zone ASC;

-- name: ListLiveEntryScopesOfCalendars :many
-- One row per live scope of the live entries of the calendars on the dates (BR10, BR43). The service groups the rows.
SELECT e.calendar_id, e.id AS entry_id, e.entry_date, s.scope_key
FROM calendar_entries e
JOIN calendar_entry_scopes s ON s.entry_id = e.id AND s.live
WHERE e.calendar_id = ANY(@calendar_ids::text[]) AND e.status = 'LIVE' AND e.entry_date = ANY(@dates::date[])
ORDER BY e.calendar_id ASC, e.entry_date ASC, e.id ASC, s.scope_key ASC;

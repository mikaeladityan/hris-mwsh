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

-- Attendance queries (docs/modules/attendance/data.md → Queries). Each task adds the queries of its layer.
-- The scope arguments follow ADR 0035: has_all_companies is true for the all-companies key, and company_ids is the
-- access list otherwise. A row outside the scope is not returned, so the service answers one 404 for both cases.

-- ───────────────────────── Geofence (T10) ─────────────────────────

-- name: ListGeofenceLocations :many
-- The active locations in scope with their current version and its zone count. `at` is the instant of the request;
-- "today" is the local date of each location (BR2, BR11).
SELECT l.id AS location_id, l.name AS location_name, l.company_id, c.legal_name AS company_name,
       v.id AS active_version_id, v.valid_from AS active_valid_from,
       (SELECT count(*) FROM attendance_geofence_zones z WHERE z.version_id = v.id)::int AS zone_count
FROM locations l
JOIN companies c ON c.id = l.company_id
-- The EXCLUDE constraint allows one live version per location and date, so this join adds no row.
LEFT JOIN attendance_geofence_versions v
       ON v.location_id = l.id AND v.cancelled_at IS NULL
      AND v.valid_from <= (sqlc.arg(at)::timestamptz AT TIME ZONE l.time_zone)::date
      AND (v.valid_until IS NULL OR v.valid_until > (sqlc.arg(at)::timestamptz AT TIME ZONE l.time_zone)::date)
WHERE l.active
  AND (sqlc.arg(has_all_companies)::bool OR l.company_id = ANY(sqlc.arg(company_ids)::text[]))
  AND (sqlc.narg(company_id)::text IS NULL OR l.company_id = sqlc.narg(company_id)::text)
ORDER BY c.legal_name, l.name, l.id
LIMIT sqlc.arg(take) OFFSET sqlc.arg(skip);

-- name: CountGeofenceLocations :one
SELECT count(*)::int
FROM locations l
WHERE l.active
  AND (sqlc.arg(has_all_companies)::bool OR l.company_id = ANY(sqlc.arg(company_ids)::text[]))
  AND (sqlc.narg(company_id)::text IS NULL OR l.company_id = sqlc.narg(company_id)::text);

-- name: GetLocationInScope :one
SELECT l.id, l.name, l.time_zone, l.company_id
FROM locations l
WHERE l.id = sqlc.arg(id)
  AND (sqlc.arg(has_all_companies)::bool OR l.company_id = ANY(sqlc.arg(company_ids)::text[]));

-- name: LockLocation :one
-- Flow.md → Locks step 8: one writer per location while a version is created.
SELECT id FROM locations WHERE id = $1 FOR UPDATE;

-- name: ListGeofenceVersions :many
-- The versions of one location, newest first, with the in-use flag (a punch names the version). A version id narrows the
-- list to one row.
SELECT v.id, v.location_id, v.valid_from, v.valid_until, v.row_version, v.cancelled_at, v.created_at,
       EXISTS (SELECT 1 FROM attendance_punches p WHERE p.geofence_version_id = v.id) AS in_use
FROM attendance_geofence_versions v
WHERE v.location_id = sqlc.arg(location_id)
  AND (sqlc.narg(version_id)::text IS NULL OR v.id = sqlc.narg(version_id)::text)
ORDER BY v.valid_from DESC, v.created_at DESC, v.id;

-- name: ListGeofenceZones :many
SELECT z.id, z.version_id, z.name, z.latitude::float8 AS latitude, z.longitude::float8 AS longitude, z.radius_m
FROM attendance_geofence_zones z
WHERE z.version_id = ANY(sqlc.arg(version_ids)::text[])
ORDER BY z.version_id, z.name, z.id;

-- name: EndOpenGeofenceVersion :execrows
-- A new version ends the open live version of the location that began before it, at the new start date (BR11).
UPDATE attendance_geofence_versions
SET valid_until = sqlc.arg(valid_until)::date, row_version = row_version + 1, updated_at = now()
WHERE location_id = sqlc.arg(location_id) AND cancelled_at IS NULL AND valid_until IS NULL
  AND valid_from < sqlc.arg(valid_until)::date;

-- name: InsertGeofenceVersion :one
INSERT INTO attendance_geofence_versions (location_id, valid_from, created_by_account_id, updated_at)
VALUES (sqlc.arg(location_id), sqlc.arg(valid_from)::date, sqlc.arg(actor_account_id), now())
RETURNING id;

-- name: InsertGeofenceZone :exec
-- The point is bound as float8 and stored as NUMERIC(9,6): the database rounds it to 6 decimals.
INSERT INTO attendance_geofence_zones (version_id, name, latitude, longitude, radius_m)
VALUES (sqlc.arg(version_id), sqlc.arg(name), sqlc.arg(latitude)::float8, sqlc.arg(longitude)::float8, sqlc.arg(radius_m));

-- name: GetGeofenceVersionForUpdate :one
SELECT id, location_id, valid_from, valid_until, row_version, cancelled_at
FROM attendance_geofence_versions
WHERE id = sqlc.arg(id) AND location_id = sqlc.arg(location_id)
FOR UPDATE;

-- name: GeofenceVersionInUse :one
SELECT EXISTS (SELECT 1 FROM attendance_punches WHERE geofence_version_id = $1) AS in_use;

-- name: CancelGeofenceVersion :execrows
UPDATE attendance_geofence_versions
SET cancelled_at = now(), cancelled_by_account_id = sqlc.arg(actor_account_id), row_version = row_version + 1, updated_at = now()
WHERE id = sqlc.arg(id) AND row_version = sqlc.arg(row_version) AND cancelled_at IS NULL;

-- name: ReopenGeofencePredecessor :execrows
-- A cancelled upcoming version gives its dates back: the live version that ended at its start date takes the
-- cancelled version's own end (open, or the start of the next version).
UPDATE attendance_geofence_versions
SET valid_until = sqlc.narg(new_valid_until)::date, row_version = row_version + 1, updated_at = now()
WHERE location_id = sqlc.arg(location_id) AND cancelled_at IS NULL
  AND valid_until = sqlc.arg(cancelled_valid_from)::date AND id <> sqlc.arg(cancelled_id);

-- name: ActiveGeofenceVersionAt :one
-- BR11: the one live version of the location on a local date. The end date is exclusive.
SELECT id FROM attendance_geofence_versions
WHERE location_id = sqlc.arg(location_id) AND cancelled_at IS NULL
  AND valid_from <= sqlc.arg(on_date)::date AND (valid_until IS NULL OR valid_until > sqlc.arg(on_date)::date);

-- name: ActiveGeofenceExceptionAt :one
-- BR11, AC13: the live exception of the employee on a local date. The end date is exclusive.
SELECT id FROM attendance_geofence_exceptions
WHERE employee_id = sqlc.arg(employee_id) AND cancelled_at IS NULL
  AND valid_from <= sqlc.arg(on_date)::date AND valid_until > sqlc.arg(on_date)::date;

-- name: GetEmployeeInScope :one
SELECT e.id, e.company_id
FROM employees e
WHERE e.id = sqlc.arg(id)
  AND (sqlc.arg(has_all_companies)::bool OR e.company_id = ANY(sqlc.arg(company_ids)::text[]));

-- name: InsertGeofenceException :one
INSERT INTO attendance_geofence_exceptions (employee_id, valid_from, valid_until, reason, created_by_account_id, updated_at)
VALUES (sqlc.arg(employee_id), sqlc.arg(valid_from)::date, sqlc.arg(valid_until)::date, sqlc.arg(reason), sqlc.arg(actor_account_id), now())
RETURNING id;

-- name: ListGeofenceExceptions :many
-- The exceptions in scope. The status follows `today`. An id, an employee, or a status narrows the list.
WITH rows AS (
    SELECT x.id, x.employee_id, e.company_id, e.employee_number, e.full_name AS employee_name, x.mode, x.valid_from,
           x.valid_until, x.reason, x.created_by_account_id, cb.full_name AS created_by_name, x.cancelled_at, x.cancel_reason,
           x.created_at,
           (CASE WHEN x.cancelled_at IS NOT NULL THEN 'CANCELLED'
                 WHEN x.valid_from > sqlc.arg(today)::date THEN 'UPCOMING'
                 WHEN x.valid_until <= sqlc.arg(today)::date THEN 'ENDED'
                 ELSE 'ACTIVE' END)::text AS status
    FROM attendance_geofence_exceptions x
    JOIN employees e ON e.id = x.employee_id
    LEFT JOIN employees cb ON cb.account_id = x.created_by_account_id
    WHERE (sqlc.arg(has_all_companies)::bool OR e.company_id = ANY(sqlc.arg(company_ids)::text[]))
      AND (sqlc.narg(id)::text IS NULL OR x.id = sqlc.narg(id)::text)
      AND (sqlc.narg(employee_id)::text IS NULL OR x.employee_id = sqlc.narg(employee_id)::text)
)
SELECT id, employee_id, company_id, employee_number, employee_name, mode, valid_from, valid_until, reason,
       created_by_account_id, created_by_name, cancelled_at, cancel_reason, status
FROM rows
WHERE (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
ORDER BY valid_from DESC, created_at DESC, id
LIMIT sqlc.arg(take) OFFSET sqlc.arg(skip);

-- name: CountGeofenceExceptions :one
WITH rows AS (
    SELECT x.employee_id,
           (CASE WHEN x.cancelled_at IS NOT NULL THEN 'CANCELLED'
                 WHEN x.valid_from > sqlc.arg(today)::date THEN 'UPCOMING'
                 WHEN x.valid_until <= sqlc.arg(today)::date THEN 'ENDED'
                 ELSE 'ACTIVE' END)::text AS status
    FROM attendance_geofence_exceptions x
    JOIN employees e ON e.id = x.employee_id
    WHERE (sqlc.arg(has_all_companies)::bool OR e.company_id = ANY(sqlc.arg(company_ids)::text[]))
      AND (sqlc.narg(employee_id)::text IS NULL OR x.employee_id = sqlc.narg(employee_id)::text)
)
SELECT count(*)::int FROM rows WHERE (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text);

-- name: LockGeofenceException :one
SELECT id, cancelled_at FROM attendance_geofence_exceptions WHERE id = $1 FOR UPDATE;

-- name: CancelGeofenceException :execrows
UPDATE attendance_geofence_exceptions
SET cancelled_at = now(), cancelled_by_account_id = sqlc.arg(actor_account_id), cancel_reason = sqlc.arg(cancel_reason), updated_at = now()
WHERE id = sqlc.arg(id) AND cancelled_at IS NULL;

-- ───────────────────────── Punches (T12) ─────────────────────────

-- name: GetEmployeeOfAccount :one
-- BR35: the employee comes from the token account, never from the request.
SELECT id, company_id, status::text AS status FROM employees WHERE account_id = $1;

-- name: GetPunchByKey :one
SELECT id, record_id, request_hash FROM attendance_punches
WHERE employee_id = sqlc.arg(employee_id) AND idempotency_key = sqlc.arg(idempotency_key)::text::uuid;

-- name: GetPunchView :one
-- The stored result of a punch, for the answer and for a replay.
SELECT p.id AS punch_id, p.record_id, p.kind::text AS kind, r.occurrence_no, p.server_at, r.work_mode::text AS work_mode,
       r.time_zone, p.zone_result::text AS zone_result, r.daily_status::text AS daily_status, r.late_minutes, r.early_leave_minutes
FROM attendance_punches p
JOIN attendance_records r ON r.id = p.record_id
WHERE p.id = $1;

-- name: ListRecordsOfDates :many
-- The records of the employee on the dates, with the time of the Clock In (period pick and ALREADY_CLOCKED_IN) and the
-- planned window, and the id of the overtime order that a day-off record belongs to (amendment A7).
SELECT r.id, r.work_date, r.occurrence_no, r.close_reason, r.planned_start_at, r.planned_end_at, r.overtime_order_id,
       (SELECT p.server_at FROM attendance_punches p WHERE p.record_id = r.id AND p.kind = 'CLOCK_IN') AS clock_in_at
FROM attendance_records r
WHERE r.employee_id = sqlc.arg(employee_id) AND r.work_date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(until_date)::date;

-- name: ListPairsWithAttendance :many
-- BR24, AC32: the pairs of the batch that have a punch or a correction. One statement for the whole batch.
SELECT DISTINCT r.employee_id, r.work_date
FROM unnest(sqlc.arg(employee_ids)::text[]) WITH ORDINALITY AS e(employee_id, n)
JOIN unnest(sqlc.arg(work_dates)::date[]) WITH ORDINALITY AS d(work_date, n) ON d.n = e.n
JOIN attendance_records r ON r.employee_id = e.employee_id AND r.work_date = d.work_date
WHERE EXISTS (SELECT 1 FROM attendance_punches p WHERE p.record_id = r.id)
   OR EXISTS (SELECT 1 FROM attendance_corrections c WHERE c.record_id = r.id);

-- name: ListEffectiveIntervals :many
-- Delta time off §2: the effective Clock In and Clock Out of every record that can sit under a pair. A record is one pair, and a
-- Clock In can fall on the day after its work date, so each pair reads the work dates one day either side. The caller keeps
-- the records whose Clock In falls on the pair date. One statement for the whole batch.
SELECT DISTINCT r.id, r.employee_id, r.work_date, r.occurrence_no, r.time_zone, r.effective_in_at, r.effective_out_at
FROM unnest(sqlc.arg(employee_ids)::text[]) WITH ORDINALITY AS e(employee_id, n)
JOIN unnest(sqlc.arg(work_dates)::date[]) WITH ORDINALITY AS d(work_date, n) ON d.n = e.n
JOIN attendance_records r ON r.employee_id = e.employee_id AND r.work_date BETWEEN d.work_date - 1 AND d.work_date + 1
WHERE r.effective_in_at IS NOT NULL
ORDER BY r.effective_in_at, r.occurrence_no, r.id;

-- name: ListRecordIDsOfPairs :many
-- The rejudge job: the records of a batch of employee and work date pairs. One statement for the whole batch.
SELECT r.id
FROM unnest(sqlc.arg(employee_ids)::text[]) WITH ORDINALITY AS e(employee_id, n)
JOIN unnest(sqlc.arg(work_dates)::date[]) WITH ORDINALITY AS d(work_date, n) ON d.n = e.n
JOIN attendance_records r ON r.employee_id = e.employee_id AND r.work_date = d.work_date
GROUP BY r.id, r.work_date, r.occurrence_no
ORDER BY r.work_date, r.occurrence_no, r.id;

-- name: ListPeriodsOfPairs :many
-- The stored planned window (the snapshot of the first punch, BR5) of every record of a batch of employee and work date pairs.
-- The half day cut reads the length of each period from it. One statement for the whole batch.
SELECT r.employee_id, r.work_date, r.occurrence_no, r.planned_start_at, r.planned_end_at
FROM unnest(sqlc.arg(employee_ids)::text[]) WITH ORDINALITY AS e(employee_id, n)
JOIN unnest(sqlc.arg(work_dates)::date[]) WITH ORDINALITY AS d(work_date, n) ON d.n = e.n
JOIN attendance_records r ON r.employee_id = e.employee_id AND r.work_date = d.work_date
ORDER BY r.employee_id, r.work_date, r.occurrence_no;

-- name: InsertRecordIfAbsent :one
-- Flow.md → Locks step 2: the unique key gives one record to parallel Clock In requests (BR4, D03). No row back means that
-- another request made it first.
INSERT INTO attendance_records (employee_id, work_date, occurrence_no, location_id, work_mode, wfa_area_id, time_zone, planned_start_at,
    planned_end_at, latest_start_at, required_minutes, planned_break_minutes, assignment_id, pattern_version_id, roster_entry_id,
    overtime_order_id, updated_at)
VALUES (sqlc.arg(employee_id), sqlc.arg(work_date)::date, sqlc.arg(occurrence_no), sqlc.arg(location_id), sqlc.arg(work_mode)::attendance_work_mode,
    sqlc.narg(wfa_area_id), sqlc.arg(time_zone), sqlc.arg(planned_start_at), sqlc.arg(planned_end_at), sqlc.narg(latest_start_at),
    sqlc.narg(required_minutes), sqlc.narg(planned_break_minutes), sqlc.narg(assignment_id), sqlc.narg(pattern_version_id),
    sqlc.narg(roster_entry_id), sqlc.narg(overtime_order_id), now())
ON CONFLICT (employee_id, work_date, occurrence_no) DO NOTHING
RETURNING id;

-- name: GetRecordForUpdate :one
SELECT id, location_id, work_mode::text AS work_mode, time_zone, work_date, planned_start_at, planned_end_at, latest_start_at, required_minutes,
       assignment_id, pattern_version_id, roster_entry_id,
       EXISTS (SELECT 1 FROM attendance_punches p WHERE p.record_id = attendance_records.id AND p.kind = 'CLOCK_IN') AS has_clock_in
FROM attendance_records
WHERE attendance_records.employee_id = sqlc.arg(employee_id) AND attendance_records.work_date = sqlc.arg(work_date)::date
  AND attendance_records.occurrence_no = sqlc.arg(occurrence_no)
FOR UPDATE OF attendance_records;

-- name: LockOpenRecords :many
-- Flow.md → Locks step 3: every open record of the employee, in a fixed order, so two writers never lock in two orders.
SELECT id FROM attendance_records
WHERE employee_id = $1 AND effective_in_at IS NOT NULL AND effective_out_at IS NULL AND close_reason IS NULL
ORDER BY work_date, occurrence_no
FOR UPDATE;

-- name: CloseOpenRecords :execrows
-- A9, BR15: the Clock In of another occurrence closes every other open record with no out time.
UPDATE attendance_records
SET close_reason = 'MISSING_CLOCK_OUT', daily_status = 'MISSING_CLOCK_OUT', row_version = row_version + 1, updated_at = now()
WHERE employee_id = sqlc.arg(employee_id) AND effective_in_at IS NOT NULL AND effective_out_at IS NULL AND close_reason IS NULL
  AND id <> sqlc.arg(keep_id);

-- name: InsertPunch :one
INSERT INTO attendance_punches (record_id, employee_id, kind, server_at, accuracy_m, zone_result, distance_m, geofence_version_id, assignment_id,
    pattern_version_id, roster_entry_id, flags, note, photo_sha256, ip, user_agent, device_id, idempotency_key, request_hash)
VALUES (sqlc.arg(record_id), sqlc.arg(employee_id), sqlc.arg(kind)::attendance_punch_kind, sqlc.arg(server_at), sqlc.narg(accuracy_m)::float8,
    sqlc.arg(zone_result)::attendance_zone_result, sqlc.narg(distance_m)::int, sqlc.narg(geofence_version_id), sqlc.narg(assignment_id),
    sqlc.narg(pattern_version_id), sqlc.narg(roster_entry_id), sqlc.arg(flags)::text[], sqlc.narg(note), sqlc.narg(photo_sha256),
    sqlc.narg(ip)::text::inet, sqlc.narg(user_agent), sqlc.narg(device_id), sqlc.arg(idempotency_key)::text::uuid, sqlc.arg(request_hash))
RETURNING id;

-- name: InsertPunchEvidence :exec
INSERT INTO attendance_punch_evidence (punch_id, selfie_key, latitude, longitude, position_at)
VALUES (sqlc.arg(punch_id), sqlc.arg(selfie_key), sqlc.arg(latitude)::float8, sqlc.arg(longitude)::float8, sqlc.arg(position_at));

-- name: InsertDeviceIfNew :one
-- BR38: no row back means that the account has used the device before.
INSERT INTO attendance_devices (account_id, device_hash, user_agent)
VALUES (sqlc.arg(account_id), sqlc.arg(device_hash), sqlc.narg(user_agent))
ON CONFLICT (account_id, device_hash) DO NOTHING
RETURNING id;

-- name: TouchDevice :one
UPDATE attendance_devices SET last_seen_at = GREATEST(last_seen_at, now()), user_agent = sqlc.narg(user_agent)
WHERE account_id = sqlc.arg(account_id) AND device_hash = sqlc.arg(device_hash)
RETURNING id;

-- name: CountAccountsOfDevice :one
SELECT count(DISTINCT account_id)::int FROM attendance_devices WHERE device_hash = $1;

-- name: FindPhotoChecksumOwners :one
-- BR37: a punch of any account with the same checksum.
SELECT count(*)::int FROM attendance_punches WHERE photo_sha256 = $1;

-- name: LastPunchPoint :one
-- BR32: the last stored point and time of the employee.
SELECT e.latitude::float8 AS latitude, e.longitude::float8 AS longitude, p.server_at
FROM attendance_punches p
JOIN attendance_punch_evidence e ON e.punch_id = p.id
WHERE p.employee_id = $1
ORDER BY p.server_at DESC
LIMIT 1;

-- name: SetClockIn :exec
UPDATE attendance_records
SET effective_in_at = sqlc.arg(effective_in_at), daily_status = 'IN_PROGRESS', late_minutes = sqlc.arg(late_minutes),
    row_version = row_version + 1, updated_at = now()
WHERE id = sqlc.arg(id);

-- name: ListRecordsAwaitingClockOut :many
-- The records of the employee with a Clock In and no Clock Out, oldest first. A closed one is part of the list.
SELECT id, work_date, occurrence_no, close_reason, effective_in_at, location_id, work_mode::text AS work_mode, time_zone,
       planned_start_at, planned_end_at, latest_start_at, required_minutes, assignment_id, pattern_version_id, roster_entry_id
FROM attendance_records
WHERE employee_id = $1 AND effective_in_at IS NOT NULL AND effective_out_at IS NULL
ORDER BY work_date, occurrence_no;

-- name: SetClockOut :execrows
-- Flow.md → Locks step 4: the atomic update. Zero rows mean that the record closed meanwhile (AC83).
UPDATE attendance_records
SET effective_out_at = sqlc.arg(effective_out_at), daily_status = 'COMPLETE', early_leave_minutes = sqlc.arg(early_leave_minutes),
    worked_minutes = GREATEST(0, (extract(epoch FROM (sqlc.arg(effective_out_at)::timestamptz - effective_in_at)) / 60)::int - break_minutes),
    row_version = row_version + 1, updated_at = now()
WHERE id = sqlc.arg(id) AND effective_in_at IS NOT NULL AND effective_out_at IS NULL AND close_reason IS NULL
  AND sqlc.arg(effective_out_at)::timestamptz > effective_in_at;

-- name: InsertAttempt :exec
-- BR41: a refused punch. It holds no selfie and no GPS.
INSERT INTO attendance_attempts (employee_id, reason, flag, ip, device_hash, work_date)
VALUES (sqlc.arg(employee_id), sqlc.arg(reason)::attendance_attempt_reason, sqlc.narg(flag), sqlc.narg(ip)::text::inet, sqlc.narg(device_hash), sqlc.narg(work_date)::date);

-- ───────────────────────── Breaks, today, history, own evidence (T13) ─────────────────────────

-- name: GetOpenRecordForBreak :one
-- The record that a break belongs to: a Clock In, no Clock Out, and not closed by a later Clock In.
SELECT id, planned_break_minutes FROM attendance_records
WHERE employee_id = $1 AND effective_in_at IS NOT NULL AND effective_out_at IS NULL AND close_reason IS NULL
ORDER BY work_date DESC, occurrence_no DESC
LIMIT 1
FOR UPDATE;

-- name: InsertBreak :one
-- Flow.md → Locks step 4 and BR14: the partial unique index allows one open break for each record.
INSERT INTO attendance_breaks (record_id, start_punch_id, effective_start_at, updated_at)
VALUES (sqlc.arg(record_id), sqlc.arg(start_punch_id), sqlc.arg(effective_start_at), now())
RETURNING id;

-- name: CloseOpenBreak :one
-- The atomic End Break of one break that GetOpenBreakForUpdate locked: no row back means that it is not open or starts later.
UPDATE attendance_breaks
SET end_punch_id = sqlc.arg(end_punch_id), effective_end_at = sqlc.arg(effective_end_at), updated_at = now()
WHERE id = sqlc.arg(id) AND effective_end_at IS NULL
  AND sqlc.arg(effective_end_at)::timestamptz > effective_start_at
RETURNING id, record_id;

-- name: SumBreakMinutes :one
-- The total of the closed breaks of a record, in whole minutes (BR14).
SELECT COALESCE(sum(floor(extract(epoch FROM (effective_end_at - effective_start_at)) / 60)), 0)::int
FROM attendance_breaks WHERE record_id = $1 AND effective_end_at IS NOT NULL;

-- name: SetRecordBreakMinutes :exec
UPDATE attendance_records SET break_minutes = sqlc.arg(break_minutes), row_version = row_version + 1, updated_at = now() WHERE id = sqlc.arg(id);

-- name: GetOpenBreakForUpdate :one
-- The latest open break of the employee, with its break row and its record row locked. The break may sit in a record that a
-- later Clock In closed, so an employee can hold one open break in each of several records: only the latest one ends.
SELECT b.id, b.record_id FROM attendance_breaks b
JOIN attendance_records r ON r.id = b.record_id
WHERE r.employee_id = $1 AND b.effective_end_at IS NULL
ORDER BY b.effective_start_at DESC, b.id DESC
LIMIT 1
FOR UPDATE OF r, b;

-- name: GetBreakIDOfPunch :one
SELECT id FROM attendance_breaks WHERE start_punch_id = $1 OR end_punch_id = $1;

-- name: GetRecordBreakAllowance :one
SELECT planned_break_minutes, break_minutes FROM attendance_records WHERE id = $1;

-- name: GetLocationName :one
SELECT name FROM locations WHERE id = $1;

-- name: GetOpenBreak :one
SELECT b.id, b.effective_start_at FROM attendance_breaks b WHERE b.record_id = $1 AND b.effective_end_at IS NULL;

-- name: ListRecordsOfEmployeeOnDate :many
-- The records of one local date of an employee, with the punch ids and the planned break allowance.
SELECT r.id, r.occurrence_no, r.planned_start_at, r.planned_end_at, r.planned_break_minutes, r.daily_status::text AS daily_status,
       r.effective_in_at, r.effective_out_at, r.close_reason, r.late_minutes, r.early_leave_minutes, r.break_minutes, r.work_mode::text AS work_mode,
       r.time_zone
FROM attendance_records r
WHERE r.employee_id = sqlc.arg(employee_id) AND r.work_date = sqlc.arg(work_date)::date
ORDER BY r.occurrence_no;

-- name: LastZoneResultOfEmployeeOnDate :one
-- The zone result of the last Clock In or Clock Out of an employee inside one local date: the zone line of the card.
-- The date is the local date of the punch time, not the work date of its record: a night shift Clock Out after midnight
-- belongs to the next local date (AC20). The caller gives the start of the date and the start of the next date.
SELECT p.zone_result::text AS zone_result
FROM attendance_punches p
WHERE p.employee_id = sqlc.arg(employee_id) AND p.kind IN ('CLOCK_IN', 'CLOCK_OUT')
  AND p.server_at >= sqlc.arg(from_at)::timestamptz AND p.server_at < sqlc.arg(until_at)::timestamptz
ORDER BY p.server_at DESC, p.created_at DESC, p.id DESC
LIMIT 1;

-- name: ListMyHistory :many
-- Own records of one month, oldest date first. The original times are the punches (BR21).
SELECT r.id, r.work_date, r.occurrence_no, r.planned_start_at, r.planned_end_at, r.planned_break_minutes, r.daily_status::text AS daily_status,
       r.effective_in_at, r.effective_out_at, r.close_reason, r.late_minutes, r.early_leave_minutes, r.break_minutes, r.time_zone,
       pin.id AS clock_in_punch_id, pin.server_at AS original_in_at, pin.note AS note,
       pout.id AS clock_out_punch_id, pout.server_at AS original_out_at
FROM attendance_records r
LEFT JOIN attendance_punches pin ON pin.record_id = r.id AND pin.kind = 'CLOCK_IN'
LEFT JOIN attendance_punches pout ON pout.record_id = r.id AND pout.kind = 'CLOCK_OUT'
WHERE r.employee_id = sqlc.arg(employee_id) AND r.work_date >= sqlc.arg(from_date)::date AND r.work_date < sqlc.arg(until_date)::date
ORDER BY r.work_date, r.occurrence_no;

-- ───────────────────────── HR reads: records, evidence, anomalies, lookups (T15) ─────────────────────────
-- Scope (ADR 0035, S05, S09): a row is visible when the caller holds the all-companies key, or the company of the employee is
-- on the access list, or the employee is in the manager chain of the caller (team_ids). An invisible row is not returned,
-- so the service answers one 404 for a missing id and an invisible id.

-- name: ListTeamEmployeeIDs :many
-- The employees below the manager, any depth, by the live assignments of the date (the manager chain, BR35). UNION stops a cycle.
WITH RECURSIVE team(id) AS (
    SELECT ea.employee_id FROM employee_assignments ea
    WHERE ea.manager_id = sqlc.arg(manager_id)::text AND ea.cancelled_at IS NULL AND ea.period @> sqlc.arg(on_date)::date
    UNION
    SELECT ea.employee_id FROM employee_assignments ea JOIN team t ON ea.manager_id = t.id
    WHERE ea.cancelled_at IS NULL AND ea.period @> sqlc.arg(on_date)::date
)
SELECT id::text FROM team;

-- name: ListRecords :many
SELECT r.id, r.employee_id, e.employee_number, e.full_name AS employee_name, r.work_date, r.occurrence_no, r.work_mode::text AS work_mode,
       r.location_id, l.name AS location_name, r.time_zone, r.daily_status::text AS daily_status, r.effective_in_at, r.effective_out_at,
       r.late_minutes, r.early_leave_minutes, r.break_minutes,
       COALESCE((SELECT array_agg(a.kind::text ORDER BY a.kind) FROM attendance_anomalies a WHERE a.record_id = r.id AND a.resolved_at IS NULL), '{}')::text[] AS anomalies
FROM attendance_records r
JOIN employees e ON e.id = r.employee_id
JOIN locations l ON l.id = r.location_id
WHERE (sqlc.arg(has_all_companies)::bool OR e.company_id = ANY(sqlc.arg(company_ids)::text[]) OR e.id = ANY(sqlc.arg(team_ids)::text[]))
  AND r.work_date >= sqlc.arg(from_date)::date AND r.work_date < sqlc.arg(until_date)::date
  AND (sqlc.narg(employee_id)::text IS NULL OR r.employee_id = sqlc.narg(employee_id)::text)
  AND (sqlc.narg(work_mode)::text IS NULL OR r.work_mode::text = sqlc.narg(work_mode)::text)
  AND (sqlc.narg(location_id)::text IS NULL OR r.location_id = sqlc.narg(location_id)::text)
  AND (sqlc.narg(division_id)::text IS NULL OR EXISTS (
        SELECT 1 FROM employee_assignments ea WHERE ea.employee_id = r.employee_id AND ea.cancelled_at IS NULL
          AND ea.period @> r.work_date AND ea.division_id = sqlc.narg(division_id)::text))
ORDER BY
  (CASE WHEN sqlc.arg(sort_by)::text = 'work_date' AND sqlc.arg(sort_order)::text = 'asc' THEN r.work_date END) ASC,
  (CASE WHEN sqlc.arg(sort_by)::text = 'work_date' AND sqlc.arg(sort_order)::text = 'desc' THEN r.work_date END) DESC,
  (CASE WHEN sqlc.arg(sort_by)::text = 'employee_number' AND sqlc.arg(sort_order)::text = 'asc' THEN e.employee_number END) ASC,
  (CASE WHEN sqlc.arg(sort_by)::text = 'employee_number' AND sqlc.arg(sort_order)::text = 'desc' THEN e.employee_number END) DESC,
  r.work_date DESC, r.occurrence_no, r.id
LIMIT sqlc.arg(take) OFFSET sqlc.arg(skip);

-- name: CountRecords :one
SELECT count(*)::int
FROM attendance_records r
JOIN employees e ON e.id = r.employee_id
WHERE (sqlc.arg(has_all_companies)::bool OR e.company_id = ANY(sqlc.arg(company_ids)::text[]) OR e.id = ANY(sqlc.arg(team_ids)::text[]))
  AND r.work_date >= sqlc.arg(from_date)::date AND r.work_date < sqlc.arg(until_date)::date
  AND (sqlc.narg(employee_id)::text IS NULL OR r.employee_id = sqlc.narg(employee_id)::text)
  AND (sqlc.narg(work_mode)::text IS NULL OR r.work_mode::text = sqlc.narg(work_mode)::text)
  AND (sqlc.narg(location_id)::text IS NULL OR r.location_id = sqlc.narg(location_id)::text)
  AND (sqlc.narg(division_id)::text IS NULL OR EXISTS (
        SELECT 1 FROM employee_assignments ea WHERE ea.employee_id = r.employee_id AND ea.cancelled_at IS NULL
          AND ea.period @> r.work_date AND ea.division_id = sqlc.narg(division_id)::text));

-- name: GetDivisionName :one
-- The division of the data pull, for the title of the print (BR29).
SELECT name FROM divisions WHERE id = $1 AND deleted_at IS NULL;

-- name: GetRecordInScope :one
SELECT r.id, r.employee_id, e.company_id, e.employee_number, e.full_name AS employee_name, r.work_date, r.occurrence_no, r.work_mode::text AS work_mode,
       w.name AS wfa_area_name, r.location_id, l.name AS location_name, r.time_zone, r.planned_start_at, r.planned_end_at,
       r.daily_status::text AS daily_status, r.close_reason, r.effective_in_at, r.effective_out_at, r.late_minutes, r.early_leave_minutes,
       r.break_minutes, r.row_version
FROM attendance_records r
JOIN employees e ON e.id = r.employee_id
JOIN locations l ON l.id = r.location_id
LEFT JOIN reference_list_items w ON w.id = r.wfa_area_id
WHERE r.id = sqlc.arg(id)
  AND (sqlc.arg(has_all_companies)::bool OR e.company_id = ANY(sqlc.arg(company_ids)::text[]) OR e.id = ANY(sqlc.arg(team_ids)::text[]));

-- name: ListPunchesOfRecord :many
SELECT p.id, p.kind::text AS kind, p.server_at, p.zone_result::text AS zone_result, COALESCE(p.accuracy_m, -1)::float8 AS accuracy_m, p.distance_m, p.flags, p.note,
       (EXISTS (SELECT 1 FROM attendance_punch_evidence ev WHERE ev.punch_id = p.id)) AS evidence_available
FROM attendance_punches p WHERE p.record_id = $1 ORDER BY p.server_at, p.created_at, p.id;

-- name: ListBreaksOfRecord :many
SELECT id, start_punch_id, end_punch_id, effective_start_at, effective_end_at FROM attendance_breaks WHERE record_id = $1 ORDER BY effective_start_at, id;

-- name: ListCorrectionsOfRecord :many
SELECT c.id, c.target::text AS target, c.break_id, c.value_before, c.value_after, c.reason, c.actor_account_id, ae.full_name AS actor_name,
       c.source::text AS source, c.request_id, COALESCE(c.request_kind::text, '')::text AS request_kind, c.created_at
FROM attendance_corrections c
LEFT JOIN employees ae ON ae.account_id = c.actor_account_id
WHERE c.record_id = $1 ORDER BY c.created_at, c.id;

-- name: ListAnomaliesOfRecord :many
SELECT id, kind::text AS kind, since, resolved_at FROM attendance_anomalies WHERE record_id = $1 ORDER BY since, id;

-- name: CountAttemptsOnDate :one
-- BR41: the refused attempts of the employee for the work date. An attempt keeps the work date of its occurrence (Q3); a row
-- with no work date falls back to the local date of the attempt in the zone of the record.
SELECT count(*)::int FROM attendance_attempts
WHERE employee_id = sqlc.arg(employee_id)
  AND COALESCE(work_date, (created_at AT TIME ZONE sqlc.arg(time_zone)::text)::date) = sqlc.arg(work_date)::date;

-- name: ListEvidenceOfRecord :many
SELECT p.id, p.kind::text AS kind, p.evidence_removed_at, ev.selfie_key, COALESCE(ev.latitude, 0)::float8 AS latitude,
       COALESCE(ev.longitude, 0)::float8 AS longitude, ev.position_at
FROM attendance_punches p
LEFT JOIN attendance_punch_evidence ev ON ev.punch_id = p.id
WHERE p.record_id = $1 AND p.kind IN ('CLOCK_IN', 'CLOCK_OUT')
ORDER BY p.server_at, p.id;

-- name: ListAnomalies :many
SELECT a.id, a.record_id, r.employee_id, e.employee_number, e.full_name AS employee_name, r.work_date, r.time_zone, a.kind::text AS kind, a.since,
       r.late_minutes, r.early_leave_minutes, r.break_minutes, r.planned_break_minutes,
       (SELECT count(*) FROM attendance_attempts t WHERE t.employee_id = r.employee_id AND COALESCE(t.work_date, (t.created_at AT TIME ZONE r.time_zone)::date) = r.work_date)::int AS refused_attempts
FROM attendance_anomalies a
JOIN attendance_records r ON r.id = a.record_id
JOIN employees e ON e.id = r.employee_id
WHERE a.resolved_at IS NULL
  AND (sqlc.arg(has_all_companies)::bool OR e.company_id = ANY(sqlc.arg(company_ids)::text[]) OR e.id = ANY(sqlc.arg(team_ids)::text[]))
  AND (sqlc.narg(kind)::text IS NULL OR a.kind::text = sqlc.narg(kind)::text)
  AND (sqlc.narg(from_date)::date IS NULL OR r.work_date >= sqlc.narg(from_date)::date)
  AND (sqlc.narg(until_date)::date IS NULL OR r.work_date <= sqlc.narg(until_date)::date)
  AND (sqlc.narg(division_id)::text IS NULL OR EXISTS (
        SELECT 1 FROM employee_assignments ea WHERE ea.employee_id = r.employee_id AND ea.cancelled_at IS NULL
          AND ea.period @> r.work_date AND ea.division_id = sqlc.narg(division_id)::text))
ORDER BY a.since DESC, a.id
LIMIT sqlc.arg(take) OFFSET sqlc.arg(skip);

-- name: CountAnomalies :one
SELECT count(*)::int
FROM attendance_anomalies a
JOIN attendance_records r ON r.id = a.record_id
JOIN employees e ON e.id = r.employee_id
WHERE a.resolved_at IS NULL
  AND (sqlc.arg(has_all_companies)::bool OR e.company_id = ANY(sqlc.arg(company_ids)::text[]) OR e.id = ANY(sqlc.arg(team_ids)::text[]))
  AND (sqlc.narg(kind)::text IS NULL OR a.kind::text = sqlc.narg(kind)::text)
  AND (sqlc.narg(from_date)::date IS NULL OR r.work_date >= sqlc.narg(from_date)::date)
  AND (sqlc.narg(until_date)::date IS NULL OR r.work_date <= sqlc.narg(until_date)::date)
  AND (sqlc.narg(division_id)::text IS NULL OR EXISTS (
        SELECT 1 FROM employee_assignments ea WHERE ea.employee_id = r.employee_id AND ea.cancelled_at IS NULL
          AND ea.period @> r.work_date AND ea.division_id = sqlc.narg(division_id)::text));

-- name: LookupEmployees :many
-- The picker: id, number, and name only, inside the scope (api.md). The search pattern is escaped by the caller.
SELECT e.id, e.employee_number, e.full_name FROM employees e
WHERE e.status <> 'CANCELLED'
  AND (sqlc.arg(has_all_companies)::bool OR e.company_id = ANY(sqlc.arg(company_ids)::text[]) OR e.id = ANY(sqlc.arg(team_ids)::text[]))
  AND (sqlc.narg(pattern)::text IS NULL OR e.full_name ILIKE sqlc.narg(pattern)::text OR e.employee_number ILIKE sqlc.narg(pattern)::text)
ORDER BY e.full_name, e.id
LIMIT sqlc.arg(take);

-- ───────────────────────── Corrections, absences, the applier, the report (T16) ─────────────────────────

-- name: LockRecordForCorrection :one
-- Flow.md → Locks step 5: the record row, then the row version check (BR42).
SELECT id, employee_id, work_date, occurrence_no, location_id, time_zone, planned_start_at, planned_end_at, latest_start_at, required_minutes,
       planned_break_minutes, effective_in_at, effective_out_at, close_reason, daily_status::text AS daily_status, row_version, break_minutes
FROM attendance_records WHERE id = $1 FOR UPDATE;

-- name: GetEmployeeCompanyID :one
SELECT company_id FROM employees WHERE id = $1;

-- name: GetCorrectionByKey :one
SELECT id, request_hash FROM attendance_corrections WHERE record_id = sqlc.arg(record_id) AND idempotency_key = sqlc.arg(idempotency_key)::text::uuid;

-- name: InsertCorrection :one
INSERT INTO attendance_corrections (record_id, target, break_id, value_before, value_after, reason, actor_account_id, source, request_id, request_kind,
    idempotency_key, request_hash, row_version_before, created_at)
VALUES (sqlc.arg(record_id), sqlc.arg(target)::attendance_correction_target, sqlc.narg(break_id), sqlc.narg(value_before), sqlc.narg(value_after),
    sqlc.arg(reason), sqlc.arg(actor_account_id), sqlc.arg(source)::attendance_correction_source, sqlc.narg(request_id),
    sqlc.narg(request_kind)::attendance_request_kind, sqlc.arg(idempotency_key)::text::uuid, sqlc.arg(request_hash), sqlc.arg(row_version_before),
    sqlc.arg(created_at))
RETURNING id;

-- name: UpdateRecordAfterCorrection :exec
-- ApplyCorrectionToRecord: the one writer of the effective times besides the punches (data.md, BR21).
UPDATE attendance_records
SET effective_in_at = sqlc.narg(effective_in_at), effective_out_at = sqlc.narg(effective_out_at), close_reason = sqlc.narg(close_reason),
    daily_status = sqlc.arg(daily_status)::attendance_daily_status, late_minutes = sqlc.arg(late_minutes), early_leave_minutes = sqlc.arg(early_leave_minutes),
    worked_minutes = sqlc.arg(worked_minutes), break_minutes = sqlc.arg(break_minutes), row_version = row_version + 1, updated_at = now()
WHERE id = sqlc.arg(id);

-- name: GetBreakOfRecordForUpdate :one
SELECT id, effective_start_at, effective_end_at FROM attendance_breaks WHERE id = sqlc.arg(id) AND record_id = sqlc.arg(record_id) FOR UPDATE;

-- name: UpdateBreakTimes :exec
UPDATE attendance_breaks SET effective_start_at = sqlc.arg(effective_start_at), effective_end_at = sqlc.narg(effective_end_at), updated_at = now() WHERE id = sqlc.arg(id);

-- name: ResolveAnomalies :exec
UPDATE attendance_anomalies SET resolved_at = now(), resolved_by_correction_id = sqlc.narg(correction_id), updated_at = now()
WHERE record_id = sqlc.arg(record_id) AND kind::text = ANY(sqlc.arg(kinds)::text[]) AND resolved_at IS NULL;

-- name: UpsertAnomaly :exec
INSERT INTO attendance_anomalies (record_id, kind, since, updated_at) VALUES (sqlc.arg(record_id), sqlc.arg(kind)::attendance_anomaly_kind, sqlc.arg(since), now())
ON CONFLICT (record_id, kind) DO UPDATE SET resolved_at = NULL, resolved_by_correction_id = NULL, updated_at = now();

-- name: CountCorrectionsByActorAndDay :one
-- BR44: the corrections of one actor on one local day.
SELECT count(*)::int FROM attendance_corrections
WHERE actor_account_id = sqlc.arg(actor_account_id) AND (created_at AT TIME ZONE sqlc.arg(time_zone)::text)::date = sqlc.arg(on_date)::date;

-- name: ListAccountsWithPermission :many
SELECT a.id FROM accounts a JOIN roles r ON r.id = a.role_id
WHERE a.status = 'ACTIVE' AND sqlc.arg(permission)::text = ANY(r.permissions) ORDER BY a.id;

-- name: GetRecordKey :one
SELECT id, employee_id, row_version FROM attendance_records
WHERE employee_id = sqlc.arg(employee_id) AND work_date = sqlc.arg(work_date)::date AND occurrence_no = sqlc.arg(occurrence_no);

-- name: ListCorrectionReport :many
-- BR44: the corrections for each actor and month, for the records in scope.
SELECT c.actor_account_id, ae.full_name AS actor_name, to_char(c.created_at AT TIME ZONE sqlc.arg(time_zone)::text, 'YYYY-MM') AS month, count(*)::int AS count
FROM attendance_corrections c
JOIN attendance_records r ON r.id = c.record_id
JOIN employees e ON e.id = r.employee_id
LEFT JOIN employees ae ON ae.account_id = c.actor_account_id
WHERE (sqlc.arg(has_all_companies)::bool OR e.company_id = ANY(sqlc.arg(company_ids)::text[]) OR e.id = ANY(sqlc.arg(team_ids)::text[]))
  AND (sqlc.narg(month)::text IS NULL OR to_char(c.created_at AT TIME ZONE sqlc.arg(time_zone)::text, 'YYYY-MM') = sqlc.narg(month)::text)
GROUP BY c.actor_account_id, ae.full_name, 3
ORDER BY 3 DESC, 4 DESC, c.actor_account_id
LIMIT sqlc.arg(take) OFFSET sqlc.arg(skip);

-- name: CountCorrectionReport :one
SELECT count(*)::int FROM (
    SELECT 1 FROM attendance_corrections c
    JOIN attendance_records r ON r.id = c.record_id
    JOIN employees e ON e.id = r.employee_id
    WHERE (sqlc.arg(has_all_companies)::bool OR e.company_id = ANY(sqlc.arg(company_ids)::text[]) OR e.id = ANY(sqlc.arg(team_ids)::text[]))
      AND (sqlc.narg(month)::text IS NULL OR to_char(c.created_at AT TIME ZONE sqlc.arg(time_zone)::text, 'YYYY-MM') = sqlc.narg(month)::text)
    GROUP BY c.actor_account_id, to_char(c.created_at AT TIME ZONE sqlc.arg(time_zone)::text, 'YYYY-MM')
) g;

-- name: ListCorrectionKinds :many
-- The counts of each target for the actors and months of one report page.
SELECT c.actor_account_id, to_char(c.created_at AT TIME ZONE sqlc.arg(time_zone)::text, 'YYYY-MM') AS month, c.target::text AS target, count(*)::int AS count
FROM attendance_corrections c
JOIN attendance_records r ON r.id = c.record_id
JOIN employees e ON e.id = r.employee_id
WHERE c.actor_account_id = ANY(sqlc.arg(actors)::text[])
  AND (sqlc.arg(has_all_companies)::bool OR e.company_id = ANY(sqlc.arg(company_ids)::text[]) OR e.id = ANY(sqlc.arg(team_ids)::text[]))
GROUP BY c.actor_account_id, 2, c.target
ORDER BY c.actor_account_id, 2, c.target;

-- ───────────────────────── Jobs: status rebuild, retention, attempts (T17) ─────────────────────────

-- name: ListActiveEmployeeIDs :many
SELECT id FROM employees WHERE status = 'ACTIVE' AND id > sqlc.arg(after) ORDER BY id LIMIT sqlc.arg(take);

-- name: ListRecordsToRebuild :many
-- The records of the last days. An absence is set by hand and stays (BR20). The employee and the date let the job read
-- the approved time off of all records in one batch.
SELECT id, employee_id, work_date FROM attendance_records WHERE work_date >= sqlc.arg(from_date)::date AND daily_status <> 'ABSENT' ORDER BY work_date, id;

-- name: SetRecordLateEarly :exec
-- A rebuild with an excused half day recomputes the minutes against the cut window.
UPDATE attendance_records SET late_minutes = sqlc.arg(late_minutes), early_leave_minutes = sqlc.arg(early_leave_minutes), updated_at = now()
WHERE id = sqlc.arg(id) AND (late_minutes <> sqlc.arg(late_minutes) OR early_leave_minutes <> sqlc.arg(early_leave_minutes));

-- name: LockRecordsForRebuild :many
-- Flow.md → Locks step 7: the records of a batch that no punch or correction holds. A held record is not in the answer; the
-- caller counts the difference. The rows come in id order, so two jobs lock in the same order. The caller reads the time off
-- after this lock, in the same transaction (D03).
SELECT r.id, r.employee_id, r.work_date, r.occurrence_no, r.time_zone, r.planned_start_at, r.planned_end_at, r.latest_start_at, r.required_minutes,
       r.planned_break_minutes, r.effective_in_at, r.effective_out_at, r.close_reason, r.daily_status::text AS daily_status,
       r.late_minutes, r.early_leave_minutes, r.break_minutes,
       EXISTS (SELECT 1 FROM attendance_breaks b WHERE b.record_id = r.id AND b.effective_end_at IS NULL) AS has_open_break,
       EXISTS (SELECT 1 FROM attendance_punches p WHERE p.record_id = r.id AND p.zone_result = 'OUT_OF_ZONE') AS out_of_zone
FROM attendance_records r WHERE r.id = ANY(sqlc.arg(ids)::text[])
ORDER BY r.id
FOR UPDATE OF r SKIP LOCKED;

-- name: SetRecordStatus :exec
UPDATE attendance_records SET daily_status = sqlc.arg(status)::attendance_daily_status, updated_at = now()
WHERE id = sqlc.arg(id) AND daily_status <> sqlc.arg(status)::attendance_daily_status;

-- name: InsertAnomalyIfAbsent :exec
-- A rebuild never reopens an anomaly that a correction or a request closed (BR20).
INSERT INTO attendance_anomalies (record_id, kind, since, updated_at) VALUES (sqlc.arg(record_id), sqlc.arg(kind)::attendance_anomaly_kind, sqlc.arg(since), now())
ON CONFLICT (record_id, kind) DO NOTHING;

-- name: ListEvidenceDue :many
-- Flow.md → Locks step 6: the evidence rows of punches whose work date is before the date, with SKIP LOCKED.
SELECT ev.punch_id, ev.selfie_key
FROM attendance_punch_evidence ev
JOIN attendance_punches p ON p.id = ev.punch_id
JOIN attendance_records r ON r.id = p.record_id
WHERE r.work_date < sqlc.arg(before)::date AND ev.punch_id > sqlc.arg(after)
ORDER BY ev.punch_id
LIMIT sqlc.arg(take)
FOR UPDATE OF ev SKIP LOCKED;

-- name: DeleteEvidenceRow :exec
DELETE FROM attendance_punch_evidence WHERE punch_id = $1;

-- name: MarkEvidenceRemoved :exec
UPDATE attendance_punches SET evidence_removed_at = sqlc.arg(removed_at) WHERE id = sqlc.arg(id) AND evidence_removed_at IS NULL;

-- name: DeleteAttemptsOlderThan :execrows
DELETE FROM attendance_attempts WHERE created_at < $1;

-- name: GetOwnPunchEvidence :one
-- The evidence of one punch of the employee. No row back means a missing punch or a punch of another employee.
SELECT p.id, p.kind::text AS kind, p.evidence_removed_at, e.selfie_key, COALESCE(e.latitude, 0)::float8 AS latitude, COALESCE(e.longitude, 0)::float8 AS longitude, e.position_at
FROM attendance_punches p
LEFT JOIN attendance_punch_evidence e ON e.punch_id = p.id
WHERE p.id = sqlc.arg(id) AND p.employee_id = sqlc.arg(employee_id);

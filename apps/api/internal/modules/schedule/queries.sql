-- Queries of the schedule module (docs/modules/schedule/data.md → Queries). Every query takes a store.DBTX; a
-- function with two or more writes runs in db.InTx (D03). Local times come out as "HH24:MI" text (BR1).

-- ── locks (data.md → Locks) ───────────────────────────────────────────────────

-- name: TakeIdempotencyLock :exec
-- Advisory lock namespace 7_309_001: see the lock namespace registry (backend-database). First statement of a write
-- that carries an idempotency key.
SELECT pg_advisory_xact_lock(7309001::int, hashtext(sqlc.arg(request_key)::text));

-- name: TakeCompanyEntriesLock :exec
-- Advisory lock namespace 7_309_002: see the lock namespace registry (backend-database). The company lock of every
-- writer or reader of roster entries and shifts.
SELECT pg_advisory_xact_lock(7309002::int, hashtext(sqlc.arg(company_id)::text));

-- ── idempotency (S11, BR32) ───────────────────────────────────────────────────

-- name: GetRequest :one
SELECT request_hash, result_type, result_id
FROM schedule_requests
WHERE actor_account_id = sqlc.arg(actor_account_id)::text AND idempotency_key = sqlc.arg(idempotency_key)::text;

-- name: InsertRequest :exec
INSERT INTO schedule_requests (actor_account_id, idempotency_key, request_hash, result_type, result_id)
VALUES (sqlc.arg(actor_account_id)::text, sqlc.arg(idempotency_key)::text, sqlc.arg(request_hash)::bytea,
        sqlc.arg(result_type)::text, sqlc.arg(result_id)::text);

-- ── time zones (BR2: "begun" by the zone of every active location of the company) ──

-- name: ListActiveLocationZones :many
SELECT DISTINCT time_zone FROM locations WHERE company_id = sqlc.arg(company_id)::text AND active;

-- ── patterns ──────────────────────────────────────────────────────────────────

-- name: InsertPattern :one
INSERT INTO schedule_patterns (company_id, name, pattern_type, updated_at)
VALUES (sqlc.arg(company_id)::text, sqlc.arg(name)::text, sqlc.arg(pattern_type)::schedule_pattern_type, now())
RETURNING id;

-- name: GetPattern :one
SELECT p.id, p.company_id, c.legal_name AS company_name, p.name, p.pattern_type::text AS pattern_type, p.active,
       p.created_at, p.updated_at
FROM schedule_patterns p
JOIN companies c ON c.id = p.company_id
WHERE p.id = sqlc.arg(id)::text;

-- name: UpdatePattern :one
UPDATE schedule_patterns
SET name = COALESCE(sqlc.narg(name)::text, name),
    active = COALESCE(sqlc.narg(active)::boolean, active),
    updated_at = now()
WHERE id = sqlc.arg(id)::text
RETURNING id;

-- ── versions ──────────────────────────────────────────────────────────────────

-- name: InsertVersion :one
INSERT INTO schedule_pattern_versions (pattern_id, pattern_type, version_no, period, substitute_start, substitute_end,
                                       cycle_weeks, cycle_anchor, updated_at)
VALUES (sqlc.arg(pattern_id)::text, sqlc.arg(pattern_type)::schedule_pattern_type,
        COALESCE((SELECT max(version_no) FROM schedule_pattern_versions WHERE pattern_id = sqlc.arg(pattern_id)::text), 0) + 1,
        daterange(sqlc.arg(valid_from)::date, NULL),
        sqlc.narg(substitute_start)::time, sqlc.narg(substitute_end)::time,
        sqlc.arg(cycle_weeks)::smallint, sqlc.narg(cycle_anchor)::date, now())
RETURNING id;

-- name: ListVersions :many
-- Every version of the pattern, newest first. valid_to is null for an open end.
SELECT v.id, v.version_no, lower(v.period)::date AS valid_from, upper(v.period)::date AS valid_to,
       COALESCE(to_char(v.substitute_start, 'HH24:MI'), '')::text AS substitute_start,
       COALESCE(to_char(v.substitute_end, 'HH24:MI'), '')::text AS substitute_end,
       v.cancelled_at, v.cancel_reason, v.row_version, v.cycle_weeks::int AS cycle_weeks, v.cycle_anchor
FROM schedule_pattern_versions v
WHERE v.pattern_id = sqlc.arg(pattern_id)::text
ORDER BY v.version_no DESC;

-- name: LockVersion :one
-- The version with its pattern and company, locked for the edit or cancel.
SELECT v.id, v.pattern_id, v.pattern_type::text AS pattern_type, p.company_id, lower(v.period)::date AS valid_from,
       upper(v.period)::date AS valid_to, v.cancelled_at, v.row_version,
       COALESCE(to_char(v.substitute_start, 'HH24:MI'), '')::text AS substitute_start,
       COALESCE(to_char(v.substitute_end, 'HH24:MI'), '')::text AS substitute_end,
       v.cycle_weeks::int AS cycle_weeks, v.cycle_anchor
FROM schedule_pattern_versions v
JOIN schedule_patterns p ON p.id = v.pattern_id
WHERE v.id = sqlc.arg(id)::text AND v.pattern_id = sqlc.arg(pattern_id)::text
FOR UPDATE OF v;

-- name: ListLiveVersions :many
-- The live (not cancelled) versions of a pattern, oldest first.
SELECT id, lower(period)::date AS valid_from, upper(period)::date AS valid_to
FROM schedule_pattern_versions
WHERE pattern_id = sqlc.arg(pattern_id)::text AND cancelled_at IS NULL
ORDER BY lower(period);

-- name: SetVersionEnd :exec
-- Moves the end of a live version. A null end opens it again.
UPDATE schedule_pattern_versions
SET period = daterange(lower(period), sqlc.narg(valid_to)::date), updated_at = now()
WHERE id = sqlc.arg(id)::text;

-- name: UpdateVersionBody :one
-- The in-place edit of an unbegun version (BR2). The row_version guard has been checked under the row lock.
UPDATE schedule_pattern_versions
SET period = daterange(sqlc.arg(valid_from)::date, upper(period)),
    substitute_start = sqlc.narg(substitute_start)::time,
    substitute_end = sqlc.narg(substitute_end)::time,
    cycle_weeks = sqlc.arg(cycle_weeks)::smallint,
    cycle_anchor = sqlc.narg(cycle_anchor)::date,
    row_version = row_version + 1,
    updated_at = now()
WHERE id = sqlc.arg(id)::text
RETURNING row_version;

-- name: CancelVersion :exec
UPDATE schedule_pattern_versions
SET cancelled_at = now(), cancel_reason = sqlc.arg(reason)::text,
    cancelled_by_account_id = sqlc.arg(account_id)::text, row_version = row_version + 1, updated_at = now()
WHERE id = sqlc.arg(id)::text;

-- ── days and shifts ───────────────────────────────────────────────────────────

-- name: InsertDay :exec
INSERT INTO schedule_pattern_days (version_id, pattern_type, week_no, cycle_weeks, weekday, period_no, is_day_off, start_time, end_time,
                                   earliest_start, latest_start, core_start, core_end, min_work_minutes, break_minutes, break_paid)
VALUES (sqlc.arg(version_id)::text, sqlc.arg(pattern_type)::schedule_pattern_type, sqlc.arg(week_no)::smallint,
        sqlc.arg(cycle_weeks)::smallint, sqlc.arg(weekday)::smallint, sqlc.arg(period_no)::smallint,
        sqlc.arg(is_day_off)::boolean, sqlc.narg(start_time)::time, sqlc.narg(end_time)::time,
        sqlc.narg(earliest_start)::time, sqlc.narg(latest_start)::time, sqlc.narg(core_start)::time,
        sqlc.narg(core_end)::time, sqlc.narg(min_work_minutes)::int, sqlc.arg(break_minutes)::int,
        sqlc.arg(break_paid)::boolean);

-- name: DeleteDays :exec
DELETE FROM schedule_pattern_days WHERE version_id = sqlc.arg(version_id)::text;

-- name: ListDays :many
SELECT week_no::int AS week_no, weekday::int AS weekday, period_no::int AS period_no, is_day_off,
       COALESCE(to_char(start_time, 'HH24:MI'), '')::text AS start_time,
       COALESCE(to_char(end_time, 'HH24:MI'), '')::text AS end_time,
       COALESCE(to_char(earliest_start, 'HH24:MI'), '')::text AS earliest_start,
       COALESCE(to_char(latest_start, 'HH24:MI'), '')::text AS latest_start,
       COALESCE(to_char(core_start, 'HH24:MI'), '')::text AS core_start,
       COALESCE(to_char(core_end, 'HH24:MI'), '')::text AS core_end,
       min_work_minutes, break_minutes, break_paid
FROM schedule_pattern_days
WHERE version_id = sqlc.arg(version_id)::text
ORDER BY week_no, weekday, period_no;

-- name: InsertShift :exec
INSERT INTO schedule_shifts (version_id, code, name, start_time, end_time, ends_next_day, break_minutes, break_paid, updated_at)
VALUES (sqlc.arg(version_id)::text, sqlc.arg(code)::text, sqlc.arg(name)::text, sqlc.arg(start_time)::time,
        sqlc.arg(end_time)::time, sqlc.arg(ends_next_day)::boolean, sqlc.arg(break_minutes)::int,
        sqlc.arg(break_paid)::boolean, now());

-- name: ListShifts :many
-- used is true when any roster entry, in any roster state, refers to the shift (BR38). A begun version is checked by the service.
SELECT s.id, s.code, s.name,
       to_char(s.start_time, 'HH24:MI')::text AS start_time,
       to_char(s.end_time, 'HH24:MI')::text AS end_time,
       s.ends_next_day, s.break_minutes, s.break_paid,
       EXISTS (SELECT 1 FROM schedule_roster_entries e WHERE e.shift_id = s.id)::boolean AS used
FROM schedule_shifts s
WHERE s.version_id = sqlc.arg(version_id)::text
ORDER BY s.code;

-- name: UpdateShiftName :exec
UPDATE schedule_shifts SET name = sqlc.arg(name)::text, updated_at = now() WHERE id = sqlc.arg(id)::text;

-- name: DeleteShift :exec
DELETE FROM schedule_shifts WHERE id = sqlc.arg(id)::text;

-- ── lists and lookups (T13) ───────────────────────────────────────────────────

-- name: ListPatterns :many
-- The page of patterns inside the company scope. total is the count of all rows that match (0 when the page is past the end).
SELECT p.id, p.name, p.pattern_type::text AS pattern_type, p.active, p.created_at, p.company_id, c.legal_name AS company_name,
       (SELECT lower(v.period)::date FROM schedule_pattern_versions v
        WHERE v.pattern_id = p.id AND v.cancelled_at IS NULL AND v.period @> sqlc.arg(today)::date
        LIMIT 1) AS current_version_start,
       count(*) OVER () AS total
FROM schedule_patterns p
JOIN companies c ON c.id = p.company_id
WHERE (sqlc.arg(scope_all)::boolean OR p.company_id = ANY(sqlc.arg(company_ids)::text[]))
  AND (sqlc.arg(search)::text = '' OR strpos(lower(p.name), lower(sqlc.arg(search)::text)) > 0)
  AND (sqlc.arg(pattern_type)::text = '' OR p.pattern_type::text = sqlc.arg(pattern_type)::text)
  AND (sqlc.arg(company_id)::text = '' OR p.company_id = sqlc.arg(company_id)::text)
  AND (sqlc.narg(active)::boolean IS NULL OR p.active = sqlc.narg(active)::boolean)
ORDER BY (CASE WHEN sqlc.arg(sort_by)::text = 'name' AND sqlc.arg(sort_order)::text = 'asc' THEN lower(p.name) END) ASC,
         (CASE WHEN sqlc.arg(sort_by)::text = 'name' AND sqlc.arg(sort_order)::text = 'desc' THEN lower(p.name) END) DESC,
         (CASE WHEN sqlc.arg(sort_by)::text = 'created_at' AND sqlc.arg(sort_order)::text = 'asc' THEN p.created_at END) ASC,
         (CASE WHEN sqlc.arg(sort_by)::text = 'created_at' AND sqlc.arg(sort_order)::text = 'desc' THEN p.created_at END) DESC,
         p.id
LIMIT sqlc.arg(take)::int OFFSET sqlc.arg(skip)::int;

-- name: ListAssignments :many
-- The page of assignments inside the company scope, newest start first. status is computed on today's date.
SELECT * FROM (
  SELECT a.id, a.target_level::text AS target_level, a.company_id, c.legal_name AS company_name,
         p.id AS pattern_id, p.name AS pattern_name, p.pattern_type::text AS pattern_type,
         COALESCE(a.employee_id, a.location_id, a.division_id, a.position_id, a.employee_type_id, a.company_id) AS target_id,
         COALESCE(e.full_name, l.name, d.name, po.name, et.name, c.legal_name)::text AS target_name,
         lower(a.period)::date AS valid_from, upper(a.period)::date AS valid_until, a.cancelled_at, a.cancel_reason, a.created_at,
         (CASE WHEN a.cancelled_at IS NOT NULL THEN 'CANCELLED'
               WHEN lower(a.period) > sqlc.arg(today)::date THEN 'UPCOMING'
               WHEN upper(a.period) IS NOT NULL AND upper(a.period) <= sqlc.arg(today)::date THEN 'ENDED'
               ELSE 'ACTIVE' END)::text AS status
  FROM schedule_assignments a
  JOIN companies c ON c.id = a.company_id
  JOIN schedule_patterns p ON p.id = a.pattern_id
  LEFT JOIN employees e ON e.id = a.employee_id
  LEFT JOIN locations l ON l.id = a.location_id
  LEFT JOIN divisions d ON d.id = a.division_id
  LEFT JOIN positions po ON po.id = a.position_id
  LEFT JOIN reference_list_items et ON et.id = a.employee_type_id
  WHERE (sqlc.arg(scope_all)::boolean OR a.company_id = ANY(sqlc.arg(company_ids)::text[]))
    AND (sqlc.arg(search)::text = '' OR strpos(lower(p.name), lower(sqlc.arg(search)::text)) > 0)
    AND (sqlc.arg(pattern_id)::text = '' OR a.pattern_id = sqlc.arg(pattern_id)::text)
    AND (sqlc.arg(target_level)::text = '' OR a.target_level::text = sqlc.arg(target_level)::text)
    AND (sqlc.arg(id)::text = '' OR a.id = sqlc.arg(id)::text)
) x
WHERE (sqlc.arg(status)::text = '' OR x.status = sqlc.arg(status)::text)
ORDER BY x.valid_from DESC, x.id
LIMIT sqlc.arg(take)::int OFFSET sqlc.arg(skip)::int;

-- name: CountAssignments :one
SELECT count(*) FROM (
  SELECT (CASE WHEN a.cancelled_at IS NOT NULL THEN 'CANCELLED'
               WHEN lower(a.period) > sqlc.arg(today)::date THEN 'UPCOMING'
               WHEN upper(a.period) IS NOT NULL AND upper(a.period) <= sqlc.arg(today)::date THEN 'ENDED'
               ELSE 'ACTIVE' END)::text AS status
  FROM schedule_assignments a
  JOIN schedule_patterns p ON p.id = a.pattern_id
  WHERE (sqlc.arg(scope_all)::boolean OR a.company_id = ANY(sqlc.arg(company_ids)::text[]))
    AND (sqlc.arg(search)::text = '' OR strpos(lower(p.name), lower(sqlc.arg(search)::text)) > 0)
    AND (sqlc.arg(pattern_id)::text = '' OR a.pattern_id = sqlc.arg(pattern_id)::text)
    AND (sqlc.arg(target_level)::text = '' OR a.target_level::text = sqlc.arg(target_level)::text)
) x
WHERE (sqlc.arg(status)::text = '' OR x.status = sqlc.arg(status)::text);

-- name: LookupEmployees :many
-- Employees of the company scope for the assignment panel: id, number, name, company only (BR21).
SELECT e.id, e.employee_number, e.full_name, e.company_id, count(*) OVER () AS total
FROM employees e
WHERE (sqlc.arg(scope_all)::boolean OR e.company_id = ANY(sqlc.arg(company_ids)::text[]))
  AND e.status <> 'CANCELLED'
  AND (sqlc.arg(search)::text = '' OR strpos(lower(e.full_name), lower(sqlc.arg(search)::text)) > 0
       OR strpos(lower(e.employee_number), lower(sqlc.arg(search)::text)) > 0)
ORDER BY e.full_name, e.id
LIMIT sqlc.arg(take)::int OFFSET sqlc.arg(skip)::int;

-- ── assignments (BR3) ─────────────────────────────────────────────────────────

-- name: TargetInCompany :one
-- True when a location or an employee belongs to the company (BR3: the target is in the company of the pattern).
SELECT CASE sqlc.arg(target_level)::text
         WHEN 'LOCATION' THEN EXISTS (SELECT 1 FROM locations WHERE id = sqlc.arg(target_id)::text AND company_id = sqlc.arg(company_id)::text)
         WHEN 'EMPLOYEE' THEN EXISTS (SELECT 1 FROM employees WHERE id = sqlc.arg(target_id)::text AND company_id = sqlc.arg(company_id)::text)
         ELSE true
       END AS ok;

-- name: InsertAssignment :one
INSERT INTO schedule_assignments (company_id, pattern_id, target_level, location_id, division_id, position_id,
                                  employee_type_id, employee_id, period, updated_at)
VALUES (sqlc.arg(company_id)::text, sqlc.arg(pattern_id)::text, sqlc.arg(target_level)::schedule_target_level,
        sqlc.narg(location_id)::text, sqlc.narg(division_id)::text, sqlc.narg(position_id)::text,
        sqlc.narg(employee_type_id)::text, sqlc.narg(employee_id)::text,
        daterange(sqlc.arg(valid_from)::date, sqlc.narg(valid_until)::date), now())
RETURNING id;

-- name: CloseOpenAssignment :exec
-- Closes the live open-ended row of the target at the new start date (BR3). Another overlap stays and the
-- exclusion constraint refuses the insert (23P01).
UPDATE schedule_assignments
SET period = daterange(lower(period), sqlc.arg(valid_until)::date), updated_at = now()
WHERE company_id = sqlc.arg(company_id)::text AND target_key = sqlc.arg(target_key)::text
  AND cancelled_at IS NULL AND upper_inf(period) AND lower(period) < sqlc.arg(valid_until)::date;

-- name: LockAssignment :one
SELECT id, company_id, lower(period)::date AS valid_from, upper(period)::date AS valid_until, cancelled_at
FROM schedule_assignments WHERE id = sqlc.arg(id)::text FOR UPDATE;

-- name: EndAssignment :exec
UPDATE schedule_assignments SET period = daterange(lower(period), sqlc.arg(valid_until)::date), updated_at = now()
WHERE id = sqlc.arg(id)::text;

-- name: CancelAssignment :exec
UPDATE schedule_assignments
SET cancelled_at = now(), cancel_reason = sqlc.arg(reason)::text, cancelled_by_account_id = sqlc.arg(account_id)::text, updated_at = now()
WHERE id = sqlc.arg(id)::text;

-- ── rosters: create and read (BR11, BR12, BR24, BR33) ─────────────────────────

-- name: TakeChainLock :exec
-- Advisory lock namespace 7_309_003: see the lock namespace registry (backend-database). One roster chain: location and
-- period start. It comes after the company lock (lock step 3).
SELECT pg_advisory_xact_lock(7309003::int, hashtext(sqlc.arg(location_id)::text || ':' || sqlc.arg(period_start)::date::text));

-- name: GetLocation :one
SELECT l.id, l.company_id, l.code, l.name, l.time_zone, l.active, c.legal_name AS company_name
FROM locations l JOIN companies c ON c.id = l.company_id
WHERE l.id = sqlc.arg(id)::text;

-- name: ActorPlacementLocation :one
-- The location of the effective placement on the date of the employee that owns the account (BR24). No row means the
-- account has no employee or no placement.
SELECT ea.location_id
FROM employees e
JOIN employee_assignments ea ON ea.employee_id = e.id AND ea.cancelled_at IS NULL AND ea.period @> sqlc.arg(on_date)::date
WHERE e.account_id = sqlc.arg(account_id)::text AND ea.location_id IS NOT NULL
ORDER BY ea.priority, ea.id
LIMIT 1;

-- name: ShiftVersionForLocation :one
-- BR11 note: the most specific live SHIFT assignment (LOCATION, else COMPANY) that covers the date, and its version
-- that is live on the date.
SELECT v.id
FROM schedule_assignments a
JOIN schedule_patterns p ON p.id = a.pattern_id AND p.active AND p.pattern_type = 'SHIFT'
JOIN schedule_pattern_versions v ON v.pattern_id = p.id AND v.cancelled_at IS NULL AND v.period @> sqlc.arg(on_date)::date
WHERE a.cancelled_at IS NULL AND a.period @> sqlc.arg(on_date)::date AND a.company_id = sqlc.arg(company_id)::text
  AND ((a.target_level = 'LOCATION' AND a.location_id = sqlc.arg(location_id)::text) OR a.target_level = 'COMPANY')
ORDER BY (a.target_level = 'LOCATION') DESC
LIMIT 1;

-- name: RosterChainCount :one
SELECT count(*) FROM schedule_rosters WHERE location_id = sqlc.arg(location_id)::text AND period_start = sqlc.arg(period_start)::date;

-- name: InsertRoster :one
-- An empty pattern_version_id is a roster with no shift list (BR50): both version columns stay null.
INSERT INTO schedule_rosters (location_id, period_start, period_end, pattern_version_id, pattern_type, created_by_account_id,
                              updated_by_account_id, updated_at)
VALUES (sqlc.arg(location_id)::text, sqlc.arg(period_start)::date, sqlc.arg(period_end)::date,
        NULLIF(sqlc.arg(pattern_version_id)::text, ''),
        CASE WHEN sqlc.arg(pattern_version_id)::text <> '' THEN 'SHIFT'::schedule_pattern_type END,
        sqlc.arg(account_id)::text, sqlc.arg(account_id)::text, now())
RETURNING id;

-- name: GetRoster :one
SELECT r.id, r.location_id, r.period_start, r.period_end, r.revision_no, r.revision_kind::text AS revision_kind,
       r.status::text AS status, r.is_current, r.row_version, r.pattern_version_id, r.correction_reason, r.return_reason,
       r.updated_at, COALESCE(NULLIF(ue.full_name, ''), ua.email, '')::text AS updated_by_name,
       l.company_id, l.code AS location_code, l.name AS location_name, l.time_zone, c.legal_name AS company_name
FROM schedule_rosters r
JOIN locations l ON l.id = r.location_id
JOIN companies c ON c.id = l.company_id
LEFT JOIN accounts ua ON ua.id = r.updated_by_account_id
LEFT JOIN employees ue ON ue.account_id = r.updated_by_account_id
WHERE r.id = sqlc.arg(id)::text;

-- name: LockRoster :one
SELECT r.id, r.location_id, r.period_start, r.period_end, r.status::text AS status, r.row_version, r.pattern_version_id, l.company_id
FROM schedule_rosters r JOIN locations l ON l.id = r.location_id
WHERE r.id = sqlc.arg(id)::text FOR UPDATE OF r;

-- name: ListRosterEntries :many
SELECT e.employee_id, e.work_date, e.period_no::int AS period_no, e.is_day_off, e.shift_id, s.code AS shift_code,
       COALESCE(e.work_mode::text, '')::text AS work_mode, e.wfa_area_id, COALESCE(ai.name, '')::text AS wfa_area_name
FROM schedule_roster_entries e
LEFT JOIN schedule_shifts s ON s.id = e.shift_id
LEFT JOIN reference_list_items ai ON ai.id = e.wfa_area_id
WHERE e.roster_id = sqlc.arg(roster_id)::text
ORDER BY e.work_date, e.employee_id, e.period_no;

-- name: ListBoardEmployees :many
-- The employees of the board: placed at the location during the period, plus the ones that hold an entry.
SELECT e.id, e.employee_number, e.full_name,
       COALESCE(dv.id, '')::text AS division_id, COALESCE(dv.name, '')::text AS division_name
FROM employees e
LEFT JOIN LATERAL (
    SELECT pa.division_id FROM employee_assignments pa
    WHERE pa.employee_id = e.id AND pa.cancelled_at IS NULL AND pa.period @> sqlc.arg(period_start)::date
    ORDER BY pa.priority DESC, lower(pa.period) DESC LIMIT 1) pl ON true
LEFT JOIN divisions dv ON dv.id = pl.division_id
WHERE e.company_id = sqlc.arg(company_id)::text
  AND (EXISTS (SELECT 1 FROM schedule_roster_entries x WHERE x.roster_id = sqlc.arg(roster_id)::text AND x.employee_id = e.id)
       OR (e.status = 'ACTIVE' AND EXISTS (
            SELECT 1 FROM employee_assignments ea
            WHERE ea.employee_id = e.id AND ea.cancelled_at IS NULL AND ea.location_id = sqlc.arg(location_id)::text
              AND ea.period && daterange(sqlc.arg(period_start)::date, sqlc.arg(period_end)::date + 1))))
ORDER BY e.full_name, e.id;

-- name: ListRosterCandidates :many
-- ACTIVE employees of the company that are not on the board (BR12).
SELECT e.id, e.employee_number, e.full_name, count(*) OVER () AS total
FROM employees e
WHERE e.company_id = sqlc.arg(company_id)::text AND e.status = 'ACTIVE'
  AND NOT EXISTS (SELECT 1 FROM schedule_roster_entries x WHERE x.roster_id = sqlc.arg(roster_id)::text AND x.employee_id = e.id)
  AND NOT EXISTS (
        SELECT 1 FROM employee_assignments ea
        WHERE ea.employee_id = e.id AND ea.cancelled_at IS NULL AND ea.location_id = sqlc.arg(location_id)::text
          AND ea.period && daterange(sqlc.arg(period_start)::date, sqlc.arg(period_end)::date + 1))
  AND (sqlc.arg(search)::text = '' OR strpos(lower(e.full_name), lower(sqlc.arg(search)::text)) > 0
       OR strpos(lower(e.employee_number), lower(sqlc.arg(search)::text)) > 0)
ORDER BY e.full_name, e.id
LIMIT sqlc.arg(take)::int OFFSET sqlc.arg(skip)::int;

-- name: ListRosterRevisions :many
SELECT r.id, r.revision_no, r.revision_kind::text AS revision_kind, r.status::text AS status, r.is_current, r.correction_reason,
       r.locked_at, COALESCE(NULLIF(le.full_name, ''), la.email, '')::text AS locked_by_name
FROM schedule_rosters r
LEFT JOIN accounts la ON la.id = r.locked_by_account_id
LEFT JOIN employees le ON le.account_id = r.locked_by_account_id
WHERE r.location_id = sqlc.arg(location_id)::text AND r.period_start = sqlc.arg(period_start)::date
ORDER BY r.revision_no DESC;

-- name: ListRosterWarnReasons :many
SELECT rule_code::text AS rule_code, reason FROM schedule_roster_warn_reasons WHERE roster_id = sqlc.arg(roster_id)::text ORDER BY rule_code;

-- name: PreviousRoster :one
-- The roster that ends the day before the period start: the current revision, else the highest one (BR11, BR33).
SELECT id, period_start, pattern_version_id
FROM schedule_rosters
WHERE location_id = sqlc.arg(location_id)::text AND period_end = sqlc.arg(period_start)::date - 1
ORDER BY is_current DESC, revision_no DESC
LIMIT 1;

-- name: RosterOfPeriod :one
-- The roster of a source period start (the copy of another week, BR56): the current revision, else the highest one.
SELECT id, period_start, pattern_version_id
FROM schedule_rosters
WHERE location_id = sqlc.arg(location_id)::text AND period_start = sqlc.arg(period_start)::date
ORDER BY is_current DESC, revision_no DESC
LIMIT 1;

-- name: ListActiveWfaAreas :many
SELECT id, name FROM reference_list_items WHERE kind = 'wfa_area' AND active ORDER BY sort_order, name, id;

-- name: CopyEntriesFromPrevious :one
-- Copies the entries of the previous roster into the roster, shifted by the day offset, for ACTIVE employees only and
-- for shift codes that the new version holds. It answers the number of rows written.
WITH moved AS (
  INSERT INTO schedule_roster_entries (roster_id, employee_id, work_date, period_no, shift_id, pattern_version_id, is_day_off,
                                       work_mode, wfa_area_id, updated_at)
  SELECT sqlc.arg(roster_id)::text, x.employee_id, x.work_date + sqlc.arg(day_offset)::int, x.period_no, ns.id,
         NULLIF(sqlc.arg(pattern_version_id)::text, ''), x.is_day_off, x.work_mode, x.wfa_area_id, now()
  FROM schedule_roster_entries x
  JOIN employees e ON e.id = x.employee_id AND e.status = 'ACTIVE'
  LEFT JOIN schedule_shifts os ON os.id = x.shift_id
  LEFT JOIN schedule_shifts ns ON ns.version_id = sqlc.arg(pattern_version_id)::text AND ns.code = os.code
  WHERE x.roster_id = sqlc.arg(previous_roster_id)::text
    AND (cardinality(sqlc.arg(employee_ids)::text[]) = 0 OR x.employee_id = ANY(sqlc.arg(employee_ids)::text[]))
    AND x.work_date + sqlc.arg(day_offset)::int BETWEEN sqlc.arg(period_start)::date AND sqlc.arg(period_end)::date
    AND (x.is_day_off OR x.work_mode IS NOT NULL OR ns.id IS NOT NULL)
  RETURNING 1)
SELECT count(*) FROM moved;

-- name: CountCopySkipped :one
-- Entries of the previous roster that the copy skips: a shift code that the new version lacks, or an employee that is
-- not ACTIVE. missing_shift counts the first, inactive counts the second.
SELECT count(*) FILTER (WHERE e.status = 'ACTIVE' AND NOT x.is_day_off AND x.work_mode IS NULL AND ns.id IS NULL) AS missing_shift,
       count(*) FILTER (WHERE e.status <> 'ACTIVE') AS inactive
FROM schedule_roster_entries x
JOIN employees e ON e.id = x.employee_id
LEFT JOIN schedule_shifts os ON os.id = x.shift_id
LEFT JOIN schedule_shifts ns ON ns.version_id = sqlc.arg(pattern_version_id)::text AND ns.code = os.code
WHERE x.roster_id = sqlc.arg(previous_roster_id)::text
  AND (cardinality(sqlc.arg(employee_ids)::text[]) = 0 OR x.employee_id = ANY(sqlc.arg(employee_ids)::text[]))
  AND x.work_date + sqlc.arg(day_offset)::int BETWEEN sqlc.arg(period_start)::date AND sqlc.arg(period_end)::date;

-- name: ListCopySkippedEntries :many
-- The cells of ACTIVE employees that the copy skips because the new version lacks the shift code, on the new date.
SELECT x.employee_id, (x.work_date + sqlc.arg(day_offset)::int)::date AS work_date, os.code
FROM schedule_roster_entries x
JOIN employees e ON e.id = x.employee_id AND e.status = 'ACTIVE'
JOIN schedule_shifts os ON os.id = x.shift_id
LEFT JOIN schedule_shifts ns ON ns.version_id = sqlc.arg(pattern_version_id)::text AND ns.code = os.code
WHERE x.roster_id = sqlc.arg(previous_roster_id)::text AND ns.id IS NULL
  AND (cardinality(sqlc.arg(employee_ids)::text[]) = 0 OR x.employee_id = ANY(sqlc.arg(employee_ids)::text[]))
  AND x.work_date + sqlc.arg(day_offset)::int BETWEEN sqlc.arg(period_start)::date AND sqlc.arg(period_end)::date
ORDER BY x.work_date, x.employee_id;

-- name: DeleteRosterEntries :exec
DELETE FROM schedule_roster_entries WHERE roster_id = sqlc.arg(roster_id)::text;

-- name: DeleteRosterEntriesOf :exec
-- The scoped save (BR60) replaces the entries of the scoped employees only; every other row stays.
DELETE FROM schedule_roster_entries
WHERE roster_id = sqlc.arg(roster_id)::text AND employee_id = ANY(sqlc.arg(employee_ids)::text[]);

-- name: ListEmployeeVersionRows :many
-- Every stored value of the entries of the employees in one roster, for the employee version (data.md → Employee
-- version, BR60). The text of a NULL column is NULL; the caller writes the marker.
SELECT e.employee_id,
       e.work_date::text AS work_date,
       e.period_no::text AS period_no,
       e.shift_id,
       CASE WHEN e.is_day_off THEN 't' ELSE 'f' END::text AS is_day_off,
       COALESCE(e.work_mode::text, '')::text AS work_mode,
       e.wfa_area_id,
       e.pattern_version_id
FROM schedule_roster_entries e
WHERE e.roster_id = sqlc.arg(roster_id)::text AND e.employee_id = ANY(sqlc.arg(employee_ids)::text[])
ORDER BY e.employee_id, e.work_date, e.period_no;

-- ── entry save and findings (BR12, BR14, BR32, BR34) ──────────────────────────

-- name: ListEntryEmployees :many
SELECT id, company_id FROM employees WHERE id = ANY(sqlc.arg(employee_ids)::text[]);

-- name: ListDoubleAssignments :many
-- Live entries of the employees in the period that belong to another chain (another location or period start).
-- Live means an open revision (DRAFT, SUBMITTED, APPROVED) or the current LOCKED one (BR33). The caller keeps the pairs
-- that the save body holds.
SELECT x.employee_id, x.work_date
FROM schedule_roster_entries x
JOIN schedule_rosters r ON r.id = x.roster_id
WHERE NOT (r.location_id = sqlc.arg(location_id)::text AND r.period_start = sqlc.arg(period_start)::date)
  AND x.employee_id = ANY(sqlc.arg(employee_ids)::text[])
  AND x.work_date BETWEEN sqlc.arg(period_start)::date AND sqlc.arg(period_end)::date
  AND (r.status IN ('DRAFT', 'SUBMITTED', 'APPROVED') OR r.is_current);

-- name: InsertRosterEntries :exec
-- A batch insert of the whole save body (no query per row). An empty shift id is a day off.
INSERT INTO schedule_roster_entries (roster_id, employee_id, work_date, period_no, shift_id, pattern_version_id, is_day_off,
                                     work_mode, wfa_area_id, updated_at)
SELECT sqlc.arg(roster_id)::text, (sqlc.arg(employee_ids)::text[])[i], (sqlc.arg(work_dates)::date[])[i],
       (sqlc.arg(period_nos)::int[])[i], NULLIF((sqlc.arg(shift_ids)::text[])[i], ''),
       NULLIF(sqlc.arg(pattern_version_id)::text, ''),
       ((sqlc.arg(shift_ids)::text[])[i] = '' AND (sqlc.arg(work_modes)::text[])[i] = ''),
       NULLIF((sqlc.arg(work_modes)::text[])[i], '')::schedule_work_mode, NULLIF((sqlc.arg(area_ids)::text[])[i], ''), now()
FROM generate_series(1, cardinality(sqlc.arg(employee_ids)::text[])) AS i;

-- name: ListWfaAreas :many
-- The Area WFA items that exist among the ids (BR49). An id of another list kind is not returned (AB21).
SELECT id, active FROM reference_list_items WHERE kind = 'wfa_area' AND id = ANY(sqlc.arg(ids)::text[]);

-- name: ListFindingRows :many
-- One row per entry with the facts that the conflict rules need: shift window, employee state, and the effective
-- placement location and zone on the date.
SELECT x.employee_id, x.work_date, x.period_no::int AS period_no, COALESCE(x.work_mode::text, '')::text AS work_mode,
       x.is_day_off, COALESCE(s.start_time::text, '')::text AS start_time, COALESCE(s.end_time::text, '')::text AS end_time,
       COALESCE(s.ends_next_day, false) AS ends_next_day, e.status::text AS employee_status,
       COALESCE(pl.location_id, '')::text AS placement_location_id, COALESCE(pl.time_zone, '')::text AS placement_zone
FROM schedule_roster_entries x
JOIN employees e ON e.id = x.employee_id
LEFT JOIN schedule_shifts s ON s.id = x.shift_id
LEFT JOIN LATERAL (
    SELECT ea.location_id, l.time_zone
    FROM employee_assignments ea JOIN locations l ON l.id = ea.location_id
    WHERE ea.employee_id = x.employee_id AND ea.cancelled_at IS NULL AND ea.period @> x.work_date
    ORDER BY ea.priority, ea.id
    LIMIT 1) pl ON true
WHERE x.roster_id = sqlc.arg(roster_id)::text
ORDER BY x.employee_id, x.work_date, x.period_no;

-- name: ListEmptyShiftCells :many
-- EMPTY_SHIFT: a board employee and a date with no entry, where the employee has no live non-SHIFT assignment of its own.
SELECT b.id AS employee_id, d::date AS work_date
FROM employees b
CROSS JOIN generate_series(sqlc.arg(period_start)::date, sqlc.arg(period_end)::date, '1 day'::interval) AS d
WHERE b.company_id = sqlc.arg(company_id)::text AND b.status = 'ACTIVE'
  AND EXISTS (SELECT 1 FROM employee_assignments ea
              WHERE ea.employee_id = b.id AND ea.cancelled_at IS NULL AND ea.location_id = sqlc.arg(location_id)::text
                AND ea.period @> d::date)
  AND NOT EXISTS (SELECT 1 FROM schedule_roster_entries x WHERE x.roster_id = sqlc.arg(roster_id)::text AND x.employee_id = b.id AND x.work_date = d::date)
  AND NOT EXISTS (SELECT 1 FROM schedule_assignments a JOIN schedule_patterns p ON p.id = a.pattern_id
                  WHERE a.target_level = 'EMPLOYEE' AND a.employee_id = b.id AND a.cancelled_at IS NULL
                    AND a.period @> d::date AND p.pattern_type <> 'SHIFT')
ORDER BY b.id, d;

-- ── roster state machine (BR13, BR15, BR23, BR33) ─────────────────────────────

-- name: DeleteWarnReasons :exec
DELETE FROM schedule_roster_warn_reasons WHERE roster_id = sqlc.arg(roster_id)::text;

-- name: InsertWarnReason :exec
INSERT INTO schedule_roster_warn_reasons (roster_id, rule_code, reason, created_by_account_id)
VALUES (sqlc.arg(roster_id)::text, sqlc.arg(rule_code)::schedule_rule_code, sqlc.arg(reason)::text, sqlc.arg(account_id)::text);

-- name: SubmitRoster :execrows
-- DRAFT to SUBMITTED. The row version guards a stale screen (D12).
UPDATE schedule_rosters
SET status = 'SUBMITTED', row_version = row_version + 1, submitted_at = now(), submitted_by_account_id = sqlc.arg(account_id)::text,
    updated_by_account_id = sqlc.arg(account_id)::text, updated_at = now()
WHERE id = sqlc.arg(id)::text AND status = 'DRAFT' AND row_version = sqlc.arg(row_version)::int;

-- name: ReturnRoster :execrows
-- SUBMITTED to DRAFT with the reason.
UPDATE schedule_rosters
SET status = 'DRAFT', row_version = row_version + 1, return_reason = sqlc.arg(reason)::text,
    updated_by_account_id = sqlc.arg(account_id)::text, updated_at = now()
WHERE id = sqlc.arg(id)::text AND status = 'SUBMITTED';

-- name: ApproveRoster :execrows
-- SUBMITTED to APPROVED. A second concurrent decision matches no row.
UPDATE schedule_rosters
SET status = 'APPROVED', row_version = row_version + 1, approved_at = now(), approved_by_account_id = sqlc.arg(account_id)::text,
    updated_by_account_id = sqlc.arg(account_id)::text, updated_at = now()
WHERE id = sqlc.arg(id)::text AND status = 'SUBMITTED';

-- name: CurrentRevisionOfChain :one
SELECT id FROM schedule_rosters
WHERE location_id = sqlc.arg(location_id)::text AND period_start = sqlc.arg(period_start)::date AND is_current;

-- name: LatestRevisionOfChain :one
-- The revision that the board shows: the current LOCKED one, else the highest revision (the open one).
SELECT id FROM schedule_rosters
WHERE location_id = sqlc.arg(location_id)::text AND period_start = sqlc.arg(period_start)::date
ORDER BY is_current DESC, revision_no DESC
LIMIT 1;

-- name: ClearCurrentOfChain :exec
UPDATE schedule_rosters SET is_current = false, updated_at = now()
WHERE location_id = sqlc.arg(location_id)::text AND period_start = sqlc.arg(period_start)::date AND is_current;

-- name: LockRosterRevision :execrows
-- APPROVED to LOCKED and current. The caller clears the old current row first, in the same transaction (BR33).
UPDATE schedule_rosters
SET status = 'LOCKED', is_current = true, row_version = row_version + 1, locked_at = now(), locked_by_account_id = sqlc.arg(account_id)::text,
    updated_by_account_id = sqlc.arg(account_id)::text, updated_at = now()
WHERE id = sqlc.arg(id)::text AND status = 'APPROVED';

-- name: InsertRosterNotices :many
-- One notice per employee and roster (BR23). The affected employees are all employees of the roster when there is no
-- previous revision, otherwise the employees whose entry differs from it. A re-run inserts nothing.
INSERT INTO schedule_roster_notices (roster_id, employee_id)
SELECT sqlc.arg(roster_id)::text, a.employee_id
FROM (
  SELECT DISTINCT x.employee_id FROM schedule_roster_entries x
  WHERE x.roster_id = sqlc.arg(roster_id)::text
    AND (sqlc.arg(previous_id)::text = '' OR NOT EXISTS (
          SELECT 1 FROM schedule_roster_entries p
          WHERE p.roster_id = sqlc.arg(previous_id)::text AND p.employee_id = x.employee_id AND p.work_date = x.work_date
            AND p.period_no = x.period_no AND p.is_day_off = x.is_day_off AND COALESCE(p.shift_id, '') = COALESCE(x.shift_id, '')
            AND p.work_mode IS NOT DISTINCT FROM x.work_mode AND COALESCE(p.wfa_area_id, '') = COALESCE(x.wfa_area_id, '')))
  UNION
  SELECT DISTINCT p.employee_id FROM schedule_roster_entries p
  WHERE sqlc.arg(previous_id)::text <> '' AND p.roster_id = sqlc.arg(previous_id)::text
    AND NOT EXISTS (
          SELECT 1 FROM schedule_roster_entries x
          WHERE x.roster_id = sqlc.arg(roster_id)::text AND x.employee_id = p.employee_id AND x.work_date = p.work_date
            AND x.period_no = p.period_no AND x.is_day_off = p.is_day_off AND COALESCE(x.shift_id, '') = COALESCE(p.shift_id, '')
            AND x.work_mode IS NOT DISTINCT FROM p.work_mode AND COALESCE(x.wfa_area_id, '') = COALESCE(p.wfa_area_id, ''))
) a
ON CONFLICT DO NOTHING
RETURNING employee_id;

-- name: OpenRevisionOfChain :one
-- The one open revision (DRAFT, SUBMITTED, or APPROVED) of a chain (BR33).
SELECT id FROM schedule_rosters
WHERE location_id = sqlc.arg(location_id)::text AND period_start = sqlc.arg(period_start)::date
  AND status IN ('DRAFT', 'SUBMITTED', 'APPROVED');

-- name: InsertRevision :one
-- The next revision of the chain, a copy of the source head. A NORMAL revision is a DRAFT. A CORRECTION is LOCKED and
-- current at once and holds the reason (BR18); the caller clears the old current row first. The unique indexes of
-- one open revision and one current revision refuse a race (BR33).
INSERT INTO schedule_rosters (location_id, period_start, period_end, revision_no, revision_kind, status, previous_revision_id,
                              is_current, pattern_version_id, pattern_type, correction_reason, locked_at, locked_by_account_id,
                              created_by_account_id, updated_by_account_id, updated_at)
SELECT s.location_id, s.period_start, s.period_end,
       (SELECT max(m.revision_no) + 1 FROM schedule_rosters m WHERE m.location_id = s.location_id AND m.period_start = s.period_start),
       sqlc.arg(kind)::text::schedule_revision_kind,
       CASE WHEN sqlc.arg(kind)::text = 'CORRECTION' THEN 'LOCKED' ELSE 'DRAFT' END::schedule_roster_status,
       s.id, sqlc.arg(kind)::text = 'CORRECTION', s.pattern_version_id, s.pattern_type,
       NULLIF(sqlc.arg(reason)::text, ''),
       CASE WHEN sqlc.arg(kind)::text = 'CORRECTION' THEN now() END,
       CASE WHEN sqlc.arg(kind)::text = 'CORRECTION' THEN sqlc.arg(account_id)::text END,
       sqlc.arg(account_id)::text, sqlc.arg(account_id)::text, now()
FROM schedule_rosters s
WHERE s.id = sqlc.arg(source_id)::text
RETURNING id, revision_no, status::text AS status, is_current, row_version;

-- name: CopyRosterEntries :exec
-- Copies every entry of the source revision into the new revision (BR16). Both rows hold the same pattern version.
INSERT INTO schedule_roster_entries (roster_id, employee_id, work_date, period_no, shift_id, pattern_version_id, is_day_off,
                                     work_mode, wfa_area_id, updated_at)
SELECT sqlc.arg(roster_id)::text, x.employee_id, x.work_date, x.period_no, x.shift_id, x.pattern_version_id, x.is_day_off,
       x.work_mode, x.wfa_area_id, now()
FROM schedule_roster_entries x
WHERE x.roster_id = sqlc.arg(source_id)::text;

-- name: ListEmployeeAccounts :many
SELECT account_id FROM employees WHERE id = ANY(sqlc.arg(employee_ids)::text[]) AND account_id IS NOT NULL;

-- name: TouchRoster :one
-- Bumps the row version and the actor of a DRAFT write; answers the new row version.
UPDATE schedule_rosters SET row_version = row_version + 1, updated_by_account_id = sqlc.arg(account_id)::text, updated_at = now()
WHERE id = sqlc.arg(id)::text
RETURNING row_version;

-- ── bulk fill (BR36, BR53, BR60) ──────────────────────────────────────────────

-- name: ListChainRows :many
-- Every revision of the chains of one location in a range of period starts, the head first: the current LOCKED
-- revision, else the highest one (same order as LatestRevisionOfChain).
SELECT id, period_start, period_end, revision_no, status::text AS status, is_current, row_version, pattern_version_id
FROM schedule_rosters
WHERE location_id = sqlc.arg(location_id)::text AND period_start BETWEEN sqlc.arg(from_start)::date AND sqlc.arg(until_start)::date
ORDER BY period_start, is_current DESC, revision_no DESC;

-- name: ListBoardPresence :many
-- For each period (start, end, and the roster id of its chain head or an empty text) and each employee of the company
-- in the list: the employee status and whether the employee is on the board list of that period. The rule is the one
-- of ListBoardEmployees. One batched read for the whole range (no query per period).
SELECT p.period_start::date AS period_start, e.id AS employee_id, e.status::text AS status,
       (EXISTS (SELECT 1 FROM schedule_roster_entries x WHERE x.roster_id = p.roster_id AND x.employee_id = e.id)
        OR (e.status = 'ACTIVE' AND EXISTS (
              SELECT 1 FROM employee_assignments ea
              WHERE ea.employee_id = e.id AND ea.cancelled_at IS NULL AND ea.location_id = sqlc.arg(location_id)::text
                AND ea.period && daterange(p.period_start, p.period_end + 1))))::boolean AS on_board
FROM generate_series(1, cardinality(sqlc.arg(starts)::date[])) AS i
CROSS JOIN LATERAL (SELECT (sqlc.arg(starts)::date[])[i] AS period_start, (sqlc.arg(ends)::date[])[i] AS period_end,
                           (sqlc.arg(roster_ids)::text[])[i] AS roster_id) AS p
CROSS JOIN employees e
WHERE e.id = ANY(sqlc.arg(employee_ids)::text[]) AND e.company_id = sqlc.arg(company_id)::text;

-- name: GetRequestResult :one
-- The stored answer of a bulk fill (BR32): the replay of a retry returns it.
SELECT result FROM schedule_requests
WHERE actor_account_id = sqlc.arg(actor_account_id)::text AND idempotency_key = sqlc.arg(idempotency_key)::text;

-- name: SetRequestResult :exec
UPDATE schedule_requests SET result = sqlc.arg(result)::jsonb
WHERE actor_account_id = sqlc.arg(actor_account_id)::text AND idempotency_key = sqlc.arg(idempotency_key)::text;

-- ── Siklus (BR52) ─────────────────────────────────────────────────────────────

-- name: InsertCycle :one
INSERT INTO schedule_cycles (location_id, name, weeks, anchor_date, created_by_account_id, updated_by_account_id, updated_at)
VALUES (sqlc.arg(location_id)::text, sqlc.arg(name)::text, sqlc.arg(weeks)::int, sqlc.arg(anchor_date)::date,
        sqlc.arg(account_id)::text, sqlc.arg(account_id)::text, now())
RETURNING id;

-- name: GetCycle :one
SELECT c.id, c.location_id, c.name, c.weeks, c.anchor_date, c.active, c.row_version, c.updated_at,
       l.company_id, l.code AS location_code, l.name AS location_name, l.time_zone
FROM schedule_cycles c JOIN locations l ON l.id = c.location_id
WHERE c.id = sqlc.arg(id)::text;

-- name: LockCycle :one
-- The row lock of a replace or a state change (D14).
SELECT c.id, c.location_id, c.active, c.row_version, l.company_id
FROM schedule_cycles c JOIN locations l ON l.id = c.location_id
WHERE c.id = sqlc.arg(id)::text FOR UPDATE OF c;

-- name: UpdateCycleHeader :execrows
-- D12: the row version is part of the WHERE. Zero rows means a stale version. The name key may raise 23505.
UPDATE schedule_cycles
SET name = sqlc.arg(name)::text, weeks = sqlc.arg(weeks)::int, anchor_date = sqlc.arg(anchor_date)::date,
    row_version = row_version + 1, updated_by_account_id = sqlc.arg(account_id)::text, updated_at = now()
WHERE id = sqlc.arg(id)::text AND row_version = sqlc.arg(row_version)::int;

-- name: SetCycleActive :execrows
-- Zero rows means the Siklus already has that state (a repeat answers 200).
UPDATE schedule_cycles
SET active = sqlc.arg(active)::boolean, row_version = row_version + 1, updated_by_account_id = sqlc.arg(account_id)::text, updated_at = now()
WHERE id = sqlc.arg(id)::text AND active <> sqlc.arg(active)::boolean;

-- name: DeleteCycleMembers :exec
-- The cells go with the members (FK cascade). The cycle row itself is never deleted (D11).
DELETE FROM schedule_cycle_members WHERE cycle_id = sqlc.arg(cycle_id)::text;

-- name: InsertCycleMembers :exec
INSERT INTO schedule_cycle_members (cycle_id, employee_id)
SELECT sqlc.arg(cycle_id)::text, unnest(sqlc.arg(employee_ids)::text[]);

-- name: InsertCycleCells :exec
-- A batch insert of all cells (no query per row). An empty shift code, mode, or area is NULL.
INSERT INTO schedule_cycle_cells (cycle_id, employee_id, day_no, period_no, shift_code, is_day_off, work_mode, wfa_area_id)
SELECT sqlc.arg(cycle_id)::text, (sqlc.arg(employee_ids)::text[])[i], (sqlc.arg(day_nos)::int[])[i], (sqlc.arg(period_nos)::int[])[i],
       NULLIF((sqlc.arg(shift_codes)::text[])[i], ''), (sqlc.arg(day_offs)::boolean[])[i],
       NULLIF((sqlc.arg(work_modes)::text[])[i], '')::schedule_work_mode, NULLIF((sqlc.arg(area_ids)::text[])[i], '')
FROM generate_series(1, cardinality(sqlc.arg(employee_ids)::text[])) AS i;

-- name: ListCycleMembers :many
SELECT e.id, e.employee_number, e.full_name
FROM schedule_cycle_members m JOIN employees e ON e.id = m.employee_id
WHERE m.cycle_id = sqlc.arg(cycle_id)::text
ORDER BY e.full_name, e.id;

-- name: ListCycleCells :many
SELECT x.employee_id, x.day_no, x.period_no::int AS period_no, x.shift_code, x.is_day_off,
       COALESCE(x.work_mode::text, '')::text AS work_mode, x.wfa_area_id, COALESCE(ai.name, '')::text AS wfa_area_name
FROM schedule_cycle_cells x
LEFT JOIN reference_list_items ai ON ai.id = x.wfa_area_id
WHERE x.cycle_id = sqlc.arg(cycle_id)::text
ORDER BY x.employee_id, x.day_no, x.period_no;

-- name: ListCycles :many
-- The page of Siklus inside the company scope. A team lead sees its own location only (restrict_location).
SELECT c.id, c.name, c.weeks, c.anchor_date, c.active, c.row_version, l.id AS location_id, l.code AS location_code,
       l.name AS location_name, l.time_zone, l.company_id,
       (SELECT count(*) FROM schedule_cycle_members m WHERE m.cycle_id = c.id)::int AS member_count,
       count(*) OVER () AS total
FROM schedule_cycles c JOIN locations l ON l.id = c.location_id
WHERE (sqlc.arg(scope_all)::boolean OR l.company_id = ANY(sqlc.arg(company_ids)::text[]))
  AND (NOT sqlc.arg(restrict_location)::boolean OR c.location_id = sqlc.arg(own_location_id)::text)
  AND (sqlc.arg(location_id)::text = '' OR c.location_id = sqlc.arg(location_id)::text)
  AND (sqlc.narg(active)::boolean IS NULL OR c.active = sqlc.narg(active)::boolean)
  AND (sqlc.arg(search)::text = '' OR strpos(lower(c.name), lower(sqlc.arg(search)::text)) > 0)
ORDER BY lower(c.name), c.id
LIMIT sqlc.arg(take)::int OFFSET sqlc.arg(skip)::int;

-- ── roster list, revision read, own primary location (T19, T62) ───────────────

-- name: ListRosters :many
-- One row for each revision of a chain inside the company scope. restrict_location limits a team lead to the own
-- location (BR24). The status filter lets the sidebar count use take = 1 (BR55).
SELECT r.id, r.revision_no, r.revision_kind::text AS revision_kind, r.status::text AS status, r.is_current,
       r.period_start, r.period_end, l.id AS location_id, l.code AS location_code, l.name AS location_name,
       l.company_id, l.time_zone,
       (SELECT count(DISTINCT e.employee_id) FROM schedule_roster_entries e WHERE e.roster_id = r.id)::int AS employee_count,
       count(*) OVER () AS total
FROM schedule_rosters r JOIN locations l ON l.id = r.location_id
WHERE (sqlc.arg(scope_all)::boolean OR l.company_id = ANY(sqlc.arg(company_ids)::text[]))
  AND (NOT sqlc.arg(restrict_location)::boolean OR l.id = sqlc.arg(own_location_id)::text)
  AND (sqlc.arg(location_id)::text = '' OR l.id = sqlc.arg(location_id)::text)
  AND (sqlc.arg(company_id)::text = '' OR l.company_id = sqlc.arg(company_id)::text)
  AND (sqlc.arg(status)::text = '' OR r.status::text = sqlc.arg(status)::text)
  AND (sqlc.narg(period_from)::date IS NULL OR r.period_start >= sqlc.narg(period_from)::date)
  AND (sqlc.narg(period_to)::date IS NULL OR r.period_start <= sqlc.narg(period_to)::date)
ORDER BY r.period_start DESC, l.code, r.revision_no DESC, r.id
LIMIT sqlc.arg(take)::int OFFSET sqlc.arg(skip)::int;

-- name: RosterRevisionOfChain :one
-- The roster row of one revision number in the chain of a location and a period start (GET /rosters/{id}?revision=).
SELECT id FROM schedule_rosters
WHERE location_id = sqlc.arg(location_id)::text AND period_start = sqlc.arg(period_start)::date
  AND revision_no = sqlc.arg(revision_no)::int;

-- name: OwnPrimaryLocation :one
-- The location and the company of the primary placement (assignment type code from platform/placement) that applies
-- on the date for the employee that owns the account (BR55, AC156). No row: no employee or no primary placement.
SELECT l.id AS location_id, l.name AS location_name, e.company_id
FROM employees e
JOIN employee_assignments ea ON ea.employee_id = e.id AND ea.cancelled_at IS NULL AND ea.period @> sqlc.arg(on_date)::date
JOIN reference_list_items t ON t.id = ea.assignment_type_id AND t.kind = 'assignment_type' AND t.code = sqlc.arg(type_code)::text
JOIN locations l ON l.id = ea.location_id
WHERE e.account_id = sqlc.arg(account_id)::text
ORDER BY ea.priority DESC, lower(ea.period) DESC, ea.id
LIMIT 1;

-- ── CSV import of assignments (BR40 to BR45): batched reads of the preview, one query for each kind of key (D09) ──

-- name: ImportCompaniesByCode :many
SELECT id, code FROM companies WHERE code = ANY(sqlc.arg(codes)::text[]);

-- name: ImportPatternsByName :many
-- Every pattern of the companies whose lower-case name is in the list. The caller matches the pair (company, name).
SELECT id, company_id, lower(name)::text AS name_key
FROM schedule_patterns
WHERE company_id = ANY(sqlc.arg(company_ids)::text[]) AND lower(name) = ANY(sqlc.arg(names)::text[]);

-- name: ImportLocationsByCode :many
SELECT id, company_id, code FROM locations
WHERE company_id = ANY(sqlc.arg(company_ids)::text[]) AND code = ANY(sqlc.arg(codes)::text[]);

-- name: ImportEmployeesByNumber :many
SELECT id, company_id, employee_number FROM employees WHERE employee_number = ANY(sqlc.arg(numbers)::text[]);

-- name: ImportEmployeeTypesByCode :many
SELECT id, code FROM reference_list_items WHERE kind = 'employee_type' AND code = ANY(sqlc.arg(codes)::text[]);

-- name: ImportDivisionsByName :many
-- A division name is unique only under one parent, so one name can match several rows (Q-I1: TARGET_AMBIGUOUS).
SELECT id, lower(name)::text AS name_key FROM divisions
WHERE deleted_at IS NULL AND lower(name) = ANY(sqlc.arg(names)::text[]);

-- name: ImportPositionsByName :many
SELECT id, lower(name)::text AS name_key FROM positions WHERE lower(name) = ANY(sqlc.arg(names)::text[]);

-- name: ImportActorEmail :one
-- The email of the account that uploaded the file: the job logs its activity lines under it (BR45). The args hold the id only.
SELECT email FROM accounts WHERE id = sqlc.arg(id)::text;

-- name: CloseOpenAssignmentsBulk :many
-- One statement for a chunk: each pair closes the live open-ended row of the target at the new start (BR3). The caller
-- sends one pair for each live row, so no target matches two pairs.
UPDATE schedule_assignments a
SET period = daterange(lower(a.period), u.valid_until), updated_at = now()
FROM unnest(sqlc.arg(company_ids)::text[]) WITH ORDINALITY AS k(company_id, n)
JOIN unnest(sqlc.arg(target_keys)::text[]) WITH ORDINALITY AS t(target_key, n) ON t.n = k.n
JOIN unnest(sqlc.arg(valid_untils)::date[]) WITH ORDINALITY AS u(valid_until, n) ON u.n = k.n
WHERE a.company_id = k.company_id AND a.target_key = t.target_key AND a.cancelled_at IS NULL
  AND upper_inf(a.period) AND lower(a.period) < u.valid_until
RETURNING a.id, lower(a.period)::date AS valid_from, upper(a.period)::date AS valid_until;

-- name: InsertAssignmentsBulk :execrows
-- One statement for a chunk. `target_ids` holds an empty text for a COMPANY target. An overlap that the re-check did not
-- see raises 23P01 and the caller replays the chunk row by row (D03, D09).
INSERT INTO schedule_assignments (company_id, pattern_id, target_level, location_id, division_id, position_id,
                                  employee_type_id, employee_id, period, updated_at)
SELECT k.company_id, p.pattern_id, l.target_level::schedule_target_level,
       CASE WHEN l.target_level = 'LOCATION' THEN t.target_id END,
       CASE WHEN l.target_level = 'DIVISION' THEN t.target_id END,
       CASE WHEN l.target_level = 'POSITION' THEN t.target_id END,
       CASE WHEN l.target_level = 'EMPLOYEE_TYPE' THEN t.target_id END,
       CASE WHEN l.target_level = 'EMPLOYEE' THEN t.target_id END,
       daterange(f.valid_from, u.valid_until), now()
FROM unnest(sqlc.arg(company_ids)::text[]) WITH ORDINALITY AS k(company_id, n)
JOIN unnest(sqlc.arg(pattern_ids)::text[]) WITH ORDINALITY AS p(pattern_id, n) ON p.n = k.n
JOIN unnest(sqlc.arg(target_levels)::text[]) WITH ORDINALITY AS l(target_level, n) ON l.n = k.n
JOIN unnest(sqlc.arg(target_ids)::text[]) WITH ORDINALITY AS t(target_id, n) ON t.n = k.n
JOIN unnest(sqlc.arg(valid_froms)::date[]) WITH ORDINALITY AS f(valid_from, n) ON f.n = k.n
JOIN unnest(sqlc.arg(valid_untils)::date[]) WITH ORDINALITY AS u(valid_until, n) ON u.n = k.n;

-- name: ImportLiveAssignments :many
-- The live periods of the resolved targets, for the overlap check of the preview and of the job.
SELECT company_id, target_key, lower(period)::date AS valid_from, upper(period)::date AS valid_until
FROM schedule_assignments
WHERE cancelled_at IS NULL AND company_id = ANY(sqlc.arg(company_ids)::text[]) AND target_key = ANY(sqlc.arg(target_keys)::text[]);

-- ── day exceptions (docs/modules/schedule/delta-time-off.md §1, §2; plan T26) ─────────────────────────────────────
-- The reader of the live exception is in platform/plannedwork (GetLiveDayException). These queries write.

-- name: GetDayExceptionByRequest :one
-- The first exception of a request on a date, also a cancelled one. The unique key has no cancelled_at condition,
-- so a replay of Apply after Remove finds the cancelled row and never revives it.
SELECT id FROM schedule_day_exceptions
WHERE request_id = sqlc.arg(request_id)::text AND work_date = sqlc.arg(work_date)::date;

-- name: InsertDayException :one
INSERT INTO schedule_day_exceptions (employee_id, work_date, kind, custom_start, custom_end, reason, source, request_id, created_by_account_id)
VALUES (sqlc.arg(employee_id)::text, sqlc.arg(work_date)::date, sqlc.arg(kind)::text, sqlc.narg(custom_start)::time, sqlc.narg(custom_end)::time,
        sqlc.arg(reason)::text, 'REQUEST', sqlc.arg(request_id)::text, sqlc.arg(created_by_account_id)::text)
RETURNING id;

-- name: ListLiveDayExceptionsOfRequest :many
-- The live rows of a request on the given dates. The request_id key serves the lookup.
SELECT id, employee_id, work_date FROM schedule_day_exceptions
WHERE request_id = sqlc.arg(request_id)::text AND work_date = ANY(sqlc.arg(work_dates)::date[]) AND cancelled_at IS NULL;

-- name: CancelDayExceptions :many
-- Sets cancelled_at on the live rows. A row that is already cancelled does not match, so a replay changes nothing.
UPDATE schedule_day_exceptions
SET cancelled_at = now(), cancelled_by_account_id = sqlc.arg(actor_account_id)::text
WHERE id = ANY(sqlc.arg(ids)::text[]) AND cancelled_at IS NULL
RETURNING id, employee_id, work_date;

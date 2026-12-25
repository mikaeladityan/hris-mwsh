-- Queries of the planned-work reader (docs/modules/schedule/data.md → Queries; plan T9, T10). The reader never
-- writes and takes no lock. The caller passes the DBTX, so every read runs in the caller's transaction (A08).
-- Local times come out as "HH24:MI" text: they are local times with no zone (BR1).

-- ── roster entry (BR5, BR33) ──────────────────────────────────────────────────

-- name: ListEffectiveRosterEntries :many
-- The roster entries of one employee on one date that readers may use. A chain with a current LOCKED revision
-- (is_current) is read from that revision only; a chain with no current row is read from its APPROVED revision.
-- A DRAFT or SUBMITTED revision and an old LOCKED revision never count (BR5, BR33). One date holds one row for
-- each period (BR62, period_no 1 to 3); two rows with the same period_no mean a broken invariant (BR12): the
-- reader answers AMBIGUOUS. A work-mode entry has no shift: its hours come from the pattern day (BR46).
SELECT e.id AS entry_id,
       e.roster_id,
       r.revision_no,
       r.pattern_version_id,
       e.is_day_off,
       e.period_no::int AS period_no,
       (e.shift_id IS NOT NULL)::boolean AS has_shift,
       COALESCE(e.work_mode::text, '')::text AS work_mode,
       COALESCE(e.wfa_area_id, '')::text AS wfa_area_id,
       COALESCE(ai.name, '')::text AS wfa_area_name,
       COALESCE(s.ends_next_day, false)::boolean AS ends_next_day,
       COALESCE(s.code, '')::text AS shift_code,
       COALESCE(to_char(s.start_time, 'HH24:MI'), '')::text AS local_start,
       COALESCE(to_char(s.end_time, 'HH24:MI'), '')::text AS local_end,
       COALESCE((EXTRACT(EPOCH FROM (s.end_time - s.start_time))::int / 60)
                + CASE WHEN s.ends_next_day THEN 1440 ELSE 0 END, 0)::int AS planned_minutes,
       COALESCE(s.break_minutes, 0)::int AS break_minutes,
       COALESCE(s.break_paid, false)::boolean AS break_paid
FROM schedule_roster_entries e
JOIN schedule_rosters r ON r.id = e.roster_id
LEFT JOIN schedule_shifts s ON s.id = e.shift_id
LEFT JOIN reference_list_items ai ON ai.id = e.wfa_area_id
WHERE e.employee_id = sqlc.arg(employee_id)::text
  AND e.work_date = sqlc.arg(work_date)::date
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
ORDER BY e.period_no, r.period_start, r.revision_no, e.id;

-- name: ListEffectiveRosterEntriesRange :many
-- The usable entries of one employee over a range of dates, for NextPlannedStart and for the range reads of T78
-- (same visibility rule and same columns as above, plus work_date).
SELECT e.work_date,
       e.id AS entry_id,
       e.roster_id,
       r.revision_no,
       r.pattern_version_id,
       e.is_day_off,
       e.period_no::int AS period_no,
       (e.shift_id IS NOT NULL)::boolean AS has_shift,
       COALESCE(e.work_mode::text, '')::text AS work_mode,
       COALESCE(e.wfa_area_id, '')::text AS wfa_area_id,
       COALESCE(ai.name, '')::text AS wfa_area_name,
       COALESCE(s.ends_next_day, false)::boolean AS ends_next_day,
       COALESCE(s.code, '')::text AS shift_code,
       COALESCE(to_char(s.start_time, 'HH24:MI'), '')::text AS local_start,
       COALESCE(to_char(s.end_time, 'HH24:MI'), '')::text AS local_end,
       COALESCE((EXTRACT(EPOCH FROM (s.end_time - s.start_time))::int / 60)
                + CASE WHEN s.ends_next_day THEN 1440 ELSE 0 END, 0)::int AS planned_minutes,
       COALESCE(s.break_minutes, 0)::int AS break_minutes,
       COALESCE(s.break_paid, false)::boolean AS break_paid
FROM schedule_roster_entries e
JOIN schedule_rosters r ON r.id = e.roster_id
LEFT JOIN schedule_shifts s ON s.id = e.shift_id
LEFT JOIN reference_list_items ai ON ai.id = e.wfa_area_id
WHERE e.employee_id = sqlc.arg(employee_id)::text
  AND e.work_date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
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
ORDER BY e.work_date, e.period_no, r.period_start, r.revision_no, e.id;

-- ── assignment by level (BR4, BR6) ────────────────────────────────────────────

-- name: ListCoveringAssignmentsRange :many
-- The live assignments of the company that overlap a range of dates and target the employee at any level, with their
-- validity, so that the caller picks the winner for each date (NextPlannedStart; one read, no query per day).
WITH RECURSIVE division_chain AS (
    SELECT d.id, d.parent_id, 0 AS depth
    FROM divisions d
    WHERE d.id = sqlc.arg(division_id)::text
    UNION ALL
    SELECT p.id, p.parent_id, c.depth + 1
    FROM divisions p
    JOIN division_chain c ON p.id = c.parent_id
    WHERE c.depth < 50
)
SELECT a.id,
       a.pattern_id,
       a.target_level::text AS target_level,
       COALESCE(dc.depth, 0)::int AS depth,
       COALESCE(lower(a.period), '0001-01-01'::date)::date AS valid_from,
       COALESCE(upper(a.period), '9999-12-31'::date)::date AS valid_until
FROM schedule_assignments a
LEFT JOIN division_chain dc ON a.target_level = 'DIVISION' AND a.division_id = dc.id
WHERE a.company_id = sqlc.arg(company_id)::text
  AND a.cancelled_at IS NULL
  AND a.period && daterange(sqlc.arg(from_date)::date, sqlc.arg(to_date)::date + 1)
  AND (
      (a.target_level = 'EMPLOYEE' AND a.employee_id = sqlc.arg(employee_id)::text)
      OR (a.target_level = 'EMPLOYEE_TYPE' AND a.employee_type_id = sqlc.arg(employee_type_id)::text)
      OR (a.target_level = 'POSITION' AND a.position_id = sqlc.arg(position_id)::text)
      OR (a.target_level = 'DIVISION' AND dc.id IS NOT NULL)
      OR (a.target_level = 'LOCATION' AND a.location_id = sqlc.arg(location_id)::text)
      OR a.target_level = 'COMPANY'
  )
ORDER BY a.id;

-- name: ListPatternVersionsRange :many
-- The live versions of the patterns that overlap a range of dates, with the cycle and the validity.
SELECT v.id,
       v.pattern_id,
       v.pattern_type::text AS pattern_type,
       COALESCE(to_char(v.substitute_start, 'HH24:MI'), '')::text AS substitute_start_local,
       COALESCE(to_char(v.substitute_end, 'HH24:MI'), '')::text AS substitute_end_local,
       v.cycle_weeks::int AS cycle_weeks,
       v.cycle_anchor,
       COALESCE(lower(v.period), '0001-01-01'::date)::date AS valid_from,
       COALESCE(upper(v.period), '9999-12-31'::date)::date AS valid_until
FROM schedule_pattern_versions v
WHERE v.pattern_id = ANY(sqlc.arg(pattern_ids)::text[])
  AND v.cancelled_at IS NULL
  AND v.period && daterange(sqlc.arg(from_date)::date, sqlc.arg(to_date)::date + 1);

-- name: ListPatternDaysOfVersions :many
-- The working period rows of the versions (a day off is absent), with the first time of each period.
SELECT d.version_id,
       d.week_no::int AS week_no,
       d.weekday::int AS weekday,
       d.period_no::int AS period_no,
       COALESCE(to_char(COALESCE(d.start_time, d.core_start), 'HH24:MI'), '')::text AS local_start
FROM schedule_pattern_days d
WHERE d.version_id = ANY(sqlc.arg(version_ids)::text[]) AND NOT d.is_day_off
ORDER BY d.version_id, d.week_no, d.weekday, d.period_no;

-- ── assignment by level, single date (BR4, BR6) ───────────────────────────────

-- name: ListCoveringAssignments :many
-- Every live assignment of the company that covers the date and targets the employee, its employee type, its
-- position, its division or an ancestor division, its location, or its company. depth is 0 for the own division
-- and grows for each ancestor (the nearest ancestor wins, BR4). The caller ranks the levels. A parent cycle is cut
-- at depth 50. An empty id never matches a row.
WITH RECURSIVE division_chain AS (
    SELECT d.id, d.parent_id, 0 AS depth
    FROM divisions d
    WHERE d.id = sqlc.arg(division_id)::text
    UNION ALL
    SELECT p.id, p.parent_id, c.depth + 1
    FROM divisions p
    JOIN division_chain c ON p.id = c.parent_id
    WHERE c.depth < 50
)
SELECT a.id,
       a.pattern_id,
       a.target_level::text AS target_level,
       COALESCE(dc.depth, 0)::int AS depth
FROM schedule_assignments a
LEFT JOIN division_chain dc ON a.target_level = 'DIVISION' AND a.division_id = dc.id
WHERE a.company_id = sqlc.arg(company_id)::text
  AND a.cancelled_at IS NULL
  AND a.period @> sqlc.arg(work_date)::date
  AND (
      (a.target_level = 'EMPLOYEE' AND a.employee_id = sqlc.arg(employee_id)::text)
      OR (a.target_level = 'EMPLOYEE_TYPE' AND a.employee_type_id = sqlc.arg(employee_type_id)::text)
      OR (a.target_level = 'POSITION' AND a.position_id = sqlc.arg(position_id)::text)
      OR (a.target_level = 'DIVISION' AND dc.id IS NOT NULL)
      OR (a.target_level = 'LOCATION' AND a.location_id = sqlc.arg(location_id)::text)
      OR a.target_level = 'COMPANY'
  )
ORDER BY a.id;

-- ── pattern version and weekday row (BR1, BR2) ────────────────────────────────

-- name: GetPatternVersionAt :one
-- The live version of the pattern on the date. The exclusion constraint of the table allows at most one (BR2).
SELECT v.id,
       v.pattern_type::text AS pattern_type,
       COALESCE(to_char(v.substitute_start, 'HH24:MI'), '')::text AS substitute_start_local,
       COALESCE(to_char(v.substitute_end, 'HH24:MI'), '')::text AS substitute_end_local,
       v.cycle_weeks::int AS cycle_weeks,
       v.cycle_anchor
FROM schedule_pattern_versions v
WHERE v.pattern_id = sqlc.arg(pattern_id)::text
  AND v.cancelled_at IS NULL
  AND v.period @> sqlc.arg(work_date)::date;

-- name: ListPatternDay :many
-- The rows of one weekday of one week of a FIXED or FLEXIBLE version, one row for each period in time order
-- (BR61, BR62). weekday is ISO: 1 is Monday, 7 is Sunday. A day off is a single row.
SELECT d.period_no::int AS period_no,
       d.is_day_off,
       COALESCE(to_char(d.start_time, 'HH24:MI'), '')::text AS start_local,
       COALESCE(to_char(d.end_time, 'HH24:MI'), '')::text AS end_local,
       COALESCE(to_char(d.earliest_start, 'HH24:MI'), '')::text AS earliest_start_local,
       COALESCE(to_char(d.latest_start, 'HH24:MI'), '')::text AS latest_start_local,
       COALESCE(to_char(d.core_start, 'HH24:MI'), '')::text AS core_start_local,
       COALESCE(to_char(d.core_end, 'HH24:MI'), '')::text AS core_end_local,
       COALESCE(d.min_work_minutes, 0)::int AS min_work_minutes,
       COALESCE((EXTRACT(EPOCH FROM (d.end_time - d.start_time))::int / 60), 0)::int AS fixed_minutes,
       d.break_minutes::int AS break_minutes,
       d.break_paid
FROM schedule_pattern_days d
WHERE d.version_id = sqlc.arg(version_id)::text
  AND d.week_no = sqlc.arg(week_no)::smallint
  AND d.weekday = sqlc.arg(weekday)::smallint
ORDER BY d.period_no;

-- name: GetWorkArrangementCode :one
-- The code of a Mode Kerja item (Data Master list work_arrangement). The Settings mapping is keyed by this code (BR48).
SELECT code FROM reference_list_items WHERE kind = 'work_arrangement' AND id = sqlc.arg(id)::text;

-- ── time zone and employment period (BR7, BR39) ───────────────────────────────

-- name: GetLocationTimeZone :one
-- The IANA zone of a location (00003). An empty id matches no row.
SELECT time_zone FROM locations WHERE id = sqlc.arg(id)::text;

-- name: GetEmploymentPeriod :one
-- The facts of the employment period (BR39). inactive_at is the time of the latest INACTIVE row of the status
-- history, or null. It is the temporary end date while employees.resign_date does not exist on this base (N9).
SELECT e.join_date,
       e.status::text AS status,
       (SELECT max(h.created_at) FROM employee_status_history h
         WHERE h.employee_id = e.id AND h.to_status = 'INACTIVE')::timestamptz AS inactive_at
FROM employees e
WHERE e.id = sqlc.arg(id)::text;

-- ── board batch (D09): the pattern day of many employees over a range of dates ──

-- name: ListPlacementBoundaries :many
-- The dates inside a range (after from_date, up to to_date) on which the placement of one of the employees can
-- change: the first date of an assignment period and the first date after its end. PatternInfoBoard splits a range
-- at these dates.
SELECT DISTINCT b::date AS boundary
FROM (
    SELECT lower(period) AS b FROM employee_assignments
    WHERE employee_id = ANY(sqlc.arg(ids)::text[]) AND cancelled_at IS NULL
    UNION ALL
    SELECT upper(period) AS b FROM employee_assignments
    WHERE employee_id = ANY(sqlc.arg(ids)::text[]) AND cancelled_at IS NULL
) t
WHERE b > sqlc.arg(from_date)::date AND b <= sqlc.arg(to_date)::date
ORDER BY 1;

-- name: ListPlacementsBatch :many
-- The effective placement of each employee on one date, in one read (the same choice as GetEffectivePlacement).
SELECT e.id AS employee_id,
       e.company_id,
       COALESCE(a.location_id, '')::text AS location_id,
       COALESCE(a.division_id, '')::text AS division_id,
       COALESCE(a.position_id, '')::text AS position_id,
       COALESCE(a.employee_type_id, '')::text AS employee_type_id,
       COALESCE(a.work_arrangement_id, '')::text AS work_arrangement_id
FROM employees e
LEFT JOIN LATERAL (
    SELECT location_id, division_id, position_id, employee_type_id, work_arrangement_id
    FROM employee_assignments
    WHERE employee_id = e.id AND cancelled_at IS NULL AND period @> sqlc.arg(on_date)::date
    ORDER BY priority DESC, lower(period) DESC
    LIMIT 1
) a ON true
WHERE e.id = ANY(sqlc.arg(ids)::text[]);

-- name: ListCoveringAssignmentsBatch :many
-- ListCoveringAssignmentsRange for many employees in one read. Each employee is matched on its effective placement of
-- on_date. valid_from and valid_until let the caller pick the winner for each date.
WITH RECURSIVE pl AS (
    SELECT e.id AS employee_id, e.company_id,
           COALESCE(a.location_id, '')::text AS location_id,
           COALESCE(a.division_id, '')::text AS division_id,
           COALESCE(a.position_id, '')::text AS position_id,
           COALESCE(a.employee_type_id, '')::text AS employee_type_id
    FROM employees e
    LEFT JOIN LATERAL (
        SELECT location_id, division_id, position_id, employee_type_id
        FROM employee_assignments
        WHERE employee_id = e.id AND cancelled_at IS NULL AND period @> sqlc.arg(on_date)::date
        ORDER BY priority DESC, lower(period) DESC
        LIMIT 1
    ) a ON true
    WHERE e.id = ANY(sqlc.arg(ids)::text[])
), chain AS (
    SELECT pl.employee_id, d.id, d.parent_id, 0 AS depth
    FROM pl JOIN divisions d ON d.id = pl.division_id
    UNION ALL
    SELECT c.employee_id, p.id, p.parent_id, c.depth + 1
    FROM divisions p JOIN chain c ON p.id = c.parent_id
    WHERE c.depth < 50
)
SELECT pl.employee_id,
       a.id,
       a.pattern_id,
       a.target_level::text AS target_level,
       COALESCE(dc.depth, 0)::int AS depth,
       COALESCE(lower(a.period), '0001-01-01'::date)::date AS valid_from,
       COALESCE(upper(a.period), '9999-12-31'::date)::date AS valid_until
FROM pl
JOIN schedule_assignments a ON a.company_id = pl.company_id
LEFT JOIN chain dc ON dc.employee_id = pl.employee_id AND a.target_level = 'DIVISION' AND a.division_id = dc.id
WHERE a.cancelled_at IS NULL
  AND a.period && daterange(sqlc.arg(from_date)::date, sqlc.arg(to_date)::date + 1)
  AND (
      (a.target_level = 'EMPLOYEE' AND a.employee_id = pl.employee_id)
      OR (a.target_level = 'EMPLOYEE_TYPE' AND a.employee_type_id = pl.employee_type_id)
      OR (a.target_level = 'POSITION' AND a.position_id = pl.position_id)
      OR (a.target_level = 'DIVISION' AND dc.id IS NOT NULL)
      OR (a.target_level = 'LOCATION' AND a.location_id = pl.location_id)
      OR a.target_level = 'COMPANY'
  )
ORDER BY pl.employee_id, a.id;

-- name: ListPatternDaySlots :many
-- Every period row of the versions, a day off included, for PatternInfoBoard.
SELECT d.version_id, d.week_no::int AS week_no, d.weekday::int AS weekday, d.period_no::int AS period_no, d.is_day_off
FROM schedule_pattern_days d
WHERE d.version_id = ANY(sqlc.arg(version_ids)::text[])
ORDER BY d.version_id, d.week_no, d.weekday, d.period_no;

-- name: ListWorkArrangementCodes :many
SELECT id, code FROM reference_list_items WHERE kind = 'work_arrangement' AND id = ANY(sqlc.arg(ids)::text[]);

-- ── day exception (T78, docs/modules/schedule/delta-time-off.md §1) ───────────

-- name: GetLiveDayException :one
-- The live day exception of one employee on one date: one day off, or custom hours (local times, no zone). The
-- partial unique key allows at most one live row for the pair (D03). A cancelled row is never read.
SELECT x.id,
       x.kind::text AS kind,
       x.source::text AS source,
       COALESCE(to_char(x.custom_start, 'HH24:MI'), '')::text AS local_start,
       COALESCE(to_char(x.custom_end, 'HH24:MI'), '')::text AS local_end
FROM schedule_day_exceptions x
WHERE x.employee_id = sqlc.arg(employee_id)::text
  AND x.work_date = sqlc.arg(work_date)::date
  AND x.cancelled_at IS NULL;

-- name: ListLiveDayExceptionsRange :many
-- GetLiveDayException for a range of dates of one employee, in one read (no query per day).
SELECT x.work_date,
       x.id,
       x.kind::text AS kind,
       x.source::text AS source,
       COALESCE(to_char(x.custom_start, 'HH24:MI'), '')::text AS local_start,
       COALESCE(to_char(x.custom_end, 'HH24:MI'), '')::text AS local_end
FROM schedule_day_exceptions x
WHERE x.employee_id = sqlc.arg(employee_id)::text
  AND x.work_date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
  AND x.cancelled_at IS NULL
ORDER BY x.work_date;

-- ── pattern day rows of many versions (T78) ───────────────────────────────────

-- name: ListPatternDayRowsOfVersions :many
-- Every row of ListPatternDay for the versions, a day off included, with the version, the week, and the weekday.
-- The range reads cut the rows in memory, so a range of any length costs one read.
SELECT d.version_id,
       d.week_no::int AS week_no,
       d.weekday::int AS weekday,
       d.period_no::int AS period_no,
       d.is_day_off,
       COALESCE(to_char(d.start_time, 'HH24:MI'), '')::text AS start_local,
       COALESCE(to_char(d.end_time, 'HH24:MI'), '')::text AS end_local,
       COALESCE(to_char(d.earliest_start, 'HH24:MI'), '')::text AS earliest_start_local,
       COALESCE(to_char(d.latest_start, 'HH24:MI'), '')::text AS latest_start_local,
       COALESCE(to_char(d.core_start, 'HH24:MI'), '')::text AS core_start_local,
       COALESCE(to_char(d.core_end, 'HH24:MI'), '')::text AS core_end_local,
       COALESCE(d.min_work_minutes, 0)::int AS min_work_minutes,
       COALESCE((EXTRACT(EPOCH FROM (d.end_time - d.start_time))::int / 60), 0)::int AS fixed_minutes,
       d.break_minutes::int AS break_minutes,
       d.break_paid
FROM schedule_pattern_days d
WHERE d.version_id = ANY(sqlc.arg(version_ids)::text[])
ORDER BY d.version_id, d.week_no, d.weekday, d.period_no;

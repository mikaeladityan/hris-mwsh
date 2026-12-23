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

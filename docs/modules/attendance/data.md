# Attendance — Data

Source of truth after migration: the goose files in `apps/api/migrations/` and the sqlc queries in `apps/api/internal/modules/attendance/queries.sql`. This file shows the tables and the decisions, not every column type. Global ERD: `apps/api/docs/DATABASE.md`. Rules: [README](README.md). Flows: [flow.md](flow.md).

Every item is `planned ([plan](../../plans/2026-12-23-attendance.md))`. Ids are `TEXT` uuids (as `employees` and `locations`). Times are `TIMESTAMPTZ(3)` in UTC. A work date is a `DATE` (the local date of the planned start, BR2).

**Migration numbers (final).** The files are `00037` geofence, `00038` records, `00039` corrections, and `00040` attempt work date: the merge of `origin/staging` renumbered them above `00036`. The text below keeps the first numbers `00030` to `00033` as history. The plan reserves `00030` to `00033` (the last number on any branch is `00029`; `feature/announcement` holds `00027`). The contract lock (2026-12-23) wrote three files: `00030` geofence, `00031` devices, records, punches, evidence, breaks, `00032` corrections, anomalies, attempts. The devices table moved to `00031` because a punch has a FK to it. `00033` has no file: the Settings catalog is Go code (`apps/api/internal/platform/hrsettings`), registered by the migrate command at each run, so the nine keys of BR30 need no SQL seed. The BE track adds them there (plan T9). The number `00033` stays free. Whichever branch merges after `feature/session-persistence` (`00034`) renumbers its files.

## Model

```mermaid
erDiagram
    LOCATIONS ||--o{ ATTENDANCE_GEOFENCE_VERSIONS : has
    ATTENDANCE_GEOFENCE_VERSIONS ||--|{ ATTENDANCE_GEOFENCE_ZONES : holds
    EMPLOYEES ||--o{ ATTENDANCE_GEOFENCE_EXCEPTIONS : has
    EMPLOYEES ||--o{ ATTENDANCE_RECORDS : has
    ATTENDANCE_RECORDS ||--o{ ATTENDANCE_PUNCHES : has
    ATTENDANCE_PUNCHES ||--o| ATTENDANCE_PUNCH_EVIDENCE : has
    ATTENDANCE_RECORDS ||--o{ ATTENDANCE_BREAKS : has
    ATTENDANCE_RECORDS ||--o{ ATTENDANCE_CORRECTIONS : has
    ATTENDANCE_RECORDS ||--o{ ATTENDANCE_ANOMALIES : shows
    ATTENDANCE_GEOFENCE_VERSIONS ||--o{ ATTENDANCE_PUNCHES : judged_by
    ACCOUNTS ||--o{ ATTENDANCE_DEVICES : uses
    ACCOUNTS ||--o{ ATTENDANCE_ATTEMPTS : makes
    ATTENDANCE_RECORDS {
        text id PK
        text employee_id FK
        date work_date
        int occurrence_no
        string daily_status
        timestamptz effective_in_at
        timestamptz effective_out_at
        string close_reason
        int row_version
    }
    ATTENDANCE_PUNCHES {
        text id PK
        text record_id FK
        string kind
        timestamptz server_at
        string flags
        uuid idempotency_key
    }
```

## Tables

| Table | Purpose | Key constraints | Indexes | Migration file | Status |
|---|---|---|---|---|---|
| `attendance_geofence_versions` | A version of the zones of one work location (BR11) | FK `location_id` RESTRICT; `valid_from`, `valid_until` (null = open); `CHECK (valid_until IS NULL OR valid_until > valid_from)`; `EXCLUDE USING gist (location_id WITH =, daterange(valid_from, valid_until) WITH &&) WHERE (cancelled_at IS NULL)`, so a cancelled version never blocks a new one; `cancelled_at`, `cancelled_by_account_id`, `row_version` | `(location_id, valid_from)` | `00030_attendance_geofence.sql` | planned |
| `attendance_geofence_zones` | A zone (name, point, radius) of a version | FK `version_id` CASCADE (a version is deleted only while unused); `latitude NUMERIC(9,6)` CHECK −90 to 90; `longitude NUMERIC(9,6)` CHECK −180 to 180; `radius_m INTEGER` CHECK 1 to 10000; `UNIQUE (version_id, name)` | `(version_id)` | `00030_attendance_geofence.sql` | planned |
| `attendance_geofence_exceptions` | Per employee: no zone check for a date range, with a reason (BR11) | FK `employee_id` RESTRICT; `mode` CHECK `= 'NO_ZONE_CHECK'` (one mode today, a column for a later mode); `CHECK (valid_until > valid_from)`; `reason` 10 to 1000 chars; `EXCLUDE USING gist (employee_id WITH =, daterange(valid_from, valid_until) WITH &&) WHERE (cancelled_at IS NULL)`; `cancelled_at`, `cancel_reason` | `(employee_id, valid_from)` | `00030_attendance_geofence.sql` | planned |
| `attendance_records` | One occurrence of planned work of one employee on one work date, with the effective times and the status projection (BR4, BR19, BR21) | `UNIQUE (employee_id, work_date, occurrence_no)` (A11); `CHECK (occurrence_no BETWEEN 1 AND 3)` (the cap of schedule BR62), `occurrence_no` is the reader value; FK `employee_id` RESTRICT, `location_id` RESTRICT; `work_mode` CHECK in WFO, WFA; `daily_status` enum; `close_reason` CHECK null or `MISSING_CLOCK_OUT`; `CHECK (effective_out_at IS NULL OR effective_in_at IS NULL OR effective_out_at > effective_in_at)`; `row_version INTEGER`; `overtime_order_id TEXT` null, **no FK** (the overtime module owns the order table, A04): the id of the overtime order that opened the Clock In window of a day off, set at the first punch, null for a planned occurrence (amendment A7) | `(work_date, employee_id)`, `(location_id, work_date)`, partial `(employee_id, work_date) WHERE effective_out_at IS NULL` (open records), partial `(employee_id, work_date, overtime_order_id) WHERE overtime_order_id IS NOT NULL` (the match of a punch to its order) | `00031_attendance_records.sql`, `00050_attendance_overtime_order_link.sql` | planned |
| `attendance_punches` | The immutable core of each punch: Clock In, Clock Out, Start Break, End Break (BR5, BR21, BR43) | FK `record_id` RESTRICT; `kind` enum; `server_at` (original time); `accuracy_m`; `zone_result` enum IN_ZONE, OUT_OF_ZONE, NOT_CHECKED; `distance_m`; `geofence_version_id` FK RESTRICT null; ids of the reader answer (assignment, pattern version, roster entry); `flags TEXT[]` with a CHECK against the flag list; `note` (10 to 500, required when a flag holds BR48 and the action is FLAG); `photo_sha256 BYTEA`; `ip`, `user_agent`; `device_id` FK; `idempotency_key UUID`, `request_hash BYTEA`; `UNIQUE (employee_id, idempotency_key)`; a partial `UNIQUE (record_id, kind) WHERE kind IN ('CLOCK_IN','CLOCK_OUT')`; **trigger `BEFORE UPDATE OR DELETE` raises** (BR43, AC56); the one allowed UPDATE is the first setting of `evidence_removed_at` with every other column equal (the retention job), a DELETE is always refused; `kind` BREAK_START and BREAK_END hold no `photo_sha256`, no `accuracy_m`, and the zone result NOT_CHECKED (A12) | `(record_id, kind, server_at)`, `(photo_sha256)`, `(device_id, server_at)`, `(employee_id, server_at)` | `00031_attendance_records.sql` | planned |
| `attendance_punch_evidence` | The selfie object key and the GPS point of a Clock In or Clock Out. The retention job deletes the row (BR25, BR47) | PK `punch_id` FK RESTRICT; `selfie_key` (random, no employee id); `latitude`, `longitude`, `position_at`; no `deleted_at`: the row is removed and `attendance_punches.evidence_removed_at` is the only trace | `(punch_id)` | `00031_attendance_records.sql` | planned |
| `attendance_breaks` | One break with its effective times (BR14, BR22) | FK `record_id` RESTRICT; `start_punch_id`, `end_punch_id` FK RESTRICT; `effective_start_at`, `effective_end_at` null while open; `CHECK (effective_end_at IS NULL OR effective_end_at > effective_start_at)`; partial `UNIQUE (record_id) WHERE effective_end_at IS NULL` (one open break) | `(record_id)` | `00031_attendance_records.sql` | planned |
| `attendance_corrections` | Append-only corrections: HR direct and approved requests (BR22, BR23, BR43) | FK `record_id` RESTRICT; `target` enum IN, OUT, BREAK_START, BREAK_END, ABSENCE; `value_before`, `value_after` (timestamptz null); `reason` 10 to 1000; `actor_account_id`; `source` HR or REQUEST; `request_id TEXT` and `request_kind` null together for source HR and set together for source REQUEST (Permohonan owns the request, no FK); `break_id` FK RESTRICT, set exactly for BREAK_START and BREAK_END; `idempotency_key`, `request_hash`; `UNIQUE (record_id, idempotency_key)`; `row_version_before INTEGER`; **trigger `BEFORE UPDATE OR DELETE` raises** | `(record_id, created_at)`, `(actor_account_id, created_at)` | `00032_attendance_corrections.sql` | planned |
| `attendance_anomalies` | The anomaly projection per record (BR19, BR20). The job rebuilds it | `UNIQUE (record_id, kind)`; `kind` enum; `since`; `resolved_at`; `resolved_by_correction_id` FK null | partial `(kind, since) WHERE resolved_at IS NULL` | `00032_attendance_corrections.sql` | planned |
| `attendance_devices` | The hash of the random device id per account (BR38) | `UNIQUE (account_id, device_hash)`; `device_hash BYTEA` (SHA-256); `first_seen_at`, `last_seen_at`, `user_agent` | `(device_hash)` | `00031_attendance_records.sql` | planned |
| `attendance_attempts` | Refused punches (BR41) | `reason` enum; `flag` null; `ip`; `device_hash`; `work_date` (nullable: the work date of the occurrence that the punch targeted; the count of a record uses it, and falls back to the local date of the attempt when it is null); no selfie, no GPS | `(employee_id, created_at)`, `(created_at)` for the 90-day job | `00039_attendance_corrections.sql`, `00040_attendance_attempt_work_date.sql` | planned |
| Settings catalog rows | The ten keys in the category "Absensi": the nine of BR30 and `attendance.anomaly.not_clocked_in_after_minutes` (ARC decision on AC23, 2026-12-23) (catalog code, no table) | Catalog code in `apps/api/internal/platform/hrsettings` (settings BR2); `attendance.flag.action` has the value type `object` (settings enum value `object`), one entry per flag, value FLAG or REFUSE, first value FLAG | – | none (no SQL seed; `00033` stays free) | planned |

Each `attendance_*` table keeps `created_at`. A table that is updated keeps `updated_at`. `attendance_records` and `attendance_geofence_versions` carry `row_version` for the check of BR42.

## Queries

| Query (sqlc name) | Used by | Notes (lock, join, page) | Status |
|---|---|---|---|
| `plannedwork.LockEmployeeShared` (helper of schedule T79) | clock-in, break, clock-out services | The shared advisory lock of `platform/plannedwork` (namespace `7_311_001`, second key `hashtext(employee_id)`). The helper lives in `platform/plannedwork` (change request S3); attendance does not declare its own SQL for it | planned |
| `InsertRecordIfAbsent`, `GetRecordForUpdate` | clock-in | `INSERT ... ON CONFLICT (employee_id, work_date, occurrence_no) DO NOTHING`, then read the winner (BR4, D03) | planned |
| `CloseOpenRecordsBefore` | clock-in of the next occurrence | Atomic `UPDATE ... SET close_reason='MISSING_CLOCK_OUT' WHERE employee_id=$1 AND effective_out_at IS NULL AND close_reason IS NULL AND id<>$2` (A9) | planned |
| `SetClockOut` | clock-out | Atomic `UPDATE ... WHERE id=$1 AND effective_out_at IS NULL AND close_reason IS NULL`; zero rows means 422 (AC83) | planned |
| `InsertPunch`, `InsertPunchEvidence` | punch services | One unique violation maps to the first result (S11) | planned |
| `FindPhotoChecksumOwners` | punch service | By `photo_sha256` over all punches, any account (BR37) | planned |
| `LastPunchOfEmployee` | punch service, speed job | Last stored point and time, for IMPLAUSIBLE_TRAVEL (BR32) | planned |
| `UpsertDevice`, `CountAccountsOfDevice` | punch service | NEW_DEVICE and SHARED_DEVICE (BR38) | planned |
| `ListRecords`, `CountRecords` | history | Scope join on the company access list and the manager chain; `page`, `take`; the count feeds the 2,000 cap (BR28) | planned |
| `ListAnomalies` | queue | Joins the count of attempts per employee and day | planned |
| `PairsWithAttendance` | the port (BR24) | One query for the batch: `unnest($1::text[], $2::date[])` joined to records that have a Clock In punch or a correction (AC32) | planned |
| `InsertCorrection`, `ApplyCorrectionToRecord` | corrections | `SELECT ... FOR UPDATE` of the record, check `row_version`, then update (BR42) | planned |
| `ListEvidenceDue`, `DeleteEvidence` | retention job | `FOR UPDATE SKIP LOCKED` on the evidence rows; skip punches with an open request (port `OpenRequestReader`) | planned |
| `RebuildDay` | status job | Recomputes `daily_status` and `attendance_anomalies` of one record. A rebuild equals the live write (BR19) | planned |
| `DeleteAttemptsOlderThan` | attempts job | 90-day delete (BR41) | planned |
| `CountCorrectionsByActorAndDay` | alert (BR44) | The count in the same transaction as the correction | planned |
| `CorrectionReport` | Laporan Koreksi | Group by actor and month | planned |
| `ListGeofences`, `GetGeofenceByLocation`, `ActiveVersionAt`, `ActiveExceptionAt` | geofence admin, punch | `ActiveVersionAt(location, local date)` uses the range index | planned |
| `ExportRows` | CSV and print | Row cap checked first, no evidence table in the join (BR29) | planned |

## Enums

| Database enum | Spec enum (`packages/contract/openapi/components/attendance.yaml`) | Values | Status |
|---|---|---|---|
| `attendance_punch_kind` | `AttendancePunchKind` | CLOCK_IN, CLOCK_OUT, BREAK_START, BREAK_END | planned |
| `attendance_work_mode` | `ScheduleWorkMode` (shared; no `AttendanceWorkMode`) | WFO, WFA | planned. A second spec enum with the same values makes oapi-codegen prefix the Go constants and breaks the schedule module (`contract.WFA`). Parity skips the pair by name; the two member lists are equal by design |
| `attendance_daily_status` | `AttendanceDailyStatus` | PLANNED, IN_PROGRESS, COMPLETE, MISSING_CLOCK_OUT, NOT_CLOCKED_IN, ABSENT | planned |
| `attendance_zone_result` | `AttendanceZoneResult` | IN_ZONE, OUT_OF_ZONE, NOT_CHECKED | planned |
| `attendance_flag` (the `flags` CHECK list) | `AttendanceFlag` | OUT_OF_ZONE, STALE_LOCATION, IMPLAUSIBLE_TRAVEL, DUPLICATE_PHOTO, NEW_DEVICE, SHARED_DEVICE, NON_MOBILE_AGENT | planned |
| `attendance_anomaly_kind` | `AttendanceAnomalyKind` | NOT_CLOCKED_IN, MISSING_CLOCK_OUT, OPEN_PAST_END, LATE, EARLY_LEAVE, OUT_OF_ZONE, BREAK_OVER, BREAK_OPEN, ABSENT | planned |
| `attendance_correction_target` | `AttendanceCorrectionTarget` | IN, OUT, BREAK_START, BREAK_END, ABSENCE | planned |
| `attendance_correction_source` | `AttendanceCorrectionSource` | HR, REQUEST | planned |
| `attendance_request_kind` | `AttendanceRequestKind` | FORGOT_CLOCK_IN, FORGOT_CLOCK_OUT, DEVICE_OR_NETWORK_FAILURE, LATE_REASON, EARLY_LEAVE_REASON, OUT_OF_ZONE_REVIEW | planned (an enum of the port, README "Ports for Permohonan") |
| `attendance_attempt_reason` | `AttendanceAttemptReason` | LOW_ACCURACY, CHALLENGE_INVALID, SUSPICIOUS_PUNCH | planned |

`bun run check:parity` fails when the two lists differ. A new flag needs the database list, the spec enum, and the Settings entry in the same change.

## Normalization

| Table | Determinants | Check | Form |
|---|---|---|---|
| `attendance_geofence_versions` | `id`; `(location_id, valid_from)` | Each non-key column depends on the version. No derived value | BCNF |
| `attendance_geofence_zones` | `id`; `(version_id, name)` | Coordinates and radius depend on the zone | BCNF |
| `attendance_geofence_exceptions` | `id` | Reason and mode depend on the exception | BCNF |
| `attendance_records` | `id`; `(employee_id, work_date, occurrence_no)` | Planned start and end, break allowance, work mode, Area WFA id, and reader ids are a **snapshot of the planned work answer at the first punch**. They are stored on purpose: a later roster change must not change a judged day (BR5, BR21). `daily_status`, `late_minutes`, `early_leave_minutes`, `worked_minutes`, `break_minutes`, `effective_in_at`, `effective_out_at` are a projection that the job rebuilds (BR19). Each has one writer: the service and `RebuildDay` | 3NF with named snapshot and projection columns |
| `attendance_punches` | `id`; `(employee_id, idempotency_key)` | Original facts of one punch. The reader ids are copied from the record (BR5) so the punch proves what it used. This is a snapshot, not a derived value | BCNF |
| `attendance_punch_evidence` | `punch_id` | Split from the punch so retention removes a row, not a column, and the core stays immutable | BCNF |
| `attendance_breaks` | `id` | Effective times of a break; the original times are the two punches | BCNF |
| `attendance_corrections` | `id`; `(record_id, idempotency_key)` | Before and after depend on the correction | BCNF |
| `attendance_anomalies` | `(record_id, kind)` | A projection, rebuilt | BCNF |
| `attendance_devices` | `(account_id, device_hash)` | The first and last time depend on the pair | BCNF |
| `attendance_attempts` | `id` | One refused request | BCNF |

Bounds of stored snapshots (L458): `accuracy_m` is stored as received (0 to 100,000, a CHECK), because the limit is a Settings value that HR may raise. `distance_m` is stored for the zone check only. The CHECK of a text column accepts every value that the read can show.

## Reference check

| Reference element | Decision | Reason |
|---|---|---|
| `locations.time_zone` (`apps/api/migrations/00003_settings.sql:89`) | kept | The zone of the work date and the local display (BR2). No coordinate column is added to `locations` |
| `employee_assignments_no_overlap` (`apps/api/migrations/00007_organization.sql:88`) | kept as the pattern | The `EXCLUDE USING gist` with a date range. The extension `btree_gist` is already installed |
| Settings `object` value type (`docs/modules/settings/data.md:95`) | kept | One key holds the action per flag |
| Legacy zones per department (legacy §6.1) | changed | The user decided per work location (`docs/prd/README.md:83`) |
| `schedule` roster and pattern ids | kept as ids only | No FK to schedule tables: the reader answer carries ids and the reader owns them. A FK would couple two modules |

## Delete strategy (D11)

| Table | Strategy | Archive / retention | Reason |
|---|---|---|---|
| `attendance_geofence_versions`, `attendance_geofence_zones` | Hard delete only while no punch uses the version and it has not begun (`cancelled_at` for a cancelled one is kept) | None | A used version is locked (BR11) |
| `attendance_geofence_exceptions` | Cancel (`cancelled_at`, reason), never delete | Kept | Audit of who got an exception |
| `attendance_records` | Never deleted | Kept | Payroll and audit need the times (D11) |
| `attendance_punches`, `attendance_corrections` | Never updated, never deleted (trigger) | Kept | BR43 |
| `attendance_punch_evidence` | Row deleted by the retention job | 6 months after the work date (Settings), unless an open request refers to it | BR25, UU 27/2022 |
| `attendance_attempts` | Deleted by a job | 90 days (code invariant) | BR41 |
| `attendance_devices` | Kept | Kept as long as any punch uses the device, which is as long as the punch exists (never deleted, BR43) | BR38 |

**Account deletion policy (review cq0-F1, cq1-F1).** The FK from `attendance_devices.account_id` to `accounts` is RESTRICT on purpose. A punch keeps its `device_id` forever, so an account with attendance history must never disappear: the audit trail (BR43) outranks a hard delete. The hard delete (`accountadmin.Delete`, status SUSPENDED or PENDING or the employee cancel flow) therefore fails with SQLSTATE 23001 (`restrict_violation`, what `ON DELETE RESTRICT` raises; 23503 is the plain FK violation) for an account that has a device row. The BE track maps both codes to 409 `ACCOUNT_HAS_HISTORY` inside `accountadmin.Delete`, so both callers (`user` hard delete, employee cancel) and adds a test; the account stays suspended instead. An account that never punched has no device row, so its hard delete works as before. `attendance_attempts` and `attendance_records` reference `employees`, not `accounts`, with the same RESTRICT effect on an employee row.
| `attendance_anomalies` | Rebuilt by the job. A resolved row stays | Kept | A rebuild must equal the live write (BR19) |

A grep of `scripts/`, seeds, fixtures, and tests for deletes of `employees`, `locations`, and `accounts` is a plan task before the migration: the RESTRICT keys of the new tables block such a delete (L290). `dbtest` removes data by dropping the cloned database, so it is not affected (the plan task verifies it).

## Data rules

- The database refuses `UPDATE` and `DELETE` on `attendance_punches` and `attendance_corrections` (trigger), also for the application role. The retention job deletes only `attendance_punch_evidence` and the plan test AC56 runs the `UPDATE` as the application role.
- One Clock In and one Clock Out per record by the partial unique index. One open break per record by the partial unique index.
- Idempotency (S11): a punch stores the key and the request hash in `attendance_punches`, and a replay returns the first result. The geofence writes (create and cancel a version, create and cancel an exception) take an `idempotency_key` but store none: the `EXCLUDE` constraints and the row version already stop a double effect, so a replay of a finished write answers 409, not the first result (decision of the coordinator, 2026-12-23).
- A challenge is one Redis key for each issued value (`attendance:challenge:<account id>:<value>`, life 120 s). An account may hold several, so parallel punches each have one. A punch deletes its key inside the transaction, just before the commit.
- Clock Out picks the oldest record with a Clock In and no Clock Out. A record that a later Clock In closed answers 422 `RECORD_CLOSED` until its own cut-off passes; after that it is skipped and the Clock Out goes to the open record (AC81, AC83).
- Amendment A7: `OvertimeWindowReader` returns the `OrderID` with each window. Attendance matches an occurrence record of a day off by `(employee_id, work_date, overtime_order_id)` and stores the id at the first punch. Date, start, and end alone are not enough: after a cancel, overtime BR7 allows an identical replacement order, and the record of the cancelled order must not be reused.
- The overtime port returns the order window (`ApprovedOrder`), not a flag: the Clock In window of a day off opens before the order start and closes at its end (AC76).
- A used geofence version cannot change: the service checks `NOT EXISTS (punch with the version)` under `SELECT ... FOR UPDATE` of the version row, and the FK from the punch is RESTRICT. A row version stops two parallel edits.
- Latitude and longitude of a punch are `NUMERIC(9,6)` with range checks. The distance is computed in Go (haversine, no PostGIS).
- A closed record (`close_reason`) gets an out time only through a correction: the atomic `SetClockOut` query has `close_reason IS NULL` in its `WHERE`, and `ApplyCorrectionToRecord` is the only other writer of `effective_out_at`. This keeps AC83 true.
- The reader may answer no work mode (BR47: WFO, WFA, or null; for example an arrangement with no entry in `schedule.work_mode.by_arrangement`). Attendance treats a missing mode as WFO, so the zone is checked. It never writes an empty value to `attendance_records.work_mode` (QA Q1).
- `attendance_records.work_mode` and the Area WFA id are copied from the reader at the first punch. They never change by a later roster save, because a roster save is refused after attendance exists (BR24).
- Settings keys: `attendance.anomaly.not_clocked_in_after_minutes` (integer, first 60, global scope like the other nine: a missing Clock In becomes NOT_CLOCKED_IN after the planned start plus this many minutes; AC23), `attendance.clock_in.window_before_minutes` (integer, first 180), `attendance.late.tolerance_minutes` (0), `attendance.early_leave.tolerance_minutes` (0), `attendance.break.fallback_allowance_minutes` (45), `attendance.clock_out.cutoff_hours_after_end` (12), `attendance.request.deadline_days` (7), `attendance.evidence.retention_months` (6), `attendance.gps.max_accuracy_meters` (50), `attendance.flag.action` (object, all FLAG). All ten keys have the global scope only (decided at the seed, `hrsettings_attendance.go`): no business rule of the module needs a finer level. The catalog change is a seed (settings BR2).

# Attendance — API

Base `/api/app/attendance`. After the contract lock, the source of truth is the OpenAPI path file `packages/contract/openapi/paths/attendance.yaml` and the route file `apps/api/internal/modules/attendance/routes.go`. This file lists endpoints, permissions, and error cases. It does not copy schema fields. Error envelope and codes: `apps/api/docs/ERROR_HANDLING.md`. Rules: [README](README.md). Tables: [data.md](data.md). Flows: [flow.md](flow.md).
The browser never calls these endpoints. The web server calls them with the BFF credential (ADR 0033).

Every item is `planned ([plan](../../plans/2026-12-23-attendance.md))`.

All routes chain Authenticate, RequireActive, RequirePerm, Validate (S01). **Exception (ASSUMPTION A13):** the routes under `/me/` chain Authenticate, RequireActive, Validate and carry `x-permission: "-"`. Each handler reads the employee from the token and never from the request (BR35). The rule S01 and its check BSEC001 get this second exception in the plan task that changes them. Every mutating endpoint writes the activity log in the same transaction (BR34, S02): the actor, the target, the reason, the value before and after, and the result. This covers corrections, absences, geofence changes, exceptions, evidence openings, and exports (AC29, AC37, AC40). Every body refuses an unknown field with 422 (BR46). A mutation takes an `idempotency_key` (UUID) in the body (S11). A missing key gives 422.

**Act-as (AB29, AC87).** Every writing `/me/` route (challenge, Clock In, Clock Out, Start Break, End Break), the correction route, and the absence route carry `x-guards: [forbid-act-as]`: an act-as token gets 403 `ACT_AS_BLOCKED` and nothing is written. Reads keep no guard. Every operation with a path parameter lists the 422 response (a malformed Guid). Coordinates and the accuracy are `number` with `format: double` (Go `float64`).

**Time zone field.** `AttendanceMyHistoryDay` (`GET /me/history`), `AttendanceRecordRow` (`GET /records`), and `AttendanceAnomalyRow` (`GET /anomalies`) carry `time_zone`, an IANA name such as `Asia/Jakarta` (schema `AttendanceTimeZone`, the schema of the record detail). It is optional on the wire and the server always fills it, from the time zone of the work location (company time zone). The screen builds a local time or a work date from an instant with it.

Empty values: an optional field that is empty is a missing key. `note` is a missing key or a string of 10 to 500 characters; `""` gives 422. `valid_until` of a version is `null` for an open version (L482).

## Endpoints

| Method | Path | Purpose and consumer | Permission | Success | Errors | Status |
|---|---|---|---|---|---|---|
| GET | `/me/today` | Today: the list of periods of the date (A11) with their records, `next_action` (kind, period number, reason when off), the limits the screen needs (accuracy limit). When the local date offers no action and the next date has an open Clock In window (an early shift), the card shows that date and its period: it is the period that Clock In targets (QA Q2). Consumer: `/me/attendance` | none (own rows) | 200 | 401 | planned |
| POST | `/me/challenges` | One-time challenge for a punch (BR36). Consumer: punch flow | none (own rows) | 201 | 401, 429 | planned |
| POST | `/me/clock-in` | Clock In. `multipart/form-data`: the photo and the fields. Consumer: punch flow | none (own rows) | 201 (200 for a replay of the same key) | 401, 409, 413, 422, 429 | planned |
| POST | `/me/clock-out` | Clock Out. Same shape as Clock In | none (own rows) | 201 (200 for a replay) | 401, 409, 413, 422, 429 | planned |
| POST | `/me/breaks/start` | Start Break. JSON body with the key only (A12). A replay of the same key and body returns the first result with the same status 201 and writes nothing; the same key with another body or another kind answers 409 `IDEMPOTENCY_CONFLICT` | none (own rows) | 201 (201 for a replay) | 401, 409, 422, 429 | planned |
| POST | `/me/breaks/end` | End Break. A replay of the same key returns the first result with the same status 200 | none (own rows) | 200 (200 for a replay) | 401, 409, 422, 429 | planned |
| GET | `/me/history` | Own month of days (`month`). Consumer: `/me/attendance/history` | none (own rows) | 200 | 401, 422 | planned |
| GET | `/me/punches/{id}/evidence` | Own selfie (short presigned URL) and point. Another owner gives 404. Writes no activity line (AC38). Consumer: Sheet Rincian Hari | none (own rows) | 200 | 401, 404 | planned |
| GET | `/records` | History for the manager in scope, HR, Admin. Paged (`page`, `take` ≤ 100, default 25). Filters `month`, `employee_id`, `division_id`, `work_mode`, `location_id`. Above 2,000 matches: 422 `FILTER_TOO_BROAD`. Consumer: `/attendance/records` | `attendance:read` | 200 | 401, 403, 422 | planned |
| GET | `/records/{id}` | Record detail without evidence. Out of scope and missing give the same 404 body (AC62). Consumer: `/attendance/records/$id` | `attendance:read` | 200 | 401, 403, 404 | planned |
| GET | `/records/{id}/evidence` | Selfie URLs (60 s) and points of the punches of the record. Writes the activity log (BR27, BR34). Consumer: Dialog Bukti Absen | `attendance:evidence:read` | 200 | 401, 403, 404 | planned |
| POST | `/records/{id}/corrections` | Correct an effective time or close a break. Body: `target`, `new_time`, `reason`, `row_version`. HR cannot correct own record (403). Consumer: panel Ubah Waktu | `attendance:correct` | 201 | 401, 403, 404, 409 `STALE_VERSION`, 422 | planned |
| POST | `/absences` | Set ABSENT for an occurrence (creates the record when none exists). Body: `employee_id`, `work_date`, `occurrence_no`, `reason`. Consumer: Dialog Tetapkan Tidak Hadir | `attendance:correct` | 201 | 401, 403, 404, 409, 422 | planned |
| GET | `/anomalies` | Anomaly queue. Paged; `kind`, `division_id`, `from`, `until`. Consumer: `/attendance/anomalies` and the sidebar count (`take=1`) | `attendance:read` | 200 | 401, 403 | planned |
| GET | `/lookups/employees` | Employee picker for the filters: `id`, `employee_number`, `name` only; `search`, `take` ≤ 50; inside the scope. Consumer: filters, exception panel, absence dialog | `attendance:read` | 200 | 401, 403 | planned |
| GET | `/geofences` | Locations with the current version. Paged. Consumer: `/attendance/geofences` | `attendance:geofence:manage` | 200 | 401, 403 | planned |
| GET | `/geofences/{locationId}` | Versions and zones of a location. Consumer: object page | `attendance:geofence:manage` | 200 | 401, 403, 404 | planned |
| POST | `/geofences/{locationId}/versions` | New version with its zones (1 to 100). Starts today or later. A used version is never edited. Consumer: page Buat Versi | `attendance:geofence:manage` | 201 | 401, 403, 404, 409 (overlap), 422 | planned |
| POST | `/geofences/{locationId}/versions/{versionId}/cancel` | Cancel an unused version that has not begun. `VERSION_IN_USE` gives 409 (AC12) | `attendance:geofence:manage` | 200 | 401, 403, 404, 409 | planned |
| GET | `/geofence-exceptions` | List. Paged; `employee_id`, `status` | `attendance:geofence:manage` | 200 | 401, 403 | planned |
| POST | `/geofence-exceptions` | Add an exception (employee, range, reason). An overlap gives 409; an end date before the start gives 422 | `attendance:geofence:manage` | 201 | 401, 403, 404, 409, 422 | planned |
| POST | `/geofence-exceptions/{id}/cancel` | Cancel with a reason | `attendance:geofence:manage` | 200 | 401, 403, 404 | planned |
| GET | `/export` | CSV of the data pull (UTF-8 BOM, CRLF, formula escape). `from`, `until` (at most 366 days), `division_id`. Row cap checked first. Activity log (S18). Consumer: Unduh CSV | `attendance:export` | 200 | 401, 403, 422 | planned |
| GET | `/export/print` | The same rows as print data for the print host (`print-report`) | `attendance:export` | 200 | 401, 403, 422 | planned |
| GET | `/reports/corrections` | Corrections per actor and month. Paged. Consumer: Laporan Koreksi | `attendance:audit:read` | 200 | 401, 403 | planned |

An XLSX request, or any `format` value other than the CSV one, gives 422 (AC40).

No endpoint updates or deletes a punch or a correction. A `PUT`, `PATCH`, or `DELETE` on those paths answers 404 or 405 (AC56). The status and retention jobs have no endpoint ([flow.md](flow.md)).

**Port callers (no endpoint).** The attendance port of `schedule` (BR24) and the two Permohonan ports (`AttendanceRequestApplier`, `OpenRequestReader`) plus `RequestOpener` are Go interfaces in `apps/api/internal/platform/`, wired in `internal/app` (A03, A08). Their callers are the schedule save and the Permohonan approval. They are not HTTP.

## The challenge flow

1. `POST /me/challenges` returns a random one-time value and its expiry (120 seconds, a code invariant). The server stores it in Redis under the account, with the issue time.
2. The client reads the GPS **after** it has the challenge, then takes the selfie.
3. The server reads the `occurrences` list of the reader for the date (at most 3, each with `occurrence_no`) and picks the period (occurrence) of the punch: Clock In goes to the first period with no Clock In whose window is open, Clock Out and breaks go to the open period (A11, S10). No body field names a period. `POST /me/clock-in` or `/me/clock-out` carries the challenge, the coordinates, the position time, the accuracy, the device id, the photo, the key, and an optional `note`. It never carries a time, a zone result, an employee id, or a flag (BR2, BR5, BR35, BR46).
4. The server checks in this order: token and employee, rate limit, photo size and magic bytes, key lookup, privacy notice (BR26), planned work and window (BR1, BR3, BR12, BR18), accuracy (BR6), challenge (BR36), then the flags (BR32 to BR39). The key lookup compares the request hash: the same key and hash return the stored result of the first success (a replay), and the same key with another hash gives 409 `IDEMPOTENCY_CONFLICT`. A replay touches no challenge: the challenge of the first success is already deleted (step 7), so no later payload can use it.
5. A flag with the action REFUSE gives 422 `SUSPICIOUS_PUNCH` with the flag name (BR40) and an attempt row. LOW_ACCURACY and CHALLENGE_INVALID always give 422 and an attempt row.
6. A flag with the action FLAG and no valid `note` gives 422 `NOTE_REQUIRED`. The answer names no flag. Only for OUT_OF_ZONE it holds `details.zone_result: "OUT_OF_ZONE"`; `GET /me/today` shows `zone_state` IN_ZONE or OUT_OF_ZONE after a WFO punch. It stores no punch and keeps the challenge unused (BR48, AC68). It writes no attempt row (BR41 lists refusals only). The client sends again with the same key, the same challenge, and the note. If the 120 seconds of the challenge pass while the employee types, the second send gives 422 `CHALLENGE_INVALID`: the screen then asks a new challenge, reads the location again, and keeps the typed note and the photo, then sends with the same key.
7. At commit the server deletes the challenge with a compare-and-delete in the same transaction as the insert. A delete that removes nothing rolls back with 422 `CHALLENGE_INVALID`. Two parallel requests with one challenge give one punch (L364, AC47).
8. The answer holds the stored punch (server time, local time, zone result for a WFO punch, late or early minutes). It holds the flags only for OUT_OF_ZONE, as the zone result (BR48, AC70).

The replay of the same key returns the first stored result with 200. The same key with another payload hash gives 409 `IDEMPOTENCY_CONFLICT` (S11). Where the key is stored: the column `idempotency_key` and `request_hash` of the punch, unique per employee ([data.md](data.md)). A punch that answered `NOTE_REQUIRED` stored nothing, so its key is free to use again with the note (AC68).

## Permission keys

| Key | Group | Level | Depends on | Status |
|---|---|---|---|---|
| `attendance:read` | attendance | view | none | planned |
| `attendance:evidence:read` | attendance | view | `attendance:read` | planned |
| `attendance:correct` | attendance | manage | `attendance:read` | planned |
| `attendance:geofence:manage` | attendance | manage | none | planned |
| `attendance:export` | attendance | view | `attendance:read` | planned |
| `attendance:audit:read` | attendance | view | `attendance:read` | planned (A14) |

The `level` and `depends_on` values are the proposal for `packages/contract/permissions.yaml`. The contract task confirms them against the S2-F2 subset rule (`backend-auth`). Every key needs a scope in `apps/web/src/features/rbac/permission/permission-scopes.ts` (`frontend-auth`). The scope of the Atasan: manager chain plus the company access list, through `platform/placement` (the plan task confirms the helper). The scope of HR and Admin: the company access list (ADR 0035).

## List query

| Param | Values | Default |
|---|---|---|
| `page`, `take` | page ≥ 1; take 1 to 100 | 1, 25 |
| `sortBy` (records) | `work_date`, `employee_number` (D05), tie-break `id` | `work_date` |
| `sortOrder` | `asc`, `desc` | `desc` |
| `month` | `YYYY-MM` | current month |

## Rate limits and sizes

| Route | Limit | Source |
|---|---|---|
| `/me/challenges`, `/me/clock-in`, `/me/clock-out`, `/me/breaks/*` | 20 requests a minute per account, one shared bucket, then 429 (code invariant) | BR45 |
| Photo | 2 MiB; above gives 413 | BR45 |
| Presigned URL life | 60 seconds | BR47 |

`middleware.RateLimit` is off under `NODE_ENV=test`. A 429 case is a QA black-box case (AC58).

## Error cases

| Status | `code` | When | Status |
|---|---|---|---|
| 409 | `ALREADY_CLOCKED_IN` | Second Clock In of an occurrence with another key. The body holds the first time (AC4) | planned |
| 409 | `BREAK_ALREADY_OPEN` | Start Break while a break is open (AC18) | planned |
| 409 | `STALE_VERSION` | A correction with an old row version (BR42, AC54) | planned |
| 409 | `VERSION_IN_USE` | Edit or cancel a geofence version that a punch used (AC12) | planned |
| 409 | `IDEMPOTENCY_CONFLICT` | Same key, other payload (S11) | planned |
| 413 | `PAYLOAD_TOO_LARGE` | Photo above 2 MiB (AC58) | planned |
| 422 | `VALIDATION_ERROR` | Unknown field, bad range, a `time` field, `employee_id` in a body (AC3, AC45, AC59) | planned |
| 422 | `NO_PLANNED_WORK`, `DAY_OFF`, `OUTSIDE_EMPLOYMENT`, `NO_GEOFENCE` | BR1, BR12 (AC2, AC14, AC46) | planned |
| 422 | `OUTSIDE_WINDOW` | Before the window opens or after the cut-off (AC1, AC19) | planned |
| 422 | `LOW_ACCURACY` | Accuracy above the Settings limit (AC7, AC53) | planned |
| 422 | `CHALLENGE_INVALID` | Reused, expired, or foreign challenge (AC47) | planned |
| 422 | `NOTE_REQUIRED` | A flagged punch without a valid note (AC68) | planned |
| 422 | `SUSPICIOUS_PUNCH` | A flag with the action REFUSE; the body names the flag (AC51, AC52, AC71) | planned |
| 422 | `PRIVACY_NOT_ACKNOWLEDGED` | BR26 (AC36) | planned |
| 422 | `NOT_CLOCKED_IN`, `NO_OPEN_BREAK`, `RECORD_CLOSED` | A Clock Out or a break in a wrong state; a Clock Out for a record that is closed (AC18, AC81) | planned |
| 422 | `FILTER_TOO_BROAD` | More than 2,000 matching rows (AC39) | planned |
| 422 | `RANGE_TOO_LONG` | A data pull above 366 days (AC40) | planned |
| 422 | `DEADLINE_PASSED` | Raised by the applier for a request after the deadline (AC77) | planned |
| 429 | `RATE_LIMITED` | BR45 | planned |
| 404 | `NOT_FOUND` | Missing and out-of-scope ids, with one body (AC62) | planned |

## Settings reads

The service reads the ten keys of BR30 through the Settings reader (`platform/settings`, subject: the employee). No attendance endpoint returns a Settings value except the accuracy limit and the clock-in window text inside `GET /me/today`, because the phone screen needs them. HR changes the other values in Settings.

## Contract changes

| Date | Change | Breaking (H06) | Plan |
|---|---|---|---|
| 2026-12-23 | New path file `attendance.yaml`, six permission keys, the enums of [data.md](data.md), additive `Settings` catalog rows | no | [plan](../../plans/2026-12-23-attendance.md) |

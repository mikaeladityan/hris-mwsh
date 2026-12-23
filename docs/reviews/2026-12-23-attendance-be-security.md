# Security review: attendance (be)

Branch: `feature/attendance-be`. Plan: `docs/plans/2026-12-23-attendance.md` (task T20). Reviewed range: the merge base with `origin/staging` to `HEAD` of the `be` track (T9 to T19, the tenth Settings key, and the fix of this review).
Reviewer: claude:sonnet (the worker that built the change; self-review). The CODE gate and the QA final review are separate reviews by another model family.

Scope: apps/api/internal/modules/attendance, apps/api/internal/platform/attendanceports, apps/api/internal/platform/hrsettings (attendance keys), apps/api/internal/platform/accountadmin (delete guard), apps/api/cmd/worker
Skill: backend-security-review

Routes reviewed: 25. Self-service (8): `GET /me/today`, `GET /me/history`, `GET /me/punches/{id}/evidence`, `POST /me/challenges`, `/me/clock-in`, `/me/clock-out`, `/me/breaks/start`, `/me/breaks/end`. HR reads (7): `GET /records`, `/records/{id}`, `/records/{id}/evidence`, `/anomalies`, `/lookups/employees`, `/reports/corrections`, `/export`, `/export/print` (8 with the two exports). HR writes (2): `POST /records/{id}/corrections`, `/absences`. Geofence (7): `GET /geofences`, `/geofences/{locationId}`, `POST /geofences/{locationId}/versions`, `/geofences/{locationId}/versions/{versionId}/cancel`, `GET /geofence-exceptions`, `POST /geofence-exceptions`, `/geofence-exceptions/{id}/cancel`. Workers reviewed: 3 (status rebuild, evidence retention, attempts cleanup).

## Findings

One should-fix finding, fixed test-first. Two observations need the owner of the contract. No must-fix finding is open.

1. **should-fix, fixed in `68a6e21a` (S06, S22)**: the User-Agent header had no length bound. The columns `attendance_punches.user_agent` and `attendance_devices.user_agent` hold 500 characters. A header of 700 characters made every Clock In and Clock Out answer 500 (`value too long for type character varying(500)`). A caller could not punch with such a client, and the 500 carried no useful answer. The handler cuts the header to 500 characters (`cutRunes`, constant `userAgentMaxChars`). Test `TestLongUserAgentIsCutNotRefused` failed first (`/tmp/next/att-be/t20-red-ua.txt`) and passes now.
2. **observation for ARC, contract (S14, A13)**: the geofence and exception write routes (4 POST) and the HR write routes carry no `x-guards: forbid-act-as`, except corrections and absences, which have it. Other modules (announcement) block act-as on every state change. An act-as token holds the key set of the target account, so an operator who acts as an HR user can create a geofence version or an exception. The activity log names the real actor (BR12 of the activity log), so the action is audited. Disposition: not fixed in the `be` track, because the guard must be in the spec first (parity test `TestGuards` compares the code with `x-guards`). ARC decides whether to add the guard to the four geofence writes. Risk if not: **Low**, audited.
3. **observation, nit (S22)**: `ListTeamEmployeeIDs` returns every report of the caller at any depth and passes the ids to each query as an array. A manager with thousands of reports sends a large array. The depth and the count are bounded by the organization, and the list is read once for each request. Disposition: accepted.

## Checklist coverage

### 0. Business rules
Every AC and AB of the tasks T9 to T19 has a named test (see the QA report for the mapping). Rows without a service test by design: AC41 (archtest), AC58 and AC60 (QA black box, the rate limit is off under test and the URL expiry needs 61 seconds), AC72 and AC73 (browser, FE track).

### 1. Authorization (S01, S05)
- 17 routes chain Authenticate, RequireActive, RequirePerm (read, evidence read, correct, audit read, export, geofence manage), the body limit where the route has one, and Validate. The 8 `/me/` routes chain Authenticate, RequireActive, Validate and carry `x-permission: "-"`: this is the A13 exception, named in BSEC001 (`scripts/check-security-quality.ts`, the prefix `/api/app/attendance/me/`). The 5 `/me/` writes also chain `ForbidActAs` (spec `x-guards: forbid-act-as`, 7 writes in total with corrections and absences; `TestGuards` of `internal/parity` passes).
- Tests: `TestSelfServiceRoutesAnswer401`, `TestRecordRoutesAnswer401And403`, `TestCorrectionRoutesAnswer401And403`, `TestGeofenceRoutesAnswer401And403` check 401 with no token and 403 with a real token that lacks the key. `TestEveryPermissionKeyIsEnforced` of the parity package checks every key.
- The evidence read has its own key (AC61): `attendance:correct` with `attendance:read` gets 403.
- The actor comes from `auth.UserFrom` only. No body names an employee for a `/me/` route: the validator refuses `employee_id`, `time`, `inside_zone`, `zone_result`, `flags`, and `occurrence_no` (AC6, AC45, AC59; `TestUnknownFieldsAreRefusedAC6AC45AC59`).
- S20: `TestRefreshTokenAndGarbageAreNoBearer` sends a refresh token and two garbage tokens to five routes of the three route groups: all answer 401.
- S14: HR cannot correct or set an absence on the own record (403, `TestCorrectionOwnRecordAndScopeAC28`, `TestAbsenceRules`). The applier writes the actor of the approval.

### 2. SQL (D04, D05, D09)
- All SQL lives in `queries.sql`. `sqlc diff` is clean. No `fmt.Sprintf` into SQL, no `database/sql` (BSEC003 passes).
- The dynamic order of `/records` is a fixed `CASE` over the spec enum (`work_date`, `employee_number`) with a tie-break.
- The search of `/lookups/employees` is a bound `ILIKE` parameter, escaped by `db.SubstringPattern` (`TestEmployeeLookup` sends `%`).
- N+1: the lists use joins and one `count` subquery for each row inside the same statement. The status job reads the employees in batches of 200, and the rebuild runs one transaction for each record on purpose (flow.md, Locks step 7).
- Page sizes have maxima in the spec (100, lookups 50). `/records` refuses above 2,000 rows (`FILTER_TOO_BROAD`, AC39), the history has at most 62 rows, the export has a row cap and a 366 day cap (lane 2, T19).

### 3. Input (H02, H03, S06)
- Every route chain has `d.Validate`. Every body has `additionalProperties: false`. Strings and arrays have `maxLength` and `maxItems` in the spec. The correction and exception reasons are also checked trimmed (10 to 1,000 characters) in the service.
- Uploads: the body limit is 2 MiB plus 64 KiB. The photo is checked by size (413), by magic bytes, and by decoding (a bad or huge image is 422). The server decodes the image and encodes the pixels again, so no EXIF block, GPS point, or device name reaches the object (`TestTheStoredSelfieHasNoEXIFMetadata`, `TestAPNGSelfieIsStoredAsPixelsOnly`). The object key is random and holds no employee id (AC60).
- Finding 1 above: the User-Agent header.

### 4. Data exposure (H04, E04, S03)
- Responses are generated types. The anomaly list and the record rows hold no deduction word (`TestAnomalyListAC23AndAC24`). The employee never reads a flag name (AC70). The `NOTE_REQUIRED` answer names no flag (`TestOutOfZoneNeedsANoteAC11AC68`).
- Selfie URLs are presigned for 60 seconds. HR and the Atasan open them only after the scope check and after the activity line is written; the owner reads the own selfie with no line (AC38).
- Activity descriptions carry the actor, the record id, the values, and the reason. The writer strips control characters and cuts to 255 characters. No selfie, no token, no coordinate is logged.

### 5. Configuration (S04, S07, S08)
- No new environment variable and no new dependency except `golang.org/x/image` (WebP decode, lane 2, T12b). No secret in code or fixtures. `cmd/worker` builds the S3 client from the existing variables.

### 6. Jobs and integrations (J04, J06, C04)
- The args hold `run_date` only. Each kind has a unique rule and a retry limit (`TestJobArgsHaveAKindAMaxAttemptsAndAUniqueRule`). The retention job deletes the object first and the row second, skips a punch with an open request, and tells the holders of `attendance:correct` after the last failed attempt (`TestRetentionFailureAlert`).
- No outbound call to a user URL (S21: n/a). The storage calls run inside a transaction only for the retention delete and the selfie put; the put happens before the commit by design (flow.md) and the object is deleted when the transaction fails (`TestFailedCommitDeletesTheSelfieObject`).

### 7. Organization scope (S09)
- No tenant boundary is added. The scope is the company access list (ADR 0035) and the manager chain, read fresh for each request (`TestManagerScopeAC37AndAC62`, `TestRecordListScopeFiltersAndPaging`).

### 8. Fraud and integrity (S10 to S19, D12 to D14)
- S10: the body holds no time, result, flag, period, or employee id. The server time, the zone result, the flags, the period, and the late minutes are computed (AC3, AC6, AC63).
- S11: a punch stores the key and the hash; a replay gives 200 and the first result, another payload 409 `IDEMPOTENCY_CONFLICT`. A correction and an absence store the key and the hash in the correction row. The break routes use the key of the punch row. The geofence writes keep no key: the `EXCLUDE` constraints and the row version stop a double effect, a replay answers 409 (decision of the coordinator, `data.md`).
- S13 and S17: `attendance_punches` and `attendance_corrections` refuse UPDATE and DELETE by trigger (the retention job sets `evidence_removed_at` once); no route changes them (`TestCorrectionsAreAppendOnlyAC56`).
- D12 to D14: the lock order is the shared employee lock, the record row, the open records in a fixed order, the punch rows, then the Redis delete (flow.md, Locks). Held-lock tests: `TestClockInWaitsForTheExclusiveEmployeeLock`, `TestNextClockInWaitsForTheOpenRecordLock`, `TestCreateVersionWaitsForTheLocationRowLock`, and the port tests of lane 2 for step 1 and the roster save.
- T07 race tests: 20 parallel Clock In (AC5), 30 runs of Clock Out against the next Clock In (AC83), 30 runs of three punches (AC86), parallel corrections (AC54), correction against retention 30 runs (AC55), parallel version creates, parallel Start Break.
- S18: the CSV escapes formula cells, caps the rows and days first, and writes an activity line (lane 2, T19).
- S19: the selfie is private, random key, presigned download, magic bytes and decode check.
- The challenge is 256 random bits, one Redis key for each value bound to the account id, life 120 seconds, deleted in the transaction before the commit; a foreign, used, and expired challenge is refused (`TestChallengeRulesAC47`). The client string is part of a Redis key, but a key is an exact `GET` and `DEL`, so no pattern is read, and account ids hold no colon.

### 9. Identity, outbound calls, cost, surface (S20 to S26)
- S20: see section 1. S21 and S23: n/a, no outbound request. S22: the punch routes share a bucket of 20 requests a minute for each account (BR45; off under `NODE_ENV=test`, a QA black-box case). S24: no debug route. S25: n/a, no password. S26: user values reach the log as attributes and in activity descriptions that the writer cleans.

### Account delete guard (N11)
- `accountadmin.Delete` maps the RESTRICT keys of `attendance_*` (SQLSTATE 23001 and 23503) to 409 `ACCOUNT_HAS_HISTORY`. Tests for the user hard delete and the employee cancel.

## OWASP coverage

Integrity classes:
- Idempotency: found and fixed earlier in the track (punch key and hash, correction key and hash, break key); the geofence writes use constraints (see S11).
- Race conditions: not found. The race and held-lock tests above pass with `-race`.
- N+1: not found. Lists use joins and one statement for each page.

OWASP Top 10:2025:
- A01 Broken Access Control: not found. Routes, scope, and IDOR checked in sections 1 and 7; observation 2 for act-as on the geofence writes.
- A02 Security Misconfiguration: not found. No new variable, no debug route, no public route.
- A03 Software Supply Chain: not found. One new library (`golang.org/x/image`, lane 2); `vulncheck` and `check:audit` are in the T38 full verify.
- A04 Cryptographic Failures: not found. The device id is stored as a SHA-256 hash, the challenge is random, the selfie is a private object.
- A05 Injection: not found. All SQL is sqlc; the `ILIKE` pattern is escaped; CSV cells are escaped.
- A06 Insecure Design: not found. Server time only, one-time challenge, flags with Settings actions, append-only history.
- A07 Authentication Failures: not found. Token type checks pass (S20 test).
- A08 Software or Data Integrity Failures: not found. Triggers protect the original punch and the corrections.
- A09 Logging and Alerting Failures: not found. Every mutation writes an activity line; the 21st correction alerts (BR44); the retention failure alerts.
- A10 Mishandling of Exceptional Conditions: found, fixed (finding 1: a long User-Agent gave 500).

OWASP API Security Top 10:2023:
- API1 Broken Object Level Authorization: not found. A foreign and a missing id give one 404 body (AC62, AB4).
- API2 Broken Authentication: not found. See A07.
- API3 Broken Object Property Level Authorization: not found. Unknown fields give 422; flags show to readers of `attendance:read` only.
- API4 Unrestricted Resource Consumption: not found. Body, photo, page, row, and range caps; the punch rate limit; the image pixel cap.
- API5 Broken Function Level Authorization: not found. Each key gates its routes; evidence has its own key.
- API6 Unrestricted Access to Sensitive Business Flows: not found. Challenge, rate limit, and flags guard the punch flow.
- API7 Server Side Request Forgery: n/a. No request to a user URL.
- API8 Security Misconfiguration: not found. See A02.
- API9 Improper Inventory Management: not found. The parity test compares the routes with the contract in both directions.
- API10 Unsafe Consumption of APIs: n/a. No third-party response is consumed.

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST /me/clock-in, /me/clock-out | ok (S10, unknown field 422) | ok (key replay, 20 parallel give 1) | ok (own token only) | ok (employee from token) | ok (accuracy limit, note length) | ok (one Clock In per period by unique index) | ok (magic bytes, decode, EXIF strip, 413) |
| POST /me/breaks/start, /end | ok (key only) | ok (key replay, 10 parallel give 1) | ok | ok | n/a | n/a | n/a |
| POST /me/challenges | ok (no body) | ok (rate limit) | ok | ok | n/a | n/a | n/a |
| POST /records/{id}/corrections | ok (original time not a field) | ok (key and hash; row version) | ok (403, own record 403) | ok (404) | ok (reason 10 to 1,000, time rules) | ok (append-only) | n/a |
| POST /absences | ok | ok (key and hash) | ok | ok (404) | ok | ok (409 on a day with a Clock In or an absence) | n/a |
| POST /geofences/.../versions and cancel | ok | ok (constraints, 409) | ok | ok (404) | ok (radius, zone count) | ok (a begun or used version is locked) | n/a |
| POST /geofence-exceptions and cancel | ok | ok (constraint, 409) | ok | ok (404) | ok (range, reason) | ok (cancel, never delete) | n/a |
| GET /export, /export/print | n/a | n/a | ok (403 without the key) | ok (scope) | ok (366 days, row cap) | n/a | ok (formula escape) |

## Result

Findings: no must-fix finding. One should-fix finding (SEC-1: an unbounded User-Agent gave a 500 on a punch, S06, S22) fixed. Two observations: the geofence writes carry no `forbid-act-as` guard in the spec (S14, owner ARC, risk Low, audited), and the team id array can be large (accepted).

Remediation: SEC-1 fixed in `68a6e21a` with the test first. Observation 1 goes to ARC as a contract change request; the `be` track adds `ForbidActAs` to the four geofence writes when the spec lists the guard.

Re-review: the fix of finding 1 is in `68a6e21a`. `TestLongUserAgentIsCutNotRefused` failed before the fix (`/tmp/next/att-be/t20-red-ua.txt`) and passes after it. The attendance package (90 s), lint, gofmt, sqlc diff, archtest, and the parity package pass alone with `-race` after the fix. Scan from the fork SHA of the track (`98da0689`): `security-quality: PASS (122 changed files, 1 security scope(s))`. Scan from the merge base with `origin/staging` (`c5337ded`): `EVIDENCE Evidence is missing frontend-security-review`, because the contract lock commits changed two files under `apps/web/src/lib` (`api-paths.ts`, `contract-types.ts`) and the FE track owns the frontend evidence file. The `be` range has no other frontend change; the scan from the merge base passes when the FE evidence file is merged.

Status: PASS

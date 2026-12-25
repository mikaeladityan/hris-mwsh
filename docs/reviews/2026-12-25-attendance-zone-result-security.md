# Security review: attendance zone result (be and fe)

Branch: `bugfix/attendance-zone-result`. Plan: `docs/plans/2026-12-25-attendance-zone-result.md` (T1 to T3, review fix `bug134-r1-r1-s0-F1`). GitHub issue #134. Reviewed range: `origin/staging..HEAD`.
Reviewer: claude:claude-sonnet-5-5 (the worker that built the change; self-review). The CODE gate is a separate review by another model family.

Scope: apps/api/internal/modules/attendance (punch.go, today.go, queries.sql, store/queries.sql.go), apps/web/src/features/attendance (use.attendance-punch-flow.ts)
Skill: backend-security-review, frontend-security-review
Findings: none (no must-fix and no should-fix finding); 1 observation (O1), not a defect
Remediation: none needed. O1 is an accepted residual that the module docs already list (AB26).
Re-review: the first scan failed with "Security evidence file is required for changed backend/frontend scope". This file is the evidence. After its commit: `bun run check:security -- --base 6c0943cb --head HEAD` printed `security-quality: PASS (12 changed files, 2 security scope(s))`.
Status: PASS

## Entry points reviewed: 3

- `POST /api/app/attendance/me/clock-in` and `POST /api/app/attendance/me/clock-out` → `handler.punch` → `service.punchTx` (NOTE_REQUIRED answer). Web: `usePunchFlow` → `attendanceService.clockIn` / `clockOut` → BFF route `POST /api/attendance/clock-in` / `clock-out` (`handlePunchUpload`).
- `GET /api/app/attendance/me/today` → `service.today` → `todayOn` → `finishToday` (new query `LastZoneResultOfEmployeeOnDate`). Web: `attendanceQueries.today`.

All three routes are self-service routes of the attendance module (`x-permission: "-"`, S01 exception in `security.md`). No route is added. No route chain changed.

## What changed

- `punch.go`: the `NOTE_REQUIRED` error holds `details: {"zone_result": "OUT_OF_ZONE"}` only when the zone result is OUT_OF_ZONE. Every other case holds no details.
- `queries.sql`: new read query `LastZoneResultOfEmployeeOnDate`. It binds `employee_id`, `from_at`, `until_at`, reads one column, has `LIMIT 1` and a fixed order.
- `today.go`: `zone_state` takes the zone result of the last punch of the local date for a WFO day. The values IN_ZONE and OUT_OF_ZONE are already in the contract enum.
- `use.attendance-punch-flow.ts`: `outOfZone` reads `body.details.zone_result`. It keeps only the value OUT_OF_ZONE.
- No contract change, no migration, no new permission key, no new dependency, no `VITE_*` value, no new server function, no new cookie.

## Backend checklist (backend-security-review)

### 0. Business rules
BR48 and AC68, AC70 (note step, no flag named), AC20 (night shift date) each have a test: `TestOutOfZoneNeedsANoteAC11AC68`, `TestStaleLocationFlagAC48`, `TestTodayZoneStateFollowsTheLastPunch`, `TestTodayZoneStateOfANightShiftAC20`. The Go tests run in CI only (user decision 2026-12-23).

### 1. Authorization (S01, S05)
The three routes keep their chain: Authenticate, RequireActive, Validate. They carry no `RequirePerm` by the S01 exception for `/api/app/attendance/me/`. The employee comes from the token (`employeeOf(ctx, user)`), never from the body or the path (S10). The new query takes `emp.id` from that call. A caller reads only the own zone result (own-row scope). Existing tests of `me_routes_test.go` still cover 401 and own-row scope.

### 2. SQL (D04, D05, D09)
The query lives only in `queries.sql`; `store/queries.sql.go` is sqlc output (`sqlc diff` exit 0). All values are bound parameters; no string-built SQL. One query per card, no loop (D09). `LIMIT 1` with a fixed `ORDER BY` bounds the read (S22, D10, L203). The date range uses `idx` on `attendance_punches (employee_id, server_at)` from `data.md`.

### 3. Input (H02, H03, S06)
No new input. The request bodies and the validators are unchanged. The client sends no zone result, time, or flag (BR2, BR5, BR35, BR46).

### 4. Data exposure (H04, E04, S03)
The `NOTE_REQUIRED` body names the zone result for OUT_OF_ZONE only. It names no flag: the tests assert that the body holds no word "flag", NEW_DEVICE, DUPLICATE, SHARED, or STALE (AC70). A STALE_LOCATION-only refusal has no `details` at all. The `/me/today` answer holds `zone_state` (IN_ZONE or OUT_OF_ZONE), never a flag. No database text, path, or stack in an error. No log change.

### 5. Configuration (S04, S07, S08)
No config, secret, or dependency change.

### 6. Jobs and integrations (J04, J06, C04)
n/a. No job or outbound call is touched.

### 7. Organization scope (S09)
No organization boundary is added.

### 8. Fraud and integrity (S10 to S19, D12 to D14)
No write path changes. The refused punch still stores nothing, keeps the challenge, and writes no attempt row. The idempotency lifecycle (S11) is untouched: the same key with the note still works after `NOTE_REQUIRED`. No float, money, or status change.

### 9. Identity, outbound calls, cost, surface (S20 to S26)
No credential, route group, or outbound call changes. The new read is bounded (S22).

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST /me/clock-in, /me/clock-out | ok: the server derives the zone result (S10) | ok: unchanged (S11) | ok: own-row only (S01 exception) | ok: the employee comes from the token | n/a | n/a | ok: unchanged |
| GET /me/today | n/a (read) | n/a | ok: own-row only | ok: the query binds the token employee | n/a | n/a | n/a |

## Coverage (owasp.md)

- Idempotency: not found. No write path changed; the replay and conflict tests are unchanged.
- Race conditions: not found. The change reads one row and adds no check-then-act.
- N+1: not found. One extra query per card; none in a loop.
- API1 object level authorization: not found. The employee comes from the token.
- API2 authentication: n/a. No credential change.
- API3 object property level authorization: not found. The answer adds one enum value that the contract already allows, and one detail for the employee's own punch.
- API4 resource consumption: not found. `LIMIT 1`, an indexed filter.
- API5 function level authorization: n/a. No route added.
- API6 sensitive business flows: found, accepted (O1).
- API7 SSRF, API8 misconfiguration, API9 inventory, API10 unsafe consumption: n/a. No outbound call, no config, no route.
- A01 access control, A03 injection (bound parameters), A04 insecure design, A05 misconfiguration, A09 logging: not found.
- A02 crypto, A06 components, A07 authentication, A08 integrity, A10 exceptional conditions: n/a. No change; the new read returns its error (not swallowed) except `ErrNoRows`, which keeps READY.

## Frontend checklist (frontend-security-review)

### 1. Authorization (FS01)
No new screen. The route guard, `<Can>`, and the sidebar entry are unchanged. The Go API stays the authority.

### 2. Session, cookie, and tokens (FS02, FA07)
No token, cookie, or storage code changed. The hook holds the zone result in component state only.

### 3. BFF boundary and request middleware (FS07, FS08, FD03)
No new server function and no new route. The punch route `handlePunchUpload` is unchanged: it forwards the API error body, as before. The client sends no zone result (`punch-route.server.test.ts` still refuses the field).

### 4. Env and bundle (FS05)
No `VITE_*` value or env read.

### 5. Rendering untrusted content (FS03)
No HTML is rendered. The hook keeps only the literal "OUT_OF_ZONE"; any other value becomes `undefined`. The note step text comes from `noteStepText`, a fixed Indonesian string.

### 6. Redirects (FS04) and 7. Errors (FS06)
No redirect change. No `console.*`. The hook does not print the body.

### 8. Client trust and integrity (FF05, FS09 to FS12)
The browser treats the zone result as display text only and sends none. The `idempotency_key` lifecycle (FS10, FS12) is unchanged. No personal data in a URL.

### 9. Uploads and downloads and 10. Dependencies
No change.

## Observation

- O1: an OUT_OF_ZONE answer tells the employee that the point is outside the punch area. A person who sends many punches could learn the zone boundary. The stored-punch answer already shows the zone result (`api.md` step 8), the module docs name the residual (AB26, accepted), and a refused or noted attempt is counted and rate limited (S11). The result is the employee's own, and it shows no flag, threshold, or distance. Disposition: accepted, no code change.

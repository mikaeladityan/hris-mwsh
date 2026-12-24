# Security review: notification quiet hours (be)

Branch: `feature/notification-quiet-hours`. Plan: `docs/plans/2026-12-24-notification-quiet-hours.md` (T7 to T10). Reviewed range: `7eeb79b1..5974deb0` (commits `f99f9599` T7, `8ce9e9b5` T8, `8930a69c` T9, `5974deb0` T10).
Reviewer: claude:claude-sonnet-5-5 (the worker that built the track; self-review, ledger row `self-review BE`). The CODE gate is a separate review by another model family.

Scope: apps/api/internal/platform/settings, apps/api/internal/platform/notify, apps/api/internal/platform/deps, apps/api/internal/modules/settings, apps/api/internal/modules/me, apps/api/internal/app
Skill: backend-security-review
Findings: no must-fix and no should-fix finding; 2 observations (O1, O2), none a security defect
Remediation: none needed. O1 and O2 change no code.
Re-review: CODE review rounds 2 to 4 fixes. The row query adds one column, `db_now` (a read of the database clock, an exact timestamp; no input, no new table), and returns the age in whole microseconds. The worker takes the window "now" and the deadline from that instant. The log test now captures every attribute, `With` attributes, groups, and repeated names. No finding remains. Round 1 fixes (commit `970da8fe`): The worker holds one absolute push deadline (`readAt + remaining`); a later read cannot move it. `ParseQuietHours` checks exact property names before it decodes, so a value with a wrong-case name counts as no quiet hours (fail open, BR54). The log keeps its closed set of attributes, which a test now enforces. No new route, query, or input. No finding remains. First review of the track: the scan `bun run check:security` is not run by this worker (verification is CI only, user decision 2026-12-23, temporary deviation). CI job `SECURITY QUALITY` runs it on the pushed SHA.
Status: PASS

Routes reviewed: no route is added or changed. The two version routes of Settings (`GET` and `POST /api/app/settings/parameters/{key}/versions`) keep their chain Authenticate, RequireActive, `RequirePerm`, and the request validator. `TestTheParameterVersionRoutesAnswer401And403` proves 401 and 403 through the real chain (AC98 to AC100).

## What changed

- T7: an optional `Parameter.Check` hook. `Service.validateValue` runs it after the JSON Schema passed, on `CreateVersion` and `CorrectVersion`. `AddParameter` runs it on `FirstValue`. The registry reaches the Settings service through `Deps.Catalog` (N4a). A nil registry or a key without a hook adds no rule.
- T8: `platform/notify/quiethours.go`, the pure rules: `ParseQuietHours`, `InWindow`, `WindowEnd`. No database, no clock, no network.
- T9: the key `notification.quiet_hours` and its catalog entry: scope global, not sensitive, first value `enabled` false, `Check: notify.CheckQuietHours`.
- T10: `quietDecision` in the push send worker (`modules/me/jobs.go`). It defers with `river.JobSnooze` or cancels the push.
- No migration, no query change, no contract change, no new permission key, no new dependency.

## Observations

1. **O1, zone data comes from the host (BR50, S07)**: `time.LoadLocation` reads the host tzdata. The plan does not embed tzdata (the same assumption as `BUSINESS_TIME_ZONE`, `config.go:179`). A host with no tzdata refuses every name except `UTC`, so a save answers 422 and the worker sends at once for a stored value it cannot load (fail open, BR54). No push is lost and no value is accepted that the host cannot load. Proposed handling: none; the deploy image already needs tzdata for `BUSINESS_TIME_ZONE`.
2. **O2, a value written outside the API (S10, AB14)**: a row written straight into the table can hold a value that breaks the rules. The worker re-parses with `ParseQuietHours` on each run, which refuses unknown properties, missing properties, bad times, equal times, `Local`, and an unloadable zone. A refused value sends the push at once and logs one warning with a fixed reason text. This is the intended fail-open of BR54. `TestAPushIsSentAtOnceWhenNoValidWindowApplies` (AC84, AB14) covers the stored value with `"extra": 1`.

## Business rules without a test (L007)

None. BR49 to BR60 map to these tests: BR49, BR50, BR59 (`quiethours_test.go`: AC80 to AC82, AC88, AC95, AC97), BR51 to BR54 (`jobs_quiet_test.go`: AC78, AC79, AC83, AC84, AC89), BR55 and BR56 (`jobs_quiet_test.go`: AC90, AC91), BR33 and S03 (`jobs_quiet_test.go`: AC92), BR2, BR35, BR10, BR13 (`catalog_test.go`, `quiet_hours_catalog_test.go`: AC85 to AC87), BR3 and BR14 (`service_version_check_test.go`, `catalog_test.go` of `platform/settings`). BR57 and BR58 and the form rules belong to the `fe` track. The `go test` runs need Postgres: CI only.

## Checklist coverage

### 1. Authorization (S01, S05)
- No route added. The version routes keep `RequirePerm(settings:read)` for `GET` and `RequirePerm(settings:manage)` for `POST`. A global value still needs `company:access:all` (AC100, `scope_permission_test.go`).
- The `Check` hook receives only the value of the request. It has no actor, company, or owner input. The worker reads the global value with `settings.Subject{}`; it needs no owner data (S10).
- The worker keeps the owner and key checks before `quietDecision`, and a wake runs them again (AC83).

### 2. SQL (D04, D05, D09)
- No query changed. No string-built SQL. `quietDecision` makes one `Reader.Resolve` call per run, outside any loop.

### 3. Input (H02, H03, S06)
- The value schema of the catalog bounds `start` and `end` (pattern `HH:MM`), `time_zone` (pattern and `maxLength` 64), and refuses extra properties. `Check` repeats the bounds in code, so a value stays refused when the schema is skipped.
- `Check` is pure and bounded: one JSON decode of a value that the body limit and the schema already cap, one regular expression match (RE2, linear time), and one `time.LoadLocation` of a name of at most 64 bytes. `WindowEnd` scans at most 2,880 minutes (`maxEndScanMinutes`).
- `Local` is refused in any case. A name that breaks the pattern is refused before `LoadLocation`, so a name with `..` or a leading `/` never reaches the file system lookup (S26). The pattern allows no `.` and no leading `/`.

### 4. Data exposure (H04, E04, S03)
- The 422 answer carries a fixed Indonesian message with the location `value`. The `Check` error text is not sent to the client.
- The worker logs: one `Info` line for a defer (`job_id`, `wait_seconds`), one line for a suppress (through `cancel`), and one `Warn` for a refused stored value (`reason`, a fixed text that names no stored value). No endpoint, `p256dh`, `auth`, or VAPID key reaches a log line (AC92 scans every attribute). The defer and the suppress write no activity row.

### 5. Configuration (S04, S07, S08)
- No new variable, secret, or dependency. See O1 for the host tzdata assumption. `vulncheck` and `check:audit` were not run: no dependency changed.

### 6. Jobs and integrations (J04, J06, C04)
- The job args are unchanged (ids only). `river.JobSnooze` does not use an attempt (River v0.51.3, N2), so `sendMaxAttempts` stays 25 and a long window cannot exhaust the retries. A deferred job keeps its `created_at`, so the age and the deadline keep counting (AC78: the second run sends with 63,000 s of TTL left).
- The suppress path uses `cancel`, the same path as the deadline, so the writer never fails (BR33). A store error from `Resolve` returns an error and River retries it; it is not a silent drop.
- No outbound call was added. The push call runs after the decision, as before.

### 7. Organization scope (S09)
- The parameter is global in one deployment. No organization or tenant boundary is added.

### 8. Fraud and integrity (S10 to S19, D12 to D14)
- No money, balance, or document is posted. The save of the parameter uses the existing version route with its idempotency key, history row, and activity log (S11, S14); T7 changes only the value check.
- `AddParameter` refuses a `FirstValue` that fails `Check`, and a sensitive key with a `FirstValue` is still refused (BR14).
- The worker is read-only with respect to Settings. A defer cannot be forced by a caller: the window comes from the stored global value, which only `settings:manage` with `company:access:all` can change.

### 9. Identity, outbound calls, cost, surface (S20 to S26)
- No new route or credential type. No outbound request. No debug route.
- Cost (S22): one Settings read and a bounded scan per push run. A window that defers a push adds one snooze per window crossing, at most one per push.

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST /settings/parameters/{key}/versions (`notification.quiet_hours`) | ok: the value is checked by schema and `Check`; no actor or status is read from the body (S10) | ok: the existing idempotency key and `request_hash` are unchanged (S11) | ok: 401 and 403 route test (AC98 to AC100) | ok: a company-scope version is refused for this global key (AC87) | n/a | n/a | n/a |
| GET /settings/parameters/{key}/versions | n/a | n/a | ok: 401 and 403 route test | n/a | n/a | n/a | n/a |
| Push send worker (no route) | ok: a stored value that breaks the rules sends at once (AB14, AC84) | ok: a wake runs the owner and key checks again (AC83) | n/a | n/a | n/a | n/a | n/a |

## Coverage (owasp.md)
- Idempotency: n/a: no balance, money, or document post. The version route keeps its idempotency key.
- Race conditions: not found: the change adds no write path. The worker reads one value per run. Two saves are serialised by the existing version logic.
- N+1: not found: one `Resolve` per run, no loop over rows.
- A01 Access control / API1 / API5 / API7: not found: no route changed; `RequirePerm` and the global-scope rule are tested (AC98 to AC100); no outbound request.
- A02 Misconfiguration / API8: not found: no new setting, variable, or route. O1 records the tzdata assumption.
- A03 Supply chain: n/a: no dependency changed.
- A04 Cryptography: n/a: no secret or hash change. The VAPID key checks are unchanged.
- A05 Injection: not found: no SQL change; the zone name is matched against a strict pattern before `LoadLocation`, so no path text reaches the file system.
- A06 Insecure design / API6: not found: the abuse-case walk above; AB13 to AB16 have tests.
- A07 Authentication / API2: n/a: no login, refresh, or credential change.
- A08 Data integrity: not found: the value is checked twice (schema and `Check`) on save and once more on each worker run.
- A09 Logging and alerting: not found: AC92 scans every log attribute for the endpoint, `p256dh`, `auth`, and the VAPID key; the `Warn` reason is a fixed text.
- A10 Exceptional conditions: not found: a refused stored value fails open (BR54); a store error is returned for a River retry; the suppress path cancels and never fails the writer (BR33).
- API3 Object properties: not found: the schema refuses extra properties; the worker parser uses `DisallowUnknownFields`.
- API4 Resource consumption: not found: the scan is capped at 2,880 steps; the zone name is capped at 64 bytes; the snooze needs no attempt.
- API9 Inventory: not found: no route added.
- API10 Third-party APIs: n/a: no third-party call added.

Status: PASS

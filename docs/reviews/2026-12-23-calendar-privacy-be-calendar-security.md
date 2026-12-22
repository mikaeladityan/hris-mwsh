# Security review: calendar-privacy (be-calendar)

Branch: `feature/calendar-privacy-be-calendar`. Plan: `docs/plans/2026-12-22-calendar-privacy.md`. Tasks: T8 to T21. Base commit: `e3ad584`.
Reviewer: claude:sonnet-5-5 (BE worker, track `be-calendar`). This is a self-review of the builder. It does not close the CODE gate.

Scope: apps/api/internal/modules/calendar, apps/api/internal/platform/holidaysource, apps/api/internal/platform/config, apps/api/internal/platform/httpx/middleware, apps/api/cmd/worker, apps/api/internal/contract, packages/contract/openapi
Skill: backend-security-review

Routes reviewed: the calendar routes of T8 to T21, including the four source routes (T20) and `POST /source/csv` (T21). Workers reviewed: 2 (`calendar_source_sync`, the expiry job).

Findings: no 🔴; 🟡 none open; 🟢 1 the CSV upload route has no rate limiter (accepted, below); 🟢 2 the `text/csv` content type is now allowed in the shared Sanitize middleware (accepted, below); 🟢 3 two rate-limit tests need a Redis with 64 databases (environment, not a defect).

### 🟢 Notes (accepted lows)

1. **apps/api/internal/modules/calendar/routes.go — `POST /source/csv` has no per-account rate limiter.** The route needs the `manage` permission, has `BodyLimit` of 64 KiB, and takes one advisory lock per promote. A holder of `manage` can upload often. Each upload is one transaction and writes the activity log. Risk: load from a trusted role only. The start route has `sourceRunLimiter` (5 per 10 minutes). Add a limiter if QA wants one.
2. **apps/api/internal/platform/httpx/middleware/sanitizer.go and validator.go — `text/csv` is a new allowed content type.** Without it a production `text/csv` POST would answer 415. The validator now reads the body of `text/csv` as plain bytes (`PlainBodyDecoder`), so the upload handler owns the parse and the line numbers. Every other route still needs the content types its spec lists: the validator rejects a `text/csv` body on a route whose spec has no `text/csv` content. `sanitizer_test.go` covers the allowed list.
3. **Rate-limit tests need Redis index 16.** `TestTheSubmitRouteIsRateLimitedPerAccount` and `TestTheStartRouteIsRateLimitedPerAccount` use `REDIS_DB` 1 plus slot 15. The local Redis has 16 databases, so the index is out of range. CI runs Redis with 64 databases. The code is unchanged. This is not a security defect.

## Checklist

### 0. Business rules
Each T8 to T21 task has named tests in its commit. T19 to T21 tests: `sync_diff_test.go`, `sync_service_test.go`, `sync_job_test.go`, `handler_source_test.go`, `source_csv_test.go`.

### 1. Authorization (S01, S05)
- Every calendar route chains Authenticate, RequireActive, RequirePerm, then Validate. The source routes and the CSV route need `manage`.
- The actor comes from `auth.UserFrom(ctx)` and from the job (email `system`), never from the body (S10).
- T02: 401, 403 with a non-system token, and the main 4xx exist for each source route and for the CSV route (401/403/415/413 matrix).

### 2. SQL (D03, D04, D09)
- All SQL is in `queries.sql`. No string-built SQL. `sqlc diff` is clean.
- Promote and reconcile run in one `db.InTx`. The calendar entries lock is `7_308_001`. The submit idempotency lock is `7_308_002`, keyed by account and key.
- A claim of a run is one atomic `UPDATE` (`ClaimSourceRun`). A second active run gives 409 `SYNC_RUNNING`.
- No query in a loop over rows.

### 3. Input (H02, H03, S06)
- The CSV route has `BodyLimit(MaxSourceCSVBytes)` of 64 KiB and `requireCSV` (415 unless `text/csv`).
- `parseSourceCSV` checks encoding, header `date,kind,name`, column count, date format and range, kind, name length, a duplicate date, the day count, and an empty file. It lists at most 20 issues.
- AB11: a name that starts with `=`, `+`, `-`, or `@` is refused, and so is a control character. A later export cannot carry a formula.
- The request validator and the generated types are the contract. No local wire type.

### 4. Data exposure (H04, E04, S03)
- Responses use generated types. The source URL and the fetched body never appear in a response or a log. A failed run stores a fixed code (`SOURCE_FETCH_FAILED`, `SOURCE_PARSE_FAILED`), not the remote text.
- The CSV 422 answer holds line numbers and codes only, never the file content.

### 5. Configuration (S04, S07, S08)
- `HOLIDAY_SOURCE_BASE_URL`, `HOLIDAY_SOURCE_TIMEOUT`, and `HOLIDAY_SOURCE_MAX_BYTES` are read by `config.Load`. No secret is in code or fixtures.
- No new dependency in T8 to T21.

### 6. Jobs and integrations (J02, J03, J04, J06, C04)
- Args are the run id only (`SourceSyncArgs{RunID}`). The job is unique by args and by a 1 minute period, in the live states plus Completed.
- The periodic job has a fixed id and a time zone cron (`CRON_TZ=<zone> 0 3 * * 1`).
- The worker had no job client. `cmd/worker/jobs.go` now builds an insert-only client so a SYNC request can queue its job (J02).
- The job returns nil after a failed fetch and stores a FAILED run. It does not retry in a loop.
- The fetch runs outside any transaction (C04).
- The kill switch `calendar.sync.enabled` and `calendar.sync.years_ahead` (0 to 2) come from Settings.

### 7. Organization scope (S09)
The change adds no organization or tenant boundary.

### 8. Fraud and integrity (S10–S19, D12–D14)
- A source snapshot is promoted in one transaction. A failed transaction stores nothing (tested: it gives 500 and leaves no rows).
- A reject or approve of a change request is a state change with a lock and a version check (T8 to T18).
- The CSV upload is not money or a document. A repeat of the same file gives the same result by the reconcile diff.

### 9. Identity, outbound calls, cost, surface (S20–S26)
- SSRF (AB1 to AB12 of calendar): only the worker fetches (never a request). `platform/holidaysource` allows https only, refuses a redirect, dials only a public IP (the check runs on the resolved address), and caps time and size. The URL comes from configuration, never from a request.
- No debug or documentation route. User values reach logs as `slog` attributes.

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST /source/runs (start) | ok: the actor is the token | ok: one active run, 409 | ok: 403 without `manage` | n/a | ok: 5 per 10 minutes | n/a | n/a |
| POST /source/csv | ok: the actor is the token | ok: same file, same result | ok: 403 without `manage` | n/a | ok: 64 KiB, 20 issues, day cap (🟢 1: no rate limit) | n/a | ok: AB11 formula, control characters, encoding, oversize |
| GET source status, runs, days | n/a | n/a | ok: 403 without the key | n/a | ok: list window | n/a | n/a |
| worker calendar_source_sync | ok: run id only | ok: unique by args | n/a | n/a | ok: size and time caps | n/a | ok: parse errors give a fixed code |

### Coverage (owasp.md)
- Idempotency: n/a: no balance or money. The submit lock `7_308_002` covers the change request key.
- Race conditions: not found: checked the entries lock, the atomic run claim, and the promote transaction.
- N+1: not found: hand review; HRIS has no statement counter (T09).
- A01 Access control / API1 / API5: not found: checked the route chain and the 401/403 tests.
- A02 Misconfiguration / API8: found: 🟢 2 (`text/csv` allowed). Checked: body limits and content types per route.
- A03 Supply chain: not found: no new dependency.
- A04 Cryptography: n/a: no new secret or crypto.
- A05 Injection: not found: sqlc only. The CSV formula check (AB11) covers the export side.
- A06 Insecure design / API6: found: 🟢 1 (no CSV rate limit). Checked: the abuse-case walk above.
- A07 Authentication / API2: not found: the standard `Authenticate`.
- A08 Data integrity: not found: checked the activity rows and the single-transaction promote.
- A09 Logging and alerting: not found: no log holds the source URL or the file content.
- A10 Exceptional conditions: not found: checked the failed fetch, the failed parse, and the failed transaction.
- API3 Object properties: not found: generated types, no client-set owner.
- API4 Resource consumption: not found: checked the 64 KiB body, the issue cap, and the fetch limits.
- API9 Inventory: not found: the routes match the spec (`check-parity` runs in CI).
- API10 Third-party APIs: not found: the holiday source answer is bounded in size and time and parsed only as ICS.

Remediation: no 🟡 or 🔴 finding. 🟢 1 is left to QA. 🟢 2 and 🟢 3 are accepted. No code change.

Re-review: this sprint is CI-only. The author ran, one package at a time with the output in `/tmp/next/calendar-privacy/`: `go test -race -count=1` over `internal/modules/calendar/...` (only the two Redis-index failures of 🟢 3), `internal/platform/holidaysource/...`, `internal/platform/config/...`, `internal/platform/httpx/...`, `cmd/worker/...`, and `internal/modules/rbac/...` (exit 0). `go build ./...`, `go vet`, and `gofmt -l` are clean. The author did not run `bun run check:security`, `gate`, `vulncheck`, or `check-parity`; CI runs them. The CODE reviewer and QA must read the CI result.

Status: PASS

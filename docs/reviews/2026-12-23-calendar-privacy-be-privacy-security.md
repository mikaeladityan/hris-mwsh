# Security review: privacy notice backend (be-privacy, T22 to T28)

Branch: `feature/calendar-privacy-be-privacy`. Plan: `docs/plans/2026-12-22-calendar-privacy.md`.
Reviewer: claude:sonnet-5-5 (BE worker, track be-privacy). The calendar tasks (T8 to T21) have their own file from be-calendar.
Commits: `7c29319` T22, `dce158e` T23, `d9003f4` T24, `dda70b9` T25, `3668393` T26, `e035abc` T27, `938ccb0` T28.

Scope: apps/api/internal/modules/privacynotice, apps/api/internal/modules/me (privacy_notice.go, routes.go), apps/api/internal/platform/privacynotice, apps/api/cmd/worker (jobs.go)
Skill: backend-security-review

Verification: scan = CI. The sprint rule (CI only) forbids a local `go test`, gate, or `check:security` run. This review is a read of the committed code and tests. No test result is claimed here.

Findings: none open. Two observations (O1, O2) below need no change.

Remediation: none needed.

Re-review: not needed, because no finding led to a code change. CI runs `bun run check:security` and the Go tests on the final commit.

Status: PASS

## Routes reviewed: 10

| Route | Chain | Key | Test |
|---|---|---|---|
| GET `/api/app/privacy-notice/versions` | Authenticate, RequireActive, RequirePerm, Validate | `privacy-notice:read` | 401, 403, list, scope |
| POST `/api/app/privacy-notice/versions` | same | `privacy-notice:manage` | 401, 403, 422, 201 |
| GET `.../versions/{id}` | same | read | 404 out of scope (P-AC11) |
| PATCH `.../versions/{id}` | same | manage | 409 `NOT_DRAFT` |
| DELETE `.../versions/{id}` | same | manage | 204 only for a never-submitted draft |
| POST `.../versions/{id}/submit` | same | manage | replay, 422, 404 |
| POST `.../steps/approve` and `.../steps/reject` | same | `RequireAnyPerm` of the three review keys; the service checks the key of the current step | 403 other holder, 403 author, 409 not in review |
| GET `/api/app/me/privacy-notice` | `me/` chain, no `RequirePerm` (S01 exception) | none | 401, own employee only |
| POST `/api/app/me/privacy-notice/acknowledgements` | `me/` chain plus `ForbidActAs` | none | 401, act-as 403, 404, 409, replay |

Jobs reviewed: `privacy_notice_publish_notify`, `privacy_notice_step_escalation` (workers, no HTTP route).

## Checklist

- **Business rules (L007):** every BR of the module has a test with its AC ID in the name. T22 to T28 tests carry the AC IDs (P-AC1 to P-AC37, AB9). Execution is pending in CI.
- **Authorization (S01, S05):** every backoffice route has `RequirePerm` or `RequireAnyPerm` after Authenticate and RequireActive, and `d.Validate` after it. The two `me/` routes use the S01 exception: they touch only the row of the employee of the token. The actor comes from `auth.UserFrom(ctx)`. The acknowledgement body has no employee id (AB1, P-AC18). `ForbidActAs` blocks act-as sessions (AB2, P-AC19).
- **Scope and IDOR (S05, S09, ADR 0035):** each service call runs `rbac.CompanyScope` and `requireVisible`. A version with a company outside the scope answers 404 on read, update, delete, submit, and decide (P-AC11 tests at service and route level). Create refuses a company out of scope.
- **Self-decision (S14, BR4):** the author never decides its own step. The conditional update and a database check both refuse it. The author is excluded from holders in `approval.Holders`, including for the escalation notice.
- **SQL (D04, D05, D09):** all SQL is in `queries.sql` (sqlc). No string-built SQL. List queries use `LIMIT/OFFSET` with a window check (`httpx.CheckListWindow`). Detail and list figures use one statement per page (no N+1). The publish job reads the audience in keyset chunks of 500 (`ListAudienceAccountChunk`, hard `LIMIT`) and inserts the dedupe rows with one `unnest` statement per chunk.
- **Input (H02, H03, S06):** the spec holds `maxLength` (title 200, body 20000, reason 500) and `maxItems` (100, 50, 20) for the request schemas. Text is stored as sent and escaped on output (AB8, P-AC31 tests).
- **Data exposure (H04, S03):** responses are generated types. The ack response holds id, version, hash, and time only. Errors use fixed messages. The `NOT_CURRENT` details name the current version id and number, which the caller may read. Job payloads carry ids and numbers only (J04).
- **Integrity (D12 to D14, S11):** submit has an `idempotency_key` with an advisory lock (namespace `7_308_004`) and a request row. The counter lock is `7_308_003`. Both are in the registry; be-calendar uses `7_308_001` and `7_308_002`. Decisions are conditional updates with one winner (AB6). The acknowledgement uses `ON CONFLICT DO NOTHING` on a unique key (AB9). Decisions and acknowledgements are append-only by database trigger (S13, S17). A published version is immutable by trigger (AB7).
- **Jobs (J01 to J06):** both workers validate the payload and cancel an invalid one (`river.JobCancel`). The publish job writes the dedupe row and the notification in one transaction per chunk, so a retry or a rerun sends nothing twice. The escalation job marks the step with one conditional update and notifies once. Unique options stop two live jobs for the same args. The jobs are inserted with `InsertTx` in the transaction of the submit or decision (J02).
- **Configuration (S04, S07, S08):** no new variable, secret, dependency, or outbound call. `bun run check:audit` is not needed: `go.mod` and `package.json` do not change.

## Observations (no change)

- **O1, escalation does not retry an early run.** `EscalateStep` matches only a step whose `due_at` has passed on the database clock. River schedules the job at that `due_at` on the same clock, so the job runs after the time. If it ran early, it would return no row and end. Risk: a missed escalation notice, not a data change. Accepted: both clocks are the Postgres clock.
- **O2, the worker process has no pusher.** The job writes notification rows. A Web Push is not sent for the publication or the escalation. This is a feature gap for the task owner (N8), not a security risk, and it leaks nothing.

## Coverage (owasp.md)

- Idempotency: found and covered: submit has a key, a request row, and a lock; the acknowledgement is idempotent by its unique key. Checked: replay, other payload, parallel identical requests. The decide, create, update, and delete routes post no balance, money, or document number; the decide route is a state transition guarded by D12.
- Race conditions: not found: checked the parallel approve and reject (one winner), the update that loses to a submit (row lock), the parallel acknowledgement (one row), the publish job rerun, and the escalation rerun.
- N+1: not found: checked list figures (one statement per page), the audience chunk query, and the one-statement `unnest` insert. No query in a loop over rows in the services and workers.
- A01 Access control / API1 / API5 / API7: not found: checked the route chains, the company scope with 404, the author exclusion, the own-row scope of `me/`, and the act-as refusal.
- A02 Misconfiguration / API8: not found: checked that no config, header, or CORS change exists in the diff.
- A03 Supply chain: n/a: no dependency change.
- A04 Cryptography: not found: the content hash is SHA-256 over title, NUL, and body. It proves the text and is not a secret.
- A05 Injection: not found: checked that all SQL is sqlc and that text input is a bound parameter. The stored body is escaped on output (AB8).
- A06 Insecure design / API6: not found: checked the review chain, the grace period, the material flag, and the single acknowledgement per version. A bulk or repeated flow has a unique key or a limit.
- A07 Authentication / API2: n/a: no token, session, or credential code changes. Act-as is refused on the acknowledgement route.
- A08 Data integrity: not found: checked the triggers (append-only, immutable published text, hash match) and the single transaction per chunk of the publish job.
- A09 Logging and alerting: not found: every mutating handler path writes the activity log in the service (S02), and the tests count the lines. The jobs write notification rows and no log line with user values.
- A10 Exceptional conditions: not found: checked that a missing template returns an error and rolls back the chunk, so River retries (test `TestPublishJobFailureRetriesTheChunkAndKeepsThePublication_PAC27`). The publication never rolls back.
- API3 Object properties: not found: checked that requests carry no status, number, author, or hash. The server sets them (S10).
- API4 Resource consumption: not found: checked the page-size window, the `maxItems` and `maxLength` values, and the chunk size of 500 in the publish job. No transaction runs longer than a chunk.
- API9 Inventory: not found: checked that the 10 routes are in `packages/contract/openapi/` and that `check-parity` covers them in CI.
- API10 Third-party APIs: n/a: no outbound call.

## Abuse-case walk

| Endpoint or job | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST versions | ok (S10) | n/a (a new draft each time) | ok 403 | ok 404 company | ok 422 limits | n/a | n/a |
| PATCH, DELETE version | ok | ok | ok 403 | ok 404 | ok 422 | ok 409 `NOT_DRAFT` | n/a |
| POST submit | ok | ok key and lock | ok 403 | ok 404 | n/a | ok 409 | n/a |
| POST approve, reject | ok | ok one winner (AB6) | ok 403 (AB5) | ok 404 | n/a | ok 409 | n/a |
| GET versions, detail | n/a | n/a | ok 403 | ok 404 | n/a | n/a | n/a |
| POST me acknowledgements | ok no employee id (AB1) | ok one row (AB9) | ok act-as 403 (AB2) | ok own employee | n/a | ok 409 stale (AB3) | n/a |
| GET me privacy-notice | n/a | n/a | n/a | ok own employee | n/a | n/a | n/a |
| publish notify job | n/a | ok dedupe table | n/a | n/a | n/a | ok ignores non-PUBLISHED | n/a |
| escalation job | n/a | ok conditional update | n/a | n/a | n/a | ok ignores decided step | n/a |

Abuse cases AB1 to AB9 of the module README map to tests: AB1 P-AC18, AB2 P-AC19, AB3 P-AC21 and P-AC22, AB4 P-AC11, AB5 P-AC4, AB6 P-AC5, AB7 P-AC1 and P-AC10, AB8 P-AC31, AB9 P-AC23 and the parallel tests. Execution is pending in CI.

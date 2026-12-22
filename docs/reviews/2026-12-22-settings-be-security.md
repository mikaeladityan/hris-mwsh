# Security review: settings pending changes and workflows (be-settings, T14)

Branch: `feature/settings-be`. Reviewed diff: `git diff a598563..fbdea14` (commit fbdea14).
Reviewer: claude:sonnet-5-5 (Orca worker, BE position), skill `backend-security-review`.

Scope: apps/api/internal/modules/settings, apps/api/internal/platform/config

Skill: backend-security-review

## Routes reviewed

Routes added in T14 (9), all in `apps/api/internal/modules/settings/routes.go`:

- `GET /changes`, `GET /changes/{changeId}`: read permission. The service filters by company scope and by the caller's role in the change (S05).
- `POST /changes/{changeId}/approve`: approve permission, `ForbidActAs`, rate limiter `settings-approve` (BR37, BR25).
- `POST /changes/{changeId}/reject`: approve permission, `ForbidActAs`.
- `GET /workflows`, `GET /workflows/{key}`, `GET /workflows/{key}/versions`, `GET /workflows/{key}/versions/{versionId}`: read permission.
- `POST /workflows/{key}/versions`: manage permission, `ForbidActAs`.

Changed routes: the sensitive create, correct and cancel of a parameter version now answer 202 with a pending change. Their chains are unchanged.

Every route chains Authenticate, RequireActive, RequirePerm and Validate (S01). The route table test checks 401 and 403 for each new route.

## Change summary

- A sensitive parameter write saves a pending change, not a version (BR14). A maker cannot decide the own change (403). A change that has a pending change blocks a second one (409).
- Approve needs a password re-check with argon2. Wrong password answers 401. The password is excluded from the idempotency request hash and is never logged or stored.
- Lock order (D14): the idempotency lock (7_303_001), then the target lock (7_303_002 for a parameter, 7_303_003 for a workflow), then the change row through one conditional `UPDATE`. Reject takes no target lock.
- Approve and reject end in one decision. A parallel pair gets one 200 and one 409 (AC24).
- BR18: a change whose start date has begun expires. The expiry commits, and the call answers 409.
- A sensitive write during act-as answers 403 `ACT_AS_BLOCKED` in the service (BR37).
- The approval limiter reads `SETTINGS_APPROVE_RATE_MAX` and `SETTINGS_APPROVE_RATE_WINDOW_SEC` and refuses a value below 1.

## Coverage (owasp.md)

- Idempotency: found and fixed during build. Create, correct, cancel, approve and reject use `settings_requests`. A replay returns the first answer (S11, AB5). A held-lock test covers the idempotency row.
- Race conditions: not found. The conditional `UPDATE` gives one decision. Tests cover parallel approve and reject, the held scope lock and the held change row (D03, D14).
- N+1: not found. The holder list, the step list and the worklist use one query each. No query runs in a loop over rows.
- A01 Access control / API1 / API5 / API7: not found. An approver must hold the step permission and have the company in scope. A change at a scope not bound to a company also needs `company:access:all`. The maker is refused. A user outside the scope gets no notification and no detail (AC31, S05).
- A02 Misconfiguration / API8: not found. The limiter defaults to 10 per 300 s when the config is zero. It is off only when `Env` is `test`.
- A03 Supply chain: n/a. No dependency change.
- A04 Cryptography: not found. The password check uses the existing argon2 verifier. No new secret or token.
- A05 Injection: not found. All SQL is in `queries.sql` with bound parameters. The interval is built in SQL from a column, not from a string.
- A06 Insecure design / API6: not found. Maker-checker is enforced in the service, not in the UI. The workflow version is fixed at submit time (BR22).
- A07 Authentication / API2: not found. Approve re-checks the password. Wrong password answers 401. The limiter bounds guesses (AB9, 429).
- A08 Data integrity: not found. Apply of an approved change runs in the same transaction as the decision. A failed apply rolls back the decision.
- A09 Logging and alerting: not found. Each mutating handler writes the activity log. Notifications carry no password and no value of a secret parameter.
- A10 Exceptional conditions: not found. A missing template version returns an error and rolls back. A workflow with zero live steps answers 422.
- API3 Object properties: not found. Handlers bind the generated request types only. The maker, status and step are server fields.
- API4 Resource consumption: not found. The lists are paged. Workflow steps are bounded (time limit 1 to 720 hours).
- API9 Inventory: not found. The new routes are in the OpenAPI spec. `check:parity` passes.
- API10 Third-party APIs: n/a. No outbound call.

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST /parameters/.../versions (sensitive) | ok: the maker and status are server fields | ok: idempotency key (S11) | ok: 401/403 tests | ok: scope and subset checks | n/a | ok: open change blocks a second one | n/a |
| POST /changes/{id}/approve | ok: the password and the step are checked | ok: replay or 409 | ok: 401/403 tests; the maker gets 403 | ok: company scope in `canDecide` | n/a | ok: a decided change answers 409 | n/a |
| POST /changes/{id}/reject | ok | ok: replay or 409 | ok: 401/403 tests | ok: same as approve | n/a | ok: 409 | n/a |
| POST /workflows/{key}/versions | ok: steps are validated | ok: idempotency key | ok: 401/403 tests | n/a: master data | n/a | ok: the old version closes in the same transaction | n/a |
| GET /changes, /changes/{id} | n/a | n/a | ok: 401/403 tests | ok: scope filter | n/a | n/a | n/a |
| GET /workflows... | n/a | n/a | ok: 401/403 tests | n/a | n/a | n/a | n/a |

## Verification

| Command | Exit | Last output |
| --- | --- | --- |
| `go test -race -count=1 ./internal/modules/settings/... ./internal/platform/config/... ./internal/app/...` (apps/api) | 0 | ok |
| `bun run --cwd apps/api gate` | 0 | golangci-lint 0 issues; sqlc diff clean; archtest ok |
| `bun run --cwd apps/api typecheck` | 0 | go build ./... |
| `bun run check:parity` | 0 | 0 error, 0 warn |

Findings: none

Remediation: none needed.

Re-review: not needed (0 findings). The scan runs on the commit that adds this file.

Status: PASS

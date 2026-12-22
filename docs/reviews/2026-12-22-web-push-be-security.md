# Security review: web-push (be)

Branch: `feature/web-push-be`. Plan: `docs/plans/2026-12-22-web-push.md`. Reviewed range: `2d47231..HEAD`.
Reviewer: claude:sonnet-5-5 (BE worker, launch 7, task T17). This is a self-review of the builder. It does not close the CODE gate.

Scope: apps/api/internal/platform/push, apps/api/internal/platform/notify, apps/api/internal/platform/settings, apps/api/internal/platform/config, apps/api/internal/platform/jobs, apps/api/internal/platform/deps, apps/api/internal/platform/db, apps/api/internal/modules/me, apps/api/internal/modules/settings, apps/api/internal/app, apps/api/cmd/worker, apps/api/migrations/00005_push_subscriptions.sql, packages/contract/openapi
Skill: backend-security-review

The range covers the contract lock commits b0dc136 (migration 00005 and the contract), 7bb6f14 (sqlc models), and the description commits e6ad63d and 781e6d3, because `check:security` needs a backend evidence file for the migration.

Routes reviewed: 4 (`GET /api/app/me/push/config`, `PUT /api/app/me/push/subscriptions`, `GET` and `DELETE /api/app/me/push/subscriptions/{endpoint_hash}`). Workers reviewed: 2 (`notification_push_fanout`, `notification_push_send`).

Findings: no 🔴; 🟡 1 address blocklist incomplete (client.go:49-51, S21) fixed in 7415c6c; 🟡 2 `ListPushTargets` has no LIMIT (queries.sql:249, S22) fixed in 68ce4b3; 🟢 1 migration comment accepted (ARC fixes it on feature/web-push); 🟢 2, 🟢 3, 🟢 4 accepted as is. Details below.

No 🔴 finding. The checkpoint (launch 7) found two 🟡 findings and four 🟢 notes. The orchestrator accepted both 🟡 findings. Launch 8 fixed them; the dispositions are under each item. The 🟢 notes are accepted lows.

### 🟡 Should fix

1. **apps/api/internal/platform/push/client.go:49-51 — the address blocklist is incomplete (S21, L169, A01/API7). Disposition: accepted and fixed in 7415c6c.**
   `ControlPublicOnly` refuses loopback, RFC 1918, link-local, unique-local, multicast, unspecified, `100.64.0.0/10`, and `0.0.0.0/8`. A probe of the same predicate (`/tmp/web-push/ssrf/main.go`, stdlib `net/netip`) shows these addresses pass:
   `198.18.0.0/15`, `192.0.0.0/24`, `240.0.0.0/4`, `255.255.255.255`, the IPv6 NAT64 prefix `64:ff9b::/96`, 6to4 `2002::/16`, the IPv4-compatible `::/96`, and the documentation prefix `2001:db8::/32`.
   Risk: a host that resolves to such an address reaches an internal network when the server network routes it (a NAT64 gateway maps `64:ff9b::7f00:1` to 127.0.0.1 upstream; cloud labs use `198.18.0.0/15`). The attacker needs a name under their control and a registered subscription. The message is a fixed encrypted POST to a path of the attacker's choice, so the impact is a blind request, not a read.
   `validatePushEndpoint` (apps/api/internal/modules/me/push.go) calls the same function, so one fix closes both.
   Fix: add the prefixes to the list. For `64:ff9b::/96` and `2002::/16`, read the embedded IPv4 address and test it again. Add one table test per prefix in `client_test.go`.
   Applied: `specialUsePrefixes` now holds `0.0.0.0/8`, `100.64.0.0/10`, `192.0.0.0/24`, `198.18.0.0/15`, `240.0.0.0/4`, `255.255.255.255/32`, `2001:db8::/32`, and `::/96`. `embeddedIPv4` reads the IPv4 address of `64:ff9b::/96` and `2002::/16`, and `nonPublic` tests it again. The table tests in `client_test.go` failed first (16 new refused cases) and pass now, with the public neighbors of each range as allowed cases (NAT64 and 6to4 with a public IPv4 stay allowed). `TestRegisterPushSubscriptionRefusesABadRequest` has three new cases: a NAT64 literal with loopback, a 6to4 literal with the metadata address, and `198.18.0.1`.

2. **apps/api/internal/modules/me/queries.sql:249 and apps/api/internal/modules/me/jobs.go:51 — `ListPushTargets` has no `LIMIT` (S22, D10, L203). Disposition: accepted and fixed in 68ce4b3.**
   The fan-out job passes the ids of one writer call. The cap of 3 subscriptions per account bounds the rows per notification, but the number of ids has no cap. A writer with a very large recipient list reads and inserts all rows in one job and one `InsertMany` call.
   Risk: memory and one long statement in the worker; not reachable from a request today (the only writer is the Settings change workflow, which notifies the checkers).
   Fix: cap the ids per fan-out job in `InsertAndPush` (chunks of a fixed size), or add `LIMIT` of `len(ids) * maxPushDevices` to the query, and test the chunk.
   Applied: `notify.MaxFanoutNotifications` is 100. `InsertAndPush` splits the ids into chunks of at most 100 and inserts the jobs with one `InsertManyTx`, so the jobs still commit with the rows. The worker cancels a payload above the cap (J06) and `ListPushTargets` has `LIMIT len(ids) * maxPushDevices` (a `bigint` argument); the job logs a warning when it reaches the bound. Tests: `TestInsertAndPushSplitsALargeWriteIntoBoundedFanoutJobs` (207 rows give jobs of 100, 100, and 7, every id named once), `TestInsertAndPushAtTheBoundMakesOneFanoutJob`, `TestPushFanoutReadsNoMoreThanTheBound` (5 rows of one account give 3 send jobs; a mutation that widens the limit fails it), `TestPushFanoutCancelsAPayloadAboveTheCap`.

### 🟢 Notes (accepted lows)

1. **apps/api/migrations/00005_push_subscriptions.sql:7 — the comment says "device cap of 10".** The code constant `maxPushDevices` and the docs say 3 (user decision 2026-12-22). A comment only; no behavior. The contract-lock owner (ARC) corrects it on `feature/web-push`; this track does not touch the migration.
2. **apps/api/internal/modules/me/queries.sql:223-232 — BR38 moves a row to the caller (S05).** A party that knows the secret endpoint URL of another device can register it with their own keys. The push service then delivers ciphertext that the real browser cannot decrypt, so that device stops showing notifications. The old owner gets no activity row. This is the documented design (BR38, the shared-computer case). The secret endpoint is the only credential. QA (T28) lists it as an accepted risk.
3. **apps/api/migrations/00005_push_subscriptions.sql:8-18 — endpoint, `p256dh`, and `auth` are stored in clear (A04).** A send needs them. They never leave the table through a response (AC71) or a log (AC64). Database read access is already a full breach of the deployment. No change needed.
4. **apps/api/internal/platform/push/sender.go (`withoutEndpoint`) — a network error text holds the host (S03).** River stores the error of a failed attempt in `river_job.errors`. The text can hold the host name of the push service, never the path token. The logs of AC64 allow the host. No change needed.

## Checklist

### 0. Business rules
BR34–BR42, BR45, BR48, and AC46–AC77 of the backend side each have a named test. The test names are in the T11 to T16 reports. AC53, AC54, AC55, AC56, AC71 are route tests (`handler_push_test.go`).

### 1. Authorization (S01, S05)
- The four routes sit under `internal/modules/me/` (S01 exception): `Authenticate`, `RequireActive`, then guards, then `d.Validate`. None has `RequirePerm`, and each touches only the rows of the token account.
- `PUT` and `DELETE` have `forbid-act-as`. The two reads stay allowed in act-as and answer for the target (AB8, same as the other `me` reads).
- The actor is `middleware.UserFromRequest(r).ID`, never the body or the path (S10). The status and delete queries carry `account_id` in the predicate: another account's hash is a 404 (S05, `TestPushStatusAndDeleteRoutesUseTheTokenAccount`).
- T02: 401 for all four routes (AC55), 403 `ACT_AS_BLOCKED` for `PUT` and `DELETE` (AC54).
- Wrong credential (S20): the routes use the same `Authenticate` as every `/api/app/*` route; no new route group.

### 2. SQL (D04, D05, D09)
- All SQL is in `queries.sql` (sqlc). No string-built SQL. `sqlc diff` is clean.
- No N+1: `ListPushTargets` is one join; the send worker reads one row per job. No dynamic `ORDER BY`. `ListPushTargets` has a `LIMIT` and the ids per fan-out job are capped (🟡 2, fixed).

### 3. Input (H02, H03, S06)
- The spec has `additionalProperties: false`, `maxLength` on the endpoint (2048), the keys, and the application server key (256), and a 64-hex pattern on `endpoint_hash`.
- `PUT` has `BodyLimit` 8 KiB before `d.Validate`. The service repeats the checks the spec cannot state: https only, no credentials, no `localhost`, a literal non-public IP, a valid P-256 point, a 16-byte auth secret.

### 4. Data exposure (H04, E04, S03)
- No response carries the endpoint or a key (`TestPushResponsesCarryNoEndpointAndNoKey`). Mapped generated types only.
- Logs: the workers log `job_id`, `reason`, `status`, and the host only. `TestPushSendCancelsOnOtherClientErrorsAndLogsNoEndpoint` fails when the endpoint reaches the log. The activity texts are fixed strings (`pushOnText`, `pushOffText`). No body logger exists.
- `config.Config` prints a safe form (`String`, `LogValue`): the VAPID private key never reaches `logger.Info("worker started", "config", cfg)`.

### 5. Configuration (S04, S07, S08)
- `VAPID_*` are read by `config.Load`; a partial or bad pair stops the process; no message holds a key value. `.env.example` has empty placeholders. No secret in code, tests, or fixtures: the test keys are generated per run.
- New dependency `github.com/SherClockHolmes/webpush-go v1.4.0` (MIT): `bun run --cwd apps/api vulncheck` → exit 0, "No vulnerabilities found". `check:audit` is n/a: no JavaScript dependency changed.

### 6. Jobs and integrations (J04, J06, C04)
- Args are ids only (`FanoutArgs`, `SendArgs`). Both workers validate their args first and cancel an unfixable payload (J06).
- The send job is unique by args (J03), `MaxAttempts` 25 with a deadline cancel. The fan-out inserts only unique send jobs.
- The outbound call has a context, a 10 s client timeout, a 5 s dial timeout, no proxy, no redirect, and a 4 KiB read cap on the answer. It runs outside any transaction (C04, D03).
- A queued job reads the subscription through a join on the owner, so a moved subscription sends nothing (AC74).

### 7. Organization scope (S09)
The change adds no organization or tenant boundary.

### 8. Fraud and integrity (S10–S19, D12–D14)
- The request carries the endpoint and keys only. The server sets the owner, the key id, and the timestamps (S10).
- The register is an upsert by the natural key `endpoint_hash` (unique constraint), so a repeat has one effect (S11 by natural key; no money or document).
- The device cap runs under `pg_advisory_xact_lock(7302002, hashtext(account_id))`. Two tests prove the lock: parallel registrations keep the cap (11 rows at the old cap without it), and a held lock blocks a registration (T07). The lock order has one lock per transaction.
- The register route has `RateLimit` per account (30 per minute, S15). It is off under `Env test` (L190) and tested under `Env development`.
- The table has CHECKs for the hash, the https scheme, the length, and the key lengths (D13). The account delete cascades (AC72).

### 9. Identity, outbound calls, cost, surface (S20–S26)
- SSRF (AB7, S21): the dialer `Control` runs on the resolved address, so DNS rebinding fails; redirects are refused; the address list covers the special-use ranges and the embedded IPv4 of NAT64 and 6to4 (🟡 1, fixed).
- The write routes refuse act-as (AB8). Shared computer (AB9): the logout removal is a frontend step; the backend moves a row to the next account that registers the endpoint (BR38).
- No debug or documentation route (S24). User values reach logs as `slog` attributes (S26).
- The registration deadline of the push message is the TTL: at most 28 days by the Settings schema (S22).

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| PUT /me/push/subscriptions | ok: owner and key id set by the server (S10) | ok: upsert by hash, one row | n/a: self-service; act-as gives 403 (AC54) | ok: another account's endpoint moves to the caller by design (BR38, note 2) | ok: cap 3 under the lock (AC59) | n/a | n/a |
| DELETE /me/push/subscriptions/{hash} | ok: the account comes from the token | ok: the second delete is 404 | n/a: act-as gives 403 | ok: another account's hash is 404 | n/a | n/a | n/a |
| GET /me/push/subscriptions/{hash} | ok | ok | n/a | ok: 404 | n/a | n/a | n/a |
| GET /me/push/config | ok | ok | n/a | n/a: no row read | n/a | n/a | n/a |
| worker notification_push_send | ok: ids only; the row is read with the owner join | ok: unique by args | n/a | ok: a moved subscription cancels (AC74) | n/a | n/a | n/a |

### Coverage (owasp.md)
- Idempotency: n/a: the change posts no balance, money, or document. The register is an upsert by a unique natural key.
- Race conditions: not found: checked the device cap (advisory lock, two tests that fail without it), the owner move (one `ON CONFLICT` statement), and the send-time owner join (AC74).
- N+1: not found: checked `ListPushTargets` (one join) and the send worker (one read per job). Hand review; HRIS has no statement counter (T09).
- A01 Access control / API1 / API5 / API7: found and fixed: 🟡 1 (blocklist, 7415c6c). Checked: S01 exception routes, `forbid-act-as`, the `account_id` predicates, 404 for other scope.
- A02 Misconfiguration / API8: not found: checked body limit, no CORS, no new route group, `.env.example`.
- A03 Supply chain: not found: `webpush-go` v1.4.0 pinned in `go.sum`; `vulncheck` clean; no JavaScript dependency.
- A04 Cryptography: found: 🟢 3 (clear storage, needed for a send). Checked: the key pair is validated at start, the payload uses RFC 8291 through the library, the private key never logs.
- A05 Injection: not found: sqlc only, no user text in a log message string, the payload is built as JSON.
- A06 Insecure design / API6: found: 🟢 2 (BR38 takeover by a holder of the endpoint). Checked: the abuse-case walk above; the rate limit on the register route.
- A07 Authentication / API2: not found: checked that the routes use the standard `Authenticate`; no new credential.
- A08 Data integrity: not found: checked the activity rows (written by the service in the same transaction), the unique send job, `InsertTx` in the writer.
- A09 Logging and alerting: not found: checked that no log carries the endpoint or a key. Alerting: no rule exists; the workers log one line per outcome.
- A10 Exceptional conditions: not found: checked that the sender strips the URL from network errors, that a 5xx retries until the deadline, and that unfixable states cancel.
- API3 Object properties: not found: `additionalProperties: false`, mapped response types, no client-set owner.
- API4 Resource consumption: found and fixed: 🟡 2 (no `LIMIT`, 68ce4b3). Checked: body 8 KiB, 10 s outbound timeout, 4 KiB answer cap, the register limit, the TTL maximum.
- API9 Inventory: not found: four routes in the spec and the route table (`check-parity --strict` exit 0); `api.md` lists them.
- API10 Third-party APIs: not found: the push service answer is bounded (4 KiB, 10 s), parsed only for the status and `Retry-After`; a long `Retry-After` is cut by the deadline.

Remediation: 🟡 1 fixed in 7415c6c (more special-use prefixes and the embedded IPv4 of NAT64 and 6to4). 🟡 2 fixed in 68ce4b3 (fan-out jobs capped at 100 ids, `LIMIT` in `ListPushTargets`). 🟢 1 is left to ARC on `feature/web-push`. 🟢 2, 🟢 3, and 🟢 4 are accepted lows; no change.

Re-review: launch 8 ran, on the final commit of this track: `go test -race -count=1` over `internal/platform/...`, `internal/modules/me/...`, `internal/modules/settings/...`, `internal/app/...`, `cmd/...`, `internal/archtest/...`, `internal/parity/...` (exit 0); `bun run --cwd apps/api gate` (exit 0); `bun run --cwd apps/api vulncheck` (exit 0, "No vulnerabilities found"); `bun scripts/check-parity.ts --strict` (exit 0). Final scan, `bun run check:security -- --base 2d47231 --head HEAD`: "security-quality: FAIL (0 finding(s), 1 evidence error(s))" with the one error "Evidence is missing frontend-security-review".

That one error is expected on this branch. The range `2d47231..HEAD` holds `apps/web/src/lib/api-paths.ts` (contract lock b0dc136), so the scan requires frontend evidence. The frontend evidence file lives on `feature/web-push-fe`. O7 merges both tracks and runs the scan again. The scan reports 0 findings.

Status: PASS

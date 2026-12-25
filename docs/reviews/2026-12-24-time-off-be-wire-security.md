# Security review: time off, track be-wire (T70)

Branch: `feature/time-off`. Plan: `docs/plans/2026-12-24-time-off.md` (T70). Reviewed diff: `git diff 599487b1..HEAD`. Commits: T64 to T67, integration, T93, T68 `b1633598`, T89 `94ce457c`, T69 `dd701344`, fixes `4f6db8f7` and `76eb5a52`.
Reviewer: claude:claude-sonnet-5-5 (the worker that built the change; self-review). The CODE gate is a separate review by another model family.

Scope: (apps/api) internal/app (wiring, mounts, catalog sync), cmd/worker (job registration), cmd/migrate (post-sync seed, `seed-atasan`), internal/seed, the routes and the approval queue of permohonan and leave, the overtime queue source and order notifier, the rejudge call in the permohonan applier, platform/approvalinbox, platform/attendanceports, platform/db (catalog process query), dbtest (one Redis slot and one storage helper)
Skill: backend-security-review
Findings: no high and no medium finding. 4 low findings, all accepted with an owner: L1 (the import job of leave does not read the key `leave:balance:adjust` again; deferred from the be-leave evidence; no code change), L2 (the queue caller of the two overtime routes reads the company access list before the transaction of the decision), L3 (the post-sync seed and `seed-atasan` write Settings versions and workflow versions with no activity line), L4 (the first-approver notice is a code default text). Details are below.
Remediation: L1 is decided here: accepted with a follow-up for the next job that touches the leave import. L2 is fixed by CODE review r1 (`towire-r1-s12-F1`): the decision now reads the company access list inside its transaction. L3 and L4 need no change.
Re-review: security-quality: PASS (731 changed files, 2 security scope(s)) after CODE review r2 fixes (`towire-r2-*`). The r2 changes: the scope test now revokes the access between the start of the request and the BEGIN of the decision transaction, so a scope read before the transaction fails it (L2); a replay of a decision without a stored answer answers the current state and stores nothing (S11); the seed starts the per-type versions on a fixed early date and fills the history of a database that an older run seeded late (BR3, BR13); the overtime `TimeOffReader` binding is dropped from T67 (Amendment W1). A revocation that commits after the scope read and before the decision commits stays a follow-up, as in the decision of requests.
Re-review r3: security-quality: PASS (731 changed files, 2 security scope(s)) after CODE review r3 fixes (`towire-r3-*`). The r3 changes: the backfill of the per-type history uses the seed value of the key and type, so a first version that HR wrote later never applies before its date (BR13, `towire-r3-s1-F1`); the scope test comment states only what the test proves (`towire-r3-s0-F1`); the plan rows T66 and Amendment W1 agree (`towire-r3-s1-F2`).
Status: PASS

## Entry points reviewed

This track adds no new business rule and no new permission key. It binds ports, mounts three modules, registers worker jobs, and adds two routes and two commands. All routes of the three mounted modules were walked, not only the changed ones.

| Surface | Change | Result |
|---|---|---|
| `leave.Register` (17 routes) | mounted in `app.go`; `writeGuard` order changed to ForbidActAs, then RequirePerm | pass (point 1, 2) |
| `permohonan.Register` | mounted; `UploadPaths()` added to the body limit exceptions; hrCreate and decide chains reordered to `self` then key | pass (point 1, 2) |
| `GET /api/app/permohonan/inbox/overtime-orders/{id}` | new; `RequireAnyPerm(overtime:order:approve, overtime:hr-step:approve)` | pass (point 3) |
| `POST /api/app/permohonan/inbox/overtime-orders/{id}/decisions` | new; ForbidActAs, the same key list, rate limit, 64 KiB body limit | pass (point 3) |
| `overtime.Register` (15 routes) | mounted; the queue source is registered before permohonan mounts | pass (point 1) |
| `schedule.Register` | gets `WithTimeOffPort`; no route change | pass |
| `cmd/worker` | registers leave (3 kinds), permohonan, and overtime jobs | pass (point 5) |
| `cmd/migrate` | `up` runs the post-sync seed; new command `seed-atasan` | pass (point 6) |

## Point checks (backend-security-review)

1. **Authorization on mounted routes (S01, BSEC001).** Every route of `leave`, `permohonan`, and `overtime` chains Authenticate, RequireActive, a key step (or the N12 exact `/me/` pair), the body limit where it has one, and Validate. `internal/parity` `TestGuards` walks the real route table at run time: it sends an anonymous call, a token without the key, and an act-as token to every operation. The three modules are no longer in `timeOffUnmountedPrefixes` (T67 asserts that the list is empty), and the parity test lists no operation as pending. Result: pass.
2. **Act-as order (S14).** Leave `writeGuard`, `hrCreate`, `decide`, and the overtime queue decision now run ForbidActAs before the key check, as every other module does. A write route gives 403 `ACT_AS_BLOCKED` to an act-as session whatever its keys. A caller without the key and without act-as still gets 403 `FORBIDDEN`. This is stricter than before for act-as, and it reveals nothing new. Result: pass.
3. **Overtime queue routes (S01, S05, S10, S11, S14).** The route key list lets a holder of an overtime approval key in. The authority is the source: `readForCaller` gives a missing order, an order outside the company access list, and an order with no step of the caller the same 404. `callerCanDecide` and `decide` use the same rules (the order waits, the window has not started, the caller is not the creator, the caller owns the step), so `can_decide` is computed on the server (S10). The caller is built by `inboxCaller` from `auth.User` (account, employee of the account read from the database, keys of the token, scope read through `rbac.CompanyScope`); nothing comes from the body. The decision body carries `idempotency_key`, `decision`, `step_order`, and `note`; the key is stored by the source in the same transaction as the decision (S11), together with the first answer, and a replay returns that stored answer (`towire-r1-s10-F2`). A blank note gives 422. A missing source gives the 404 of a missing item. Result: pass, with finding L2.
4. **Approval of a time off schedules the rejudge (J02, D12).** `rejudgeDays` calls `RejudgeScheduler.Schedule` with the transaction of the approval or of the cancellation, so the job exists exactly when the decision commits and rolls back with it. The default is the fail-closed `UnwiredRejudgeScheduler`, so an unwired approval rolls back and never leaves a stale judgment. A date with two half-day claims is scheduled once. A type that deducts nothing makes no ledger call (AC27) and still schedules the rejudge. Result: pass.
5. **Worker wiring (J01, J04, J06, A02).** `buildJobs` registers the leave workers through `AddWorkerSafely` (a duplicate kind is an error), and the permohonan and overtime jobs through their `RegisterJobs`. The import worker is built with a nil insert client: only the API process inserts the job (the runner does not insert in the worker). `WorkerPermohonanPorts` builds a second ledger and type reader on the worker pool; each is stateless apart from the pool and the Settings reader. The periodic jobs keep their fixed ids and unique options of their modules; the lock namespaces 7_312_001 to 7_312_006 are each used once (registry in `backend-database/references/queries.md`). Result: pass.
6. **Seed and migrate (D01, D03, S13, S04).** The post-sync seed uses only bound `sqlc` queries. Each insert keeps an existing row (`ON CONFLICT DO NOTHING`, or `WHERE NOT EXISTS` on the scope key), so a second run changes nothing and never overwrites a value that HR edited. The leave cursor is inserted once with the business date. `seed-atasan` takes the catalog sync lock, refuses with `ErrWorkflowVersionExists` when a process holds any other version (cancelled or not), and writes nothing in that case; it runs only by hand after the deploy (N5). The values are numbers and booleans from code, no user input, no secret. `migrate` is a command line program, not a network route. Result: pass, with finding L3.
7. **Catalog sync (D03, S13).** `syncProcesses` compares and upserts `allows_atasan`, and writes no first version for a process with no first steps (the five time off processes). The upsert binds every value. Result: pass.
8. **Dependency removal (A02, A03).** `OvertimeOrderReader` and `NoOvertimeOrders` are removed with their only caller. Attendance reads the real window reader (`overtime.NewWindowReader`), which reads `ACTIVE` orders only and is revoked by a cancel in its own transaction (AB10 of overtime). The binding in `app.go` and in the worker is the same type. No module imports another module: the wiring lives in `internal/app`, which may import all (A02, A08). Result: pass.
9. **Data exposure (H04, E04, S03).** The new queue response is the generated type `ResponsePermohonanInboxOvertimeOrder`, filled from names, status, window, zone, steps, and `can_decide`. A detail with no order fields is a wiring fault (500 through the shared error path, no text to the client). No token, hash, or internal flag is in any new response. The notifier text holds the order reference only. Result: pass.
10. **Configuration (S04, S07, S08).** No config key, secret, dependency, `go.mod`, `package.json`, or `.env*` change. `dbtest` adds one Redis slot (leave 27, overtime 28, permohonan 26; `TestRedisSlotsAreNotShared` covers duplicates) and a storage helper for tests only. Result: pass.
11. **Activity log (S02, L139).** The two queue routes and the mounted modules write their activity lines in their transactions, as reviewed in the track evidence. The overtime source writes the decision line with the order reference only. Result: pass, with finding L3 for the commands outside HTTP.
12. **Scope of the integration tests (T07 to T11).** `time_off_flow_test.go` and its world file run the three modules through `httpx.Base` with real tokens, Postgres, and Redis (approve, cancel, rejudge, overtime credit, adjustment, own-row scope, 401 and 403 by route). They add no production code. The fixes `4f6db8f7` (seed first value of `period_months` before every join date) and `76eb5a52` (the rejudge on approval) came from these tests. Result: pass.

## Deferred item L1 of the be-leave evidence (the import job recheck)

The be-leave evidence (T41, L1) assigned this decision to T70: the adjustment import job rereads the uploader account (active) and the company access list at each chunk (`job_import.go` `ownerScope`, `rbac.ReadActAsActor`). It does not read the key `leave:balance:adjust` again.

- **Facts checked now.** The route `POST /adjustment-imports/execute` checks the key, refuses act-as, takes two rate limits, and stores the run with the owner account id. The worker reads the args (import id and owner account id only), cancels the job when the run is gone, and then writes each chunk through `Ledger.Adjust` with `ActorAccountID` of the owner. `Ledger.Adjust` refuses the own employee (403 `SELF_ADJUST` in a row skip). The company access list and the account status are read in the chunk transaction. `ReadActAsActor` returns no keys, so a key recheck needs a new query on the role of the uploader and a new port in `rbac`.
- **Window.** The key can only be lost between the execute call and the end of the run: the run is at most 2,000 rows (`leave.adjust_import.max_rows`), written in chunks, and River starts it at once. A deactivated account, a removed company, or a removed access stops the run at the next chunk, so the loss of the whole account is covered. Only the loss of the key alone with the account kept is open.
- **Impact.** A former key holder finishes a file that they already uploaded, previewed, and confirmed, for rows in their own company scope, with the reason, the idempotency of each row, and the daily alert counter of BR18. They gain no new reach.
- **Decision.** Accept (low). T70 owns the wiring files and the evidence only, the plan gives no recheck task, and the change needs a new platform read in `rbac` and a test in a track that is merged and reviewed. Follow-up for the next job that touches the leave import: read the effective keys of the owner in `ownerScope` through a platform function, and cancel the run with a fixed error code when `leave:balance:adjust` is missing. Owner: BE of the next leave change. No open high or medium finding remains for this item.

## Backend checklist (backend-security-review)

### 0. Business rules
This track adds no rule. The cross-module scenarios of `time_off_flow_test.go` cover the seams of the BR rows that cross modules (approval to ledger to rejudge, overtime holiday credit to leave, own-row routes, the guard order). The BR tables of the module evidence files stay with their tracks (T124 repeats them).

### 1. Authorization (S01, S05)
Every route of the three mounted modules is gated and checked at run time by `TestGuards`. The two new queue routes have a key list and the source check (point 3). Result: pass.

### 2. SQL
The new queries (`seed/queries.sql`, the catalog process query, the overtime `GetOrderView` and `ListStepViews` reads in the queue detail) take bound parameters only. The queue detail reads one order and its steps by id: no query in a loop. The list queries of the modules are unchanged. Result: pass.

### 3. Input
The new routes have the spec bounds of the frozen contract; the handler checks the key, the decision value, the step order, and a blank note. The body is decoded once with `decodeStrict`. The body limit is 64 KiB. Result: pass.

### 4. Data exposure
See point 9. Result: pass.

### 5. Configuration
See point 10. No dependency change, so `check:audit` is not needed. `bun run --cwd apps/api vulncheck` is part of the local gate of this launch.

### 6. Jobs and integrations
See point 5. No outbound call is added. Result: pass.

### 7. Organization scope (S09)
No tenant boundary is added. The company access list stays a scope inside one deployment (ADR 0035) and is read from the database by the queue caller.

### 8. Fraud and integrity
No new balance, money, or document write path. The ports `Ledger`, `CompCreditor`, and `TypeReader` are bound to the one leave ledger that carries the advisory lock and the append-only triggers. Idempotency, locks, and append-only rules are those of the track evidence files. Result: pass.

### 9. Identity and surface (S20 to S26)
The routes live under `/api/app/*` and accept the access token only. No debug route, no public route, no outbound URL, no password path. `seed-atasan` is a local command with no network surface. Result: pass.

## Findings

| ID | Severity | Rule | Where | Disposition |
|---|---|---|---|---|
| L1 | low | S25, S14 | `leave/job_import.go` `ownerScope` | Accepted. Deferred item of the be-leave evidence, decided above. Follow-up named. |
| L2 | low | S05, D03 | `permohonan/service_inbox_overtime.go` `inboxCaller` | Fixed after CODE review r1 (`towire-r1-s12-F1`). `DecideOvertimeOrder` now builds the caller with `CompanyScope` and the employee id inside the transaction of the decision, as `service_decide.go` does for requests. A revocation that committed before the transaction reads is seen, and the decision answers 404 (test `TestOvertimeQueueDecisionNeedsTheCompanyAccessNow`). A revocation that commits after that read and before the write commits is not blocked by a row lock; that window is the same as in the decision of requests. The GET of an item reads in one read-only snapshot (`towire-r1-s10-F1`). |
| L3 | low | S02, S13 | `seed/post_sync.go`, `seed/seed_atasan.go`, `cmd/migrate` | Accepted. The seed writes first Settings values and first workflow versions with no activity line, as the catalog sync does for its first values. An operator with database access runs it by hand; the run prints its counts. A second run changes nothing and a run never overwrites a value of HR. |
| L4 | low | BR16 | `overtime/order_notify.go` | Accepted. The notice of a new order is a code default text, as the other notices of the three modules. No renderer for Settings templates exists in `platform/`. This is the open follow-up of the be-permohonan and be-overtime evidence. |

## Abuse-case walk

This track adds two mutating routes, the worker bindings, and two commands. The other mutating endpoints are walked in the track evidence files.

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST /inbox/overtime-orders/{id}/decisions | ok (S10, actor, status, `can_decide` from the server) | ok (S11, key stored with the decision, replay returns the current item) | ok (key list, source step check, act-as 403, creator refused) | ok (404 for out of scope, same as missing) | n/a | ok (the source refuses an order that is not pending or whose window started) | n/a |
| GET /inbox/overtime-orders/{id} | n/a | n/a | ok (key list, 404 for a foreign step) | ok (404) | n/a | n/a | n/a |
| `migrate seed-atasan` | ok (no input, values from code) | ok (second run writes zero rows) | n/a (command line, database credentials) | n/a | n/a | ok (refuses any version it did not write) | n/a |
| `migrate up` post-sync seed | ok | ok (second run writes zero rows) | n/a | n/a | n/a | ok (keeps edited rows) | n/a |

## Coverage (owasp.md)

- Idempotency: not found. The two queue decisions and every ledger path keep their stored keys. Checked: `service_inbox_overtime.go`, `service_applier.go`, `service_cancel_apply.go`, the seed queries.
- Race conditions: not found. The rejudge job commits with the approval (J02). The seed runs under the catalog sync lock or a `WHERE NOT EXISTS` insert. L2 notes one bounded read before a transaction.
- N+1: not found. The queue detail reads the order, its steps, and the zone in three queries. `rejudgeDays` builds one list and makes one scheduler call. The leave type numbers loop reads each Settings key once because the reader caches the versions (noted in the be-leave evidence).
- A01 Access control / API1 / API5 / API7: not found. Key lists, the source check, 404 out of scope, `TestGuards`. API7 (SSRF): n/a, no outbound call.
- A02 Misconfiguration / API8: not found. No config change; act-as order made stricter.
- A03 Supply chain: n/a. No dependency change.
- A04 Cryptography: n/a. No crypto change.
- A05 Injection: not found. All new SQL is bound; no string-built SQL (the seed `Sprintf` builds a JSON number from an integer constant, not SQL).
- A06 Insecure design / API6: not found. A removed port has no other caller; a fail-closed default exists for the rejudge port. L1 notes the key window of the import.
- A07 Authentication / API2: n/a. No credential change.
- A08 Data integrity: not found. The seed never overwrites an edited row; the approval and the rejudge job commit together.
- A09 Logging and alerting: found, low, accepted (L3). The commands write no activity line.
- A10 Exceptional conditions: not found. An unwired port fails closed; a missing source is a 404; a detail with no order fields is a 500 with no client text.
- API3 Object properties: not found. The new body is a generated strict type; the response is a mapped type.
- API4 Resource consumption: not found. The new routes have a body limit and a rate limit; the detail reads one order.
- API9 Inventory: not found. The two operations are in the spec and in the parity test; the pending list is empty.
- API10 Third-party APIs: n/a. No third-party call.

## Observations

- O1: The plan row T70 requires `SECURITY QUALITY` green in W3 on the head that holds this file. The orchestrator pushes after this commit and records the SHA.
- O2: `bun run check:security` ran on the committed range before this file existed (480 changed files, PASS) and after its commit (481 changed files, PASS). After CODE review r1 the check ran again on the range `origin/staging` merge base to HEAD (730 changed files, PASS). The Re-review line holds that result.

Status: PASS

# Security review: time off contract phase, T10 transitional commit (be and fe)

Branch: `feature/time-off`. Plan: `docs/plans/2026-12-24-time-off.md` (T92, reads T10). Reviewed commit: `c615a211` (`git show c615a211`). Check base: `fa0847e5`.
Reviewer: claude:claude-sonnet-5-5 (the worker that built the change; self-review). The CODE gate is a separate review by another model family.
T14 adds its own `Re-review:` entry for the lock diff before it commits. This file covers T10 only.

Scope: apps/api (internal/app/catalog.go, internal/modules/settings, internal/platform/approval, internal/platform/db/store, regenerated store/ and internal/contract files), apps/web (src/features/attendance, src/features/settings/approval, src/features/settings/workflow, src/features/settings/parameter), packages/contract/openapi (components/settings, attendance, schedule), packages/shared/src/settings
Skill: backend-security-review, frontend-security-review
Findings: none (no must-fix and no should-fix finding); 2 observations (O1, O2), not defects. T10 point checks: (1) the null guards add no new read of data: pass. (2) A PERMISSION step keeps its permission check: pass. (3) No `modules/` path is in T14: not testable yet, T14 is not written; the rule is recorded as a check for the T14 re-review (see O2). Open note "an ATASAN step stores an empty string in `settings_change_steps` until T25": judged not a security or integrity risk before T25 (see below).
Remediation: none needed. O1 and O2 are accepted residuals with an owner (T25, T14).
Re-review: no fix was needed, so no code was checked again. After the commit of this file, `bun run check:security -- --base fa0847e5 --head HEAD` printed `security-quality: PASS (88 changed files, 2 security scope(s))`. The full `check:security` of CI runs in probe C0.
Status: PASS

## Entry points reviewed: 5

All five are existing routes. T10 adds no route, no route chain change, no permission key, no migration, no dependency.

- `GET /api/app/settings/workflows/{key}/versions/{id}` → `workflowVersionDetail` (now `textPtr(st.ApproverPermission)`).
- `GET /api/app/settings/changes` and `/changes/{id}` → `toStep`, `workflowStepValues` (now `&st.ApproverPermission`).
- `POST /api/app/settings/.../changes` (submit) → `submit`, `startStep`, `notifyHolders` (now `.String`).
- `POST /api/app/settings/changes/{id}/decide` → `advanceToStep`, `holdsStep` (unchanged; the `ApproverPermission` of `ListChangeStepsRow` stays a `string`).
- Workflow apply → `applyWorkflow` (now `text(st.ApproverPermission)`), and the startup catalog sync `syncProcesses` (now `pgtype.Text{..., Valid: true}`).

Web entry points: `approval-detail.tsx` (steps table), `workflow-version-columns.tsx` (steps table), `attendance.labels.ts`, `history.logic.ts`, `parameter.labels.ts`. No server function changed.

## What changed (read from the diff)

- sqlc output for migrations 00042 to 00048 (`store/models.go` of every module, `queries.sql.go` of settings and `platform/db`). `approver_permission` of `workflow_steps` became `pgtype.Text`. `store/` files are generated; they hold no hand-written logic.
- Seven Go readers compile with a null guard or a wrap: `.String` for reads that feed a check or a copy, `pgtype.Text{Valid: true}` or `text(...)` for writes, `textPtr(...)` or `&st.ApproverPermission` for the wire.
- OpenAPI: `approver_permission` is `[string, "null"]` on two response schemas; new optional `approver_kind`, `allows_atasan`, `leave_type` scope level, two attendance enum values, `ScheduleTimeOffClaim`, `time_off` on the board, `exception_id` and `source` on planned work.
- Web: three display fallbacks `?? "Atasan Langsung"`, three label additions, two Zod scope lists (`leave_type`), one logic test.
- Tests: `TestWorkflowResponsePermissionShapeUnchanged_H06` and `workflow-step-null-permission.test.ts`. They run in CI only (user decision 2026-12-23, temporary deviation).

## Point 1: the null guards add no new read of data

Every changed line maps a column that the same query already selected (`approver_permission` in `GetEffectiveWorkflowSteps`, `ListWorkflowSteps`, `ListApprovalWorkflowSteps`, `InsertWorkflowStep`, `InsertSeedWorkflowStep`). Only the Go type changed (`string` to `pgtype.Text`). No `queries.sql` file changed, so no new `SELECT`, no new join, no new column, and no new field reaches a response that did not reach it before. The response fields `approver_kind` and `allows_atasan` are in the spec but the Go handlers do not fill them yet (T25 owns that). The wire answer for a PERMISSION step is the old one, and the H06 test proves it.

## Point 2: a PERMISSION step keeps its permission check

- `holdsStep` (`service_change.go:319`) reads `step.ApproverPermission` from `ListChangeStepsRow`, which is the `settings_change_steps` column. That column is still `string` and `NOT NULL`. T10 did not touch this check. The maker rule (`row.MakerID != user.ID`), the `user.Act` refusal, the company scope, and `company:access:all` stay as before.
- `submit` copies `p.row.ApproverPermission.String` into `settings_change_steps`. For a PERMISSION step the value is valid and equal to the old value, so the stored key is unchanged.
- `workflow_steps_approver_kind_permission_check` (migration 00042) makes `approver_kind = 'PERMISSION'` equal to `approver_permission IS NOT NULL`. A PERMISSION row cannot lose its key in the database.
- `checkWorkflowSteps` (`service_workflow.go:42`) still requires each submitted key to be in the process catalog `ApproverPermissions`.
- `platform/approval.EffectiveWorkflow` returns `.String` and the readers in `calendar` and `privacynotice` use their own tables, so they are not affected.

## Open note: an ATASAN step stores an empty string in `settings_change_steps` until T25

Answer: **[Certain]** this is not a security or integrity risk before T25. Reasons:

1. **No code path creates an ATASAN row before T25.** `InsertWorkflowStep` and `InsertSeedWorkflowStep` do not name `approver_kind`, so the database default `PERMISSION` applies. `applyWorkflow` and `checkWorkflowSteps` accept only keys from the catalog. The only way to get an ATASAN row now is a direct database write or a migration. The `leave` and `permohonan` seeds that would use it belong to later tasks.
2. **An empty permission cannot pass a check.** `rbac.HasPerm(user, "")` is `u.IsSystem || slices.Contains(u.Perms, "")`. A role holds keys from the catalog only, so no normal account holds `""`. The `IsSystem` account passes every key, with an empty or a real one, so the empty string adds no new bypass. In `ListStepHolders`, `'' = ANY(r.permissions)` is false for every non-system role. A change with an empty step would notify only system accounts, and no ordinary holder could decide it. That fails closed (no approver), not open.
3. **The escalation path is separate.** `holdsStep` also accepts `EscalationPermission` after the time limit, and that column is never empty (`catalog.go:247` and the NOT NULL column). A stuck step would escalate to `company:access:all` holders. It would not become decidable by anyone without a key.
4. **The database still guards the shape.** The workflow row keeps the ATASAN and NULL pair by CHECK. The `settings_change_steps` copy is a snapshot with no CHECK on the empty string; it is a display value until T25 replaces it with a real kind. Rollback of 00042 refuses when an ATASAN step exists.

Residual (O2): the snapshot row of such a step would show `approver_permission: ""` (not null) in `GET /changes`. T25 must copy the kind and write NULL, and must add a test that an ATASAN change step has no permission holder fallback. No action in T10.

## Backend checklist (backend-security-review)

### 0. Business rules
No rule changes. The H06 test names the one contract promise of T10 (the old shape of a PERMISSION step). Rules of the new modules belong to later tasks.

### 1. Authorization (S01, S05)
No route added or changed. The chain of every settings route stays Authenticate, RequireActive, RequirePerm, Validate. `holdsStep`, `canDecide`, and the maker rule are unchanged. The actor comes from `auth.UserFrom(ctx)` as before (S10).

### 2. SQL (D04, D05, D09)
No `queries.sql` change. sqlc output only. No string-built SQL, no loop query added. Page size limits are not touched.

### 3. Input (H02, H03, S06)
No request schema changed except the Zod and spec scope list that gains `leave_type`. The value is a closed enum in the spec and in the form schema. The server still validates the scope against the catalog.

### 4. Data exposure (H04, E04, S03)
No new column read, no new response field filled. `approver_permission` is a permission key name, not a secret. No log change.

### 5. Configuration (S04, S07, S08)
No config, secret, or dependency change.

### 6. Jobs and integrations (J04, J06, C04)
n/a. `insertEscalationJob` and `notifyHolders` keep their arguments. The `permission` argument is now `.String`, same value for a PERMISSION step.

### 7. Organization scope (S09)
No organization boundary added.

### 8. Fraud and integrity (S10 to S19, D12 to D14)
No write path gains a field from the client. `applyWorkflow` writes the key that the catalog check accepted. No balance, money, or status change. The workflow version writes keep their transaction and their activity log.

### 9. Identity, outbound calls, cost, surface (S20 to S26)
No credential, route group, or outbound call changes. `ScheduleTimeOffClaim` and `time_off` are response schema additions with no route yet (the board fills them in a later task). The board list is bounded by the visible employees and the period when T25 or later wires it; record this for that task (S22).

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| Settings workflow version create (apply) | ok: key checked against the catalog (S10) | ok: unchanged (S11) | ok: `RequirePerm` unchanged | ok: unchanged | n/a | n/a | n/a |
| Settings change submit and decide | ok: the step key comes from the stored version, not the body | ok: unchanged | ok: `holdsStep` unchanged; an empty key matches no role | ok: company scope unchanged | n/a | ok: decided step is refused as before | n/a |
| GET workflow detail, GET changes | n/a (read) | n/a | ok: read key unchanged | ok: unchanged | n/a | n/a | n/a |

## Coverage (owasp.md)

- Idempotency: not found. No write path changed; no new request carries money or a document.
- Race conditions: not found. No check-then-act added or changed.
- N+1: not found. No query added; the callers keep their loops over steps without a query inside.
- API1 object level authorization: not found. No lookup changed.
- API2 authentication: n/a. No credential change.
- API3 object property level authorization: not found. Property `approver_permission` is already in the response; it can now be null.
- API4 resource consumption: not found. No new query or list. The new `time_off` list has no producer yet (see section 9).
- API5 function level authorization: not found. No route added; `holdsStep` unchanged.
- API6 sensitive business flows: found, accepted (O2 for the empty snapshot value until T25).
- API7 SSRF, API8 misconfiguration, API9 inventory, API10 unsafe consumption: n/a. No outbound call, no config, no route.
- A01 access control, A03 injection, A04 insecure design, A09 logging: not found.
- A02 crypto, A05 misconfiguration, A06 components, A07 authentication, A08 integrity, A10 exceptional conditions: n/a. No change.

## Frontend checklist (frontend-security-review)

### 1. Authorization (FS01)
No new screen, route, or sidebar entry. Route guards, `<Can>`, and `perm:` stay as before. The Go API stays the authority.

### 2. Session, cookie, and tokens (FS02, FA07)
No token, cookie, or storage code changed.

### 3. BFF boundary and request middleware (FS07, FS08, FD03)
No server function, server route, or middleware changed. The workflow service reads the contract type through the existing server function.

### 4. Env and bundle (FS05)
No `VITE_*` value or env read.

### 5. Rendering untrusted content (FS03)
`approver_permission ?? "Atasan Langsung"` renders a string in a React text node (escaped). The fallback is a fixed Indonesian string. No `dangerouslySetInnerHTML`. The labels are fixed strings.

### 6. Redirects (FS04) and 7. Errors (FS06)
No redirect, no `console.*`, no error rendering change.

### 8. Client trust and integrity (FF05, FS09 to FS12)
The new Zod scope value `leave_type` is a filter and form value only. The server still checks it. No authority field, no idempotency key change, no personal data in a URL.

### 9. Uploads and downloads and 10. Dependencies
No change.

## Observations

- O1: the generated `store/models.go` files grow in every module (about 600 lines each). They carry types of the new tables and no logic. A reader of the diff cannot review them by hand. Disposition: accepted. `sqlc diff` in CI (sop-gate) proves they match the migrations.
- O2: until T25, an ATASAN step would copy an empty string into `settings_change_steps.approver_permission`, and the response would show `""` and no `approver_kind`. No code path creates such a step now. Disposition: accepted, owner T25 (write NULL or the kind, add the test). T14 re-review also checks that its diff holds no `apps/api/internal/modules/` path (plan track table, T14 rule); T10 itself is the named exception for the null-guard fixes.

## T14 Re-review: the contract lock diff (be and fe)

Reviewed diff: the lock commit that is the parent of the commit that adds this section (`git show HEAD~1` at that commit). Check base: `fa0847e5`. T11, T12, and T13 added the paths and components (their own commits, same base); T14 adds the permission keys and the lock.
Reviewer: claude:claude-sonnet-5-5 (the worker that built the change; self-review). The CODE gate is a separate review by another model family.
Scope: apps/api (generated files only: `internal/contract/api.gen.go`, `internal/platform/rbac/permissions_gen.go`), apps/web (`src/lib/api-paths.ts`, `src/lib/contract-types.ts`, `src/features/rbac/permission/permission-scopes.ts`, `src/test/rbac/permission-scopes.test.ts`), packages/contract (`permissions.yaml`, `openapi/components/{leave,overtime,permohonan,rbac}.yaml`, the generated bundle and types, `src/time-off-permissions.test.ts`, `src/spec.test.ts`), packages/shared (`src/{permohonan,leave,overtime}/`)
Skill: backend-security-review, frontend-security-review
Findings: none (no must-fix and no should-fix finding); 3 observations (O3 to O5), not defects.
Remediation: none needed. O3 to O5 are accepted residuals with an owner (T25 to T61, T109 to T119).
Re-review: the point checks below ran against the lock diff. No code was changed after them. `bun run --cwd packages/contract gate` was green (68 tests, 7 files) and `bun scripts/check-parity.ts` printed `0 error, 3 warn` (the three `no Go module folder` warnings for `permohonan`, `leave`, and `overtime`, expected until the handlers exist).
Status: PASS

### Backend point checks (backend-security-review)

1. **No route without a permission (BSEC001, S01).** `src/time-off-permissions.test.ts` reads the bundled spec. The operations with `x-permission: "-"` in the three modules are exactly the 14 pairs of N12 (8 `permohonan`, 2 `leave`, 4 `overtime`). Every other operation names a key of `permissions.yaml`. The six `/leave/types` operations carry `master-data:manage`, by method and path. Negative cases (a seventh `/types` operation, another key on `POST /types`, a `-` on `GET /permohonan/requests`, no `-` on `POST /me/orders/{id}/decline`, an unknown key) are in the test. Result: pass.
2. **Twelve new keys, no key outside the plan.** `permohonan:{read,approve,hr-step:approve,create:onbehalf}`, `leave:balance:{read,adjust}`, `overtime:{read,order:create,order:approve,hr-step:approve,verify,holiday-work:validate}`. The leave type routes add no key (`top1-s0-F15`). The catalog grows from 44 to 56 and `RequestRolePermission.maxItems` follows (56). Result: pass.
3. **Prerequisites do not widen an approver.** The four approve keys have `depends_on: []` on purpose. A `depends_on: permohonan:read` would force every Atasan role to hold the company wide HR list read, and the subset rule (S2-F2) would then give the Atasan more than the queue. `leave:balance:adjust` depends on `leave:balance:read` (the adjust screens list balances first, like `attendance:correct` on `attendance:read`). The test pins both facts. Result: pass.
4. **Levels.** `view` for the three read keys, `manage` for create, adjust, verify, and holiday validation, `full` for the four approve keys (a decision that changes another person's record, S14). The levels feed the RBAC screen presets only; the server checks keys. Result: pass.
5. **Enum fold keeps one meaning.** `LeaveDeducts` and `LeaveDocumentRule` replace the duplicates `PermohonanTypeDeducts` and `PermohonanDocumentRule` (same values, one owner: `leave`, `leave/data.md:130`). No value changed and no authority field was touched. Result: pass.
6. **The overtime step kind equals the database.** `OvertimeStep.approver_kind` used `PermohonanApproverKind` (`ATASAN`, `KEY`), but `overtime_order_steps.approver_kind` has the CHECK `('ATASAN', 'PERMISSION')` (migration 00048, as in 00042). It now uses `WorkflowApproverKind` (`PERMISSION`, `ATASAN`). `permohonan_steps` keeps its own database enum with `KEY` (migration 00046), so `PermohonanApproverKind` stays. Result: pass; a wrong wire value would have made the future mapper fail closed or leak the stored name, so the fix is a security-relevant alignment.
7. **No `modules/` path in the lock.** `git diff --name-only fa0847e5..HEAD` for T14 lists no `apps/api/internal/modules/` path. The only Go files are the two generated ones. Result: pass (this closes the T10 check of O2).
8. **Generated files only by the generators.** `bun run --cwd packages/contract generate` wrote the bundle, `api.gen.ts`, `api.gen.go`, `permissions.gen.ts`, and `permissions_gen.go`. The gate step `git diff --exit-code` found no hand edit. `go build ./...` in `apps/api` exited 0. Result: pass.
9. **Request bodies keep the integrity fields.** The new form schemas carry `idempotency_key` on every mutation and an optimistic guard (`step_order`, `expected_version`, `expected_revision`, `expected_proposal_revision`) where the contract has one. No schema sends `status`, `units`, `approver`, `kind` attributes of a step, `day_type`, `minutes`, or `credit_units` (AB7, AB8); the tests send each one and expect a refusal. Result: pass.

### Frontend point checks (frontend-security-review)

1. **Authorization (FS01).** Each new key has a scope in `permission-scopes.ts`: `permohonan:` → `permohonan`, `leave:` → `leave`, `overtime:` → `overtime`. Each scope is the key family of its own module and no wider. `master-data:manage` stays in `master-data`, so the Cuti scope does not take the leave type routes. The test `permission-scopes.test.ts` (`covers the static registry without falling back to unknown`, and the new T14 case) checks the 12 keys. `bun run --cwd apps/web test:logic src/test/rbac/permission-scopes.test.ts` passed (12 tests). Result: pass.
2. **BFF allowlist (ADR 0033, X3).** `api-paths.ts` adds the 47 paths of the three modules with the methods of the spec, and no more. The type `Record<ApiPath, …>` fails on a missing or extra key. `src/test/lib/api.server.test.ts` passed (28 tests). The allowlist is a path filter, not an authorization step: the Go `RequirePerm` stays the authority. Result: pass.
3. **Types only (FF02, FT02).** `contract-types.ts` adds `Schema<…>` and `OperationQuery<…>` aliases of the generated types and no local mirror. The three form schema folders use `satisfies ContractSchema<…>`, keep `.strict()`, no `z.coerce`, and an unrefined `...FieldsSchema` base where a refinement exists. `bun run --cwd packages/shared check` (conventions R009, R015, and `tsc`) exited 0. Result: pass.
4. **No new sink.** No `dangerouslySetInnerHTML`, no `VITE_*` value, no cookie or storage code, no redirect. The schemas only validate strings. Result: pass.
5. **Typecheck.** `bun run --cwd apps/web typecheck:heap` exited 0 on the new aliases and paths. Result: pass.

### Observations

- O3: the form kind rules (`refineByKind`) are a UX help only. The API repeats every rule (limits, backdate, overlap, balance) and stays the authority. Disposition: accepted, owners T25 to T61.
- O4: `permohonan:create:onbehalf` and `leave:balance:adjust` change data of another employee. The own-record bans and the company access list are service rules (BR11, BR18); the contract cannot express them. Disposition: accepted, owner of the service tests (T39, T50, T61).
- O5: the web `SCOPE_DEFINITIONS` descriptions are written once now. The FE screen tasks (T109 to T119) may refine the wording but must not move a key to a wider scope. Disposition: accepted.
Status: PASS

## T14 Re-review r1: the fixes of the CODE review of the lock (be and fe)

Re-review: the CODE review r1 of `df4d283e..300aa2eb` (codex, 20 slices) gave 24 medium and 8 low findings. The fixes changed the spec, the form schemas, and tests; no handler, route, migration, or permission key. The delta only tightens validation.

1. **No new route or key.** The 12 keys, the 14 `x-permission: "-"` pairs, and the paths are unchanged. `packages/contract/src/time-off-permissions.test.ts` now also catches a `-` on a module root path such as `GET /api/app/leave` (`tolock-r1-r1-s16-F1`). Result: pass.
2. **Stricter bodies, no looser one.** `RequestLeaveAdjustment.days` refuses 0. `RequestLeaveAdjustmentImportPreview` refuses an unknown part. The four Permohonan form bodies require and refuse fields per `kind` and refuse `CANCELLATION`. `RequestOvertimeHolidayDecision` requires a `note` of 10 to 500 characters for `REFUSE`. The one relaxed rule is the `APPROVE` note (1 to 500 characters, as `api.md` says); it still has the 500 bound. The probe `apps/api/internal/contract/time_off_schema_test.go` runs the 2020-12 request validator of the API on each rule. Result: pass.
3. **Closed value sets.** The inbox overtime detail uses the owner enums (`day_type`, `status`, `compensation`, `OvertimeStep`). `SchedulePlannedWork.source` is `HR`, `REQUEST`, or null. A free string no longer passes. `ResponsePermohonanRequest` ties each `kind` to its one detail object. Result: pass.
4. **Form schemas.** Text lengths count code points like OpenAPI. An instant needs seconds. The overtime mapper sends UTC. A correction (`expected_revision` above 0) needs a reason. These checks stay UX help; the API repeats them. Result: pass.
5. **Go code.** Only test files changed in Go (`internal/contract`, `internal/modules/settings`). `go build ./...` exited 0. The two touched packages ran: `go test -race ./internal/contract/ -run TestTimeOff` and the settings H06 test passed.
6. **Gates.** `bun run --cwd packages/contract gate` (69 tests), `bun run --cwd packages/shared gate` (388 tests), `bun scripts/check-parity.ts` (`0 error, 3 warn`, the same three warnings), `bun run --cwd apps/web typecheck:heap` (exit 0), and `bun run check:security -- --base fa0847e5 --head HEAD` (`security-quality: PASS (121 changed files, 2 security scope(s))`) ran before this entry.
Status: PASS

## T14 Re-review r2: the fixes of the CODE review r2 of the lock (be and fe)

Re-review: CODE review r2 of `7ee9747f..d3f477f2` gave 2 medium and 1 low finding. The fixes change only a form helper and two tests; no spec, route, migration, handler, or permission key changed.

1. **A silent time shift is closed (`tolock-r2-r2-s2-F1`).** `zInstant` accepted a fraction of any length, and `toUtcInstant` goes through `Date`, which keeps milliseconds only. An overtime window with `.123456` would reach the API 456 microseconds off. The schema now refuses a fraction longer than 3 digits, so the mapper never shifts a value. The form check stays a UX help; the API repeats the `date-time` format. Tests: microseconds refused in preview and create; `.123+07:00` becomes `.123Z`. Result: pass.
2. **N5 test runs the production handler (`tolock-r2-r2-s0-F1`).** `workflow-step-null-permission.test.ts` now calls `workflowVersionDetailFn` itself (its validator and handler), the real session call, and the real API client over a fake `fetch`. Only the session middleware is replaced by a middleware that gives the handler a session context. Result: pass.
3. **Serialized body check (`tolock-r2-r2-s3-F1`).** The comment is corrected and the test also checks the JSON text of the Permohonan create mapper. Result: pass.
4. **Gates.** `bun run --cwd packages/shared gate` (389 tests), `bun run --cwd packages/contract gate` (69 tests), `bun scripts/check-parity.ts` (`0 error, 3 warn`), `bun run --cwd apps/web typecheck:heap` (exit 0), `bun run --cwd apps/web test:logic src/test/settings` (308 tests), and `go build ./...` (exit 0) ran before this entry.
Status: PASS

## T14 Re-review r5: the fixes of CI probe C1 (be)

Re-review: CI probe C1 on `683c6e5e` failed in `sop-gate` (`go vet`) and in the `workflow` job (module parity). The fix adds no route, handler, permission key, or migration.

1. **The three module folders are package docs only.** `apps/api/internal/modules/{permohonan,leave,overtime}/doc.go` hold a package comment and no code: no `Register`, no route, no handler (flow §6.2). This changes point 7 of the T14 Re-review above: the lock now holds these three `doc.go` paths and still no route and no handler. `go test ./internal/archtest/` and `go tool golangci-lint run` on the three packages accept them (0 issues). Result: pass.
2. **A test file followed a generated name.** `ScheduleExceptionSource` (`HR`, `REQUEST`) made the generator prefix the constants of `AttendanceCorrectionSource`. `corrections_test.go` uses `contract.AttendanceCorrectionSourceHR`. `rg 'contract\.(HR|REQUEST)\b' apps/api` finds no other reader. The meaning of the test is unchanged. Result: pass.
3. **Gates.** `go vet ./...` and `go build ./...` (exit 0), `bun scripts/check-parity.ts` (`0 error, 0 warn`), `bun test scripts` (276 tests), and `bun run --cwd packages/contract gate` (69 tests) ran before this entry.
Status: PASS

## T14 Re-review r6: the fixes of the integration job of CI probe C1 (be)

Re-review: the `backend-integration` job of C1 failed in two tests. The fix changes test files only; no route, handler, permission key, or migration changed.

1. **No route goes unchecked by accident.** `apps/api/internal/parity/registered_test.go` holds `timeOffPendingOperations`, the 52 contract operations of `permohonan`, `leave`, and `overtime` that have no route yet. The list is exact: a typo, a duplicate, an unsorted entry, and an entry that is already registered each fail the source test (a mutant list with a typo and a registered operation failed with three messages, then was reverted). An operation that is not listed and has no route still fails. The three tests that send a request to every operation skip only a listed operation. Each build task removes its operations when it registers the route, and the T67 checkpoint asserts that the list is empty (plan amendment 9). A 401 or 403 check of a pending operation therefore moves to the task that registers it (T39 and the other endpoint tasks, S01). Result: pass, with the open item that T67 closes.
2. **The removed-key test stays an invalid-key test.** `TestRolePermissionsRejectsInvalidKeys` uses `legacy:module:removed`, a key that never existed. `leave:balance:read` is a valid key since T14. The 422 and the unchanged role keep the meaning of AC17. Result: pass.
3. **Gates.** `go test -race ./internal/parity/` and `./internal/modules/rbac/` (exit 0), `go vet ./...` and `go build ./...` (exit 0), and `golangci-lint` on the two packages (0 issues) ran before this entry.
Status: PASS

## T14 Re-review r7: amendment A1, `time_zone` on the approver and HR responses (be and fe)

Re-review: the amendment adds one required, read-only string `time_zone` (IANA zone name) to `OvertimeOrderRow`, `ResponseOvertimeOrder`, `OvertimeRealizationRow`, `ResponseOvertimeRealization`, `PermohonanAttendanceDetail`, and `ResponsePermohonanInboxOvertimeOrder`. No route, handler, permission key, migration, or request field changed.

1. **No new access and no new data class.** Each response already carries the instants of the employee to the same callers, and the scope checks (`RequirePerm`, company access list, 404 out of scope) are unchanged. The zone is the name of a work location zone. `ResponseOvertimeEmployeeLookup` already gives it to the same callers. Result: pass.
2. **The field is server computed and not an input.** It is in no request schema, so a client cannot set it (S10). The handlers read it from the work location of the employee on the work date. Result: pass.
3. **Scope of the amendment.** The own routes (`/me/orders`) and `OvertimeHolidayWorkRow` stay unchanged. Plan Amendment A1 lists the decision for each schema. Result: pass.
4. **Frontend.** The page shows the times in this zone. A client input cannot set the zone name. The FE builder must pass the value to the formatter without a fallback to the browser zone. Result: pass, with this note for the FE track.
5. **Gates.** `bun run --cwd packages/contract gate`, `go build ./...`, `bun scripts/check-parity.ts`, `bun run --cwd apps/web typecheck:heap`, and `bun run check:security -- --base fa0847e5 --head HEAD` ran after the commit of the contract files.
Status: PASS

## T14 Re-review r8: amendment A2, form-options zone, `can_cancel`, own order zone (be and fe)

Re-review: the amendment adds three required, read-only response fields: `time_zone` on `ResponsePermohonanFormOptions`, `can_cancel` on `ResponseOvertimeOrder`, and `time_zone` on `OvertimeMyOrderRow` and `ResponseOvertimeMyOrder`. No route, handler, permission key, migration, or request field changed.

1. **No new access.** The form-options routes keep their keys and scope (`permohonan:create:onbehalf` with the company access list, 404 out of scope). The zone is the name of a work location zone, as in A1. The own routes give the zone of the owner only. Result: pass.
2. **`can_cancel` is a UX flag, not the authority (S10).** The server computes it for the caller. The cancel route still checks creator, status, window, act-as, and `RequirePerm`, and answers 403 or 409 as before. The builder must use one shared predicate for the flag and the cancel service, so the two cannot differ. It is in no request schema. Result: pass, with this note for the BE track.
3. **No client input.** Both fields are `readOnly` and appear in no request body, so a client cannot set them. Result: pass.
4. **Fix of CODE review r1 (`toa2-r1-r1-s0-F1`, `toa2-r1-r1-s0-F2`).** `can_cancel` now also needs the effective `overtime:order:create` permission, so a creator who lost the key never sees a flag that leads to 403. The two form-options operations get an optional `work_date` query parameter (format date, validated by the request validator): the zone is that of the work location on that date, so a correction before a transfer converts with the zone in force then. The parameter is optional, takes no new access, and the employee scope (token or company access list) is unchanged. Result: pass.
5. **Gates.** `bun run --cwd packages/contract gate`, `go build ./...`, `bun scripts/check-parity.ts`, `bun run --cwd apps/web typecheck:heap`, and `bun run check:security -- --base fa0847e5 --head HEAD` ran after the commit of the contract files.
Status: PASS

## T14 Re-review r9: amendment A3, `approver_kind` and nullable `approver_permission` on the step request (be and fe)

Re-review: the amendment adds an optional `approver_kind` to `RequestSettingsWorkflowStep` and makes `approver_permission` nullable, with an `if/then/else` rule. No route, permission key, or migration changed. One transitional compile fix touches `modules/settings/handler_change.go` (`createWorkflowVersion`): a null key becomes `""`, and `checkWorkflowSteps` refuses `""` as an unknown key, so a null key or an `ATASAN` body still answers 422 until T25. The web change is one form schema file (typecheck only).

1. **Authority stays on the server.** The spec rule is a first filter. The service (T25) must refuse `ATASAN` with a non-null key, a `PERMISSION` step with a null key, and `ATASAN` in a process with `allows_atasan = false` (the maker-checker processes stay `PERMISSION` only). A client cannot skip these checks by choosing a body shape. Result: pass, with this note for T25 (the row has the tests).
2. **A PERMISSION step keeps its key check.** A body without `approver_kind` is a `PERMISSION` step and needs a non-empty key in the spec, the shared schema, and the database CHECK (`workflow_steps_approver_kind_permission_check`, migration 00042). Result: pass.
3. **No new access and no new read.** `settings:manage` and the company scope of the write are unchanged. The change adds no field to a response. Result: pass.
4. **Open note closes in T25.** O2 above (an `ATASAN` change step copies an empty string) is reachable through the API once T25 ships. T25 must copy the kind and write NULL, as O2 says, before the route accepts `ATASAN`. Result: accepted, owner T25.
5. **Gates.** `bun run --cwd packages/contract gate`, `bun run --cwd packages/shared gate`, `go build ./...`, `bun scripts/check-parity.ts`, `bun run --cwd apps/web typecheck:heap`, and `bun run check:security -- --base fa0847e5 --head HEAD` ran after the commit of the contract files.
Status: PASS

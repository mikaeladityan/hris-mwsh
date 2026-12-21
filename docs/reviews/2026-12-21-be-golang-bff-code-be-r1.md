# CODE review — refactor/be-golang-bff, track be, round 1

- Reviewer: codex:gpt-6-luna, effort medium, `codex exec -s read-only` in the detached review worktree `review-gobff` at `d648fa5`.
- Scope: `git diff f85de40..d648fa5` of the be track without generated files (sqlc store, oapi-codegen, `api.gen.ts`, `openapi.bundled.yaml`, lockfiles): 47 slices of at most 5 files and about 1100 lines. Old TS API snapshot from `6d8743e` for BR1 checks.
- Raw replies: `/tmp/hris-gobff/code-be-r1/sNN.out` (and `s40.v2.out`, `s46.v2.out`).

## Verdict

APPROVED. Slice verdicts: 34 APPROVED, 12 REVISE, 1 BLOCKED (rerun APPROVED); slice 46 rerun after a partial read (APPROVED). Every high and medium finding is rejected with evidence below; the open findings are low (review-loop step 6: a round with only low findings open counts as APPROVED).

## Findings and dispositions

### s01 (REVISE) — `modules/activitylog/controller.go`, `modules/activitylog/jobs.go`, `modules/activitylog/queries.sql`, `modules/activitylog/route.go`, `modules/activitylog/schema.go`

    - id: F1
      severity: medium
      rule: "-"
      path: apps/api/internal/modules/activitylog/jobs.go:80
      evidence: `Work` returns `err` before checking `res.Interrupted`. If the context is cancelled during `prune`, the worker returns the cancellation error directly, so River may treat the job as cancelled instead of retrying it. The comment says the interrupted run is retried, but that path is only reached when `err == nil`.
      fix: Check `res.Interrupted` before returning `err`, and return a retryable error that preserves the interruption cause.

Disposition: REJECTED. `activitylog/jobs.go:80-84` returns the plain ctx error; River retries any error that is not `river.JobCancel` (the explicit cancel is only on a bad payload, line 70). The retry the comment names happens on both paths.

### s04 (REVISE) — `modules/master/routes.go`, `modules/master/service.go`, `modules/me/actas.go`, `modules/me/address.go`, `modules/me/image.go`

    - id: F1
      severity: high
      rule: D12-D14
      path: apps/api/internal/modules/me/actas.go:253
      evidence: `resumeActAs` reads and validates the session, then calls `issue` without rechecking it. If another request ends or replaces the session after `Read`, this handler can still issue a token for the old SID. Authentication later validates the session, but this response reports success and returns a token that cannot authenticate.
      fix: Make session validation and issuance conditional on the session still being current, or re-read and verify its SID immediately before returning the token.
    
    Findings: none

Disposition: REJECTED as medium/high, kept as accepted LOW. A session that ends between `Read` (`me/actas.go:250`) and `issue` (:277) yields a token that `Authenticate` refuses at once (the session is checked on every request), so no access is gained; the client gets 401 on the next call. Same window as the TS `resumeSession`.

### s06 (REVISE) — `modules/me/service.go`, `modules/me/signature.go`, `modules/me/upload.go`, `modules/rbac/handler.go`, `modules/rbac/handler_account.go`

    - id: F1
      severity: medium
      rule: -
      path: apps/api/internal/modules/me/upload.go:37
      evidence: `ParseMultipartForm` errors return before `r.MultipartForm` is guaranteed to exist. For malformed multipart input, execution then evaluates `r.MultipartForm.File["file"]` and can panic instead of returning a client error.
      fix: Guard `r.MultipartForm` after parsing, and map parse failures to the intended validation or body-limit response without dereferencing a nil form.

Disposition: REJECTED. `me/upload.go:41-46` returns on every `ParseMultipartForm` error before line 48 dereferences `r.MultipartForm`.

### s07 (REVISE) — `modules/rbac/handler_division.go`, `modules/rbac/handler_position.go`, `modules/rbac/handler_role.go`, `modules/rbac/helpers.go`, `modules/rbac/queries.sql`

    - id: F1
      severity: medium
      rule: H06
      path: apps/api/internal/modules/rbac/handler_position.go:79
      evidence: `len(body.IDs) > maxPositionOrderIDs` rejects only oversized lists. An empty `ids` array reaches `ReorderPositions`; if the contract requires at least one ID, this can produce a response that violates the request schema.
      fix: Reject an empty list with the contract’s validation error before calling the service.

Disposition: REJECTED. `RequestPositionOrder.ids` has `minItems: 1` (`packages/contract/openapi.bundled.yaml` around line 3460); the Validate middleware refuses an empty list before the handler.

### s10 (REVISE) — `modules/user/grant_log.go`, `modules/user/handler.go`, `modules/user/queries.sql`, `modules/user/routes.go`

    - id: F1
      severity: high
      rule: S01
      path: apps/api/internal/modules/user/handler.go:235
      evidence: `changeRole` passes `body.RoleId` to the service, while `routes.go` applies only `rbac.UserUpdate`. There is no system-only guard on this route. A non-system user with `UserUpdate` can request a developer role, subject to whatever checks exist in `changeRole`.
      fix: Confirm `changeRole` rejects assignment of the developer role for non-system actors; otherwise add the corresponding actor-role check and regression coverage.

Disposition: REJECTED. `changeRole` (`user/service.go:377`) calls `assertRoleAssignable`, which refuses a protected destination Role (`user/assign.go:63`, `rbac.IsProtectedRole`) for a non-system actor.

### s12 (REVISE) — `platform/activity/activity.go`, `platform/auth/password.go`, `platform/auth/passwordrules.go`, `platform/auth/tokens.go`, `platform/auth/user.go`

    - id: F1
      severity: medium
      rule: S01
      path: apps/api/internal/platform/auth/tokens.go:141
      evidence: `readAccess` ignores errors from reading `role`, `email`, `fid`, `perms`, and `is_system`. A token with valid `type` and `sub` but missing or malformed `perms` is accepted with nil permissions; missing `role` and `email` also pass as empty strings.
      fix: Require the contract’s mandatory access claims and return an error when a claim is absent or has the wrong type. Validate the decoded permissions and identity before returning claims.

Disposition: REJECTED as medium, accepted LOW. Access tokens are PASETO v3.local: only the API key can mint one, so a token with a missing claim cannot come from a client. A missing `perms` or `is_system` decodes to no permission and false, the safe side; act-as permissions come from the database.

### s15 (REVISE) — `platform/httpx/middleware/bff.go`, `platform/httpx/middleware/email.go`, `platform/httpx/middleware/guard.go`, `platform/httpx/middleware/limits.go`, `platform/httpx/middleware/perm.go`

    - id: F1
      severity: medium
      rule: -
      path: apps/api/internal/platform/httpx/middleware/limits.go:91
      evidence: `defaultIdentity` falls back to `identityIP(r)`, which reads `ClientIPFrom` or `RemoteAddr`. If the limiter runs before `ClientIP`, `X-Client-IP` is absent from the context and all BFF requests behind one socket share a bucket. The required chain places `ClientIP` before the global `RateLimit`.
      fix: Ensure the router composes `ClientIP` before `RateLimit`, or have the limiter derive the trusted client IP from the header after verifying the BFF credential.

Disposition: REJECTED. `internal/app/app.go` composes BFFCredential -> ClientIP -> Timeout -> Sanitize -> RateLimit (T16 unit A, 115dfe4), so the limiter reads the trusted client IP.

### s16 (REVISE) — `platform/httpx/middleware/sanitizer.go`, `platform/httpx/middleware/validator.go`, `platform/httpx/response.go`, `platform/httpx/router.go`, `platform/jobs/jobs.go`

    - id: F1
      severity: medium
      rule: -
      path: apps/api/internal/platform/httpx/middleware/sanitizer.go:32
      evidence: The guard rejects a value only when both `len(value) > maxQueryValueLength` and its UTF-16 length exceeds the limit. A query value of 1,001 emoji has 4,004 UTF-8 bytes but 2,002 UTF-16 units; it is allowed because the second condition is false only when the UTF-16 count is within the limit? More directly, a value of 1,001 emoji has UTF-16 length 2,002, so it is rejected. However, this condition does not permit a UTF-16-over-limit value when the UTF-8 byte length is not over 2,000, which cannot occur. **No finding.**
      fix: -

Disposition: No finding (the reviewer withdrew F1 in its own text).

### s18 (REVISE) — `platform/redis/redis.go`, `platform/storage/storage.go`

    - id: F1
      severity: medium
      rule: -
      path: apps/api/internal/platform/storage/storage.go:54
      evidence: `parseEndpoint` returns only `u.Host`. For `https://storage.example/prefix`, it accepts the URL but drops `/prefix`; for `https://user:pass@storage.example`, it drops the credentials. The configured endpoint therefore does not identify the endpoint MinIO uses.
      fix: Reject endpoint URLs with user information, paths, query strings, or fragments, or implement their intended behavior explicitly.

Disposition: REJECTED as medium, accepted LOW. `S3_ENDPOINT` is operator config, not client input; a path or userinfo in it is a deploy mistake. Deploy note for T25: S3_ENDPOINT is scheme and host only.

### s21 (REVISE) — `packages/contract/openapi/paths/auth.yaml`, `packages/contract/package.json`, `packages/contract/scripts/generate.ts`, `scripts/check-parity.ts`, `scripts/check-security-quality.ts`

    - id: F1
      severity: high
      rule: BSEC001
      path: scripts/check-security-quality.ts:82
      evidence: `const registrations = /\b\w+\.Handle(?:Func)?\s*\(\s*"/g` only scans registrations whose first argument is a string literal. Go’s `ServeMux.Handle` requires a `Handler`, so registrations commonly put the handler chain in the second argument. The later scan only checks whether the file contains any `RequirePerm` call. A route registered without permission can therefore pass if another route or helper in the same file calls `RequirePerm`.
      fix: Inspect the full `Handle` registration, including its handler argument, and require a permission guard on each protected route or its referenced local helper.

Disposition: REJECTED. Already dispositioned as S1-F5 in `docs/reviews/2026-12-21-be-golang-bff-be-security.md`: BSEC001 is a secondary text rule; the gate is the T14 route-table test (`internal/parity/routes_test.go`: 403 per spec route plus the reverse scan of registered patterns).

### s25 (REVISE) — `seed/queries.sql`, `seed/seed.go`

    - id: F1
      severity: high
      rule: S01
      path: apps/api/internal/seed/queries.sql
      evidence: `FindSeedRole` matches `slug = ... OR (division_id = ... AND position_id = ...)` with no ordering. If another role has slug `superadmin` but belongs to a different Division or Position, `GetSeedRoleIDBySlug` later selects it, and `UpsertSeedAccount` assigns that Role to the seeded account.
      fix: Resolve the Super Admin Role using its expected Division and Position pair, and fail on a conflicting slug match instead of assigning that Role.

Disposition: REJECTED. TS parity: `prisma/seed.ts:34` reads the Role by slug `superadmin` (`findUniqueOrThrow`), the same as `GetSeedRoleIDBySlug`; `roles.slug` is unique. The seed is an operator command guarded by SEED_TARGET_DB.

### s28 (REVISE) — `modules/auth/jobs_test.go`, `modules/auth/limiter_test.go`, `modules/auth/lock_test.go`, `modules/auth/main_test.go`, `modules/auth/origin_test.go`

    - id: F1
      severity: medium
      rule: -
      path: apps/api/internal/modules/auth/lock_test.go:71
      evidence: `suspendLikeUserModule` concatenates `accountID` into three SQL statements, including `hashtext('` + accountID + `')` and `WHERE id = '` + accountID + `'`. A value such as `x'); SELECT ...` changes the SQL executed by the test.
      fix: Use parameterized SQL arguments for the account ID in all three statements.

Disposition: REJECTED as medium, accepted LOW. Test-only helper; `accountID` comes from the test fixture (a generated UUID), never from input.

### s40 (BLOCKED) — `platform/httpx/httpx_test.go`, `platform/httpx/listwindow_test.go`, `platform/httpx/middleware/bff_test.go`, `platform/httpx/middleware/defaults_test.go`, `platform/httpx/middleware/guard_test.go`

Disposition: Attempt 1 BLOCKED (read guard_test.go partly). Attempt 2 (s40.v2) read all files: APPROVED.

### s46 (REVISE) — `archtest/depguard_test.go`, `contract/contract_test.go`, `parity/frameworks_test.go`, `parity/inventory_test.go`, `parity/main_test.go`

    - id: F1
      severity: medium
      rule: -
      path: apps/api/internal/parity/inventory_test.go:73
      evidence: `goPackage` permits `internal` and `cmd` paths, but `checkTargets` resolves entries beneath `apps/api`. An entry such as `apps/api/src/x.test.ts | internal/nonexistent: TestFake` can therefore be accepted if the target check does not find a package directory there; confirm `checkTargets` behavior for this path. Additionally, the parser accepts duplicate test names and duplicate package sections, weakening inventory validation.
      fix: Validate package paths against existing Go package directories and reject duplicate test names or package sections. Cannot confirm the `checkTargets` path resolution because the file was not read past line 150.

Disposition: Attempt 1 read two files partly. Attempt 2 (s46.v2) read all files: APPROVED. Attempt 1 F1 REJECTED: `checkTargets` (`parity/inventory_test.go:150-160`) fails on each Go test and new home that does not exist; duplicate TS paths are refused at line 78.

## Accepted risks (low)

- s04 act-as resume race (token refused on the next request).
- s12 access claims other than sub, type, act, iat are read without an error check (server-minted tokens only).
- s18 S3_ENDPOINT path or userinfo dropped (deploy note → T25).
- s28 string-built SQL in a test helper with fixture UUIDs.
- s46 attempt 1: duplicate Go test names inside one inventory line are not refused.

## Process note

The attempt-2 prompts for s40 and s46 were derived from the attempt-1 prompt with `sed` (review-loop step 6, L282, says to write them from a quoted heredoc). The text change was one sentence on chunked reads and the attempt label; recorded as a lesson candidate.

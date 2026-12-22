# Security review: company-access-scope fe track (T22 to T27), self-review checkpoint T28

Branch: `feature/company-access-scope-fe`. Reviewed diff: `469372f..ddaa0a7` (T22 `f69b960`, T23 `b1729c7`, T24 `d7ffc63`, T25 `08657d8`, T26 `008db4d`, fix `da2c3de`, T27 `ddaa0a7`).
Reviewer: claude:sonnet (the fe worker that built the track; self-review, flow §7).

Scope: apps/web/src/features/user, apps/web/src/features/rbac, apps/web/src/features/activity-log, apps/web/src/test/{user,rbac,activity-log}

Skill: frontend-security-review

Section result: no must-fix and no should-fix finding. Three nits are accepted without a fix. The track adds no server function, no route, no sidebar entry, no `VITE_` value, and no package. The API stays the authority for every scope decision.

## Entry points reviewed: 7

1. User list: `UserFullView` → `useUserQuery` → `userService.list` → `userListFn` (GET, `requireSessionMiddleware`) → `GET /api/app/users` (`user:read`; new query `without_company`; the scope filter and the 403 for `without_company` without the all-key are API side: verify after merge).
2. Filter "Tanpa perusahaan": `CompanyFilter` → `useUserTableState.setWithoutCompany` → URL param `without_company` (a boolean) → entry 1.
3. Create panel: `CreateUserPanel` → `useFormUser.create` → `userService.create` → `userCreateFn` (POST, `requireSessionMiddleware`) → `POST /api/app/users` (`user:create`; `company_ids` out of scope answers 404, empty for a non-all caller answers 422: verify after merge).
4. Company options: `useCompanyOptions` → `companyScopeQueries.inScope` → `lookupService.companies` → `lookupCompanyListFn` (GET) → `GET /api/app/settings/lookups/companies` (no permission key by ADR 0036 decision 8; the API leaves out companies outside the scope: verify after merge).
5. RBAC write controls: `rbacAccess`, `requireCompanyAll`, `<Can allOf>` around the existing division, position, Jabatan, and permission mutations. No new call. Each call keeps its server function, its `system:*:manage` key, and (after the `be` track) the all-key check (BR-R4: verify after merge).
6. RBAC account list: `RoleAccountSection` → `useRbacAccounts` → `GET /api/app/rbac/accounts` (`system:account:assign`; rows follow the scope: verify after merge). Display change only.
7. Activity log: `ActivityLogPage` → `useActivityLogs` → `GET /api/app/activity-logs` (`activity_log:read`). Display change (column `company_code`, empty state) and the clean button gate (`activity_log:clean` and `company:access:all`; the API answers 403 without the all-key: verify after merge).

## Findings

| # | Severity | Disposition | Fix commit |
|---|---|---|---|
| 1 | nit | accepted, no fix | – |
| 2 | nit | accepted, no fix | – |
| 3 | nit | accepted, no fix | – |

1. **nit, `apps/web/src/features/user/components/dialogs/create.tsx` (`reportError`), FS06**: every 404 of `POST /users` shows "Perusahaan tidak ditemukan" and clears `company_ids`. The contract and `user/api.md` give 404 on create only for a company outside the scope, so the text is correct today. If the API adds another 404 cause, the text misleads. No data leaks; the message is fixed text, not an API dump. Accepted: it follows `user/ui.md` → Server errors.
2. **nit, `apps/web/src/features/user/components/index.tsx` and `filter-bar.tsx`, FS01**: a caller without `company:access:all` can type `?without_company=true` in the URL. The filter control is hidden (DS-O03), but the param still goes to the API. The API answers 403, and the list shows the load error with a Reset button. Nothing leaks, and the UI is not the boundary. Accepted: `<Can>` is UX only (`ui.md`).
3. **nit, `apps/web/src/features/user/components/dialogs/create-company-field.tsx` (`useCompanyOptions`), FD06**: an effect asks for the next lookup page until none is left. It is bounded by the number of companies in scope (page size 20, a list of at most 50 per account by the contract) and stops on `hasNextPage` false. A wrong `total` from the API could repeat the calls. Accepted: the API owns the paging contract; the call count is one per page, not per row.

## Checklist coverage

### 1. Authorization (FS01)
- No new screen, so no new `beforeLoad`, route, or sidebar entry. The existing guards of `/user`, `/activity-log`, and `/settings` stay.
- New UI gates: `CompanyFilter` (`<Can perm={company.accessAll}>`), the clean button (`<Can allOf=[activity_log:clean, company:access:all]>`), and every division, position, Jabatan, and permission write control (`<Can allOf=requireCompanyAll(<manage key>)>`; the create-position control uses `anyOf` plus `allOf`). All keys come from `PERMISSIONS`. No raw string.
- No new bypass logic: `<Can>` and `usePermissions` read `isSuperAdminAtom`. `rbacAccess` keeps its `isSuperAdmin` argument.
- Keys match the contract: `company:access:all` exists in `packages/contract/permissions.yaml`. Go-side `RequirePerm` and the all-key check: verify after the `be` merge.

### 2. Session, cookie, and tokens (FS02, FA07)
- No token, cookie, or session value is touched. No Web Storage use in the diff (grep for `localStorage`, `sessionStorage` on changed non-test files: no hit).
- No company id of another company is held in client state. The company options come from the lookup, which returns only companies in scope (BR32, verify after merge). `company_ids` lives in the form state of the open panel only. After a 404 the field is cleared and the lookup read again. No company id is in the URL, a query key of another account (the lookup key carries the account id through `useSettingsScope`, FS02), or Web Storage.

### 3. BFF boundary and request middleware (FS07, FS08, FD03)
- No new server function. The create call is the existing `userCreateFn` (POST, so the CSRF check of `start.ts` applies). The list and lookup calls are GET reads.
- No `fetch`, no new `bffCall` path. `without_company` and `company_ids` pass through the existing `apiInput` validators and the generated types (`toUserQuery`, `toRequestUserCreate` satisfy the contract).

### 4. Env and bundle (FS05)
- No `import.meta.env`, `process.env`, or `VITE_` value in the diff.

### 5. Rendering untrusted content (FS03)
- No `dangerouslySetInnerHTML`, `innerHTML`, `eval`, or `new Function`. Company code and name, and the log `company_code`, render as React text.

### 6. Redirects (FS04)
- No redirect or `navigate` with a user value. The URL patch writes the boolean `without_company` and `page` only.

### 7. Errors (FS06)
- Error texts are fixed Indonesian strings ("Perusahaan tidak ditemukan", "Perusahaan tidak aktif", the lost-answer notice). The 422 field message is mapped from the path, not rendered from an object. No `error.stack`, no `console.*`.

### 8. Client trust and integrity (FF05, FS09 to FS12)
- `company_ids` is a user choice, not an authority. The API checks scope (404 before 422) and the empty list rule. The preselect and the required rule in the panel are UX only. The form never sends a company the actor did not pick from the lookup, but the API does not rely on that.
- `without_company` is a filter value. No owner, role, permission, or total goes to the API as an authority.
- Contract `RequestUserCreate` has no `idempotency_key`, so the outcome layer (FS12) does not apply. A double submit is blocked in the UI (the submit button and "Batal" are disabled while the mutation runs) and in the API (unique email, 409). A lost answer keeps the draft, shows a notice, and reloads the list (DS-M07 without a key).
- No name, email, or phone in a URL: the only new URL param is the boolean `without_company` (FS11).
- Destructive actions are unchanged (`ConfirmDialog`). Their controls are now also gated by the all-key.

### 9. Uploads and downloads
- Not in scope.

### 10. Dependencies
- No `package.json` or lockfile change in the fe track.

### Coverage (owasp.md)
- Idempotency: not found in this track. No contract request here has `idempotency_key`. The create double submit is blocked by the disabled button and the API unique-email check (409).
- Race conditions: not found. The company options effect is bounded by pages; the preselect effect runs on the lookup result only. No check-then-act on the client.
- N+1: not found. One lookup call per page of companies (not per row), one list call per URL state. Tests assert the exact call list (FQ07).
- A01 Access control / API1 / API5 / API7: the UI hides write controls, filters, and the clean button without `company:access:all`. The API is the boundary. Object-level scope (404 out of scope) is verify-after-merge for each route listed above.
- A02 Misconfiguration / API8: no config change.
- A03 Supply chain: no dependency change.
- A04 Cryptography: n/a, no change.
- A05 Injection: no raw HTML or string-built URL. The filter value is a boolean.
- A06 Insecure design / API6: n/a for the frontend; the scope rules are API side.
- A07 Authentication / API2: unchanged. No session code touched.
- A08 Data integrity: the response is the saved value. The panel sends no computed value as an authority.
- A09 Logging and alerting: no `console.*`, no token or body in any message. The activity log writer is API side.
- A10 Exceptional conditions: lost answer, 404, 422, and load failure each have a fixed state. A failed lookup shows "Daftar perusahaan gagal dimuat" with a retry.
- API3 Object properties: the new fields are read-only display (`company_all`, `company_count`, `company_code`). The create body adds `company_ids` from the contract.
- API4 Resource consumption: the lookup is paged (20 per page) and bounded by the scope. The user list keeps the window of 25.
- API9 Inventory: no new path. The BFF allowlist already lists every path used (T27 checks it with `apiPathAllows`).
- API10 Third-party APIs: n/a.

## Checked, no issue
- Authorization: three UI layers unchanged for the three screens; new gates use `PERMISSIONS`; the API owns the scope.
- Session: no token in the browser; no storage use; POST server functions only for the create.
- Integrity: no authority fields; no personal data in URLs; no `idempotency_key` in the contract, so none to manage.
- Rendering: no raw HTML.

## Ledger row (for the plan owner to copy; the track does not write the plan)

`| self-review FE | T28 | claude:sonnet | 469372f → ddaa0a7 | frontend-security-review checklist on `469372f..ddaa0a7` (the browser never calls the API; `<Can>` is UX only; no company id of another company in client state; CSRF on POST server functions) | 0 | docs/reviews/2026-12-22-company-access-scope-fe-security.md: no must-fix, no should-fix, 3 nits accepted; tests and type check not run (CI only) |`

## Not run
- Tests, `typecheck`, and `check:security`: CI only (user decision 2026-12-23). Browser check: not requested.

Findings: 3 nits (F1 to F3), all accepted without a fix. No finding is open. No must-fix, no should-fix.

Remediation: none needed.

Re-review: pending CI. The orchestrator fills this line at O7 with the output of `bun run check:security -- --base <merge-base> --head HEAD`.

Status: PASS

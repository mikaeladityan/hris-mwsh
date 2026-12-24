# Security review: notification quiet hours (fe)

Branch: `feature/notification-quiet-hours`. Plan: `docs/plans/2026-12-24-notification-quiet-hours.md` (T13, T14). Reviewed range: commits `51028288` T13 and `2cf186a0` T14.
Reviewer: claude:claude-sonnet-5-5 (the worker that built the track; self-review, ledger row `self-review FE`). The CODE gate is a separate review by another model family.

Scope: apps/web/src/features/settings/quiet-hours, apps/web/src/app/(application)/system-settings/quiet-hours, apps/web/src/features/settings/settings-access.ts (read-only: apps/web/src/features/settings/parameter, apps/web/src/features/settings/settings-command.ts)
Skill: frontend-security-review
Findings: no must-fix and no should-fix finding; 2 observations (O1, O2), none a security defect
Remediation: none needed. O1 and O2 change no code.
Re-review: CODE review rounds 2 and 3 fixes. `TextareaForm` adds `aria-invalid` and merges `aria-describedby` with the id of its error message. The summary parser also asks the browser time zone database for the zone. No new server function, route, `VITE_` value, or HTML output. No finding remains. Round 1 fixes: The attempt slot moves from the form to the page (same idempotency key and body, no new storage; the slot stays in memory). The fields and "Setel Ulang" lock while a save is pending or uncertain. The summary parser refuses a value with another property set, and the page says that quiet hours do not apply. The shared schema exports the time pattern. No new server function, route, `VITE_` value, or HTML output. No finding remains. First review of the track: the scan `bun run check:security` is not run by this worker (verification is CI only, user decision 2026-12-23, temporary deviation). CI job `SECURITY QUALITY` runs it on the pushed SHA.
Status: PASS

Entry points reviewed: 3.

- Read: `QuietHoursPage` → `useQuietHoursSummary` → `quiet-hours.service.loadSummary` → `parameter.service.listVersions` → `parameterVersionListFn` → `GET /api/app/settings/parameters/{key}/versions` (`settings:read`).
- Impact: `QuietHoursImpact` → `useQuietHoursImpact` → `quiet-hours.service.impact` → `parameter.service.impact` → `parameterImpactFn` → `GET …/{key}/impact` (`settings:manage`). Only the maker form renders it.
- Save: `QuietHoursForm` → `useFormParameterVersion` → `parameter.service.createVersion` → `parameterVersionCreateFn` → `POST …/{key}/versions` (`settings:manage`, plus `company:access:all` for the global scope).

## What changed

- One new file route, one feature folder, one tab entry, and one permission helper. No new server function, no new service call to the API, no new permission key, no new dependency, no `VITE_*` value.
- The page calls the existing parameter server functions through the feature service and the existing write hook. The write hook owns the idempotency key and the outcome layer.

## Checklist result

### 1. Authorization (FS01)
- Route: `beforeLoad` calls `requirePermission(context.store, PERMISSIONS.settings.read)`; the parent shell guard has the same key. The tests `quiet-hours-route-guard.test.ts` cover a visit with no session (redirect to login with `next`), a session without `settings:read` (refused), and the bootstrap race.
- Write controls: the form and "Simpan" render only when `canSaveQuietHours(has)` holds (`settings:manage` and `company:access:all`). The page uses this helper in place of `<Can>` because the rule needs two keys at once; both layers read the same `usePermissions`, so the super admin bypass comes from `isSuperAdminAtom`. Tests prove that a viewer and a maker without `company:access:all` see no "Simpan" (AC93).
- Sidebar: the tab belongs to the Settings shell and carries `perm: settings:read` in `SETTINGS_TABS`. No sidebar item changed.
- Keys come from `PERMISSIONS`. The API is the authority: the `be` evidence file and `TestTheParameterVersionRoutesAnswer401And403` prove 401 and 403 on both version routes (AC98 to AC100).
Section result: PASS, no finding. See O1.

### 2. Session, cookie, and tokens (FS02, FA07)
No token, cookie, or session code is touched. The page holds the current value and the next version in TanStack Query under a key that starts with the signed-in account id. No `localStorage` or `sessionStorage` use. No module-level state.
Section result: PASS, no finding.

### 3. BFF boundary and request middleware (FS07, FS08, FD03)
No new server function and no new route handler. The save uses `parameterVersionCreateFn` (`POST`, `requireSessionMiddleware`, `apiInput`). The reads use `GET` server functions. The path and the key come from constants (`QUIET_HOURS_KEY`), never from the URL or the form. The CSRF and CSP middleware are unchanged.
Section result: PASS, no finding.

### 4. Env and bundle (FS05)
No `import.meta.env`, `process.env`, or `*.server.ts` import in the changed files (grep over `features/settings/quiet-hours` and the route: no hit).
Section result: PASS, no finding.

### 5. Rendering untrusted content (FS03)
All values render as React text nodes: the zone name, the times, the version dates, and the server messages in the form `Alert`. No `dangerouslySetInnerHTML`, no `eval`, no `href` from user data (the history link is a typed route with the constant key).
Section result: PASS, no finding.

### 6. Redirects (FS04)
No `navigate`, `redirect`, or `next` value is added. The page stays on its route after a save.
Section result: PASS, no finding.

### 7. Errors (FS06)
`splitQuietHoursIssues` reads only `details[].path` and `details[].message`. A 422 on `value` shows the generic server message in the `Alert`; a 403 shows a fixed Indonesian text; other errors show the API message or a fixed fallback. No stack and no `console.*` call is added.
Section result: PASS, no finding.

### 8. Client trust and integrity (FF05, FS09 to FS12)
- Form validation is UX only. The form refuses a bad time format, equal times, `Local`, and a name that breaks the pattern. The server loads the zone and checks again (BR50, BR60); a pattern-valid unknown name such as `Mars/Base` reaches the API and answers 422.
- The request body holds the value, the start date, the reason, and the constant scope `global`. It holds no actor, status, or role. The server decides the scope check.
- Idempotency: the write goes through `useFormParameterVersion`, which adds one `idempotency_key` per attempt in the slot. A lost answer keeps the key and the payload; the fields are read-only and "Kirim Ulang" resends the same body (test "Kirim Ulang"; the same call twice). A confirmed rejection settles the attempt.
- The URL holds no value: the page has no search param and no id.
Section result: PASS, no finding. See O2.

### 9. Uploads and downloads
Not applicable: the change has no file input and no export.

### 10. Dependencies
No package added or changed. `bun run check:audit` is not required.

## Observations

1. **O1, `<Can>` is not used for the form (FS01)**: the plan row names three UI layers; for the write control the page uses `canSaveQuietHours` over `usePermissions`, which needs two keys. `<Can allOf>` would render the same. The effect is equal, and the guard is still UX only. Proposed handling: none; a reviewer may ask for `<Can allOf>` as a style change.
2. **O2, the form reads the summary before it mounts**: the form takes its start values from the summary query. When a stale cache holds an older value, "Setel Ulang" restores that value, and the API still checks the new version against the live data (`409` reloads the summary). Not a security finding. Proposed handling: none.

## Coverage (owasp.md)
- Idempotency: not found: checked that the save sends one key per attempt through the existing outcome layer, and that a lost answer resends the same key and body (test in `quiet-hours-page.test.tsx`); the reads send no key.
- Race conditions: not found: checked the double click (the submit button is disabled while the write is pending) and that the API checks the version dates (Settings BR10).
- N+1: not found: checked that `loadSummary` makes one read for the effective version and one read per page of the scheduled versions (at most `ceil(total / 100)`), and that no call runs per row; `quiet-hours.service.test.ts` asserts the exact call list.
- A01 Access control / API1 / API5 / API7: not found: checked the route guard, the hidden form, and the API `RequirePerm` of both routes (be evidence).
- A02 Misconfiguration / API8: not found: checked that no `VITE_*` value, header, or route option is added.
- A03 Supply chain: n/a: no dependency change.
- A04 Cryptography: n/a: no crypto in the changed files.
- A05 Injection: not found: checked the text-node rendering and the absence of `dangerouslySetInnerHTML`.
- A06 Insecure design / API6: not found: checked that the form rules are UX only and that the server owns the zone check.
- A07 Authentication / API2: not found: checked that every server function behind the page lists `requireSessionMiddleware`.
- A08 Data integrity: not found: checked that the body has no authority field and that the scope is a constant.
- A09 Logging and alerting: n/a: no log call added in the web code.
- A10 Exceptional conditions: not found: checked the 422, 403, 409, lost-answer, and read-error paths.
- API3 Object properties: not found: checked that only the declared version fields go to the API.
- API4 Resource consumption: not found: checked that the scheduled read stops at the window that `nextListPage` allows.
- API9 Inventory: not found: checked that the route file and the contract paths match (`bun scripts/check-parity.ts --strict` exit 0).
- API10 Third-party APIs: n/a: no third-party call.

## Checked, no issue
- Authorization: route guard, hidden form for a viewer, tab with `settings:read`; keys match the Go `RequirePerm`.
- Session: no token in the browser; no cookie change.
- Integrity: no authority field in the request; the `idempotency_key` lifecycle comes from the existing write hook.
- Rendering: no `dangerouslySetInnerHTML`; server text shows as text.

## Verification run in this launch
- `bun run --cwd apps/web test:ui src/test/settings`: exit 0.
- `bun run --cwd apps/web test:logic src/test/settings src/test/system-settings src/test/layout`: exit 0.
- `bun run --cwd apps/web typecheck:heap`: exit 0.
- `bun run --cwd apps/web check:conventions`, `check:arch`: exit 0.

Status: PASS

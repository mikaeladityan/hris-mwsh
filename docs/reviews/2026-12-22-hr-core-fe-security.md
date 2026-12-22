# Security review: hr-core frontend track (T33–T48)

Branch: `feature/hr-core-fe`. Reviewed diff: merge base `2d47231` to `72aaf9c` (65 production files under `apps/web/src`, plus tests).
Reviewer: the FE worker (claude:sonnet), self-review under the plan row T49. CODE review by another model family follows in T50.

Scope: apps/web/src/features/employee, apps/web/src/features/organization, apps/web/src/features/me/change-password, apps/web/src/features/auth (shell, handlers, store), apps/web/src/features/settings (employee level, master data lists), apps/web/src/features/user (Karyawan badge), apps/web/src/hooks/use-submit-flow.ts, apps/web/src/lib/bff-result.ts, apps/web/src/app/(application)/employees, apps/web/src/app/(application)/contracts, apps/web/src/app/(application)/change-password, apps/web/src/app/(application)/system-settings/master-data/contract-types.tsx

Skill: frontend-security-review

Entry points reviewed: 7 routes, 20 server functions (7 employee, 13 organization), 10 of them `POST`.

## Checklist coverage

1. Authorization (FS01) **[Certain]**
   - Routes with `requirePermission` from `PERMISSIONS`: `/employees` and `/employees/$id` and `/contracts/expiring` (`employee:read`); `/employees/new` and `/employees/$id/assignments/new` (`employee:manage`); `/system-settings/master-data/contract-types` (`master-data:manage`). `/change-password` has no key by design (BR23, the `me/` exception).
   - `<Can>` wraps Tambah Karyawan, Ubah Data, Ubah Status, Tambah/Batalkan Penempatan, Tambah/Batalkan Kontrak, and the Jenis Kontrak write controls. `test/employee/elements.test.tsx` and `test/organization/elements.test.tsx` check each role of the permission matrix.
   - Sidebar entries "Daftar Karyawan" and "Kontrak Segera Habis" carry `perm: PERMISSIONS.employee.read`.
   - No raw permission string, no new super-admin logic.
   - The User list hides access actions for employee accounts. This is UX only; the API answers 409 (BR13).
   - Go `RequirePerm` per route: **verify after merge.** The `employee` BE module is not on any BE branch yet (be T17). The `organization` module is on `feature/hr-core-be-organization`. I compared each server function with the operation in `packages/contract/openapi/`.

2. Session, cookie, tokens (FS02, FA07) **[Certain]**
   - No file in the diff touches `session.server.ts`, `start.ts`, `csrf.ts`, or `csp.ts`. No token, cookie, or session ID enters an atom, a query key, storage, or a URL.
   - `localStorage` appears once, in `route.tsx`, for the sidebar collapsed flag. That code was there before this track and holds no sensitive value.
   - The `must_change_password` flag lives in `currentUserAtom` and the cached `/me` answer. It is a boolean, not a credential.

3. BFF boundary (FS07, FS08, FD03) **[Certain]**
   - All 20 server functions in `employee.functions.ts` (7) and `organization.functions.ts` (13) list `requireSessionMiddleware`, take input through `apiInput<path, method>()`, and call `bffCall` with a contract path. No `fetch`, no proxy route.
   - Every state-changing function (10) uses `method: "POST"`, including the `PATCH` and `DELETE` operations. The 10 `GET` functions only read.
   - The new 403 `PASSWORD_CHANGE_REQUIRED` branch in `bff-result.ts` keeps the session (a permission 403 never logs out). Its target is the fixed path `CHANGE_PASSWORD_PATH`.

4. Env and bundle (FS05) **[Certain]**: no `import.meta.env`, no `process.env`, no new `VITE_*` value in the diff.

5. Rendering (FS03) **[Certain]**: no `dangerouslySetInnerHTML`, `innerHTML`, `eval`, `new Function`, `target="_blank"`, or print builder in the diff. Names, notes, and reasons render as React text.

6. Redirects (FS04) **[Certain]**: the only `window.location.assign` calls in the diff go to the constants `/login?notice=inactive` and `CHANGE_PASSWORD_PATH`. No `next` value, no user-built target. Row links use router `Link` with ids.

7. Errors (FS06) **[Certain]**: no `error.stack`, no `console.*` in the diff. Form errors show `ApiClientError.message` or a fixed Indonesian text (`SAVE_FAILED_MESSAGE`, `FORBIDDEN_MESSAGE`).

8. Client trust and integrity (FF05, FS09–FS12) **[Certain]**
   - The three create commands that carry `idempotency_key` (employee, assignment, contract) go through `useSessionCommand` and `useSubmitFlow`: one key per page or panel open, the same key and payload on "Kirim Ulang", and the identity read at each send. Tests: `use.employee-form.test.tsx`, `use.organization.test.tsx`, and the lost-answer cases in the create, assignment, and contract tests.
   - No request carries a role, an owner, a status the user may not set, or a total. The status dialog sends `to_status`, `reason_id`, and `note`; the API checks the transition (BR5).
   - Destructive actions use a confirm dialog with a required reason (cancel) or `ConfirmDialog` (delete contract type).
   - **No default password in client state.** The create page never receives or shows it. The success notice names it in words only. The change-password form holds the typed values in the form state and sends them once; the hook stores no password. `grep -i password` over `features/employee` and `features/organization` finds no value (only the notice text). `test/employee/elements.test.tsx` "after Simpan ..." asserts that the create body has no password field.

9. URLs (FS11) **[Likely]**: the URL holds ids, filters, `page`, `take`, sort, `tab`, `as_of`, `within_days`, `company_id`. One exception, see finding L1.

10. Uploads: none in this track. Exports: none. Dependencies: no `package.json` or lockfile change in the diff, so no audit run.

## Coverage (owasp.md)

- Idempotency: found, handled: create employee, assignment, and contract send one key per attempt (FS10, FS12). Cancel, status change, and update have no key in the contract; the API owns their safety (verify after merge).
- Race conditions: n/a in the browser; the API owns them. The form is read-only while an outcome is uncertain.
- N+1: not found: the list, tabs, and worklist make one call per screen; the manager lookup is one call with `take=20`. Tests assert the calls.
- A01 Access control / API1 / API5 / API7: three UI layers on each screen; the API is the authority (verify after merge for `employee`).
- A02 Misconfiguration / API8: n/a, no config or header change.
- A03 Supply chain: n/a, no dependency change.
- A04 Cryptography: n/a.
- A05 Injection: not found; no HTML sink, no string-built URL (path params go through `apiInput`).
- A06 Insecure design / API6: the create form keeps one submit for all three groups (BR8).
- A07 Authentication / API2: the forced password change redirects to a fixed path; the API enforces BR23 (verify after merge).
- A08 Data integrity: no authority field in a request body.
- A09 Logging and alerting: no `console.*`; nothing logged.
- A10 Exceptional conditions: uncertain outcome handled (DS-M07); 404 uses the not-found page.
- API3 Object properties: request bodies come from the contract types; no extra keys.
- API4 Resource consumption: lists page at 25; lookups ask `take` at most 100.
- API9 Inventory: server functions map one to one to contract operations.
- API10 Third-party APIs: n/a.

## Findings

Findings: none open. Accepted low risks and open items (flow §7 disposition):

- **L1 (FS11, low, accepted):** the `search` param of `/employees` holds a name fragment or a number in the URL. `employee/ui.md` (FD04, FS11) decides it, "as the other lists do". Risk: a name shows in the browser history and in access logs. Accepted by design; revisit if the product owner wants POST search.
- **L2 (open item, verify after merge):** Go `RequirePerm` and the 409 on user access actions for employee accounts (BR13) belong to be T17.
- **L3 (act-as, low, accepted):** the password-change guard skips an act-as session (`actAsTargetId === null` in `auth.shell.ts`). The API still refuses with 403, and the `onPasswordChangeRequired` handler covers that answer.
- T50 known limits, all accepted low risk with no security effect except where noted:
  1. Lookups show the first page only (a long list hides options; no data leak).
  2. `addMonthsLastDay` clamps at month end (a business rule pinned by a test).
  3. Duplicate end-date refine in the assignment form and the contract panel (UX only; the API validates).
  4. No clear control for optional selects.
  5. Lookup search is client-side, not server-side.
  6. `employee/ui.md` needs an update for the outline Ubah Status (ARC, docs).
  7. The Karyawan badge in the User list is not a link.
  8. Hyphen vs underscore kind names in docs (ARC, docs).
  9. No `employee` BE module folder yet (parity warn; this is L2's cause).

Remediation: none needed.

## Verification

| Command | Exit | Last output |
| --- | --- | --- |
| `bun run --cwd apps/web test:ui` (T48) | 0 | `Tests 932 passed (932)` |
| `NODE_OPTIONS=--max-old-space-size=8192 bun run --cwd apps/web gate` (T48) | 0 | `Tests 1232 passed (1232)`, typecheck green |

Re-review: `bun run check:security -- --base 2d47231feb23ad9aff75a154db2543dea44c05b8 --head HEAD` after the evidence commit printed `EVIDENCE Evidence is missing backend-security-review` and `security-quality: FAIL (0 finding(s), 1 evidence error(s))`. The frontend scope has no error (the first run also named `Findings:`; fixed). The one error is the backend scope: this branch holds three BE migrations merged from the BE track (`apps/api/migrations/00006_employee.sql`, `00007_organization.sql`, `00008_settings_employee_scope.sql`). Their security evidence belongs to the BE track (`backend-security-review`). The FE worker does not review or claim it. The error clears when that evidence reaches this branch with the BE merge.

Status: PASS (frontend scope)

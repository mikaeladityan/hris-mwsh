# Security review: employee-import (fe)

Branch: `feature/employee-import-fe`. Plan: `docs/plans/2026-12-22-employee-import.md` (tasks T24 to T31, T46 to T48). Reviewed range: the `fe` commits of the branch up to T31 (`5d3dcf1`).
Reviewer: claude:sonnet (the worker that built the change; self-review). The CODE gate is a separate peer review by the agent reviewer (T33).

Scope: apps/web, packages/shared (form schemas)
Skill: frontend-security-review

The track adds the import wizard and batch pages, the credential download, the sensitive reveal, the account email dialog, the username forms, the login identifier, and a BFF lock for a flagged session. The Go routes of the `be` track exist on `feature/employee-import-be`; items about route keys are marked "verify after merge" for the whole-branch CODE review.

Entry points reviewed: 20 server functions of the `employee` and `import` files, 2 new ones in `me` and `user`, the auth functions (login, logout, shell) that the lock and the identifier touch, and 3 file routes (`employee-import`, `employee-import-template`, `employee-import-credentials`).

## Findings

No must-fix finding. No should-fix finding that stays open. Four items, each with its disposition.

1. **info, `apps/web/src/lib/session-call.server.ts`, `session.server.ts`, `auth-session.server.ts` (FS02, BR54 item 6)**: the BFF locks a session of a flagged account. The session now holds `mustChangePassword` (set at sign-in from the login reply). `callAsSession`, `callRawAsSession`, and `openActAs` answer 403 `PASSWORD_CHANGE_REQUIRED` and send no API request for any call off the allowlist (`PATCH /api/app/me/password`, `GET /api/app/me`, `GET /api/auth/me`). A successful password change clears the flag and rotates the session ID. Tests: `test/auth/restricted-session.test.ts` (9 cases). Disposition: built as designed. The API stays the authority (`RequireActive`).
2. **nit, `employeeSensitiveFn` is a `GET` server function with an audit side effect (FS07)**: the API writes one activity line per call. A cross-site `GET` to the function URL can add an audit line but cannot read the answer (the browser blocks the response, CSRF middleware allows `GET`). Disposition: accepted. The reveal must be a `GET` in the contract (`employeeGetSensitive`); changing it is a contract change. The values stay in a mutation state with `gcTime: 0`, never in a query cache, URL, or storage.
3. **nit, a flag set after sign-in is not seen by the BFF (BR54)**: an admin cannot set the flag on a live session today, and the API reads the flag from the database on each request. Disposition: accepted. The BFF is the second layer only. A session saved before the field shipped counts as unflagged; the API still refuses.
4. **nit, `UsernameForm` and the HR dialog trust the format check of the browser as UX only (FF05)**: the API checks again and answers 422. Disposition: accepted. Both forms map 409 and 422 to the field and every other answer to the error channel.

## Checklist coverage

### 1. Authorization (FS01)
- Import routes, batch pages, and the wizard use the guards, `<Can>`, and sidebar `perm:` that T24 to T29 added. T46 to T48: "Tampilkan Data Sensitif" and the NIK and address fields of the edit panel need `employee:sensitive:read` (the edit also needs `employee:manage`); "Isi Email" needs `employee:manage` and hides for the own employee; "Ubah Username" needs `user:update` and hides for the own row. All keys come from `PERMISSIONS`. Tests: `employee-sensitive.test.tsx`, `employee-r2.test.tsx`, `user-username.test.tsx`, `import/elements.test.tsx` (matrix).
- Route-side `RequirePerm` keys: verify after merge against `apps/api/internal/modules/employee/routes.go`, `me/routes.go`, and `user/routes.go`.
- No new super-admin logic.

### 2. Session, cookie, and tokens (FS02, FA07)
- No token reaches browser code. The new server functions return typed results only. The session cookie code is unchanged; only a `mustChangePassword` field joins the Redis record.
- The password change rotates the session ID when it clears the flag. Sign-in keeps its rotation.

### 3. BFF boundary and request middleware (FS07, FS08, FD03)
- Every new server function lists `requireSessionMiddleware`, takes input through `apiInput`, and calls `bffCall` with a contract path. `employeeSetAccountEmailFn`, `meSetUsernameFn`, and `userSetUsernameFn` use `POST`. CSRF wiring is unchanged (`start.wiring.test.ts` green in the run of `test/lib`).
- The three file routes check CSRF and the session, pass three response headers, and force `no-store` for the credential file (BR55).

### 4. Env and bundle (FS05)
- No `VITE_*` value added. No `process.env` in client code.

### 5. Rendering untrusted content (FS03)
- No `dangerouslySetInnerHTML`. Row issues show a column label and a fixed message, never a cell value (BR28). The new badge and the notices are static text.

### 6. Redirects (FS04)
- The login form keeps the same-origin check of `next` (test: an unsafe `next` falls back to `/`).

### 7. Errors (FS06)
- The login form shows one text for every 401 (BR43, AC89). No component prints `error.stack`. No `console.*` was added.

### 8. Client trust and integrity (FF05, FS09, FS10, FS11, FS12)
- No authority field goes to the API. The create form keeps one `idempotency_key` per attempt on the session command (T39); the optional email sends no key when empty.
- No NIK, address, email, username, or password in a URL, `localStorage`, `sessionStorage`, or query cache. The credential download sends the batch id only. The reveal values live in mutation state and in the edit form state of the open panel.
- The credential file is streamed by the file route with no copy (BR55); no password shows on the page, in a toast, or in the URL (`import-batch-detail.test.tsx`, AB32).

### 9. Uploads and downloads
- The CSV upload keeps the T26 route: hidden file input behind a `Button`, size and extension checks as UX only, the route checks size and CSRF.

### 10. Dependencies
- No package added.

## Coverage (owasp.md)

- Idempotency: the create form uses the session command with one key per attempt (FS10, FS12). The import approve sends the `content_hash` of the batch that the screen showed (AC74). Username, email, and reveal calls are not idempotent by contract; the API answers a repeat with 409.
- Race conditions: the reveal and the credential download are single-click actions with a pending state; a second approve answers 409 and the page reloads (AC74). No browser-side race protection is claimed.
- N+1: no API call per row or in a loop. Exact call assertions in the service tests (FQ07).
- OWASP Top 10:2025: A01 (broken access control) and A07 (identification) are covered by items 1 and 2 and the BFF lock; A03 (supply chain) n/a, no package added; A05 (misconfiguration) n/a. Not found for the rest.
- OWASP API Top 10:2023: API1 and API5 are decided by `RequirePerm` on the `be` track (verify after merge).

## Checked, no issue
- Authorization: guards, `<Can>`, sidebar, and keys match the plan for the new elements.
- Session: no token in the browser; the lock for a flagged session has a test per branch.
- Integrity: no authority fields; no personal data in URLs or storage.
- Rendering: no raw HTML; fixed messages only.

## Not run
- `bun run check:security`, `frontend-verify` gates, and the full `test:ui` suite (user decision 2026-12-23: CI is the evidence for this sprint). The test files of each task ran alone, with `tsc` and `check-conventions` green.

Findings: none must-fix, none should-fix, 3 nits accepted, 1 info.

Remediation: none needed.

Re-review: pending CI

Status: PASS

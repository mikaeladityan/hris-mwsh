# Security review: import-platform, fe track (T14, T15, T16, T23), self-review T17

Branch: `feature/csv-import-platform-fe`. Plan: `docs/plans/2026-12-23-csv-import-platform.md`. Reviewed range: `e8a31d0..HEAD`, `apps/web/src`.
Reviewer: claude:sonnet (the worker that built the track; self-review, flow §7). The CODE gate is a separate review.

Scope: apps/web (`apps/web/src/lib/import-file-route.server.ts`, `apps/web/src/lib/import-upload.ts`, `apps/web/src/lib/api.server.ts`, `apps/web/src/lib/session-call.server.ts`, `apps/web/src/features/me/file-route.server.ts`, `apps/web/src/components/import`)

Skill: frontend-security-review

Findings: 3 nits and 1 should-fix, all dispositioned below

Remediation: the should-fix (F1) is fixed in this commit; the nits are accepted with no change

Re-review: scan = CI (`bun run check:security` runs in CI; the sprint has no local gate). Local grep of the added production lines for `dangerouslySetInnerHTML`, `localStorage`, `sessionStorage`, `window.location`, `import.meta.env`, `process.env`, `eval(`, `new Function`: no hit.

Status: PASS

## Entry points reviewed: 3

The platform has no route and no permission key. It gives parts, and each module plan writes its own route file and guard. Items that need the module are marked "verify after merge".

1. **CSV upload route helper**: browser `uploadCsv` (`import-upload.ts`) → server route of a module (`app/api/files/<module>-import.ts`, module plan) → `handleCsvUpload` → `callAsSession` → API preview operation (module plan, `RequirePerm` with the module key).
2. **CSV template route helper**: `<a href download>` (`TemplateDownloadButton`) → server route of a module → `handleCsvDownload` → `callRawAsSession` → `createApiClient.callRaw` → API template operation (module plan).
3. **Wizard parts**: `ImportWizard`, `CsvUploadPanel`, `ImportProgress`, `ImportRowErrors`. They hold no server state and call no service. The module hook owns the mutations and the status query.

## Findings

1. **should-fix, fixed: `callRaw` and `callRawAsSession` had no direct test (FQ01, FQ07).** Only the route test reached them, through a mock. A regression in the credentials, the path check, or the failure mapping would not fail a test. Disposition: fixed. `api.server.test.ts` now has four `callRaw` tests (credentials and CSV `Accept`, body unread, `ApiClientError` for 4xx and non-JSON 5xx, the path check before any fetch). `session-call.server.test.ts` has four `callRawAsSession` tests (effective act-as token, a 401 ends the session, a 403 keeps it, an unknown error rethrows).
2. **nit, `import-file-route.server.ts` (FS07): `handleCsvDownload` runs no CSRF check.** A `GET` only reads (`isSafeMethod`), the session check still runs, and the global middleware treats `GET` the same way. The answer is the static CSV template of the module, which a cross-site page cannot read. Disposition: accepted. A module that serves a template with data must not use this helper.
3. **nit, `import-file-route.server.ts` (S06): the length check uses the declared `Content-Length`.** `request.formData()` reads the real body. The same design is in `handleFileUpload` (image routes). The API route keeps `middleware.BodyLimit` and `maxFileBytes` is checked again on the parsed file. Disposition: accepted, same as the existing file routes.
4. **nit, `import-file-route.server.ts`: `handleCsvDownload` streams the API body without a size cap.** The API is trusted (own backend, template of a few rows). Disposition: accepted.

## Checklist coverage

### 1. Authorization (FS01)
- No screen, route, or sidebar entry is added. The parts check no permission (`ui.md` → Permission matrix). The module route guard and `<Can>` come with each module plan. The API `RequirePerm` is the authority. Verify after merge: each module upload, template, execute, and status route uses the module import key (or the module write key).
- No inline super-admin logic.

### 2. Session, cookie, tokens (FS02, FA07)
- No token reaches browser code. `uploadCsv` sends the file and declared text fields to a same-origin route with `credentials: "same-origin"` and no `Authorization` header. The token is added in `callAsSession` and `callRawAsSession` on the server.
- `callRawAsSession` uses `settleFailure`: a 401 for the own token ends the session, a 401 for an act-as token ends only the act-as state, and a 403 `Account is not active` ends the session. A permission 403 keeps it (test).
- No cookie is set, no Web Storage is used, and no module-level state holds request data.

### 3. BFF boundary and request middleware (FS07, FS08, FD03)
- `handleCsvUpload` checks CSRF itself (`isCsrfAllowed`), the session, the declared length (411, 413), one `file`, the file size (413), and the `.csv` name or `text/csv` type (400) before one call to the API. Only the fields in `rule.fields` travel, each at most 2,048 bytes (counted in bytes), not repeated, and a string. Any other field gives 400 and no call (23 tests).
- `callRaw` goes through the same `send` as `call`: the path must be a key of the contract, the method must exist, the params are checked, and the URL must stay in the API origin (test). The API response headers do not reach the browser except `Content-Type` and `Content-Disposition`, copied into a new `Response` with `Cache-Control: private, no-store`.
- `rule.apiPath` is a value that the module sets at build time. No request value selects the API path. The browser cannot set the token kind, the client IP, or another call option.
- No `fetch` to the API outside `api.server.ts`. No generic proxy route.

### 4. Env and bundle (FS05)
- No `VITE_*` value and no `process.env` in the added code. `*.server.ts` files are imported only by server code and tests (`import-upload.ts` and the components import no `.server` file).

### 5. Rendering untrusted content (FS03)
- No `dangerouslySetInnerHTML`. Cell values of `sample_rows`, issue messages, and the file name render as React text. The issue message comes from the module map, and `{name}` placeholders are filled with `params` values as text. No value is used as `href` or `src`. The template link uses a `href` from module code, not from user data.

### 6. Redirects (FS04)
- No redirect and no `navigate` with a user value. `onBack` is a module callback.

### 7. Errors (FS06)
- No `error.stack`. `uploadCsv` maps a non-JSON answer to a fixed Indonesian message. The wizard shows `uploadError` and `executeError` strings that the module maps. No `console.*` call is added.

### 8. Client trust and integrity (FF05, FS10)
- The client file check (`csvFileProblem`) is UX only, and the BFF and the API check again.
- No owner, role, or total goes to the API. `import_id` is the only id, and the API scopes it to the owner (404 for another account, BR10).
- Idempotency: the execute contract has no `idempotency_key`. The API makes the job unique by `import_id` (BR11). In the browser, "Jalankan Impor" is disabled while `isExecuting`, and the confirm dialog disables both buttons while pending. That is UX only. The server guard is the unique job. Verify after merge in the module hook: one execute call per confirm.
- The URL holds no personal data. The confirm dialog is the only path to `onExecute`, and 0 valid rows disable it (AC19, AC23).

### 9. Uploads and downloads
- The file input is hidden and opened by a `Button` (DS-N03). The upload goes through one server route per module. The file name is never used as a path or a key in the browser. The CSV formula guard is in the API reader (`FORMULA_CHARACTER`); the browser builds no CSV.

### 10. Dependencies
- No package added.

### Coverage (owasp.md)
- Idempotency: found: execute is unique by `import_id` on the server (BR11); the browser disables the action while pending. Verify after merge: the module hook sends one execute per confirm.
- Race conditions: not found: the web parts hold no server state; a double confirm is stopped by the pending state and by the server unique job.
- N+1: not found: no API call per row or in a loop; the parts call no service.
- A01 Access control / API1 / API5 / API7: verify after merge: module routes carry the module key; the platform adds no route.
- A02 Misconfiguration / API8: not found: no env, no header change except the `Response` headers of the template route (`Cache-Control: private, no-store`).
- A03 Supply chain: n/a: no package added.
- A04 Cryptography: n/a.
- A05 Injection: not found: no HTML sink, no SQL, no shell; API path from code only.
- A06 Insecure design / API6: found: the review step is a separate action behind a confirm dialog and cannot be skipped by a prop (AC23).
- A07 Authentication / API2: found: the session check runs before any API call; a missing session answers 401 with no call (test).
- A08 Data integrity: found: the field allowlist and one-file rule stop extra data from reaching the API.
- A09 Logging and alerting: not found: no log call added, no token or file content printed.
- A10 Exceptional conditions: found: refusals and API failures are values with a status and a fixed message; an unknown error rethrows.
- API3 Object properties: found: only `file` and the declared fields are forwarded.
- API4 Resource consumption: found: 411, 413 by length, 413 by file size, 400 for a long field; the API keeps its own body limit and row cap.
- API9 Inventory: n/a: no route is added.
- API10 Third-party APIs: n/a.

### Checked, no issue
- Authorization: no UI layer is needed in the platform; keys come with each module.
- Session: no token in the browser; no cookie code changed.
- Integrity: no authority field in a request; one execute per confirm by UI and by the server.
- Rendering: no raw HTML; no URL built from user data.

## Tests run (each file alone, exit 0)

Logic: `import-file-route` 23, `import-upload` 5, `import-status-poll` 10, `import-step` 17, `api.server` 26, `session-call.server` 19, `me/file-route.server` 14. UI: `template-download-button` 3, `csv-upload-panel` 11, `csv-rules-alert` 2, `import-row-errors` 12, `import-progress` 13, `import-wizard` 21. `tsc --noEmit` exit 0.

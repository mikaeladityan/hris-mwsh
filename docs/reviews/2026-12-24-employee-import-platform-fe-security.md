# Security review: employee import adopts the CSV import platform (fe)

Branch: `refactor/employee-import-platform`. Plan: `docs/plans/2026-12-24-employee-import-platform.md` (T13 to T16). Reviewed range: `cfcd6303..HEAD` for `apps/web/src` (commits `76e5901c` T13, `38e41658` T14, `c1538ed0` T15, `e6272253` T16).
Reviewer: claude:claude-sonnet-5-5 (the worker that built the track; self-review, ledger row `self-review FE`). The CODE gate is a separate review by another model family.

Scope: apps/web/src/features/employee/import, apps/web/src/app/api/files, apps/web/src/components/import, apps/web/src/lib/contract-types.ts (read-only: apps/web/src/lib/import-file-route.server.ts, apps/web/src/lib/import-upload.ts)
Skill: frontend-security-review
Findings: no must-fix and no should-fix finding; 3 observations (O1 to O3), none a security defect, each with a proposed handling for the orchestrator
Remediation: none needed for a security defect. O1 to O3 change no code in this launch.
Re-review: first review of the track. The scan `bun run check:security -- --base cfcd6303 --head HEAD` runs after the commit of this file; its output is in the worker report. The worker did not fetch from the network.
Status: PASS

Entry points reviewed: 4.

- Upload: `CsvUploadPanel` → `useFormImportUpload` → `import.service.upload` → `uploadCsv` → BFF route `POST /api/files/employee-import` → `handleCsvUpload` → `POST /api/app/employee/import/batches` (`employee:import`, `RequirePerm` in the API).
- Template: `TemplateDownloadButton` link → BFF route `GET /api/files/employee-import-template` → `handleCsvDownload` → `GET /api/app/employee/import/template` (`employee:import`).
- Credentials (unchanged route): `useActionImportDownload.credentials` → `POST /api/files/employee-import-credentials` → `POST …/credentials` (`employee:import`).
- Row list: `ImportRowsTable` → `useImportRows` → server function → `GET …/batches/{id}/rows` (`employee:import` or `employee:import-approve`).

## What changed

- The two employee file routes are thin wires of the shared `handleCsvUpload` and `handleCsvDownload` with one rule each (`EMPLOYEE_IMPORT_UPLOAD_RULE`, `EMPLOYEE_IMPORT_DOWNLOAD_RULE`). The employee route code that checked the body no longer exists.
- Step 1 renders the shared `CsvUploadPanel`. The template is a plain link. The Talenta fields are in the `uploadExtra` slot.
- The row table shows "Baris N". `importIssueText` guards an unknown `code` and a `null` or unknown `column`.
- No new server function, no new route file, no new permission key, no new dependency, no `VITE_*` value.

## Checklist result

### 1. Authorization (FS01)
No new screen. The three UI layers of `/employee/import`, `/employee/import/batches`, and `/employee/import/batches/$id` are unchanged: `requirePermission` in `beforeLoad` with `PERMISSIONS.employee.import` (and `importApprove` on the batch pages). Step 1 still hides the panel and the template link without `employee:import` (test "AC52 UI"). Every key comes from `PERMISSIONS`. The API is the authority: `RequirePerm` on both routes (verified in the `be` evidence file, same branch). No inline super-admin logic.
Section result: PASS, no finding.

### 2. Session, cookie, and tokens (FS02, FA07)
No token reaches the browser code. The step reads the first line of the chosen file with `FileReader` in the browser only; the content goes nowhere through that call. The two file routes call `resolveOrRefuse` first (session), then the API through `callAsSession` or `callRawAsSession`. No cookie code changed. No module-level state added.
Section result: PASS, no finding.

### 3. BFF boundary and request middleware (FS07, FS08, FD03)
- Upload: `handleCsvUpload` checks CSRF, the session, 411 without `Content-Length`, 413 over the body limit, 413 over the file limit, an undeclared, repeated, or file-valued field, a value over 2,048 bytes, no file or two files, and a non-CSV file, before it calls the API (BR66, AC147; tests in `import-file-route.server.test.ts`). The declared fields are `company_code` and `work_arrangement` only. A `role` field answers 400 and calls no API.
- Template: a `GET` that only reads. CSRF does not apply to a safe method. The session check runs first. Only `Content-Type`, `Content-Disposition`, and `Cache-Control: private, no-store` pass from the API answer. No other API header reaches the browser.
- No `fetch` to the Go API from a route: both routes use `callAsSession` or `callRawAsSession` with a fixed contract path (`rule.apiPath`). No proxy route forwards a path from the request.
- `import.service.ts` calls only same-origin `/api/files/...` paths from constants.
Section result: PASS, no finding. See O1 for the template link.

### 4. Env and bundle (FS05)
No `import.meta.env`, no `process.env`, and no `*.server.ts` import in client code in the changed files (grep over `features/employee/import`: no hit).
Section result: PASS, no finding.

### 5. Rendering untrusted content (FS03)
React text nodes render the file name, the issue text, the error message, and the row values. There is no `dangerouslySetInnerHTML`, no `eval`, and no new `href` from user data (the template `href` is a constant). A row issue shows a fixed message from the code map and never a cell value (BR28); an unknown code gets a fixed fallback text. A server error message that is not a mapped code still shows as a text node.
Section result: PASS, no finding.

### 6. Redirects (FS04)
No redirect or `navigate` with a user value is added. The wizard puts the batch id from the API answer in the URL through the existing route search.
Section result: PASS, no finding.

### 7. Errors (FS06)
`importErrorMessage` maps the four file codes (guarded with `Object.hasOwn`, so a code such as `constructor` does not hit the prototype), the parameter code, and 429 to fixed Indonesian text. Other errors show `ApiClientError.message` (API text). No stack and no `console.*` call is added.
Section result: PASS, no finding.

### 8. Client trust and integrity (FF05, FS09 to FS12)
- Form validation is UX only. The panel check (`csvFileProblem`) and the Talenta hint (`isTalentaHeaderLine`) only decide what the screen shows. The API repeats every check (BR61, BR45). A wrong hint is corrected by the 400 `IMPORT_PARAMETERS_REQUIRED` path, which shows the two fields.
- The request holds the file and, for a Talenta file only, `company_code` and `work_arrangement`. No owner, role, or total goes as an authority.
- The upload mutation has no `idempotency_key` in its contract request; a double submit stages two batches that the API limits and the user can cancel (BR24). The panel disables the button while the mutation is pending.
- The URL holds the batch id only. No name or email is in a URL.
Section result: PASS, no finding.

### 9. Uploads and downloads
The file input is hidden and opened by a shadcn `Button` (DS-N03). The upload goes through `uploadCsv` to one route under `apps/web/src/app/api/files/`, and the route checks CSRF, session, body size, file size, and file type before the API call. The client file name is sent only as the multipart file name; the browser never uses it as a path. The CSV template comes from the API, not from `exportToCSV`.
Section result: PASS, no finding.

### 10. Dependencies
No package added or changed. `bun run check:audit` is not required.
Section result: PASS, no finding.

## Observations

1. **O1, template link on an error answer (FS08, UX)**: `TemplateDownloadButton` is `<a href download>`. When the session has expired or the API refuses, the route answers a JSON `BffResult` with the status, and the browser may save that body as the template file or show an empty download. No data leaks (the answer holds an error code and a fixed message). The old employee button used `fetch` and showed an error toast. Proposed handling: the owner of `components/import/template-download-button.tsx` (platform, T13 scope excluded it) decides whether a pre-check is worth it; the `ui.md` row names a link (AC142), so the worker keeps it.
2. **O2, no idempotency key on the upload (FS10)**: the contract request of the upload has no `idempotency_key`. Two quick clicks cannot start two requests while `pending` is true, but a retry after a lost answer can stage a second batch. The API limits staged batches and the owner can cancel a batch (BR24). Proposed handling: none for this job; an ARC decision if a duplicate batch becomes a problem.
3. **O3, the label "Mode Kerja" and the doc "Pola kerja" (wording, L230)**: the Talenta select label is "Mode Kerja" (today's text); the `ui.md` Elements row says "Pola kerja", and the reason text `IMPORT_TALENTA_PARAMS_REASON` says "mode kerja". The worker did not change the plan or the doc. Not a security finding. Proposed handling: SA aligns the doc wording, or a later task renames the label.

## Coverage (owasp.md)
- Idempotency: not found: checked the upload request (no `idempotency_key` in the contract) and the template GET (read only); see O2.
- Race conditions: not found: checked a stale first-line read (a newer file choice makes the older answer ignored by a token in `import-step-upload.tsx`), and the double click (button disabled while pending).
- N+1: not found: checked the row table (one `useImportRows` call per page, no call per row) and the step (one config call).
- A01 Access control / API1 / API5 / API7: not found: checked route guards, the hidden panel without `employee:import`, and the API `RequirePerm` of both routes (be evidence).
- A02 Misconfiguration / API8: not found: checked the download headers (`private, no-store`, no API header copied) and the absence of a new `VITE_*` value.
- A03 Supply chain: n/a: no dependency change.
- A04 Cryptography: n/a: no crypto in the changed files.
- A05 Injection: not found: checked the text-node rendering, the formula check owned by the API (BR63), and the absence of `dangerouslySetInnerHTML`.
- A06 Insecure design / API6: not found: checked that the Talenta hint is UX only and the API decides (BR45).
- A07 Authentication / API2: not found: checked that both routes resolve the session before the API call.
- A08 Data integrity: not found: checked the BFF refusal of undeclared, repeated, and file-valued fields (BR66, AC147).
- A09 Logging and alerting: n/a: no log call added in the web code.
- A10 Exceptional conditions: not found: checked the 413, 411, 400, and 429 paths and the unknown-code fallback texts.
- API3 Object properties: not found: checked that only the declared fields go to the API and that the row view holds the masked NIK only (BR44).
- API4 Resource consumption: not found: checked the body limit (5 MiB + 64 KiB), the file limit (5 MiB), and the 2,048-byte field limit in the BFF.
- API9 Inventory: not found: checked that the route files and the contract paths match (`bun run check:parity` exit 0).
- API10 Third-party APIs: n/a: no third-party call.

## Checked, no issue
- Authorization: guards on 3 screens; keys match the Go `RequirePerm`.
- Session: no token in the browser; no cookie change; both routes check the session first.
- Integrity: no authority field in the request; the BFF refuses unknown fields.
- Rendering: no `dangerouslySetInnerHTML`; fixed issue texts; guarded code and column lookups.

## Verification run in this launch
- `bun run --cwd apps/web typecheck`: exit 0.
- `bun run --cwd apps/web test:logic src/test/employee/import`: exit 0.
- `bun run --cwd apps/web test:ui src/test/employee/import src/test/components/import`: exit 0.

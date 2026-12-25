# Security review: time off, track fe (T74)

Branch: `feature/time-off-fe`. Plan: `docs/plans/2026-12-24-time-off.md` (T74). Reviewed diff: `git diff $(git merge-base HEAD feature/time-off)..HEAD`, merges left out (158 source files under `apps/web/src`, tests and `routeTree.gen.ts` excluded).
Reviewer: claude:claude-sonnet-5-5 (the worker that built the change; self-review). The CODE gate is a separate review by another model family.

Scope: (apps/web) src/features/{leave,overtime,permohonan}, src/features/settings/workflow, src/features/schedule (roster cells), src/features/attendance (status chip, correction panel), src/features/me/file-upload.ts, src/app/(application)/{cuti,lembur,permohonan,master-data/jenis-cuti}, src/app/(employee)/me/permohonan, src/app/api/files/leave-adjustment-import*.ts, src/app/api/permohonan/, src/components/employee-shell, src/components/layout/sidebar.config.ts, src/lib (list helpers, opaque-key, contract-types)
Skill: frontend-security-review
Findings: no high and no medium finding. 2 low findings, both accepted: L1 `apps/web/src/features/permohonan/use.permohonan.ts:186` (FS04) assigns the signed attachment URL to `window.location` or to the opened window without a scheme check; the URL comes from the API answer and never from user input. L2 `apps/web/src/features/permohonan/permohonan.functions.ts:45` and `:77` (FS08) the two attachment URL reads use `method: "GET"` although the API issues a short-lived signed URL; the call changes no state, so GET stays.
Remediation: none needed. L1: the URL is the answer of the BFF and its host is the storage host that the API signs; a user cannot choose it. A scheme check is a hardening for the next change of that hook. L2: the read has no side effect on data (BR13).
Re-review: security-quality: PASS (728 changed files, 2 security scope(s))
Status: PASS

## Entry points reviewed

| Surface | Chain | Result |
|---|---|---|
| Leave (17 server functions) | component, `useForm*` or `useAction*`, `leave.service.ts`, `leave.functions.ts`, API route with `RequirePerm` (`leave:*`, `master-data:manage`) | pass |
| Overtime (16 server functions) | the same chain, API keys `overtime:*` | pass |
| Permohonan (20 server functions) | the same chain, own routes with no key (N12 pairs), HR and queue routes with keys | pass |
| Upload routes `app/api/permohonan/me/requests.ts`, `app/api/permohonan/requests.ts`, `app/api/files/leave-adjustment-import.ts` and its template | `handlePermohonanCreateUpload`, `handlePermohonanOnBehalfUpload`, `handleCsvUpload` | pass (point 9) |
| Routes with a guard | `beforeLoad` with `requirePermission` and `PERMISSIONS.*` keys, also the queue (any of four approval keys) | pass |
| Employee shell | bottom nav (five items), back link, permohonan tabs | pass |

## Checklist (frontend-security-review)

1. **Authorization (FS01).** Every new backoffice route calls `requirePermission(context.store, PERMISSIONS.<module>.<key>)` in `beforeLoad`; no raw permission string was found (`requirePermission(` without `PERMISSIONS` has zero hits). Write controls sit in `<Can>`, and the sidebar entries carry `perm:`. The employee routes under `(employee)/me/permohonan` are the self-service exception: the API reads the employee from the token. The UI layers are UX only; the API `RequirePerm` and the own-row scope are the authority (be-wire evidence, point 1, `TestGuards`). Result: pass.
2. **Session and tokens (FS02, FA07).** The diff adds no cookie, no atom with a token, and no Web Storage write (`localStorage` and `sessionStorage` have zero hits). The mutation cache keeps no signed URL: the hook keeps the opened window in a map and passes a call number as the variable (`tofe-r2-r2-s22-F1`, `tofe-r3-r3-s1-F1`). Result: pass.
3. **BFF boundary (FS07, FS08, FD03).** All 53 server functions of the three features list `requireSessionMiddleware`. Each state-changing function uses `method: "POST"`; the GET functions only read (list, detail, lookup, form options, attachment URL, import status). No function calls `fetch`: they use the service and `bffCall`. The only `fetch` is `features/me/file-upload.ts`, which posts a `FormData` to the same-origin server route with `credentials: "same-origin"`. `start.ts` and `csp.ts` are not changed. Result: pass, with finding L2.
4. **Env and bundle (FS05).** `import.meta.env` and `process.env` have zero hits in the diff. No `VITE_*` value is added. Result: pass.
5. **Rendering (FS03).** `dangerouslySetInnerHTML`, `innerHTML`, `eval`, and `new Function` have zero hits. No print builder is added. `target="_blank"` has zero hits. Names, notes, and reasons of other users render as React text. Result: pass.
6. **Redirects (FS04).** No `next` parameter is read in this diff. Navigation uses typed route paths. The one `window.location.assign` takes the signed URL of the API answer (finding L1). Result: pass.
7. **Errors (FS06).** Components show `ApiClientError.message` or a fixed Indonesian text. No `error.stack`, no `console.*` of a body. Result: pass.
8. **Client trust and integrity (FF05, FS09 to FS12).** No form sends an owner, role, status, or total as an authority: the own create sends the type, dates, and note, and the API reads the employee from the token. The HR on-behalf create sends the employee id, which the API checks against the company access list (be-permohonan evidence). Every mutation with `idempotency_key` takes one per dialog open and keeps it while the outcome is uncertain (`opaque-key.ts`, `ResendNotice`, the create form's single attempt slot); the form stays read-only until `Kirim Ulang`. Search params hold ids, status, page, and dates only; no name, phone, or e-mail is in a URL (FS11). Destructive actions (cancel, decline, deactivate) use `ConfirmDialog` or a decision dialog with a reason (FF08). Result: pass.
9. **Uploads (file-upload).** The two permohonan routes check CSRF (`isCsrfAllowed`), the session, the declared length (411 for none, 413 above 15 MiB plus the envelope), and the parts (only `payload` and up to three `files`; a repeated or file `payload` is refused; payload at most 16 KiB; file type JPEG, PNG, or PDF; 5 MiB each) before one API call. The API checks the magic bytes and the rules again. The leave import route reuses `handleCsvUpload` with `LEAVE_IMPORT_UPLOAD_RULE`. The file name of the client is never used as a path. Result: pass.
10. **Dependencies.** `package.json` and `bun.lock` are not changed by the fe track. Result: pass (`bun run check:audit` not needed).

## OWASP coverage (frontend)

- Broken access control: points 1 and 9; the browser holds no authority.
- Injection and XSS: point 5.
- Cryptographic failures and tokens: point 2.
- Insecure design (double submit, lost answer): point 8, FS10 and FS12.
- Security misconfiguration: points 3 and 4 (no change to CSP, CSRF, cookie, or env).
- SSRF and open redirect: point 6; the server routes forward only to fixed API paths (`PERMOHONAN_UPLOAD_RULES.apiPath`).
- Race conditions: point 8.
- N+1: no API call per row. The list screens call one list function per page, and the detail screens call one read.

# Frontend security review — calendar and privacy-notice (fe track)

Scope: `apps/web/src/features/calendar`, `apps/web/src/features/privacy-notice`, `apps/web/src/app/(application)/calendar`, `apps/web/src/app/(application)/privacy-notice`, `apps/web/src/app/api/calendar`, `apps/web/src/components/layout/sidebar.config.ts`, `apps/web/src/lib/api.server.ts` (the `textBody` option)
Skill: frontend-security-review
Findings: none open. Two items stay "verify after merge" (no finding):
1. `apps/web/src/features/privacy-notice/components/notice-list.tsx:114` (FS01). The tab "Menunggu Saya" is hidden by the review keys. That is UX only. Verify after the `be` merge that `GET /api/app/privacy-notice/versions?scope=waiting_me` answers an empty list, not another account's rows, for an account without a review key.
2. The keys of the guards (`calendar:read`, `calendar:manage`, `privacy-notice:read`, `privacy-notice:manage`, and the three review keys) match the plan and `docs/modules/*/ui.md`. Verify after the merge that each Go route calls `RequirePerm` with the same key.
Remediation: none needed.
Re-review: CI only (user decision, temporary). The author ran no scan. `bun run check:security` runs in CI on the final commit. Nothing was run locally.
Status: PASS

## Entry points reviewed: 27 server functions and 1 server route

Chain: component → `useForm*` / `useAction*` hook → `*.service.ts` → `*.functions.ts` → Go route (path of the contract, key in `ui.md`).

- Calendar: 17 server functions in `calendar.functions.ts`. Reads use `GET`, writes use `POST`. Keys: `calendar:read` for reads, `calendar:manage` for create, update, link a location, submit a change, cancel, start a sync run. `calendar:approve` for approve and reject.
- Privacy notice: 10 server functions in `privacy-notice.functions.ts`. Keys: `privacy-notice:read`, `privacy-notice:manage`, the three review keys; the two `me` functions need an active account only (S01 exception, employee page is T40).
- Server route `POST /api/calendar/source-csv` (`source-csv-route.server.ts`): CSRF, session, `text/csv` only (415), declared length (411, 413), real body length (413), then `callAsSession` to `/api/app/calendar/source/csv`.

## Checked, no issue

- **Authorization (FS01).** Each screen has the three UI layers. Route guards: `requirePermission(context.store, PERMISSIONS.…)` on 9 routes; `src/test/calendar/route-guards.test.ts` and `src/test/privacy-notice/route-guards.test.ts` pin each key. Write controls sit in `<Can>` (calendar list, detail, source page, change detail; privacy list; the draft form opens only with `privacy-notice:manage`). The sidebar items have `perm:` with the same read keys (`src/test/layout/sidebar.calendar-privacy.test.ts`). All keys come from `PERMISSIONS`; no raw string. No inline super-admin logic.
- **Session and tokens (FS02, FA07).** No code in these folders touches a token, a cookie, `localStorage`, or `sessionStorage` (grep of the scope: no hit). No module-level user state.
- **BFF boundary (FS07, FS08, FD03).** Every server function lists `requireSessionMiddleware` (17 and 10 uses). Every write is `POST`. Every path is in `lib/api-paths.ts` (calendar, privacy-notice, `me/privacy-notice`). Inputs go through `apiInput` or a form schema. The `textBody` option of `createApiClient` sends `Content-Type: text/csv` only; the path allowlist, the 401 handling, and the BFF headers stay. The CSV route builds its own `Response` and no API header reaches the browser.
- **Env and bundle (FS05).** No `import.meta.env` and no `process.env` in the scope.
- **Untrusted content (FS03).** The notice body and the day names render as plain text (`whitespace-pre-wrap`). No `dangerouslySetInnerHTML`. The test "P-AC31" proves that markup stays text. No print builder in the scope.
- **Redirects (FS04).** The scope has no `next` value. `navigate` targets are fixed routes or ids from the API result.
- **Errors (FS06).** No `error.stack`, no `console.*`. A refused action shows the text of its code or the API message, else a generic Indonesian text.
- **Client trust and integrity (FF05, FS10, FS11, FS12).** Writes with `idempotency_key` (calendar change submit, privacy-notice submit) use `useSessionCommand` and `useCommandAttemptSlot`: one key per attempt, the key and the payload stay while the outcome is uncertain, the form is read-only with "Kirim Ulang". No owner, status, role, or total goes to the API as an authority. The employee page and its `compliant` flag are T40 (the employee shell is not merged): the FE only reads `compliant` and sends nothing based on it. URLs hold ids, scope, status, company id, paging, and the title search text only. Deletes and decisions use `ConfirmDialog`.
- **Uploads (section 9).** The CSV goes as text to one server route, not through a server function. The route checks CSRF, session, media type, and size twice. The browser also refuses a file over 64 KB and an empty file before any request.
- **Dependencies.** No package added.

### Coverage (owasp.md)

- Idempotency: found: change submit and notice submit send one `idempotency_key` per attempt (FS10, FS12); approve, reject, cancel, and delete have no key in the contract and the Go API owns their replay safety. A disabled button is not the only guard.
- Race conditions: n/a for the browser; two decisions on one step end in 409 `STEP_NOT_CURRENT` or `CHANGE_EXPIRED`, shown as an Alert in the dialog.
- N+1: not found: checked every list hook; one API call per list or detail, no call per row, no call in a loop (FD06).
- A01 Access control / API1 / API5 / API7: three UI layers per screen; the API stays the boundary; two items verify after merge (see Findings).
- A02 Misconfiguration / API8: no change to `start.ts`, CSP, or env; the new route is under `/api/calendar/` and inherits the request middleware (CSRF, security headers).
- A03 Supply chain: n/a, no dependency change.
- A04 Cryptography: n/a, no secret or hash in the FE scope.
- A05 Injection: no raw HTML, no string-built URL from user data, no `eval`.
- A06 Insecure design / API6: the tab hiding and `Hapus Draf` hiding are UX; the API refuses the action (409 `ALREADY_SUBMITTED`, 403 for the author).
- A07 Authentication / API2: no change to the session code; the CSV route uses `resolveContext` and `callAsSession`, so a missing session answers 401.
- A08 Data integrity: the CSV size is checked twice; the notice body limit (20,000) is a form rule and the API validates it again.
- A09 Logging and alerting: no logging added in the FE scope.
- A10 Exceptional conditions: an unreadable answer shows a generic text; a lost answer shows the uncertain state; a 413 shows the size text.
- API3 Object properties: the FE sends only the request fields of the contract (converters typed to the DTO).
- API4 Resource consumption: CSV 64 KiB; list pages 20 and 25; the year table loads one year.
- API9 Inventory: the new paths are in `api-paths.ts`; no path outside the contract.
- API10 Third-party APIs: n/a.

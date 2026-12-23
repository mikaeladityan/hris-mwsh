# Security review: attendance, fe track (T22 to T30), self-review T31

Branch: `feature/attendance-fe`. Plan: `docs/plans/2026-12-23-attendance.md`. Reviewed range: `98da0689..HEAD` (the contract lock to the T30 commit and its fixes), `apps/web/src`.
Reviewer: claude:sonnet (the worker that built the track; self-review, flow §7). The CODE gate is a separate review by another model family.

Scope: apps/web (`apps/web/src/features/attendance`, `apps/web/src/app/(application)/attendance`, `apps/web/src/app/(employee)/me/attendance`, `apps/web/src/app/api/attendance`, `apps/web/src/lib/clear-origin-caches.ts`, `apps/web/src/features/auth/use.auth.ts`, `apps/web/src/components/layout/sidebar-nav.tsx`, `apps/web/src/components/layout/sidebar.config.ts`, `apps/web/src/components/employee-shell/bottom-nav.tsx`, `apps/web/src/features/rbac/permission/permission-scopes.ts`)

Skill: frontend-security-review

Findings: 1 must-fix and 1 should-fix, both fixed with a failing test first; 5 items accepted or marked "verify after merge" (listed below)

Remediation: F1 (a cancel key shared by two exceptions, FS10) and F2 (the export route passed the API headers to the browser, FS07) are fixed in the T31 commit. F3 to F7 are accepted or are items for the whole-branch review.

Re-review: after the fixes, `bun run --cwd apps/web test:logic src/test/attendance` and `test:ui src/test/attendance` are green (output in `/tmp/next/att-fe/`), `typecheck`, `check:conventions`, and `check:arch` exit 0. A mutation proof of the CSRF tests of the punch route: with the check changed to a never-refusing branch, `punch-route.server.test.ts` fails 2 tests (cross-site, wrong Origin); with the code restored, 21 pass. `bun run check:security -- --base <merge-base> --head HEAD` is run on the committed refs (see the Scan section).

Status: PASS

## Entry points reviewed: 13

Each line: route or component → hook → service → server function or BFF route → Go route and permission key. The Go routes of the `be` track are not in this branch, so each "Go route" item is **verify after merge** against `packages/contract/openapi/paths/attendance.yaml`.

1. `/me/attendance` (Today) → `useAttendanceToday` → `attendance.service.today` → `attendanceTodayFn` (own token) → `GET /me/today`, no key (S01 exception).
2. Punch flow → `usePunchFlow` → `postPunch` → BFF route `POST /api/attendance/clock-in` and `/clock-out` → `handlePunchUpload` → `callAsSession` (own token) → `POST /me/clock-in`, `/me/clock-out`, no key.
3. Challenge and breaks → `useActionAttendanceChallenge`, `useActionAttendanceBreak` → `attendanceChallengeFn`, `attendanceBreakStartFn`, `attendanceBreakEndFn` (own token) → `POST /me/challenges`, `/me/breaks/start`, `/me/breaks/end`.
4. `/me/attendance/history` and the day Sheet → `useMyAttendanceHistory`, `useMyPunchEvidence` → `attendanceMyHistoryFn`, `attendanceMyEvidenceFn` (own token) → `GET /me/history`, `GET /me/punches/{id}/evidence`.
5. `/attendance/records` → `useAttendanceRecords` → `attendanceRecordListFn` → `GET /records`, `attendance:read`.
6. `/attendance/records/$id` and the three actions → `useAttendanceRecord`, `useAttendanceRecordEvidence`, `useFormAttendanceCorrection`, `useFormAttendanceAbsence` → `GET /records/{id}`, `GET /records/{id}/evidence` (`attendance:evidence:read`), `POST /records/{id}/corrections` and `POST /absences` (`attendance:correct`).
7. `/attendance/anomalies` and the sidebar count → `useAttendanceAnomalies`, `useAttendanceAnomalyCount` → `GET /anomalies`, `attendance:read`.
8. `/attendance/geofences`, `$locationId`, `versions/new` → `useAttendanceGeofences`, `useAttendanceGeofenceLocation`, `useFormGeofenceVersion`, `useActionGeofenceVersionCancel` → `GET /geofences`, `GET /geofences/{locationId}`, `POST .../versions`, `POST .../versions/{versionId}/cancel`, `attendance:geofence:manage`.
9. `/attendance/geofence-exceptions` → `useAttendanceGeofenceExceptions`, `useFormGeofenceException`, `useActionGeofenceExceptionCancel` → `GET`, `POST /geofence-exceptions`, `POST /geofence-exceptions/{id}/cancel`, `attendance:geofence:manage`.
10. `/attendance/export` CSV → `downloadAttendanceCsv` → BFF route `GET /api/attendance/export` → `handleAttendanceExport` → `callRawAsSession` → `GET /export`, `attendance:export`.
11. `/attendance/export` print → `useActionAttendanceExport.printPdf` → `attendanceExportPrintFn` → `GET /export/print`, `attendance:export`.
12. `/attendance/reports/corrections` → `useAttendanceCorrectionReport` → `GET /reports/corrections`, `attendance:audit:read`.
13. Logout → `useActionAuth.logout` → `clearOriginCaches` (Cache Storage of the origin).

## Findings

1. **must-fix, fixed: `exception-cancel-dialog.tsx` kept one idempotency key for the whole life of the page (FS10).** The dialog stays mounted, and `useState(() => crypto.randomUUID())` ran once. Cancelling exception A and then exception B sent the same key with another path and another body. Risk: the API answers 409 `IDEMPOTENCY_CONFLICT` for B, or a replay of the result of A, so the second cancel never happens or looks done. Fix: `useMemo(..., [exceptionId])` gives one key for each exception and keeps it across a retry of the same exception. Failing test first: `geofence-screens.test.tsx` → "sends a new key for each exception and keeps the key of one exception across a retry (FS10)" failed with `expected 'e977f9dc…' not to be 'e977f9dc…'`, then passed. The version cancel (`geofence-detail.tsx`) already made a new key at each open.

2. **should-fix, fixed: `export-route.server.ts` passed the `Content-Type` and `Content-Disposition` of the API to the browser (FS07, "no API response header reaches the browser").** A changed or wrong API answer could send `text/html` or an `inline` disposition of a file name with a path, so the browser would render a page of the origin. Fix: the type is always `text/csv; charset=utf-8` with `X-Content-Type-Options: nosniff`, and the disposition passes only as `attachment; filename="[A-Za-z0-9._-]{1,100}.csv"`, else a default. Failing tests first (4 failed), then green: `export-route.server.test.ts` (it.each of four dispositions and the type test).

3. **accepted, nit — `device-id.ts` (FS02): the device id is in `localStorage`.** It is the one value that BR38 asks the browser to keep. It is a random id, not a token, the server stores only its hash, and the arch test `attendance-storage.arch.test.ts` proves that no other attendance file writes Web Storage. A script on the page could read it, but a device id alone grants nothing; the other layers (challenge, session, CSP) stay.

4. **accepted, nit — `export-route.server.ts` (FS07): the GET route refuses a cross-site request itself.** The global middleware lets a safe method pass. A pull writes an activity line, so `isSameOriginRead` demands `Sec-Fetch-Site: same-origin` or the exact `Origin`. Tested (403 cross-site, 403 wrong Origin, pass with the exact Origin).

5. **verify after merge — the route side of every call (S01, S05, T1).** The own-row scope of `/me/*`, `forbid-act-as` on the seven writing routes (contract `e09f0733`), `RequirePerm` keys of each HR route, the 404 of another owner's evidence, and the 2,000 row cap are API checks. The web side is proven: every `/me/` server function and the punch route use the **own** token (`attendance.functions.test.ts`, `punch-route.server.test.ts`), so an acting admin never punches for the target, and a 403 `ACT_AS_BLOCKED` shows the generic refusal with no resend (`use.attendance-punch-flow.test.tsx`, `use.attendance-commands.test.tsx`).

6. **accepted — the history and the HR rows carry no time zone (display only).** Times of `/me/history` and the record list show in WIB, the zone of the default deployment. This is a display gap, not a trust gap: the instants are server values. A contract follow-up can add `time_zone` to those answers.

7. **verify after merge — the service worker (BR49).** The shell cache is deferred by the ARC decision (plan N11). `public/sw.js` is untouched and has no fetch handler (arch test). The logout clears every Cache Storage key (`clear-origin-caches.ts`, tested, also when the server step fails).

## Coverage by checklist section

- **1 Authorization (FS01).** Nine HR route files call `requirePermission(context.store, PERMISSIONS.attendance.<key>)` (`routes.test.ts` runs each guard with and without its key, and with the dependent keys alone). The writes sit in `<Can>` (`record-detail.tsx`, `geofence-detail.tsx`, `exceptions-list.tsx`), and the sidebar items carry `perm:`. The two employee routes carry no key by design (S01 exception, tested by a source check). No raw key string: all keys come from `PERMISSIONS`.
- **2 Session, cookie, tokens (FS02).** No token in any atom, key, URL, or result. No new cookie. Only `localStorage` use: the device id (finding 3). Query keys carry the account id, so a cache never crosses accounts.
- **3 BFF boundary (FS07, FS08, FD03).** The CSRF middleware of `start.ts` covers every request (`punch-routes.test.ts` checks the wiring). The three BFF routes also check it themselves and a mutation proof showed the tests fail without it. Every server function lists `requireSessionMiddleware` and every POST uses `method: "POST"` (`attendance.functions.test.ts`). Every call uses `bffCall` or `callAsSession` with a contract path. No generic proxy. The punch route forwards only the eight declared text fields and the photo (a `time`, `employee_id`, `zone_result`, `occurrence_no`, `flags`, `file` field gives 422), at most 2 MiB plus the envelope, JPEG, PNG, or WebP.
- **4 Env and bundle (FS05).** No `VITE_*`, no `process.env` in attendance code. The `.server.ts` files are imported by the route files and tests only.
- **5 Rendering (FS03).** No `dangerouslySetInnerHTML`. Notes, reasons, and names render as React text (tests with `<script>` in a note, a reason, and a print value). The print builder escapes values. Presigned image URLs pass `isSafeImageUrl` (https, or http only on an http page; `javascript:` and `data:` refused). Every `target="_blank"` link has `rel="noopener noreferrer"`. CSP `img-src` allows `https:` and `blob:` for the selfie and the preview, and no `Permissions-Policy` blocks the camera or the location.
- **6 Redirects (FS04).** No `next` value and no user-built redirect. Navigation targets are typed routes with ids.
- **7 Errors (FS06).** No stack in a component. A punch refusal shows the generic text; a flag name never reaches the employee (`use.attendance-punch-flow.test.tsx`, `attendance-today-page.test.tsx`).
- **8 Client trust and integrity.** The client sends no time, zone result, flag, employee id, or period number (punch route, `punch-upload.test.ts`). Every key follows the lifecycle: the punch flow one key for the open flow, reused for a note, a renewed challenge, and Kirim Ulang, released after success or a confirmed refusal; the break one key for each attempt, kept after a lost answer; the HR writes on the outcome layer with one key for each attempt; the cancels one key for each target (finding 1). Search params hold ids, enums, a month, a date, and a page only (`attendance.search.test.ts`).
- **9 Uploads and downloads.** The selfie has no file input and no gallery (AC49, tested at the DOM). The camera and the position stay in memory (arch test). The CSV comes from the API through the BFF route (finding 2, 4); `exportToCSV` is not used.
- **10 Dependencies.** No new package.

## Coverage (owasp.md)

- **Authentication and session:** unchanged flows; the new BFF routes resolve the session first and answer 401 as a value; logout also clears Cache Storage.
- **Access control and IDOR:** UI layers are UX only; the API decides. Evidence of another owner is a 404 of the API; the web never builds an id from another source than the API answer or the URL of the route.
- **Injection and XSS:** see section 5.
- **Idempotency and race conditions:** double submit is guarded by one key for each attempt and the API unique key, not by a disabled button; a lost answer is uncertain and resends with the same key and payload.
- **N+1:** no call in a loop. The sidebar count reads one row. Evidence loads for the one punch that the employee opened.
- **Sensitive data:** the selfie and the position stay in memory and go to the BFF route only. The URL never holds a name or a reason.
- **Security misconfiguration:** no new header or cookie; the export route sets `nosniff` and `no-store`.

## Scan

Run on the committed refs after the T31 commit (`git fetch origin main staging` first):

1. `bun run check:security -- --base "$(git merge-base "$(bun scripts/base-branch.ts)" HEAD)" --head HEAD` (base `c5337ded`) exits 1 with `Evidence is missing backend-security-review`. The range holds the contract-lock files of `apps/api` (`apps/api/internal/contract/api.gen.go`, the migrations) that came in with the contract merges. Their security record belongs to the `be` track (plan T20), so this result is expected in the `fe` worktree and is not a finding of this track. The whole-branch scan runs after the `be` merge.
2. `bun run check:security -- --base e09f07336a396780faa8739fb7984b6f04305ceb --head HEAD` (base: the last contract SHA, so only the `fe` changes count) exits 0: `security-quality: PASS (114 changed files, 1 security scope(s))`.

Output of both runs: `/tmp/next/att-fe/t31-security.txt`, `/tmp/next/att-fe/t31-security2.txt`.

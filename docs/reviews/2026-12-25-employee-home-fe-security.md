# Security review: employee home page Beranda (fe)

Branch: `feature/employee-home`. Plan: `docs/plans/2026-12-25-employee-home.md` (T1, T2). Reviewed range: `1df123be..688094d7` for `apps/web`.
Reviewer: claude:opus-5.6 (the session that built the track; self-review, ledger row `self-review FE`). The CODE gate is a separate review by another model family.

Scope: apps/web/src/features/home, apps/web/src/app/(employee)/me/home.tsx, apps/web/src/components/employee-shell, apps/web/src/features/auth/auth.landing.ts, apps/web/src/features/me/announcement/components/required-card.tsx, apps/web/src/features/me/signature/components/signature-card.tsx, apps/web/src/features/schedule/components/my-schedule-page.tsx, apps/web/src/components/layout/account-menu.config.ts, apps/web/public/manifest.json
Skill: frontend-security-review
Findings: no must-fix and no should-fix finding; 1 observation (O1), not a security defect
Remediation: none needed
Re-review: first review of the track
Status: PASS

Entry points reviewed: 1 route, no write.

- `/me/home` → `HomePage` → `useAttendanceToday` → `todayFn` → `GET /api/app/attendance/me/today` (self-service, S01 exception).
- `/me/home` → `RequiredCard` → `useRequiredAnnouncements` → the own announcement list → `GET /api/app/me/announcements` with `filter=pending` (own rows).
- `/me/home` → `useMePrivacyNotice` → the own notice → `GET /api/app/me/privacy-notice` (existing read).

## Checklist result

1. Authorization (FS01): PASS. Self-service page with no permission key, as the other `/me/*` pages. `redirectAccountWithoutEmployee` sends an account without an `employee_id` to `/account`; this is UX only. The API reads the employee from the token.
2. Session, cookie, and tokens (FS02, FA07): PASS. No token, cookie, or Web Storage code is added. The loader reads the user from the store of the request, not from module state.
3. BFF boundary (FS07, FS08, FD03): PASS. No new server function, server route, or middleware change. The page uses the query factories of `attendance`, `me/announcement`, and `privacy-notice`.
4. Env and bundle (FS05): PASS. No `import.meta.env`, `process.env`, or `*.server.ts` import.
5. Rendering untrusted content (FS03): PASS. React text nodes render the name, position, place, and announcement title. No raw HTML. The SVG is a constant. No `href` comes from user data; an announcement id is a typed route parameter.
6. Redirects (FS04): PASS. `EMPLOYEE_LANDING_PATH` is a constant. `shellRedirect` copies no request path (test in `shell.landing.test.ts`). The login `next` check is unchanged.
7. Errors (FS06): PASS. The card shows a fixed Indonesian message and a retry button. No error object is shown or logged.
8. Client trust and integrity (FF05, FS09 to FS12): PASS. The page writes nothing. The punch link only opens `/me/attendance`, so one screen owns the attempt and its idempotency key. No personal data is in a URL; `month` stays empty and `tanda-tangan` is a fixed hash.
9. Uploads and downloads: not in scope. The signature card gets an anchor only.
10. Dependencies: none added.

## Coverage (owasp.md)

- Broken access control: own rows only; the API scopes each read to the token.
- Injection and XSS: no raw HTML and no built URL.
- CSRF: no state-changing call.
- Idempotency and race conditions: not applicable; the page has no write.
- N+1: three reads for one page and none per row.
- Sensitive data: name and position of the signed-in account only. The page stores nothing.

## Observation

O1. A page load of `/me/home` reports a React hydration mismatch in the development server: the server renders the skeleton and the browser already holds the streamed answer. `/me/attendance`, `/me/announcements`, and `/me/schedule` do the same (7 or 8 of 8 loads). The cause is the shared pattern of `startQuery` in a loader, which exists on `staging`. React renders the tree again and the page works. It is the finding Q8 of `docs/qa/2026-12-25-attendance-mobile-redesign.md`, not a security defect.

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

## Addendum: page head, Akun menu, and profile form (T7 to T10)

Reviewed range: `5b8a5374..7a7d9355` for `apps/web`. Same reviewer. Result: PASS, no finding.

Entry points: three new routes, no new server function, and no new API call.

- `/me/profile` → `EmployeeProfileForm` → `useFormMe`, `useFormMeUsername` → the own profile and the own username (`PATCH /api/app/me`, `PUT /api/app/me/username`).
- `/me/signature` and `/me/devices` → the existing cards and hooks.

1. Authorization (FS01): PASS. The routes are self-service and have no permission key. Each has the same guard as `/me`: an account without an `employee_id` goes to `/account`. `/me/devices` hides during an act-as session, and the API refuses that read.
2. Integrity (FF05, FS09, FS10): PASS. The form sends only its own fields. The API keeps the format, uniqueness, and waiting time of a username. The profile goes first; a failed profile save sends no username. A saved part is not sent again. Neither request has an `idempotency_key` in the contract, and a repeat gives the same state.
3. Redirects (FS04): PASS. The back link uses the browser history or a constant path of the navigation.
4. Errors (FS06): PASS. A username error shows a fixed text on its field. No error object is shown.
5. Sensitive data (FS02, FS11): PASS. No token and no personal data in a URL or in storage. `data-shell` on `body` is a constant.
6. Rendering (FS03): PASS. React text nodes only. The photo URL comes from the API as before.
7. Two sessions that save at the same time: the last save wins, as on `/account`.

## Addendum: Jadwal and Pengumuman (T11)

Reviewed range: `b1269aad..ba4f4df6` for `apps/web`. Same reviewer. Result: PASS, no finding.

The change is display only: no new route, server function, API call, or write. It reads `occurrences` of the own schedule answer, which the
page already received (FS01). Titles and area names are React text nodes, and the body still renders through `markdown-lite` (FS03). A tap on the date
strip changes no URL and stores nothing (FS11). The acknowledgement sends the same version and hash as before (FS10).

## Addendum: Pemberitahuan and Pemberitahuan Privasi (T12)

Reviewed range: `7b1a9948..5a06a77e` for `apps/web`. Same reviewer. Result: PASS, no finding.

The change is display only: no new route, server function, API call, or write. The chevron of a notification uses the same check as its link
(`isSafePushLink`, FS04). The notice text stays a React text node (FS03). The acknowledgement sends the same version and hash as before (FS10).

## Addendum: privacy alert and home card (T13, T14)

Reviewed range: `c01eace1..74d18c13` for `apps/web`. Same reviewer. Result: PASS, no finding.

No new route, server function, API call, or write. `Tutup` changes memory of the page only: it stores nothing in Web Storage (FS02) and sends no
acknowledgement. The API still refuses a punch without the acknowledgement (attendance BR26), so the alert protects nothing by itself (FS01).
A failed read of the announcements has its own fixed text and shows no error detail (FS06).

## Addendum: motion of the employee app (T15 to T17)

Reviewed range: `e7326771..3cb80bf2` for `apps/web`. Same reviewer. Result: PASS, no open finding.

No new route, server function, API call, write, or package. The motion is CSS in `styles.css`, so the CSP does not change.

1. Integrity (FS10, FS12): the punch panel now stays 180 ms after the answer. A second tap in that time could send a new punch. The panel is `inert` from the
   first frame of the exit, and each closing panel of the shell takes no pointer event. The browser check counts one send. The attempt slot and the key are unchanged.
2. Sensitive data (FS02, attendance BR49): the photo and the position stay in memory. The flow unmounts when the panel has left, and each run has its own state.
   The answer of the last punch stays in memory of the page: it holds the kind, the period, and the time that the page already shows.
3. Rendering (FS03): React text nodes only. `data-fresh`, `data-direction`, and `data-state` hold constants.

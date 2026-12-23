# Security review: schedule UX delta, fe track (T65 to T71, T81), self-review T72

Branch: `feature/schedule-fe`. Reviewed diff: the commits of T65 to T71 and T81 (`08df860`, `3b70a38`, `52d5e2ea`, `82da147f`, `c3a42ae8`, `6e3a0709`, `0a9e11b8`, `cb086028`, `e7db3857`, `909e2bc5`, `0b0659cf`) and the fix commit of this review.
Reviewer: claude:sonnet (the fe worker that built the track; self-review, flow §7).

Scope: apps/web/src/features/schedule, apps/web/src/app/(application)/schedule, apps/web/src/components/employee-shell, apps/web/src/components/layout, apps/web/src/lib/pwa-install.ts, apps/web/src/test/schedule

Skill: frontend-security-review

Findings: 4 findings, all fixed in the fix commit (numbered list below); 3 nits accepted without a fix.

Remediation: finding 1 by `work-hours.input.ts` (shape and size check before the loop); findings 2 to 4 by `attempt-key.ts` (one key for each payload, a new key after a success). Tests: `apps/web/src/test/schedule/schedule-security.test.ts` (16 cases).

Re-review: the four sites were read again after the fix: no `crypto.randomUUID()` is left inside a click handler of the schedule feature (`grep -rn "randomUUID" apps/web/src/features/schedule`: the page-level keys of the create calls and the form key only). `bun run --cwd apps/web check:conventions` 0 error, `tsc --noEmit` 0, `verify-greps` no hit, and `schedule-security.test.ts`, `roster-grid.test.tsx`, `cycle-form.test.tsx`, `roster-fill.test.tsx` pass, each alone.

Status: PASS

## Entry points reviewed: 12

1. Quick form: `WorkHoursForm` → `useActionScheduleWorkHours` → `saveWorkHours` → `scheduleWorkHoursFn` (POST, `requireSessionMiddleware`, validator `parseWorkHoursInput`) → `runWorkHours` → `bffCall` `POST /api/app/schedule/patterns` and `POST /api/app/schedule/assignments` (`schedule:manage`; verify after merge that both routes check the key: they are existing routes).
2. Lookups of the quick form: `GET /schedule/lookups/start-date`, `GET /schedule/lookups/pattern-defaults` (`schedule:manage`), company and target lookups (existing).
3. Duplikat: `?salin=<guid>` → `useSchedulePattern` → `GET /schedule/patterns/{id}` (`schedule:read`). The param is a validated GUID.
4. Board read: `RosterBoard` → `useScheduleBoard` → `scheduleRosterBoardFn` (GET) → `GET /schedule/rosters/board` (`schedule:read`; a Store Head gets the own location only: API side).
5. Board save: `useActionScheduleBoardSave` → `scheduleRosterCreateFn` then `scheduleEntriesSaveFn` (POST) → `POST /schedule/rosters`, `PUT /schedule/rosters/{id}/entries` (`schedule:roster:manage`; scope and `STALE_SCOPE` are API side).
6. State actions: `useActionScheduleRoster` → submit, return, approve, lock, revisions, corrections (`schedule:roster:manage`, `:approve`, `:lock`).
7. Fill: `useActionScheduleRosterFill` → `POST /schedule/rosters/bulk-fill` (dry run and real), `POST .../copy-previous`, `POST /schedule/rosters` with `copy_previous`.
8. Siklus: `useActionScheduleCycle` and `useScheduleCycle(s)` → `/schedule/cycles` (GET, POST), `/schedule/cycles/{id}` (GET, PUT, PATCH).
9. Roster list: `useScheduleRosters` → `GET /schedule/rosters`; the sidebar badge `RosterBadgeSync` → the same list with `take=1`.
10. Jadwal Saya: `GET /me/schedule` (self-service, no key). The card only shows `work_mode` and the area name (display).
11. Install card: no server call. Browser only: `beforeinstallprompt`, `localStorage` key `hris.pwa-install.closed-until`.
12. Manifest and icons: static files in `public/`.

## Findings

| # | Severity | Disposition | Fix commit |
|---|---|---|---|
| 1 | should fix | fixed | fix commit of T72 |
| 2 | should fix | fixed | fix commit of T72 |
| 3 | should fix | fixed | fix commit of T72 |
| 4 | should fix | fixed | fix commit of T72 |
| 5 | nit | accepted, no fix | – |
| 6 | nit | accepted, no fix | – |
| 7 | nit | accepted, no fix | – |

1. **should fix, `apps/web/src/features/schedule/work-hours.functions.ts` (validator), FS07, FS01 amplification**: the validator passed the body of the browser through without a check. An account with `schedule:manage` could send thousands of groups or targets, and the server function would call the API once for each, in a loop. Fixed: `parseWorkHoursInput` refuses a body with more than 10 groups, more than 50 targets for a group, a bad form key, or a bad group index, before any call. The API still validates every value.
2. **should fix, `apps/web/src/features/schedule/components/roster-actions.tsx` (`Buat Revisi`), FS10, FS12**: the key was `crypto.randomUUID()` inside the confirm handler: a new key for each click. A resend after a lost answer could create a second revision. Fixed: `newAttemptKey` keeps one key while the payload is the same and resets after a success.
3. **should fix, `apps/web/src/features/schedule/components/roster-actions.tsx` (`Ubah Satu Hari`), FS10, FS12**: the same fault for the correction. Fixed with the same helper; the key follows the employee, the date, the value, and the reason.
4. **should fix, `roster-board.tsx` (save) and `cycle-form.tsx` (create), FS10**: one key for the whole page open, while the payload changed between attempts. The API answers 409 `IDEMPOTENCY_KEY_REUSED` for one key with two bodies, so a user who fixed a refused save could not save. Fixed: the key follows the payload; the roster create key stays (its body never changes for a board).
5. **nit, `roster-board.search.ts` and `roster-list.search.ts`, FS11**: the grid filter `q` (a typed name or employee number) is a URL param, and so is the `search` of the Siklus list. FS11 says no names in a URL. Accepted: `ui.md` → List state in the URL fixes it by decision (UX2-Q3), the value is typed by the same user who sees the page, the route is behind the session, and the BFF sends no `Referer` to a third party (`Referrer-Policy` of `securityHeaders`). Reopen when a shared link or a log of URLs appears.
6. **nit, `apps/web/src/components/employee-shell/use-pwa-install.ts`, FS02**: `localStorage` holds the time that the install card stays closed. It is the only value, holds no account data, and is not sensitive. Accepted by design (BR63).
7. **nit, `apps/web/src/features/schedule/components/roster-grid.tsx`, FS03**: cell marks put the text of a finding in an `aria-label`. React escapes attributes, the text comes from the API, and no HTML is built. Accepted.

## Checklist coverage

### 1. Authorization (FS01)
- New routes and their guards: `/schedule/rosters/` (`schedule:read`), `/schedule/rosters/week` (read), `/schedule/rosters/$id` (read), `/schedule/cycles/` (read), `/schedule/cycles/new` (`schedule:roster:manage`), `/schedule/cycles/$id` (read; the form is read-only without the manage key), `/schedule/patterns/new` (`schedule:manage`, existing). Every guard is `requirePermission(context.store, PERMISSIONS.…)`.
- `<Can>` wraps the write controls: `Lainnya`, `Simpan Konsep`, the palette, the state buttons by key (`rosterManage`, `rosterApprove`, `rosterLock`), `Tambah Siklus`, `Aktifkan` and `Nonaktifkan`, `Simpan`. Two layers more than `<Can>`: the read-only flag of the grid for a status other than Konsep.
- Sidebar: "Jadwal Mingguan" and "Siklus" carry `perm: schedule.read` (`sidebar.permissions.test.ts`). The badge reads the list only with the approve or lock key and the read key.
- Keys come from `PERMISSIONS`. No raw string. No new super-admin logic.
- Not covered by a screen test: the route guards and the hidden controls for a reader (`<Can>` is faked in the screen tests). Listed as pending rows in `elements-ux.test.ts`. API `RequirePerm`: verify after merge.

### 2. Session, cookie, and tokens
- No token in the browser: the new server functions use `requireSessionMiddleware` and return typed results. No cookie, no `localStorage` value of the session. The quick form composes the API calls on the server with the session of the request (N30).

### 3. BFF boundary
- Every new server function lists `requireSessionMiddleware`. State-changing ones are POST: `scheduleWorkHoursFn`, the cycle writes. Reads are GET: board, cycles, start date, pattern defaults.
- All API calls go through `bffCall` with contract paths. No `fetch`. `work-hours.run.ts` imports `node:crypto` and only the server function file imports it (the build passes and the client bundle has no `node:crypto`).
- `scheduleWorkHoursFn` takes input through `parseWorkHoursInput` (finding 1).

### 4. Env and bundle
- No `VITE_*` value added. No `process.env` in the new client code.

### 5. Rendering untrusted content
- No `dangerouslySetInnerHTML`, no `eval`. The install steps are fixed text with icons.

### 6. Redirects
- No redirect from a user value. `navigate` calls use fixed paths; `?salin` is checked as a GUID; `period_start` and ids from the URL are checked by `validateRosterBoardSearch` and the list validators. The entry redirect of BR55 is not built (the web has no read of the own placement location).

### 7. Errors
- Toasts show `ApiClientError.message`. No stack, no object dump. A refused call of the quick form shows the text of the API or the sentence of `failureText`.

### 8. Client trust and integrity
- `work_mode` is never an input on the employee shell (AB18): `Jadwal Saya` only shows `planned.work_mode` and the area name; no control writes it. The grid sends `work_mode` as a cell value of a roster entry, and the API checks it against the Mode Kerja rule of the employee (A-U11 skip is UX only).
- No owner, role, status, or total goes to the API as an authority. Totals of the grid are display only.
- Idempotency: board save, correction, revision, bulk fill (preview key and fill key, a new pair on each change), Siklus create, and the quick form (a derived key for each body) follow the payload (findings 2 to 4). A lost answer keeps the key and the payload.
- URL params hold ids, dates, status, and filters; the two name-like params are finding 5.
- Destructive or state-changing actions use `ConfirmDialog` (`Setujui`, `Kunci Jadwal`, `Buat Revisi`, `Kembalikan`, `Ubah Satu Hari`).

### 9. Uploads and downloads
- None in this track.

### 10. Dependencies
- No package added. The icons are three PNG files made from the existing logo.

### OWASP coverage (frontend view)
- Access control: UI layers present, API is the authority (verify after merge).
- Injection and XSS: no HTML sink; React escapes text and attributes.
- Idempotency and race conditions: double submit is guarded by one key for each payload (FS10); the lost-answer path keeps the key (FS12); a disabled button is not the guard.
- N+1: no API call per row or in a loop in the browser; the one server-side loop is bounded by finding 1.

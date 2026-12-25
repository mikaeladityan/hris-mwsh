# Security review: attendance mobile redesign (fe)

Branch: `feature/attendance-mobile-redesign`. Plan: `docs/plans/2026-12-25-attendance-mobile-redesign.md` (T1 to T3).
Reviewer: claude:opus-5.6 (the session that built the change; Fast security check, flow §2.1).

Scope: apps/web/src/features/attendance (components, `today.logic.ts`, `history.logic.ts`, `shift-bar.logic.ts`), apps/web/src/styles.css
Skill: frontend-security-review
Findings: no high, medium, or low finding
Remediation: none needed
Re-review: first review of this change
Status: PASS

Entry points reviewed: 3. All are existing self-service routes that read the employee from the token (S01 exception).

- `/me/attendance` → `useMyAttendanceToday` and the break actions → existing services and server functions.
- The punch flow → `useAttendancePunchFlow` → existing challenge, Clock In, and Clock Out calls.
- `/me/attendance/history` → history and evidence queries → existing server functions.

## Checked

- Authorization (FS01): no route, guard, permission key, or sidebar entry changed.
- Session and BFF (FS02, FS07, FS08, FD03): no server function, service, query, hook, cookie, or middleware changed. No new network call.
- Env and dependencies (FS05): no `VITE_*` value, no `process.env`, and no package change. The hero arcs are an inline SVG with constant values.
- Rendering (FS03): React text nodes render the location, the status, and the note. There is no raw HTML and no new link.
  The evidence image still passes `isSafeImageUrl` and keeps `referrerPolicy="no-referrer"`. The map link keeps `rel="noopener noreferrer"`.
- Inline styles hold only percent numbers that `shiftBar` computes from parsed dates. A date that does not parse draws nothing.
- Client trust (FF05, FS09): the bar, the tones, and the month counts are display only. No request holds them. The screen shows no phone clock.
- Double submit and lost answer (FS10, FS12): the punch hook and its tests are unchanged. The `disabled` conditions of every button are unchanged.
  The uncertain state still hides the steps and offers only the resend with the same key.
- Privacy (FS11): no personal data in a URL, a log, or Web Storage. The screenshots use fake data and stay in the gitignored `.design-board/`.
- HTTP N+1 (FD06): the history rows make no call. The evidence loads only after the person opens it.

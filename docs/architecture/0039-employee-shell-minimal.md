# 0039 Minimal employee shell

Status: Accepted (2026-12-23, user; branch `feature/schedule`). Other pipelines call it "the ADR 0037 amendment of the schedule pipeline".
Amends: [ADR 0037](0037-two-shells-one-web-app.md). It supersedes only the rule of 0037 §4 that `attendance` builds the employee shell. The rest of 0037 stays. It changes no rule of ADR 0033.
Number: 0038 is taken by `0038-approval-steps-and-readers.md` on branch `feature/calendar-privacy`.

## Context

ADR 0037 fixed two shells but left the shell rule open, and it planned the employee shell for
`attendance`. The module `schedule` needs a page "Jadwal Saya" for employees now. Two other
pipelines already plan employee pages: `announcement` (`/me/announcements`) and `calendar-privacy`
(`/me/privacy-notice`). The user decided (2026-12-23): build a minimal employee shell now, mobile-only,
with a web app manifest and no service worker.

## Decision

1. **Route group `(employee)`** in `apps/web/src/app/`. Every page in it is mobile-only. On a wide screen the content stays one centered column with a maximum width.
2. **Layout.** A top bar with the page title and a bell with the unread count (added 2026-12-23, user decision 4 of the legacy review: the bell opens the shell page `/me/notifications`, which uses the existing `me/notifications` endpoints). A banner slot under it. The landing page `/me/schedule` has a card slot above the day cards, filled by `announcement` (at most 5 rows, announcement BR29). A bottom nav with three items: `Jadwal` (`/me/schedule`), `Pengumuman` (`/me/announcements`), `Akun` (`/me`).
3. **Auth guard.** The shell shares the session, CSRF, and CSP of the backoffice (ADR 0033). A guard server function reads `/auth/me`. Both shells use the same guard code.
4. **Shell rule (closes the open point of ADR 0037 §3).** `GET /api/auth/me` returns an additive nullable `employee_id`. No permission key selects a shell. After login:
   - An account with at least one backoffice sidebar destination goes to `/`.
   - Another account with an `employee_id` goes to `/me/schedule` (amended 2026-12-25: `/me/home`, see the amendment).
   - An account with neither goes to `/` as today.
   The rule is written as BR26 and AC49 to AC52, AC59 in [`schedule`](../modules/schedule/README.md). It is UX only. The API `RequirePerm` stays the authority (FS01).
5. **Forced password change.** An account with `must_change_password` and an `employee_id` goes to `/me/change-password`. An account without one goes to `/account/change-password`.
6. **Profile pages.** The components of Profil Saya (profile, address, password, photo, signature) become one set. An account with an `employee_id` opens them at `/me`, `/me/address`, `/me/change-password` in the employee shell. An account without one opens them at `/account`, `/account/address`, `/account/change-password` in the backoffice layout. Each set redirects an account of the other kind (BR30). The old backoffice `/me` route is removed: `/me` is one path, and an account without `employee_id` is redirected to `/account`.
7. **Navigation between shells.** The backoffice account menu shows `Buka Aplikasi Karyawan` and `Jadwal Saya` when `employee_id` is set. The `Akun` page of the employee shell shows `Buka Backoffice` when the account has a backoffice destination (BR28).
8. **Manifest, no service worker.** A web app manifest exists now: name, icons, `start_url`, `display: standalone`, colors from `apps/web/src/styles.css` tokens. No service worker and no offline cache exist until `attendance` (#54) needs them (BR29).
9. **Banner slot.** The privacy notice shows in the banner slot and as an item under `Akun`. `privacy-notice` owns the text and the screen (BR31).
10. **Scope of ADR 0037 §4.** The sentence "no route, no manifest, no service worker now" no longer holds for the route group and the manifest. It still holds for the service worker.

## Other pipelines

| Pipeline | Page | Needs from this shell |
|---|---|---|
| `announcement` | `/me/announcements` | The layout, the bottom nav item `Pengumuman`, the guard |
| `calendar-privacy` | `/me/privacy-notice` | The layout, the banner slot, the `Akun` item |

Their frontend tasks depend on this shell being on `staging`. `schedule` owns the shell build and does not move their pages.

## Considered

| Option | Result | Reason |
|---|---|---|
| Wait for `attendance` to build the shell | Rejected | Three pipelines need employee pages now |
| Responsive pages inside the backoffice shell | Rejected | Same reason as ADR 0037 |
| Shell chosen by permission key | Rejected | A key would be a second authority. `employee_id` is data, not a right |
| Profile only in the employee shell | Rejected | An admin without an employee record would lose address, photo, and signature pages |
| Service worker now | Rejected | No feature needs offline yet |

## Consequences

- `apps/web` gains a route group, a layout, a manifest, and the moved profile routes.
- `auth` gains one additive field, `employee_id`, in `ResponseAuthMe`.
- Old profile URLs redirect. A test covers each redirect (AC58).

## Amendment 2026-12-25 — Beranda

The user decided that the employee shell gets a home page. `/me/home` replaces `/me/schedule` as the landing page of
Decision 2 and Decision 4. The card slot and the install card move there. The bottom navigation has five items:
`Beranda`, `Jadwal`, `Absensi`, `Pengumuman`, `Akun`. The manifest starts at `/me/home`. Its `id` stays `/me`, so an
installed app stays the same app. The rule is schedule BR64.

# QA report — employee home page Beranda

- Branch: `feature/employee-home` (on top of `feature/attendance-mobile-redesign`)
- Plan: `docs/plans/2026-12-25-employee-home.md`
- Module docs: `docs/modules/schedule/`, `docs/modules/announcement/`
- Tested code commit: `57150079` (Beranda), `7a7d9355` (page head, Akun, profile form), `ba4f4df6` (Jadwal, Pengumuman), `5a06a77e` (Pemberitahuan, Pemberitahuan Privasi), `74d18c13` (privacy alert, home card), `3cb80bf2` (motion)
- QA holder: kujangga · Mode: solo
- Result: PENDING. Each row is PASS. The user signs the black box part at the end stop.

The branch changes no file in `apps/api` or `packages`. The findings Q1 to Q4 of
`docs/qa/2026-12-25-attendance-mobile-redesign.md` stay open on `staging`. They are outside this change.

**Environment.** Real Go API, BFF, Postgres, and Redis on a copy of the development database. Browser: Chrome for Testing, phone
profile, 390 px. Harness, saved assertions (`results.tsv`), and screenshots: `.design-board/qa/employee-home/` (gitignored).

**Limits.** No real phone ran. The iPhone case uses Chrome with an iPhone Safari agent. The install event is a fake event.
Announcements and accounts are test rows in the copy.

## Black box

| ID | AC | Steps | Expected | Actual | Result | Evidence |
|---|---|---|---|---|---|---|
| BB1 | AC50 | Log in as an employee without an HR permission. | The landing is `/me/home`. | As expected. | PASS | `H1` |
| BB2 | AC50 | Log in as an employee with HR permissions, then open the account menu. | The landing is `/`. "Buka Aplikasi Karyawan" opens `/me/home`. | As expected. | PASS | `H28`, `H29` |
| BB3 | AC60 | Read the bottom menu, then open the page at 1280 px. | Five items in order. The phone column is centered. | As expected. | PASS | `H6`, `H8` |
| BB4 | AC151 | Read `/manifest.json`. | `start_url` `/me/home`, `scope` `/`, `standalone`. | As expected. | PASS | `H31` |
| BB5 | AC152 | Fire the install event, tap Pasang Aplikasi, and dismiss. | The prompt runs once. The card goes away. | As expected. | PASS | `H22` |
| BB6 | AC153 | Open the page with an iPhone Safari agent. | The steps show and no install button. | As expected. | PASS | `H33` |
| BB7 | AC154 | Open the page again after the dismissal, and open it with an unread privacy notice. | No install card. With the notice, only the banner shows. | As expected. | PASS | `H23`, `H20` |
| BB8 | AC155 | Wait 3 seconds with no install event. | The manual hint shows and no install button. | As expected. | PASS | `H21` |
| BB9 | AC157 | Open the page with a plan of 09:00 to 17:30. | Name, position, date, hours, WFO, and location. | As expected. | PASS | `H2` |
| BB10 | AC157 | Open a day with three periods. | First start, last end, "3 periode", and the bar of the named period. | "00:05 - 11:00", "3 periode", "Periode 2" with 03:10 and 05:00. | PASS | `H9` |
| BB11 | AC157 | Open a WFA day while the employee works. | The area name and Absen Pulang. | As expected. | PASS | `H16` |
| BB12 | AC157 | Tap Absen Masuk. | `/me/attendance` opens. No camera or location request ran on Beranda. No punch is stored. | As expected. | PASS | `H10`, `H11` |
| BB13 | AC158 | Open the page before the window, on a day off, and on a day with no schedule. | The reason shows and no action. A day without a period has no hours and no bar. | "Absen masuk dibuka pukul 06:00", "Hari ini libur. Tidak ada jadwal kerja.", "Belum ada jadwal untuk hari ini." | PASS | `H3`, `H18` |
| BB14 | AC158 | Open the page with an unread privacy notice. | The reason shows and no action. | "Baca pemberitahuan privasi dulu." | PASS | `H19` |
| BB15 | AC159 | Block the requests, open the page, then allow them and tap Muat Ulang. | The error is in the card only. The retry loads the card. | As expected. | PASS | `H25`, `H26` |
| BB16 | AC159 | Open the page with no pending announcement. | No announcement card. | As expected. | PASS | `H4` |
| BB17 | AC160 | Open the four shortcuts and read the current menu item. | Riwayat marks Absensi. The other three mark Akun. The signature card is in view. | As expected. | PASS | `H5`, `H7` |
| BB18 | AC160 | Open `/me/home` with an account that has no employee. | `/account` opens. | As expected. | PASS | `H27` |
| BB19 | announcement AC54 | Open the page with seven pending announcements. | Five rows and the badge "5+". | As expected. | PASS | `H17` |
| BB20 | announcement AC54 | Acknowledge one of two announcements and go back. | One row stays. | 2 rows, then 1 row. | PASS | `H32` |
| BB21 | - | Open `/me/schedule`. | No install card and no announcement card. | As expected. | PASS | `H24` |
| BB22 | - | Open `/me/home` with no session. | The login page. | `/login?next=%2Fme%2Fhome` | PASS | `H30` |
| BB23 | - | 360, 390, and 430 px, and 360 px with 200 percent text. | No sideways scroll. Each control is 44 px or higher. Menu labels never overlap. | As expected. At 200 percent the menu labels are cut with an ellipsis, as designed. | PASS | `size-*.png` |
| BB24 | - | axe-core (WCAG 2 A and AA). | No violation. | None. | PASS | `H15` |
| BB25 | - | Compare the page with the mockup `1-beranda.png`. | Same order and look. | Same, except the company name (the API sends none), the light top bar of the shell, and the count badge. | PASS | `size-390-100.png` |
| BB26 | AC161 | Open each page below a menu item, scroll, and go back. | Title, "Kembali", and bell on a transparent head. The new page starts at its top. | As expected. The browser back button restores the scroll place. | PASS | `K3` to `K6` |
| BB27 | AC162 | Open `/me`. | Summary, "Data Saya", "Pengaturan", Keluar, and no form. | As expected. | PASS | `K1`, `K2` |
| BB28 | AC163 | Open the pages with an account that has no employee, then `/account`. | `/account` opens with every card. | As expected. The picture of `/account` is equal pixel by pixel before and after the new controls. | PASS | `K11`, `K12`, `P9` |
| BB29 | AC164 | Save a new phone with a taken username. | The phone is saved. The username field shows its error. | As expected. | PASS | `P1`, `P2` |
| BB30 | AC164 | Save a free username, then clear the phone. | The username is saved and locks with its date. The phone still saves. | As expected, also after a reload. | PASS | `P3` to `P5` |
| BB31 | - | Measure each employee page: control height, axe, 360 px with 200 percent text. | 44 px or higher, no violation, no sideways scroll. | As expected. | PASS | `P6` to `P8` |
| BB32 | AC165 | Open Jadwal on a split day of three periods, on a WFA plan, and on days off. | Dark panel for today, cards, all periods, and muted days off. | As expected: `00:05 - 11:00 WIB`, "3 periode", and three lines. | PASS | `j-*.png` |
| BB33 | AC165 | Tap a date of the strip. | The card of the day comes into view with the focus. The URL stays. | As expected. | PASS | `L3` |
| BB34 | announcement AC57 | Open the list, acknowledge one row, and open the list again. | The row moves from "Perlu Konfirmasi" to "Lainnya". The count drops. | 3, then 2. | PASS | `p-list.png`, `p-list2.png` |
| BB35 | - | axe, 360 and 430 px, and 360 px with 200 percent text on both pages. | No violation, no cut text, 44 px or higher. | As expected after a fix of the strip and of the icon beside a title. | PASS | `L1`, `L2`, `L4` |
| BB36 | AC72 | Open `/me/notifications` with 28 rows, change the page, and tap a row. | One card, unread rows marked, a working pager, and the linked page. | As expected. | PASS | `R3`, `r-0.png` |
| BB37 | privacy-notice P-AC21 | Acknowledge the notice, then load the page again. | The thank-you text, then the acknowledged state with its date. | As expected. A first run failed: the seeded version had no UUID. A valid version fixed the data. | PASS | `R4` |
| BB38 | - | axe, 360 and 430 px, and 360 px with 200 percent text on both pages. | No violation, no cut text, 44 px or higher. | As expected after a fix of the pager. | PASS | `R1`, `R2` |
| BB39 | AC166 | Open Beranda, Jadwal, and Absensi with a required notice. Tap `Tutup`. | The alert floats, and no element of the page moves. | Equal positions before and after. | PASS | `N1`, `f-0.png` |
| BB40 | AC166 | After `Tutup`, tap the bell, then load the app again. | The bell works, the alert stays away, and it is back after the load. | As expected. | PASS | `N2`, `N3` |
| BB41 | AC166 | Tap "Baca Sekarang". | The notice opens without the alert. | As expected. | PASS | `N5` |
| BB42 | announcement AC58 | Open Beranda without and with pending rows. | The placeholder, then the rows with the badge 2. | As expected. | PASS | `N6`, `c-priv.png`, `c-split.png` |
| BB43 | - | axe, 360 and 430 px, and 360 px with 200 percent text. | No violation, no cut text, 44 px or higher. | As expected. | PASS | `N1`, `N4`, `N6`, `N7` |

| BB44 | AC167 | Load an employee page with a required notice. Tap `Tutup`. | The alert enters, leaves, and is gone. | As expected. | PASS | `M1`, `M2` |
| BB45 | AC167 | Press a shortcut of Beranda. | The icon goes to 0.94. | As expected. | PASS | `M3` |
| BB46 | AC167 | Open and close the address dialog and the day detail of Riwayat. | Both enter and leave. The dialog stays centered. The sheet keeps its height and text until it is gone. | Equal height and text in each of 15 frames. | PASS | `M4`, `M5` |
| BB47 | AC167 | Do two full punches with one account, and a Clock Out with a second account. | Steps move forward and back. After the send, one bar or mark and one time move, once. A page load moves none. | As expected. The first run looked for a class name in place of the animation name; the check was wrong, not the page. | PASS | `M7` to `M10` |
| BB48 | AC167 | Look at the button of the closing punch panel, and count the sends. | The panel takes no tap. One send, plus one with the note that the server asks for. | As expected. | PASS | `M11` |
| BB49 | AC167 | Repeat BB44 to BB46 and a Clock Out with reduced motion. | No animation and no movement. Each state changes at once. | As expected, after a fix of the press rule. | PASS | `M1` to `M11`, reduced |
| BB50 | AC167 | Open `/account` as a backoffice user. | No motion property and no new animation. | As expected. | PASS | `M6` |

BB44 to BB50 use `results-motion.tsv` and `results-motion-punch.tsv`. The harness records each start event of an animation. Nobody measured the
frame rate on a real phone.

BB26 to BB31 ran on `7a7d9355` or on the commits of T7 and T8 just before it.

AC156 (start date lookup of the roster) is in the number range of the plan, but this branch does not touch it.

## White box

Code paths are relative to `apps/web/src/`, and test paths to `apps/web/src/test/`.

| ID | BR or X | Code location (path:line) | Test that proves it | Result | Note |
|---|---|---|---|---|---|
| WB1 | BR26 | `features/auth/auth.landing.ts:17` | `AC50: an account with no backoffice destination and an employee_id lands on /me/home` (`auth/shell.landing.test.ts`) | PASS | |
| WB2 | BR27 | `components/employee-shell/bottom-nav.logic.ts:5` | `matches whole segments only, and marks nothing outside the shell` (`employee-shell/bottom-nav.logic.test.ts`) | PASS | RED before the change: Akun was current on each page. |
| WB3 | BR29 | `apps/web/public/manifest.json:26` | `starts at the employee shell and runs standalone` (`employee-shell/manifest.test.ts`) | PASS | |
| WB4 | BR63 | `features/home/components/home-page.tsx:18` | `waits for the notice before the install card shows, and shows it when that read fails` (`home/home-page.test.tsx`) | PASS | RED before the fix of the review. |
| WB5 | BR64 | `features/home/home.logic.ts:7` (`homePeriod`) | `is the period that the server names`; `falls back when the named period is not in the list` (`home/home.logic.test.ts`) | PASS | |
| WB6 | BR64 | `features/home/home.logic.ts:18` (`punchLinkLabel`) | `is null with a reason, without a kind, and before the notice is acknowledged` (`home/home.logic.test.ts`) | PASS | |
| WB7 | BR64 | `features/home/components/home-today-card.tsx:96` | `a failed read of today shows its error and Muat Ulang; the rest stays` (`home/home-page.test.tsx`) | PASS | |
| WB8 | BR64 | `components/employee-shell/install-card.tsx:17` | `the punch link stays the only primary action beside the install button (DS-B01)` (`home/home-page.test.tsx`) | PASS | RED before the fix of the review. |
| WB9 | announcement BR29 | `features/me/announcement/components/required-card.tsx:15` | `lists 5 rows and the badge '5+' when the fetch returns 5 rows and a next_cursor (at least 6 pending)` (`me/announcement/required-card.test.tsx`) | PASS | |
| WB10 | BR27 | `components/employee-shell/back-link.tsx` | `employee-shell/back-link.test.tsx` | PASS | RED before the change. |
| WB11 | BR65 | `features/me/components/account-hub.tsx` | `me/profile.account-hub.test.tsx`, `me/profile.routes.test.tsx` | PASS | |
| WB12 | BR65, employee BR59 | `features/me/components/employee-profile-form.tsx` | `me/employee-profile-form.test.tsx` (9 cases) | PASS | The tests were written with the form, so no RED run exists. |
| WB13 | BR22, BR62 | `features/schedule/my-schedule.format.ts` (`daySummary`) | `schedule/my-schedule.format.test.ts`, `schedule/my-schedule.page.test.tsx` | PASS | RED before the change. |
| WB14 | announcement BR20 | `features/me/announcement/components/own-announcement-list.tsx` | `AC57: the two groups` (`me/announcement/own-announcement-list.test.tsx`) | PASS | RED before the change. |
| WB15 | attendance BR49 | `features/attendance/components/today/attendance-today-page.tsx` (`FlowRun`) | `a closed flow keeps nothing: the next one starts at Lokasi with a new challenge and no photo` (`attendance/attendance-today-page.test.tsx`) | PASS | It guards the old behavior, so it was green before the change. |
| WB16 | AC167 | `features/attendance/today.logic.ts` (`showsStoredPunch`) | `showsStoredPunch` (`attendance/today.logic.test.ts`); `after a punch only the period and the time of that punch are fresh` (`attendance/attendance-today-page.test.tsx`) | PASS | RED before the change (UI test). |
| WB17 | BR31 | `features/privacy-notice/components/employee-notice-banner.tsx` | `AC167: 'Tutup' waits for the exit animation, and then removes the alert`; the AC166 cases run without an animation | PASS | RED before the change. |

Suites on `3cb80bf2`: `check` exit 0 (0 error, 0 warn; arch 22); logic 2858 passed; UI 2323 passed (1040 and 1283); `build`, `check-parity --strict`,
`check:bun`, and `verify-greps` exit 0.

Suites on `74d18c13`: `check` exit 0 (0 error, 0 warn; arch 22); logic 2856 passed; UI 2317 passed; `build`, `check-parity --strict`,
`check:bun`, and `verify-greps` exit 0. The first run of UI shard 1 had 2 failures under host load (`calendar/change-form`: timeout,
`employee/employee-create`). The branch changes neither file. The rerun of the whole shard alone passed, 1035 of 1035.

Suites on `5a06a77e`: `check` exit 0 (0 error, 0 warn; arch 22); logic 2856 passed; UI 2314 passed; `build`, `check-parity --strict`,
`check:bun`, and `verify-greps` exit 0.

Suites on `ba4f4df6`: `check` exit 0 (0 error, 0 warn; arch 22); logic 2856 passed; UI 2314 passed; `build`, `check-parity --strict`,
`check:bun`, and `verify-greps` exit 0. The UI suite ran just before a change of one logic test file.

Suites on `7a7d9355`: `check` exit 0 (0 error, 0 warn; arch 22); logic 2853 passed; UI 2308 passed; `build`, `check-parity --strict`,
`check:bun`, and `verify-greps` exit 0.

Suites on `57150079`:

| Suite | Result |
|---|---|
| Web `gate` (conventions, arch, typecheck, `test:logic`) | exit 0: 0 error, 0 warn; arch 22 passed; logic 2852 passed, 276 files |
| Web `test:ui` | exit 0: 2281 passed, 193 files |
| Web `build`, route tree | exit 0; the route tree has no change |
| `check-parity --strict`, `check:bun`, `verify-greps` | 0 error, 0 warn; the pin matches; no hit |
| `check:security` | PASS (76 changed files, with the attendance redesign) |

The Go suite, the contract gate, and `check:audit` did not run: no file of them changed.

## Security evidence

| File | Status line | High or medium closed? |
|---|---|---|
| `docs/reviews/2026-12-25-employee-home-fe-security.md` | PASS | No finding |

## Code review

| Record | Target | Verdict | Open items |
|---|---|---|---|
| `docs/reviews/2026-12-25-employee-home-code-branch-r1.md` | `454b85de` | REVISE | None: all findings are fixed |
| `docs/reviews/2026-12-25-employee-home-code-branch-r2.md` | `57150079` | APPROVED | None |

T7 to T17 have no code review by another model family. The user deferred it on 2026-12-25.

## Findings

| ID | Severity | Finding | Status |
|---|---|---|---|
| Q11 | Low | The hydration mismatch Q8 of the attendance report is on each employee page, also on Beranda: 7 or 8 of 8 page loads on the development server. The cause is the shared pattern of `startQuery` in a loader. React repairs the page. | open, on `staging` too |
| Q12 | Low | At 360 px the heading "Pengumuman Wajib Dibaca" takes two lines beside the badge and "Lihat semua". No text is lost. | open, by design |
| Q13 | Medium | Jadwal showed only the first period of a split day, so an employee read `00.05 - 03.00` for a day that ends at 11:00. The API sent all periods. | fixed in `ba4f4df6` |

## Sign-off

- White box: claude:opus-5.6 for kujangga, 2026-12-25
- Black box: PENDING (user)

# QA report — attendance mobile redesign

- Branch: `feature/attendance-mobile-redesign`
- Plan: `docs/plans/2026-12-25-attendance-mobile-redesign.md`
- Module docs: `docs/modules/attendance/`
- Tested code commit: `3c8c05ad`. The last commit that changes product code is `8b202ceb`.
- QA holder: kujangga · Mode: solo
- Result: **FAIL**. Q1 to Q4 are fixed on `staging`, and their rows pass again (Follow-up 2026-12-26). BB43 to BB45 still fail on the low findings Q7 to Q9. The redesign itself has no open high or medium finding.

This report is a delta for the redesign of three screens. The branch changes no file in `apps/api` or `packages`.
The backend rules rely on that unchanged code, on `docs/qa/2026-12-23-attendance.md`, and on the Go suite below.

**Environment.** Real Go API, worker, BFF, Postgres, Redis, and MinIO on a copy of the development database.
Browser: Chrome for Testing, phone profile (Pixel 7), 390 px, fake camera, emulated position. Harness, saved assertions
(`results.tsv`), and screenshots: `.design-board/qa/attendance-mobile/` (gitignored). The full matrix ran on `3fa95a9e`.
BB38 and BB44 ran again on `8b202ceb`, the commit that changed them.

**Limits.** No real phone, real GPS, or real camera ran. The fake camera sends one still picture, so a second punch gets
DUPLICATE_PHOTO. The emulated position keeps an old time, so many test punches get STALE_LOCATION. Both come from the harness.

## Black box

| ID | AC | Steps | Expected | Actual | Result | Evidence |
|---|---|---|---|---|---|---|
| BB1 | AC1 | Plan 02:00 to 10:00, open the screen at 01:07. | Absen Masuk is on. | On, with the schedule 02:00 - 10:00. | PASS | `BB1` |
| BB2 | AC1 | Plan 09:00 to 17:30, open the screen at 01:07. | No punch is possible and the opening time shows. | "Absen masuk dibuka pukul 06:00". The button is absent, not disabled (Q10). | PASS | `state-early.png` |
| BB3 | AC3, AC63 | Clock In with the browser in Asia/Tokyo. | The server time shows in WIB. | 01:07, equal to the stored server time. | PASS | `BB8` |
| BB4 | AC63 | Clock In at a Makassar location with the browser in New York. | The time shows in WITA. | 02:07 WITA for 18:07:38Z. | PASS | `BB45` |
| BB5 | AC4 | Double tap Kirim Absen. | One punch. | One punch. | PASS | `BB49` |
| BB6 | AC4 | Lose the answer of an accepted Clock Out, then Kirim Ulang. | The outcome is uncertain. The resend uses the same key. One punch. | "Absen belum diketahui berhasil atau tidak." Two sends, one key, one punch. | PASS | `lost-unknown.png` |
| BB7 | AC4 | Close the flow while the outcome is uncertain. | A question comes first. | "Tutup tanpa memastikan status?" | PASS | `lost-close-ask.png` |
| BB8 | AC7 | Accuracy 51 m, then 50 m after Coba Lagi. | Lanjut is off, then on. | Off, then on. | PASS | `acc-low.png` |
| BB9 | AC7 | Refuse the location permission. | The cause shows and Lanjut is off. | "Izinkan akses lokasi di pengaturan browser." Lanjut is off. | PASS | `acc-denied.png` |
| BB10 | AC49 | Refuse the camera permission. | The cause and Coba Lagi show. Nothing is stored. | As expected. | PASS | `camera-denied.png` |
| BB11 | AC49 | Search the flow for a file input. | None. | None. | PASS | `BB2` |
| BB12 | AC11 | Clock In outside the zone with a note. | The punch holds OUT_OF_ZONE and the note. | As expected. | PASS | `BB21` |
| BB13 | AC68 | Clock In outside the zone with no note. | Nothing is stored. The step says that the point is outside the titik absen. | Nothing is stored. The step says only "Tulis catatan sebelum absen dikirim." | FAIL (Q4) | `ooz-note.png` |
| BB14 | AC68, AC70 | Read the header after a punch in the zone and a punch outside it. | "Di dalam titik absen" and "Di luar titik absen". | Both show "Titik absen siap". | FAIL (Q4) | `ooz-after.png` |
| BB15 | AC69 | Send a note of 9 characters. | The field refuses it. Nothing is stored. | "Catatan minimal 10 karakter". No punch. | PASS | `happy-note-error.png` |
| BB16 | AC69 | Send a note with `<b>`, then read the day sheet. | The note shows as text. | The markup shows as text. | PASS | `happy-sheet.png` |
| BB17 | AC70 | Clock In from a new device. | A note is asked and no flag is named. | As expected. | PASS | `happy-note.png` |
| BB18 | AC51, AC69 | Phone browser. Read the stored flags and user agent. | No NON_MOBILE_AGENT flag. The phone user agent is stored. | Every punch holds NON_MOBILE_AGENT. The stored user agent is `node`. | FAIL (Q1) | `BB51`, table `attendance_punches` |
| BB19 | AC78 | WFA employee, no geofence, far away. | The button is on, "Bebas lokasi", no OUT_OF_ZONE. | As expected. | PASS | `wfa.png` |
| BB20 | AC78 | The same punch: "no flag and no note required". | No note step. | A note is required, because of Q1. | FAIL (Q1) | `BB44` |
| BB21 | AC14 | WFO location with no geofence. | No punch is possible. The text names the missing titik absen. | "Titik absen belum diatur untuk lokasi ini. Hubungi HR." The button is absent (Q10). | PASS | `state-nogeo.png` |
| BB22 | AC36 | Employee with an unread privacy notice. | No punch is possible. The strip opens the notice. | As expected. The button is absent (Q10). | PASS | `state-priv.png` |
| BB23 | AC76 | Day off, and a day with no schedule. | One reason and no button. | "Hari ini libur. Tidak ada jadwal kerja." and "Belum ada jadwal untuk hari ini." | PASS | `state-off.png`, `state-nosched.png` |
| BB24 | AC16 | Absen Pulang before the planned end, then Kembali. | A question comes first. Nothing is stored. | As expected. | PASS | `happy-early.png` |
| BB25 | AC16 | Confirm the early Absen Pulang. | The screen shows the stored early minutes. | "Pulang cepat 533 menit", equal to the record. | PASS | `happy-done.png` |
| BB26 | AC17, AC18 | Start and end a break. | One open break, then a total. | "Istirahat 0 menit dari 60 menit". | PASS | `happy-break.png` |
| BB27 | AC42, AC73 | Turn the network off, tap Mulai Istirahat, wait, turn it on. | "Not sent" shows. Nothing is sent later. | No message shows. The break is stored by itself when the network returns. | FAIL (Q2) | `offline-break.png`, `BB28` |
| BB28 | AC42, AC73 | The same for Kirim Absen. | "Absen belum terkirim" and Kirim Ulang. Nothing is sent later. | "Mengirim..." stays. The request leaves by itself when the network returns. | FAIL (Q2) | `dbg-off1.png`, `dbg-off2.png` |
| BB29 | AC47 | Wait 123 seconds at Konfirmasi, then send. | Nothing is stored. The challenge renews. The next send works. | "Sesi absen berakhir. Lokasi dibaca ulang.", then one punch. | PASS | `exp-renewed.png` |
| BB30 | AC84 | Split day with three periods, Clock In and Clock Out of period 1. | Period 1 Selesai, 2 Berikutnya, 3 Belum dibuka, button Absen Masuk. | As expected. | PASS | `split-next.png` |
| BB31 | AC16 | Late Clock In on the split day. | The screen shows the stored late minutes. | "Terlambat 63 menit", equal to the record. | PASS | `split-late.png` |
| BB32 | AC24 | Search the screen for potongan, denda, sanksi. | None. | None. | PASS | `BB63` |
| BB33 | AC25 | Open the day sheet. | Original and effective times. | Both show with the zone label. | PASS | `happy-sheet.png` |
| BB34 | AC38 | Tap Lihat Foto Masuk. | The own selfie loads. | It loads. | PASS | `BB17` |
| BB35 | AC22 | History of December with 10 days of every status. | 8 Lengkap, 3 Terlambat, 1 Lupa Pulang, and every status in words. | As expected. | PASS | `hist.png` |
| BB36 | AC22 | A month without records, and a failed read. | An empty text. Muat Ulang works. The next month is off at the current month. | As expected. | PASS | `hist-empty.png`, `hist-error.png` |
| BB37 | AC63 | A WITA day and a night shift in the history. | 08:55 - 17:35 WITA and 22:03 - 06:10 WIB. | As expected. | PASS | `BB55`, `BB54` |
| BB38 | AC84 | A split day in the history. | P1, P2, and P3 with their times, also for a screen reader. | Round 1: "P108:00". Rerun: "P1 08:00 - 10:00 WIB". | PASS | `hist.png` (Q6) |
| BB39 | AC72 | Log out, then list the Cache Storage. | Empty. | Empty. No personal key in Web Storage. | PASS | `BB66` |
| BB40 | - | Open the screen with no session. | The login page. | `/login?next=%2Fme%2Fattendance` | PASS | `BB67` |
| BB41 | - | Absensi and Riwayat at 360, 390, and 430 px. Absensi at 200 percent text. | No sideways scroll and no cut text. | None. | PASS | `BB56`, `BB64`, `BB65` |
| BB42 | - | axe-core (WCAG 2 A and AA) on Lokasi, Konfirmasi, history, the day sheet, and five day states. | No violation. | None after the fix of Q5. | PASS | `BB4`, `BB25`, `BB57`, `BB58` |
| BB43 | - | Keyboard: open the day sheet with Enter, close it with Escape. | Focus returns to the row. | It opens and closes. Focus goes to the page body. | FAIL (Q9) | `BB59` |
| BB44 | - | Every control is 44 px or higher (DESIGN.md → Checklist). | 44 px. | The privacy link is fixed (Q5). The Close icon is 16 px (Q7). | FAIL (Q7) | `BB3`, `BB42b` |
| BB45 | - | Page errors during a full day. | None. | One hydration mismatch at a cold load. The base version has it too. | FAIL (Q8) | `BB18` |
| BB46 | - | Pixel compare of 7 HR pages with the base version at 1440 px. | No difference. | 0 px on `/`, records, geofences, anomalies, schedule patterns, employee, and calendar. | PASS | `bo-new_*.png`, `bo-base_*.png` |
| BB47 | - | Submit the login form before its script is ready. | No password in the URL. | The browser opens `/login?identifier=...&password=...`. | FAIL (Q3) | `BB68` |

First comparisons of geofences and anomalies differed, because a filter still loaded. They are equal after the load ends.

## White box

Tests are in `apps/web/src/test/attendance/`. Code is in `apps/web/src/features/attendance/`.

| ID | BR or X | Code location (path:line) | Test that proves it | Result | Note |
|---|---|---|---|---|---|
| WB1 | BR1, BR3 | `today.logic.ts:156` (`actionBarState`) | `turns the button off before the window opens and names the opening time (AC1)` (`attendance-today-page.test.tsx`) | PASS | The test builds an answer with a button kind. The real API sends NONE (Q10). |
| WB2 | BR4 | `components/history/history-row.tsx:17` | `shows one row for a split date with one line for each period (AC84)` (`history-view.test.tsx`) | PASS | RED before the fix of Q6. |
| WB3 | BR4 | `components/today/today-times.tsx:44` | `a lost answer keeps the key, so the next tap is a replay and not a second break (BR4)` (`attendance-today-page.test.tsx`) | PASS | |
| WB4 | BR6 | `components/punch-flow/punch-steps.tsx:47` | `blocks Lanjut when the accuracy is above the limit of the server, and says so (AC7)` (`attendance-today-page.test.tsx`) | PASS | |
| WB5 | BR8, BR9 | `today.logic.ts:117` (`headerLines`) | `shows the Area WFA name and 'Bebas lokasi' for a WFA day` (`today.logic.test.ts`) | PASS | |
| WB6 | BR13 | `today.logic.ts:187` (`earlyLeaveMinutes`) | `counts the whole minutes before the planned end`; `is zero at or after the planned end` (`today.logic.test.ts`) | PASS | |
| WB7 | BR14 | `components/today/today-times.tsx:44` | `shows the times of the record and the break total` (`attendance-today-page.test.tsx`) | PASS | |
| WB8 | BR19 | `history.logic.ts:129` (`monthCounts`) | `counts days, not periods: complete, late, and without a Clock Out` (`history.logic.test.ts`) | PASS | |
| WB9 | BR20 | `history.logic.ts:122` | `shows BREAK_OVER and MISSING_CLOCK_OUT by name and hides every other kind` (`history.logic.test.ts`) | PASS | |
| WB10 | BR2 | `history.logic.ts:103` (`dayLines`) | `shows the time in the zone that the API names for the day, and the label of that zone, never the zone of the browser` (`history.logic.test.ts`) | PASS | |
| WB11 | BR26 | `components/today/attendance-today-page.tsx:87` | `shows the privacy banner with its link and turns the button off (AC36)` (`attendance-today-page.test.tsx`) | PASS | RED before the fix of Q5. |
| WB12 | BR27, BR47 | `components/history/punch-evidence.tsx:14` | `loads no evidence until the employee taps a photo button (BR47)`; `never puts a javascript: URL into an img` (`history-view.test.tsx`) | PASS | |
| WB13 | BR31 | `apps/web/src/hooks/use-command-outcome.ts:116` | `an offline phone shows 'belum terkirim' and also offers Kirim Ulang (AC42)` (`use.attendance-punch-flow.test.tsx`) | FAIL | Q2. The test sets `navigator.onLine` only. The browser also fires an `offline` event, and then TanStack Query holds the send. |
| WB14 | BR37 | `components/punch-flow/punch-steps.tsx:73` | `has no file input at the step Foto (AC49)` (`attendance-today-page.test.tsx`) | PASS | |
| WB15 | BR39 | `apps/api/internal/modules/attendance/punch_handler.go:64` | `TestNonMobileAgentAC51` (`apps/api/internal/modules/attendance/punch_test.go`) | FAIL | Q1. The test sets the header `User-Agent`. The BFF sends the browser agent in `X-Client-User-Agent`. |
| WB16 | BR48 | `components/punch-flow/punch-steps.tsx:219` | `refuses a note shorter than 10 characters at the field and sends nothing (BR48)`; `keeps a note with markup as plain text and sends it unchanged (AC69)` (`attendance-today-page.test.tsx`) | PASS | |
| WB17 | BR48 | `apps/api/internal/modules/attendance/punch.go:238` | `names the zone only when the server says OUT_OF_ZONE` (`attendance-today-page.test.tsx`) | FAIL | Q4. The error of the API holds no `zone_result`, so the branch never runs. |
| WB18 | - | `shift-bar.logic.ts:24` (`shiftBar`) | `draws the recorded hours from Clock In to Clock Out`; `handles a shift over midnight`; `draws nothing for a plan that does not parse or has no length, and ignores a record that does not parse` (`shift-bar.logic.test.ts`) | PASS | |
| WB19 | - | `apps/web/src/styles.css:99` (`.attendance-surface`) | No test. BB46 compares the pages. | PASS | The new values exist only inside the class. |

Suites:

| Suite | Commit | Result |
|---|---|---|
| Web conventions, arch, typecheck, verify-greps | `8b202ceb` | 0 error, 0 warn; arch 22 passed; exit 0; no hit |
| Web `test:logic` | `3c8c05ad` | 2836 passed, 274 files |
| Web `test:ui` | `3c8c05ad` | 2252 passed, 191 files |
| Web `build` | `3c8c05ad` | exit 0 |
| Go `go test -race -count=1 ./...`, own database and Redis | `19f9c08a` (same `apps/api`) | exit 0: 55 of 55 test packages ok, 0 failed |

## Security evidence

| File | Status line | High or medium closed? |
|---|---|---|
| `docs/reviews/2026-12-25-attendance-mobile-redesign-security.md` | PASS | No finding in the diff. Q1 and Q3 are outside the diff. |

## Code review

| Record | Target | Verdict | Open items |
|---|---|---|---|
| - | - | - | Not run. The plan has no code-review record of another model family. |

## Findings

| ID | Severity | Finding | Status |
|---|---|---|---|
| Q1 | High | The API reads the browser of a punch from `User-Agent`, but the BFF is the caller, so the value is `node`. Every punch gets NON_MOBILE_AGENT. With the first Settings value FLAG, every employee must type a note at every punch. With REFUSE, nobody can punch. The stored user agent is useless as evidence. `platform/devicesession/device.go:27` reads the correct header. | fixed in `01bc3724` (PR #135); see Follow-up 2026-12-26 |
| Q2 | High | An action tapped offline waits in memory and leaves by itself when the network returns (`networkMode: 'online'`). BR31 forbids a queue. The stored time is the time of the return, not of the tap. A break tapped offline is stored late with no message. The hook is shared with other forms. | fixed in `4aae362e` (PR #137); see Follow-up 2026-12-26 |
| Q3 | Medium | A submit of the login form before its script is ready is a GET. The identifier and the password go into the URL, the browser history, and the server access log. | fixed in `6829c1b2` (PR #138); see Follow-up 2026-12-26 |
| Q4 | Medium | The zone result never reaches the employee. `NOTE_REQUIRED` holds no `zone_result`, and `/me/today` answers READY after a punch. The contract and `ui.md` promise IN_ZONE or OUT_OF_ZONE. | fixed in `dc53ea3b` (PR #136); see Follow-up 2026-12-26 |
| Q5 | Low | The link Buka Pemberitahuan Privasi was 16 px high and failed the contrast on the warning strip. | fixed in `8b202ceb` |
| Q6 | Low | The period prefix had no space before the time ("P108:00" for a screen reader). | fixed in `8b202ceb` |
| Q7 | Low | The Close icon of the shared Sheet and Dialog is 16 px, and its name is the English word "Close". A fix changes the backoffice too. | open, on `staging` too |
| Q8 | Low | A cold load of `/me/attendance` gives a hydration mismatch: the server renders the skeleton and the browser already has the data. React repairs it. | open, on `staging` too |
| Q9 | Low | After the day sheet closes, the keyboard focus goes to the page body. | open, on `staging` too |
| Q10 | Low | `ui.md` promises a disabled button with a reason. The API sends the action NONE, so only the reason shows. Decide which one is right. | open, on `staging` too |

## Sign-off

- QA: kujangga, 2026-12-25 (run by claude:opus-5.6)
- Black box (solo mode: the user): PENDING

## Follow-up 2026-12-26

Four bugfix PRs closed Q1 to Q4 on `staging`. This section checks them again on `staging` at `3a7fa0d8`.
The rows above stay as the record of the run on `3c8c05ad`.

| Finding | Fix | Merge commit |
|---|---|---|
| Q1 | The punch handler reads the browser agent through `devicesession.DeviceFrom(r).UserAgent` (header `X-Client-User-Agent`) | `01bc3724` (PR #135) |
| Q2 | The shared command hook uses `networkMode: 'always'` and ends an offline attempt as not sent | `4aae362e` (PR #137) |
| Q3 | The login form uses `method="post"`, and the submit button stays disabled until the page is hydrated | `6829c1b2` (PR #138) |
| Q4 | `NOTE_REQUIRED` carries `details.zone_result`, and `/me/today` takes `zone_state` from the last punch | `dc53ea3b` (PR #136) |

### White box again

| ID | BR | Code location (path:line) | Test that proves it | Result | Note |
|---|---|---|---|---|---|
| WB13 | BR31 | `apps/web/src/hooks/use-command-outcome.ts:125` | `R3-H2: an offline submit ends uncertain and keeps the claim, so a second hook on the slot sends nothing and nothing leaves when the network returns` (`apps/web/src/test/hooks/use.command-outcome.test.tsx`) | PASS | Q2. `test:logic` on the two hook files: 68 passed |
| WB15 | BR39 | `apps/api/internal/modules/attendance/punch_handler.go:65` | `TestPunchStoresClientAgentAC51` (`apps/api/internal/modules/attendance/punch_test.go`) | PASS | Q1. `TestNonMobileAgentAC51` and `TestNonMobileAgentRefusedAC51` pass too (`go test -race -count=1`) |
| WB17 | BR48 | `apps/api/internal/modules/attendance/punch.go:240` | `TestOutOfZoneNeedsANoteAC11AC68` (`punch_test.go`); `names the zone only when the server says OUT_OF_ZONE` (`attendance-today-page.test.tsx`) | PASS | Q4. `TestTodayZoneStateFollowsTheLastPunch` passes too. `test:ui`: 1 passed |

### Black box again

**Environment.** Commit `76a2cdd2` (no change under `apps/` or `packages/` against `staging` `3a7fa0d8`). Real Go API, worker, BFF, and
MinIO on `hris_qa_rerun`, a copy of the development database. Headless Chromium (Playwright), Pixel 7 profile, 412 px,
fake camera with one video file per punch, emulated position. Harness, saved assertions (`results.tsv`), and screenshots:
`.design-board/qa/attendance-mobile-rerun/` (gitignored). The user said yes to the browser run at the Plan stop (2026-12-26).

**Fixtures.** Through the API as the superadmin: company, location in Asia/Jakarta, geofence version with one zone of 100 m,
division and role, FIXED pattern 08:00–22:00, company schedule assignment, and two FULL_WFO employees with accounts from a
redeemed account link. Through SQL on the copy only: the period start of the pattern and the assignment moved to 2026-12-26,
because the API refuses a start date of today (`START_BEGUN`). `go run ./cmd/migrate seed-atasan` added the approval
workflow; without it, the out-of-zone send got a 500 ("no effective workflow version", a fixture gap, not a product finding).

| ID | Clause | Expected | Actual | Result | Evidence |
|---|---|---|---|---|---|
| BB13 | a | Nothing is stored. | The note step opened. An empty note was refused. 0 punches and 0 attempts for the employee after both sends. | PASS | `BB13-ooz-note-step.png`, `BB13_BB14b.json` |
| BB13 | b | The step says that the point is outside the titik absen. | "Lokasi kamu di luar titik absen. Tulis catatan sebelum absen dikirim." | PASS | `BB13-ooz-note-step.png` |
| BB14 | a | "Di dalam titik absen" after a punch in the zone. | "Titik absen siap" before, "Di dalam titik absen" after the Clock In (stored IN_ZONE). | PASS | `BB14a-BB18-after-inzone-clockin.png`, `P1.json` |
| BB14 | b | "Di luar titik absen" after a punch outside the zone. | "Di luar titik absen" after the Clock In with a note (stored OUT_OF_ZONE, 1112 m). | PASS | `BB14b-after-ooz-clockin.png`, `BB13_BB14b.json` |
| BB18 | a | No NON_MOBILE_AGENT flag. | 3 phone punches; NON_MOBILE_AGENT is in none of their flags. | PASS | `db-punches.txt`, table `attendance_punches` |
| BB18 | b | The phone user agent is stored. | All 3 rows store the Pixel 7 Chrome user agent, equal to `navigator.userAgent`. | PASS | `db-punches.txt`, `P1.json` |
| BB20 | a | No note step. | Absen Pulang in the zone from the known device: one send, no note step; stored CLOCK_OUT IN_ZONE, no flag, no note. | PASS | `BB20-inzone-no-note.png`, `BB20.json` |
| BB27 | a | "Not sent" shows. | "Istirahat belum terkirim. Periksa jaringan lalu coba lagi." It still shows 20 s after the network returned. | PASS | `BB27-offline-break.png`, `BB27-after-online.png` |
| BB27 | b | Nothing is sent later. | 0 break rows before and 20 s after the network returned; after it, only the today read was sent. | PASS | `BB27.json` |
| BB28 | a | "Absen belum terkirim" and Kirim Ulang. | "Absen belum terkirim. Periksa jaringan lalu coba lagi." and a visible Kirim Ulang button. | PASS | `BB28-offline-kirim-absen.png` |
| BB28 | b | Nothing is sent later. | 0 CLOCK_OUT rows before and 20 s after the network returned; no punch request after it. | PASS | `BB28-after-online.png`, `BB28.json` |
| BB47 | a | No password in the URL. | Scripts blocked: the form is `method="post"` and the submit button is disabled, so a tap and Enter send nothing. A forced `form.submit()` sends a POST. No URL of 14 requests holds the identifier or the password. | PASS | `BB47-login-before-script.png`, `BB47-forced-native-submit.png`, `BB47.json` |

**Deviations.**
1. BB20 uses the second punch of the phone. The first punch of a new device always gets NEW_DEVICE and a note step (AC50, AC70).
2. The first punch (BB14a, BB18) also got STALE_LOCATION from the harness: Chromium stamps the emulated position when it is set.
   The later punches set the position again when the challenge arrives, and none got STALE_LOCATION. No clause of BB14a or BB18 depends on that flag.
3. BB27 and BB28: the browser logs no request while it is offline. "Nothing is sent later" rests on the requests after the
   network returned and on the row counts.

**Result of the follow-up.** Every row of Q1 to Q4 passes again. BB43 (Q9), BB44 (Q7), and BB45 (Q8) still fail on low
findings, so the Result stays FAIL (`docs/qa/README.md` → Findings and result). A PASS needs a fix of Q7 to Q9 or the user's acceptance of them.

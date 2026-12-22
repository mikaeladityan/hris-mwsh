# Attendance

Status: discovery in progress (2026-12-23, solo mode). Round 1 questions wait for the user. No design, no plan, no code yet.
**QA is mandatory for this module** (user decision 2026-12-23): black box per AC, white box per BR, every abuse case, and the full local verify before the merge. Security and best practice are mandatory too. See "Threat model".
Owner modules (target): backend `apps/api/internal/modules/attendance/`, contract `packages/contract/openapi/paths/attendance.yaml`, form schemas `packages/shared/src/attendance/`, frontend `apps/web/src/features/attendance/`
Base path (target): `/api/app/attendance`. The self-service routes of an employee go in module `me` (same rule as `GET /api/app/me/schedule`).
Plans: none yet. The build waits for the contract lock of `schedule` (user decision 2026-12-23).
Branch: `feature/attendance` (from `staging`). Tier: Full. Design scope: `product` (several slices, one module).

UI names: the employee pages are mobile only, in the employee shell (ADR 0039 on `feature/schedule`). The word list of DS-W06 to DS-W11 applies to every UI text.

## Purpose

Attendance records when an employee starts and ends work, and where. It compares each record with the
planned work of `schedule` and the calendar. HR and the Atasan (manager) review the exceptions.
Payroll, leave, and overtime read the result.

## Problem and impact

- **Problem.** HRIS has no attendance record. `schedule` can say when an employee must work. Nothing says when the employee did work. Late arrival, missing clock-out, and work from anywhere (WFA) are not visible.
- **Who has it.** The employee (needs a fast, clear clock-in on a phone). The Atasan (needs the exceptions of the team). HR (needs a trusted record, corrections with a reason, and the data for payroll).
- **Outcome.** An employee clocks in and out on a phone with GPS, a live selfie, and the server time. The system judges each day against the planned work answer. HR and the Atasan see only the exceptions. Every correction has a reason and an audit line.
- **Success signal.** (1) Each working day of an active employee has one daily status without a manual step. (2) A correction never changes an original punch. (3) A selfie or a GPS point is never shown to a person without a permission and an audit line. (4) No business value is in code.
- **Non-goals (proposed).**
  - Payroll money, deductions, and fines. Attendance never creates a sanction (legacy HRIS PRD §7.6).
  - Leave balance and the leave request flow (`leave`).
  - Overtime orders and verified overtime (`overtime`). Attendance gives the worked time only.
  - The weekly grid, patterns, and the calendar (`schedule`, `calendar`).
  - The request workflow itself (Permohonan). Attendance applies an approved request.
  - A native app, face matching, and detection of mock location (Q11, legacy OD-02).
  - Hardware machines and QR codes in the first slice (Q1).
- **Affected modules and data.** `schedule` (reader, port), `calendar` (reader), `organization` and Settings (locations, zone, geofence data, parameters), `employee` (account link, join and exit date), `privacy-notice`, `notification`, `activity-log`, `storage` (S3), `jobs` (River), Permohonan, `overtime`, `leave`, `payroll`. New data: attendance records, punches, geofences, corrections, retention marks.

## Codebase findings

Method: CodeGraph is not needed for a docs-only pass. The reads used `git show` on the other branches and plain file reads. Branch designs are not code: the rows below say `designed` when the source is a branch design.

### Exists (on `staging`)

- `locations` has `time_zone` (IANA) and no coordinates and no radius: `apps/api/migrations/00003_settings.sql:81`, `:89`; `docs/modules/settings/data.md:73`. `docs/modules/settings/README.md:319` (Q6) and `docs/modules/organization/README.md:34` say that geofences are a separate PRD row. **A geofence table does not exist.**
- The storage client has `Put`, `Delete`, `PresignGet` for private objects: `apps/api/internal/platform/storage/storage.go:86`, `:95`, `:104`. The selfie reuses it (skill `file-upload`).
- River jobs run in `cmd/worker` (`apps/api/internal/platform/jobs/jobs.go`). The retention job and the 15-minute status job use it (ADR 0034).
- `apps/web/public/manifest.json` exists. The service worker does not.
- There is no `attendance` module, no leave module, no overtime module, no Permohonan module in `apps/api/internal/modules/`.
- Backlog rows of attendance: `docs/prd/README.md:83` to `:97`. Removed rows: #22 (one primary device), #28, #54 (offline packages): `docs/prd/README.md:130`, `:132`, `:134`.

### Designed on other branches (not built)

- **Schedule reader** `platform/plannedwork` (`feature/schedule`, `docs/modules/schedule/README.md`): BR19 (answer: status, local start and end, zone, break minutes and paid flag, ids of assignment, pattern version, roster entry, calendar entries), BR47 (`work_mode` WFO, WFA, or null; `wfa_area` id and name), BR7 (work date = local date of the start; a night shift is one occurrence on its start date), BR8 to BR10 (calendar OFF, WORK, HALF), BR20 (Settings: attendance window before and after the start, flexible limits, break limit).
- **Attendance port** (schedule BR34, AC69, AC70): `platform/plannedwork` declares a port that answers, for a batch of employee-and-date pairs, which pairs have attendance. `attendance` implements it. `internal/app` wires it. Schedule answers 422 `ATTENDANCE_EXISTS`. How a parallel clock-in waits for a roster save is open (schedule assumption A10). This module owns the answer.
- **WFA area** (schedule BR49): a Data Master reference list `wfa_area` (code, name, active, order). Schedule stores the id only. Coordinates and radius belong here.
- **Employee shell** (ADR 0039): route group `(employee)`, mobile only, bottom navigation, a banner slot, a manifest, no service worker. ADR 0039 §8: "the service worker comes with `attendance`".
- **Calendar reader** (`feature/calendar-privacy`, `docs/modules/calendar/README.md` BR12, BR13, BR28): live entries per location and employee type; effect OFF, WORK, or HALF with work-from and work-until bounds.
- **Privacy notice** (PRD row at `docs/prd/README.md:82`): versioned notice and employee acknowledgement before normal attendance. Kept against legacy PRV-01.
- **CSV import platform** (`feature/csv-import-platform`, `/tmp/next/import-common.md`): preview, review, River job, template, formula guard. Reuse when an import fits.

### Legacy input (legacy HRIS PRD)

- §6.1 geofence per department with zones (lat, lng, radius 1 to 10,000 m, boundary counts inside) or a flexible mode with no zone check; accuracy limit 50 m; a used version is locked. §6.2 exception per employee for a date range, with a reason.
- §7.1 clock-in: GPS first, then live selfie, server time; one clock-in per work date; window from 3 hours before the start to the end of the shift; out-of-zone is saved with a flag and opens a request.
- §7.2 clock-out until 06:00 next day; a dialog states the hour shortfall; no word "fine" in any text.
- §7.3 late and early-leave minutes, rounded up; no tolerance, no grace, no deduction. OD-17 (flexible window) is open in the legacy.
- §7.4 break buttons, 45 minutes general allowance, a flag above it, no deduction.
- §7.5 original time never changes; effective time changes only by correction.
- §7.6 anomalies, recomputed every 15 minutes and on change; "absent" is set by HR by hand.
- §7.7 history per month, filters, 2,000-row cap; selfie and GPS of another person only on the detail page, each opening audited.
- §8.1 to §8.3 requests (kinds, reason 10 to 1,000 characters, attachment up to 5 MiB), decision by the Atasan, re-submit once, HR direct correction with a reason.
- §10 overtime orders by the Atasan, HR verifies the intersection of the order and the punches.
- §11.5 data pull up to 366 days, no selfie, no GPS, no original time.
- §15.3 retention: selfie and GPS removed 6 months after the work date unless an open request refers to them.
- §17 server time is official; times stored in UTC and shown in the location zone.
- Legacy decisions CAS-11, PRV-03, PRV-06, ATT-16, ATT-17: see the rows in the backlog; the user changed some (below).

### Practice (research, 2026-12-23; vendor pages are marketing, so each row is a hint, not proof)

- Practice: Talenta Live Attendance sets a radius per branch. The default is 80 m when the company sets none. The range is 50 to 1,000 m. One employee can have several work locations. A clock-in outside the radius is sent with a reason and waits as pending for the Atasan or HR. Selfie is required or optional per team. Face matching and a liveness check exist. The app asks the user to switch off mock location. The offline mode stores the punch and syncs later, but GPS validation needs a connection. Sources: <https://help-center.talenta.co/hc/en-us/articles/12173252263833>, <https://help-center.talenta.co/hc/en-us/articles/9288650157465>, <https://www.talenta.co/solusi/absensi-mobile/>. The two radius figures conflict between pages. [Likely]
- Practice: Gadjian lets HR approve or reject a selfie photo, restricts a punch to spots that admin sets, links attendance to shift, late, and overtime, and has digital overtime orders. The pages found do not describe corrections. Source: <https://www.gadjian.com/en/features/aplikasi-mobile-karyawan>. [Likely]
- Practice: Jibble combines selfie face recognition, geofence, kiosk, and an offline mode that syncs later. All claims are vendor pages. Source: <https://www.jibble.io/offline-attendance-app>. [Guessing] for offline GPS behavior.
- Practice: Deputy runs auto-rounding every 15 minutes, skips manual timesheets and auto-closed ones, and may auto-close a timesheet that stays open (for example after 23 hours). Eddy changed from auto clock-out after 12 hours to a "missing punch" mark that stays out of totals until corrected. Sources: <https://help.deputy.com/hc/en-au/articles/4689509976463>, <https://eddy.com/product-updates/missing-punch-indicators-for-time-tracking/>. Nothing was found for Homebase and BambooHR missing clock-out rules. [Likely]
- Practice: overtime limit is 4 hours a day and 18 hours a week, with rest-day and holiday overtime handled apart. Standard time is 7 hours a day (6-day week) or 8 hours a day (5-day week), 40 hours a week. Sources: PP 35/2021 Pasal 26 and Pasal 21 to 22, <https://peraturan.go.id/files3/pp-no-35-tahun-2021_asli.pdf>; <https://www.hukumonline.com/klinik/a/batas-dan-regulasi-lembur-perusahaan-cl4293/>. Secondary sources disagree on whether the cap covers rest-day overtime. Read Pasal 26 and 31 before design. [Likely]
- Practice: a break of at least 30 minutes after 4 hours of continuous work comes from UU 13/2003 Pasal 79 (schedule BR10 cites it). The search did not show it inside PP 35/2021. Read the article before design. [Likely]
- Practice: a face image is biometric and specific personal data under UU 27/2022. Processing needs explicit consent and a stated purpose. These are practitioner readings, not tested cases. Sources: <https://jdih.komdigi.go.id/produk_hukum/view/id/832/t/undang-undang-nomor-27-tahun-2022>, <https://www.hukumonline.com/berita/a/poin-poin-penting-bagi-tim-hr-dalam-melaksanakan-isi-uu-pdp-lt65587caf9a370>. The search also names PP 33/2026 as an implementing regulation; its content is not verified. [Guessing] on PP 33/2026.
- Practice: a web page cannot read the "mock location" flag of a phone. It can check consistency (IP region against GPS, speed between two points). Vendor SDKs that catch mock GPS need a native app. Sources: <https://fingerprint.com/blog/location-spoofing-detection/>, <https://pctechmag.com/2026/08/how-websites-detect-geolocation-spoofing-and-location-mismatches/>. Vendor claims. [Likely]
- Practice: a browser selfie check catches printed photos and screen replay. It does not catch a virtual camera that injects video through `getUserMedia`. A liveness certificate (ISO/IEC 30107-3) covers physical attacks only. Sources: <https://mojoauth.com/blog/injection-attacks-virtual-cameras-selfie-recovery>, <https://www.iso.org/standard/53227.html>. [Likely]
- Practice: Background Sync is not available on Safari for iOS (caniuse: not supported up to Safari 26.5). Background work on iOS stops after about 30 seconds. An offline punch queue on a PWA must sync when the app is open. Sources: <https://caniuse.com/wf-background-sync>, <https://developer.apple.com/forums/thread/767029>. [Certain] for the caniuse row; [Likely] for the 30-second note.

### Not found / gaps

- No Permohonan module row in `docs/prd/README.md` on this branch. Schedule's UX answer UX-Q7 asks for one. It may live on `feature/schedule`. This discovery does not add it, to avoid a merge conflict. The coordinator must confirm.
- The company form FRM-IT-07 (`/tmp/next/form-it/form-jadwal-it.pdf`) has no text layer in this environment. The description in `/tmp/next/schedule-ux-answers.md` UX-Q8 is the source: Thursday is WFA near "Office 1" and "Manukan". This module needs a zone for that area.
- Value shapes of stored columns: no attendance column exists. No dev-database query applies yet.
- Number of accounts that hold a future key: none exist. No count applies yet.

### Recommendation

Build attendance in four slices in this order. Each slice has its own plan:

1. **Geofence data and admin.** Zones per work location, versioned, with the per-employee exception, and the zones of the WFA area.
2. **Clock-in and clock-out, breaks, daily status, history, and the attendance port.** The employee pages, the first service worker decision (Q10).
3. **Anomaly queue and corrections.** Needs Permohonan for the employee request. HR direct correction can ship before it.
4. **Retention, privacy gate, and data pull.**

## Weak points of the request

1. **[Certain]** Offline conflicts with a user decision. Backlog row #54 was removed on 2026-12-23 ("a network failure goes through a manual attendance request", legacy ATT-17). The same day, the user wrote that the service worker comes with attendance. Q10 asks which one holds.
2. **[Certain]** The geofence has no home. `locations` has no coordinates. The user decided "per work location", and the WFA area is a reference-list item that stores only an id (schedule BR49). A radius for "near Office 1 and Manukan" needs a zone table that can attach to a location or to a WFA area. Q2 asks.
3. **[Certain]** A browser cannot detect fake GPS (native app only). The legacy left this open (OD-02). The product is a web app (ADR 0033). Any "anti-fake" rule is a flag for review and never a block. Q11 asks.
4. **[Likely]** The legacy clock-out rule "until 06:00 next day" breaks a night shift that ends at 06:00: a punch at 06:10 would be refused. The legacy dropped midnight shifts (DIBUANG ATT-04). The user kept them in `schedule`. The cut-off must relate to the planned end. Q6 asks.
5. **[Likely]** The legacy break rule (45 minutes for everyone, buttons) and the schedule design (break minutes per pattern, a paid flag, BR19, BR59) give two answers for "how long may a break be". Q7 asks.
6. **[Likely]** A photo of a face is biometric data (UU 27/2022). The legacy retention is 6 months. The privacy notice module is kept. A clock-in without an acknowledged notice would collect data without the stated purpose. See BR26 and Q9.
7. **[Likely]** The module is too big for one plan: about 36 rules. Split in slices (see Recommendation) and state the plan order at the Ready stop.
8. **[Guessing]** The correction deadline "until the payroll period locks" (legacy §8.1) has no meaning now: payroll has no period. A Settings number of days replaces it until payroll exists (Q8).
9. No conflict found with `docs/product-context.md`. No organization boundary is added: the company access scope of ADR 0035 applies as it is (S09).

## Actors and permissions

Key names are proposals. `backend-auth` and the design fix the final names.

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| Employee | Clock in and out, start and end a break, read own history and own evidence, see own planned work | none (self-service in `me`: own rows only) | own rows | planned |
| Atasan | Read the daily status and the anomaly queue of the team; decide an employee request (through Permohonan); open the selfie and GPS of a request or an anomaly they review | `attendance:read`, `attendance:evidence:read`, Permohonan key | manager scope + company access list | planned |
| HR | Read all attendance; correct directly with a reason; set an absence; manage geofences and exceptions; pull data | `attendance:read`, `attendance:correct`, `attendance:geofence:manage`, `attendance:export`, `attendance:evidence:read` | company access list | planned |
| Admin | Same as HR; corrects the attendance of HR | the keys of HR | company access list | planned |
| Finance, IT | No attendance history, no evidence | none | - | planned |
| System (River job) | Rebuild daily status, delete expired evidence | none | all | planned |

A system position passes every permission check. Do not use it to show a 403 or a hidden control.

## Scope

In scope (slices of the Recommendation):

- Geofence zones per work location with versions and a per-employee exception; zones for a WFA area.
- Clock In, Clock Out, Start Break, End Break on the employee shell, mobile only.
- Daily status, history per month with filters, the anomaly queue.
- Corrections: HR direct correction; apply an approved Permohonan request.
- The attendance port of `schedule`.
- Retention of selfie and GPS, the privacy gate, the data pull.
- Settings category "Absensi" with every business value.

Out of scope: see Non-goals. Also out: reconciliation with the legacy attendance system and pilot monitoring (PRD row `docs/prd/README.md:91`) until a cutover plan exists. That row stays `idea` (ASSUMPTION A3).

## Threat model

User decision 2026-12-23: for attendance, QA is mandatory, and security and best practice are mandatory. The user names these risks: fake live location, race conditions, and many gaps that let a person change the data. This section is the threat model. It uses STRIDE (Spoofing, Tampering, Repudiation, Information disclosure, Denial of service, Elevation of privilege) for the grouping and the OWASP Web Security Testing Guide (business logic and process timing, WSTG-BUSL-04) for the race cases. Every control has a rule (BR), an example (AC), and an abuse case (AB) in the tables below, so a test proves it.

### The honest limit of a web app (PWA)

**[Certain]** A web page cannot read the Android "mock location" flag and cannot ask Google Play Integrity for a device verdict. Both need native Android code. A browser geolocation value can be replaced by a developer tool, an extension, or a rooted phone, and the server cannot tell. **[Likely]** A "live selfie" in a browser stops a printed photo and a screen replay at best. A virtual camera that injects video through `getUserMedia` passes a liveness check, and a liveness certificate (ISO/IEC 30107-3) covers physical attacks only. **[Likely]** Every control for these two threats is a signal and a review step. None of them is a guarantee. The only full answer is a native wrapper (TWA or Capacitor) with a signed device verdict: it is a separate project and out of scope here (Q11 asks).

Sources: Android `Location.isMock` and Play Integrity need a native app (<https://developer.android.com/google/play/integrity/overview>; Google says the verdict works best with other signals, not alone); a rooted device can hide the mock flag (<https://dev.to/alex_g_aeeb05ba69eee8a4fd/flutter-security-why-ismocklocation-is-dead-in-2026-and-how-to-fix-it-2odn>, opinion); Chrome DevTools can override geolocation with any coordinates (<https://developer.chrome.com/docs/devtools/sensors>); a site can only score consistency of several signals (<https://fingerprint.com/blog/location-spoofing-detection/>, vendor); a browser selfie check does not stop injected video (<https://mojoauth.com/blog/injection-attacks-virtual-cameras-selfie-recovery>, vendor); buddy punching practice is device binding, a new-device alert, and a manager review, and vendors differ on "block" or "flag" (<https://www.shoplworks.com/en/blog-insight/proxy-attendance-prevention-app-jun>, <https://timeero.com/post/stop-buddy-punching-face-recognition>, vendor pages); race conditions are a timing flaw that code review and parallel tests find (<https://wiki.owasp.org/index.php/Reviewing_Code_for_Race_Conditions>, <https://amandaguglieri.github.io/hackinglife/OWASP/WSTG-BUSL-04/>, a mirror of WSTG v4.2: check the official text).

### Threats, controls, and residual risk

Residual: Low, Medium, High after the control. "PWA limit" says what a web app cannot detect. The business choice goes to the user (Q3, Q11).

| ID | STRIDE | Threat | Control (rules) | PWA limit and residual | Options and recommendation |
|---|---|---|---|---|---|
| T1 | S | Mock location app, emulator, or rooted device gives false GPS | Accuracy limit (BR6); zone check (BR7 to BR9); impossible-travel flag (BR32); stale-location flag (BR36); review queue (BR20); evidence kept for review (BR25) | A web app cannot see the mock flag or the device state. Residual **High** for a determined user | (1) Flag and review (recommended). (2) Refuse on a signal: more false refusals from GPS drift. (3) Native wrapper with a device verdict: a later project |
| T2 | S | Browser geolocation override (DevTools sensors, an extension, a desktop browser) | Employee pages are mobile only (ADR 0039); desktop or unknown user agent gets the flag NON_MOBILE_AGENT (BR39); IP and GPS consistency signal (BR32) | The user agent and IP are spoofable. Residual **High** | Flag (recommended); refuse a non-mobile agent (breaks a tablet) |
| T3 | S, T | Location replay: old valid coordinates, or coordinates captured at the office and sent from home | One-time server challenge per punch with a short life (BR36); the coordinates must be read after the challenge was issued (flag STALE_LOCATION) | The coordinates are sent by the client. A script that reads a fake fix after the challenge still passes. Residual **Medium** | Challenge plus flag (recommended); no challenge: simpler, replay is open |
| T4 | S | Photo replay: the same photo twice, a photo of a photo, a screen | Camera capture only, no file input (BR6); checksum compare across all punches (BR37); evidence review by HR and the Atasan (BR27) | A virtual camera injects video and no web check catches it. A photo of a photo passes a simple check. Residual **Medium to High** | Exact-duplicate flag plus review (recommended). Liveness SDK: vendor claim, adds cost, does not stop injection |
| T5 | S, R | Buddy punching and account sharing (a colleague punches with the phone or the login) | Random device id per install, flag NEW_DEVICE and SHARED_DEVICE (BR38); selfie review; one session rule of the auth module | Clearing storage creates a new device id. A face match is out of scope. Residual **Medium** | Flag a new or shared device (recommended); HR must approve a new device (more HR work, safer); no device record |
| T6 | T | Clock or time zone manipulation on the phone | The server time is the only time; the client sends no time; the zone comes from the location (BR2, BR16) | No limit. Residual **Low** | Server time only (no option) |
| T7 | T | Replay or duplicate submit of one punch | Idempotency key plus unique key (BR4); one-time challenge (BR36) | No limit. Residual **Low** | One key per punch (no option) |
| T8 | T, D | Race: double clock-in; clock-in against a roster lock; two corrections of one record; a correction against the retention job | Unique key and a lock with its own namespace (BR4, BR24); row version on each correction (BR42); the job skips a record with an open request or a running correction (BR25, BR42) | No limit. Residual **Low** | Atomic write plus row version (recommended); a long advisory lock only: it hides conflicts |
| T9 | T | Tampering with the request: another employee id, a zone result, a work mode, an unknown field | The server derives every result; the BFF sends only contract fields and the API refuses unknown fields (BR5, BR35, BR46) | No limit. Residual **Low** | Strict validation (no option) |
| T10 | I | IDOR on a record, a photo, or a request id; guessing object keys | 404 outside scope (BR27); random object keys with no employee id; presigned URL with a short life (BR47); each foreign opening audited | No limit. Residual **Low** | Short URL life, first value 60 s (Settings) |
| T11 | T, R, E | An HR user edits the record and leaves no trace, or reads evidence without need | The original time never changes (BR21, BR43); corrections are append-only with before, after, reason, actor (BR22); the activity log in the same transaction (BR34); HR cannot correct own record (BR22); separate keys to correct and to read evidence (BR27); a daily count of corrections per actor with an alert (BR44) | A person with database access or two colluding admins can still change data. Residual **Medium** | Append-only plus alert (recommended); two-person approval of each HR correction: the user removed maker-checker (CAS-07) |
| T12 | I | Retention: photos and GPS kept too long; a leak of biometric data (UU 27/2022) | Delete after 6 months (BR25); access only by key and scope (BR27); private storage and a sensitive data class (BR47); the privacy notice before the first punch (BR26); no face matching (BR37) | A backup copy and a failed delete job keep data longer. Residual **Medium** | 6 months (recommended, Q9); a failed delete retries and alerts HR (BR25) |
| T13 | D | A flood of punches or huge photos | Size limit, rate limit, a cap on refused attempts (BR45) | Rate limit is off in tests: QA checks 429 by hand. Residual **Low** | Settings numbers |
| T14 | R | An employee denies a punch ("I did not clock in") | The record stores server time, selfie, GPS, device id, IP; the employee sees a receipt; the log is append-only (BR5, BR21, BR43) | The evidence proves the account and the phone, not the person. Residual **Medium** | Keep the evidence for the dispute window (Q9) |
| T15 | I | A leak through the history list, the anomaly list, or the export | Scope on every list; export has no selfie, GPS, or original time (BR28, BR29); formula escape | No limit. Residual **Low** | No option |
| T16 | E | A user with a read key gets a write path (a missing `RequirePerm`) | Every route chains Authenticate, RequireActive, RequirePerm, Validate (S01); route test per key | No limit. Residual **Low** | Route parity test |

### QA and verification are mandatory for this module

User decision 2026-12-23 (verbatim intent): QA must run for attendance, and security and best practice must run, because the need is high and the gaps that allow data manipulation are many.

1. The module has a QA report in `docs/qa/`: a black-box case for every AC, a white-box check for every BR, and every abuse case AB. `QA report: n/a` is not allowed for this module.
2. The security review (`backend-security-review`, `frontend-security-review`) runs in the building session. The CODE review is by another model family.
3. The full local verify runs before the merge: the gates of `backend-verify` and `frontend-verify`, with the parallel race tests and the route tests. CI output alone is not enough for this module. The start bundle repeats this rule.
4. A race or abuse test that is flaky is a bug. A test is never skipped, weakened, or marked `.skip` to get green.
5. Each threat of the table has at least one AC and one AB. A new control gets its AC and AB in the same change.

## Business rules

Status values: `proposed` means a default that waits for the answer of the question in brackets. Sources: "legacy §" is the legacy HRIS PRD.

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | An employee clocks in only when the account and the employee are active and the planned work answer of the work date is a work day (not DAY_OFF, not NO_SCHEDULE_MATCH). | legacy §7.1; schedule BR19 | service | proposed (A1) |
| BR2 | The work date is the local date of the planned start in the zone of the location. Server time is the official time. The device clock is never used. All instants are stored in UTC. | schedule BR7; legacy §17 | service | planned |
| BR3 | Clock-in opens a Settings number of minutes before the planned start (first value 180) and closes at the planned end. Outside the window the answer is 422 and the screen points to a request. | legacy §7.1 (user decision); schedule BR20 | service + Settings | planned |
| BR4 | One Clock In and one Clock Out per employee per work date. The same idempotency key returns the first result. A second Clock In with another key answers 409 with the first time. Parallel requests give one record. | legacy §7.1, §17; S11, D03 | DB unique + service | planned |
| BR5 | A punch stores: server time, latitude, longitude, accuracy, a selfie object key and its checksum, the ids of the planned work answer that it used (schedule BR19), the geofence version, the work mode, and the zone result. The client sends coordinates and the photo only. It never sends a time or a result. | legacy §7.1; PRD row #23 (checksum) | service | planned |
| BR6 | A punch needs GPS accuracy at or below a Settings limit (first value 50 m) and a selfie taken live. A gallery file is refused. The selfie is a private S3 object. | legacy §6.1, §7.1; `file-upload` | service + FE | proposed (Q1) |
| BR7 | Work mode WFO: the GPS point must lie inside a zone of the active geofence version of the work location. A point exactly at the radius counts inside. | legacy §6.1; schedule BR47 | service | planned |
| BR8 | Work mode WFA without an area: no zone check. Selfie and GPS are still stored. | schedule BR47; legacy §6.1 (flexible mode) | service | proposed (Q2) |
| BR9 | Work mode WFA with an area: the GPS point must lie inside a zone of that area. | schedule BR47, BR49 | service | proposed (Q2) |
| BR10 | A punch outside the zone is stored with the flag OUT_OF_ZONE and a request to the Atasan opens by itself, unless the Settings action of BR40 is REFUSE. | legacy §7.1; Talenta help center | service | proposed (Q3) |
| BR11 | A geofence is a list of zones (name, latitude, longitude, radius in whole meters, 1 to 10,000, at most 100 per version). It is versioned by start date. A version that a punch used is locked. HR may give one employee another mode for a date range with a reason. An active exception wins. | legacy §6.1, §6.2; user decision 2026-12-23 | service + DB | proposed (Q2) |
| BR12 | Without a planned work answer or without a geofence version, Clock In is not available. The screen says why. | legacy §7.1; OD-18 open | service | proposed (A1) |
| BR13 | Late minutes = minutes from the planned start to the Clock In, rounded up, minus the tolerance. Early-leave minutes = minutes from the Clock Out to the planned end, rounded up, minus the tolerance. A negative result is zero. The tolerance is a Settings number (first value 0). | legacy §7.3; schedule BR20 | service | proposed (Q4) |
| BR14 | A break uses Start Break and End Break after Clock In and before Clock Out. One break is open at a time. The total is shown. A total above the allowance sets the flag BREAK_OVER. Nothing is deducted. | legacy §7.4; schedule BR19 | service | proposed (Q7) |
| BR15 | Clock-out closes at the planned end plus a Settings number of hours (first value 12) on the same occurrence. After it, the day gets the anomaly MISSING_CLOCK_OUT. Nothing closes the day by itself. | legacy §7.2; Eddy practice | service + job | proposed (Q6) |
| BR16 | A shift that crosses midnight is one occurrence on its start work date. Its Clock Out may have the next calendar date. Durations use UTC instants. | schedule BR7 | service | planned |
| BR17 | When the calendar effect of the date is HALF, the planned window is the one that the reader gives. Late and early-leave are judged against it. | schedule BR10; calendar BR28 | reader | planned |
| BR18 | On a day off, Clock In is not available. An overtime order opens it (the rule belongs to `overtime`; attendance reads the answer). | legacy §10 | service | proposed (Q5) |
| BR19 | The daily status is a projection. A River job rebuilds it every 15 minutes and on each change of the day. A rebuild gives the same result as the live write. | legacy §7.6; issue #24 | job + service | planned |
| BR20 | An anomaly has a kind (NOT_CLOCKED_IN, MISSING_CLOCK_OUT, LATE, EARLY_LEAVE, OUT_OF_ZONE, BREAK_OVER, BREAK_OPEN, ABSENT). It shows to the Atasan in scope and to HR until it is resolved. ABSENT is set by HR by hand. An anomaly never makes a deduction or a sanction. | legacy §7.6; issue #25 | service | planned |
| BR21 | The original time of a punch never changes. The effective time starts equal and changes only by a correction. Every calculation uses the effective time. | legacy §7.5 | DB + service | planned |
| BR22 | HR corrects the effective time, sets an absence, or closes a break, with a reason of 10 to 1,000 characters. The correction stores the value before, the value after, the reason, the actor, and the time. The out time must be after the in time. A break lies between in and out. No time lies in the future. HR cannot correct own attendance; Admin does. | legacy §8.3; user decision 2026-12-23 (#26) | service | planned |
| BR23 | An employee request for a correction goes through Permohonan. The Atasan decides. A rejected request may be sent once more with more information; HR decides last. An approved request calls an attendance service that writes a correction with the source "request". | legacy §8.1, §8.2; user decision 2026-12-23 | Permohonan + service | proposed (Q8) |
| BR24 | Attendance implements the port of `schedule`: for a batch of employee-and-date pairs, it answers which pairs have attendance. A pair has attendance when a punch or a correction exists. One call for a whole batch. A clock-in that runs in parallel with a roster save for the same pair gives one winner under a lock (the design assigns a namespace in the lock registry). | schedule BR34, AC69, AC70, A10 | port + lock | planned |
| BR25 | A daily job deletes the selfie object and the GPS columns of a punch when its work date is more than 6 months ago (Settings value), unless an open request refers to the punch. Times, flags, and corrections stay. The job writes the activity log. | legacy §15.3; PRV-03, PRV-06 | River job | proposed (Q9) |
| BR26 | An employee with an unacknowledged privacy notice that requires it cannot clock in. The answer is 422 `PRIVACY_NOT_ACKNOWLEDGED` and the shell banner links to the notice. | PRD row `privacy-notice`; UU 27/2022 | service | proposed (A2) |
| BR27 | An employee reads own selfie and GPS. HR and Admin read them by permission. The Atasan reads them for the requests and anomalies of employees in scope. Finance and IT never read them. Each opening by a person other than the owner writes the activity log. Another scope gives 404. | legacy §7.7, CAS-11; ADR 0035; S05 | service | proposed (Q9) |
| BR28 | History is per month. Filters: employee, division, work mode, location, month. A manager sees the team in scope. HR and Admin see the company access list. A result above 2,000 rows shows a message to narrow the filter. | legacy §7.7; user decision (HR lists are paged) | service + FE | planned |
| BR29 | The data pull covers up to 366 days, an optional division, in XLSX and PDF, for HR and Admin. It holds no selfie, no GPS, no original time. The export follows S18 (row cap, formula escape, activity log). | legacy §11.5; S18 | service | planned |
| BR30 | The code holds no business value. Settings category "Absensi" holds: clock-in window, accuracy limit, tolerance, break allowance fallback, clock-out cut-off hours, retention months, correction deadline days, status job interval, and the 2,000-row cap. The code keeps only enums, state rules, and invariants. | user decision "no hardcode"; Settings | catalog + archtest | planned |
| BR31 | Network failure at clock-in: the employee sees the error and a link to a request. No offline queue exists. | PRD row #54 removed; legacy ATT-17 | FE | proposed (Q10) |
| BR32 | Each punch also stores the client IP and the user agent. A job flags a pair of punches whose distance and time imply a speed above a Settings limit. The flag follows the action of BR40 (first value FLAG). | practice (consistency signals) | service + job | proposed (Q11) |
| BR33 | A punch from a CSV or a machine import is stored with the source IMPORT, no selfie, no GPS, and the flag IMPORTED. It follows `/tmp/next/import-common.md` (review before execute, River job, template, formula guard). | user requirement 2026-12-23 (CSV import where it fits) | service + job | proposed (Q1) |
| BR34 | The activity log gets one line for every mutation: a correction, an absence, a geofence change, an exception, an evidence opening, a retention run. | S02 | handlers | planned |
| BR35 | The employee clocks in for the own account only. The company access list limits the read side. A client cannot name another employee. | S01, S05 | handlers | planned |
| BR36 | Before a punch, the client asks the server for a challenge: a random one-time value bound to the account, with a life of a Settings number of seconds (first value 120). The punch must carry it. A reused, expired, or foreign challenge gives 422 `CHALLENGE_INVALID`. The client reads the GPS after it got the challenge. A position time older than the challenge time, or more than a Settings skew in the future (first value 60 s), sets the flag STALE_LOCATION. | Threat T3, T7; practice (consistency signals) | service + Redis | proposed (Q3) |
| BR37 | The selfie comes from the camera only; the capture page has no file input. The server stores the SHA-256 checksum. A checksum that already exists on another punch (the same or another account) sets the flag DUPLICATE_PHOTO on the later punch. No face matching runs. | Threat T4; legacy ATT-16, PRD #23 (checksum); UU 27/2022 | service + FE | proposed (Q11) |
| BR38 | The client keeps a random device id and sends it with each punch. The server stores its hash, the first and last time seen, and the user agent. A device id not yet seen for the account sets NEW_DEVICE. A device id used by more than one account sets SHARED_DEVICE on the punches of both accounts. The id is not a device fingerprint and is not read from the hardware. | Threat T5; Shopl and Timeero practice | service | proposed (Q11) |
| BR39 | A punch whose user agent is not a mobile browser sets the flag NON_MOBILE_AGENT. | Threat T2; ADR 0039 | service | proposed (Q3) |
| BR40 | Each flag has a Settings action: FLAG or REFUSE. First value FLAG for every flag. REFUSE returns 422 `SUSPICIOUS_PUNCH` with the flag name. The flags are OUT_OF_ZONE, STALE_LOCATION, IMPLAUSIBLE_TRAVEL, DUPLICATE_PHOTO, NEW_DEVICE, SHARED_DEVICE, NON_MOBILE_AGENT. LOW_ACCURACY (BR6) and CHALLENGE_INVALID (BR36) are always refused. | Threat T1 to T5; user decision 2026-12-23 | service + Settings | proposed (Q3) |
| BR41 | A refused punch writes an attempt row: account, time, reason, flag, IP, device hash. It stores no selfie. HR and the Atasan in scope see the count of refused attempts per employee and day. Attempt rows are kept for a Settings number of days (first value 90). | Threat T1, T13; S11 | service + job | proposed (Q3) |
| BR42 | A correction sends the row version of the record. A stale version gives 409 `STALE_VERSION`. Two parallel corrections of one record give one winner. The retention job never deletes the evidence of a record with an open request or a running correction. A correction never fails because the evidence is gone. | Threat T8; D12 to D14 | service + DB lock | planned |
| BR43 | The original columns of a punch are written once. The database refuses an UPDATE of them from the application role. A correction row is never updated or deleted. No route exists for either. | Threat T11; legacy §7.5 | DB + service | planned |
| BR44 | A Settings number of corrections per actor per local day (first value 20) raises one notification to Admin when it is passed. The correction still saves. Admin reads a report of corrections by actor and month: count, reasons, and kinds. | Threat T11 | service + job | proposed (Q11) |
| BR45 | A selfie above 2 MiB gives 413. A route for punches has a rate limit per account (Settings, first value 20 a minute). Above it, 429. | legacy §7.1; Threat T13 | middleware | planned |
| BR46 | The API refuses an unknown field in every attendance body with 422. The BFF sends only the fields of the contract. | Threat T9; OpenAPI contract (ADR 0032) | validator | planned |
| BR47 | An object key is random and holds no employee id and no name. A presigned URL lives a Settings number of seconds (first value 60). The selfie and the GPS follow the data class of the platform row "Sensitive data protection" when it ships. Until then the bucket is private and no public URL exists. | Threat T10, T12; `file-upload`; UU 27/2022 | storage + Settings | planned |

## Acceptance criteria

Setup used by the examples: employee Reffy, location "Office 1" (`Asia/Jakarta`), a FIXED pattern 09:00 to 17:30 with a 60-minute break, Settings first values (window 180 minutes, accuracy 50 m, tolerance 0, clock-out cut-off 12 hours, retention 6 months). Date 2027-01-05 unless said. Geofence: one zone, center C, radius 100 m.

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1, BR3 | Given the window of 180 minutes, when Reffy clocks in at 06:00:00, then the answer is 201. At 05:59:59 the answer is 422 and the message points to a request. | `/me/attendance` | service test |
| AC2 | BR1 | Given the answer of the reader is DAY_OFF for 2027-01-05 (a Wednesday holiday, calendar effect OFF), when Reffy clocks in, then 422 and no record. Given NO_SCHEDULE_MATCH, then 422 with the reason. | `/me/attendance` | service test |
| AC3 | BR2 | Given the device clock says 08:00 and the server time is 09:12, when Reffy clocks in, then the stored time is 09:12 and the late minutes are 12. A request body with a `time` field is refused with 422. | - | service test |
| AC4 | BR4 | Given Reffy clocked in at 09:00 with key K1, when the same key K1 is sent again, then the first result returns and one record exists. A second request with key K2 answers 409 and names 09:00. | `/me/attendance` | service test |
| AC5 | BR4 | Given 20 parallel Clock In requests with 20 keys, when they run, then one answers 201, 19 answer 409, and one record exists. | - | service test (parallel) |
| AC6 | BR5 | Given a clock-in with coordinates and a photo, when it is stored, then the record holds the server time, the accuracy, the object key, the checksum, the pattern version id, the work mode, and the zone result. A body with `inside_zone: true` is refused with 422. | - | service test |
| AC7 | BR6 | Given accuracy 50 m, when Reffy clocks in, then 201. Given accuracy 51 m, then 422 and the screen offers "Coba lagi". A photo that is not an image by magic bytes gives 422. | `/me/attendance` | service test |
| AC8 | BR7 | Given WFO and a zone of 100 m, when the point is 100.0 m from C, then the result is IN_ZONE. At 100.5 m the result is OUT_OF_ZONE. | - | service test (fixed distances) |
| AC9 | BR8 | Given WFA with no area and a point 40 km from Office 1, when Reffy clocks in, then 201, zone result NOT_CHECKED, and GPS and selfie are stored. | - | service test |
| AC10 | BR9 | Given WFA with the area "Dekat Office 1 dan Manukan" and two zones, when the point is inside the second zone, then IN_ZONE. When it is outside both, then OUT_OF_ZONE. | - | service test |
| AC11 | BR10 | Given WFO and a point outside the zone, when Reffy clocks in, then 201 with the flag OUT_OF_ZONE, and the Atasan gets one request and one notification. A second clock-out outside the zone adds no second request for the same day. | `/me/attendance` | service test |
| AC12 | BR11 | Given a geofence version V1 that one punch used, when HR changes V1, then 409 and the message asks for a new version. Given V2 with a start date in the past, then 422. Given an exception with an end date before the start date, then 422. | `/attendance/geofences` | service test |
| AC13 | BR11 | Given an active exception "flexible" for Reffy from 2027-01-04 to 2027-01-08 with a reason, when Reffy clocks in WFO 5 km away, then no zone check applies. On 2027-01-08 the exception is over at 00:00 of the end date, so the check applies again. | - | service test |
| AC14 | BR12 | Given Reffy has no geofence version at the location and the work mode is WFO, when Reffy opens the clock-in screen, then the button is off and the text says that the location policy is missing. | `/me/attendance` | UI test |
| AC15 | BR13 | Given tolerance 0, start 09:00, when Reffy clocks in at 09:00:00 then on time; at 09:00:30 then late 1 minute; at 09:12:00 then late 12 minutes. | - | service test |
| AC16 | BR13 | Given end 17:30 and tolerance 0, when Reffy clocks out at 17:00:00, then early-leave 30 minutes. At 17:30:00 then none. | - | service test |
| AC17 | BR14 | Given the allowance 60 minutes, when Reffy takes breaks of 35 and 30 minutes, then the total is 65 and BREAK_OVER shows 5 minutes. Given total 60, then no flag. | `/me/attendance` | service test |
| AC18 | BR14 | Given a break is open, when Reffy starts another break, then 409. Given no Clock In, when Reffy starts a break, then 422. | - | service test |
| AC19 | BR15 | Given end 17:30 and the cut-off 12 hours, when Reffy clocks out at 05:30 on 2027-01-06, then 201. At 05:31 then 422 and the day has MISSING_CLOCK_OUT. | - | service test |
| AC20 | BR16 | Given a night shift 22:00 to 06:00 that starts on 2027-01-04, when Reffy clocks in 2027-01-04 22:03 and clocks out 2027-01-05 06:10, then both punches have the work date 2027-01-04 and the worked time is 487 minutes (22:03 to 06:10). | - | service test |
| AC21 | BR17 | Given the calendar effect HALF with work-until 13:00, when Reffy clocks out at 12:30, then early-leave 30 minutes. | - | service test (fake reader) |
| AC22 | BR19 | Given a day with a clock-in and no clock-out, when the job runs after the cut-off, then the status is MISSING_CLOCK_OUT. When the job runs twice, then the result is the same. A rebuild of a past day equals the stored status. | - | service test |
| AC23 | BR20 | Given a day with a planned start 09:00 and no clock-in, when the job runs at 10:01, then NOT_CLOCKED_IN shows for the Atasan in scope. At 10:00 it does not. | `/attendance/anomalies` | service test |
| AC24 | BR20 | Given the anomaly list, when the Atasan reads it, then no field holds a deduction, a fine, or a sanction. A search of the UI text for "potongan", "denda", "sanksi" finds none. | - | UI test |
| AC25 | BR21 | Given a correction moves the effective in-time from 09:40 to 09:00, when the record is read, then original 09:40 and effective 09:00 show. A request that changes the original time gives 422. | `/attendance/records/$id` | service test |
| AC26 | BR22 | Given HR sends a correction with a reason of 9 characters, then 422. With 10 characters, then 200. With 1,001 characters, then 422. | `/attendance/records/$id` | service test |
| AC27 | BR22 | Given a correction with the out time equal to the in time, then 422. Given a time in the future, then 422. Given a break outside in and out, then 422. | - | service test |
| AC28 | BR22 | Given HR corrects the own record, then 403. Given Admin corrects the record of that HR, then 200. | - | service test |
| AC29 | BR22, BR34 | Given a correction, when it is saved, then the activity log holds one line with the actor, the value before, the value after, and the reason. | - | service test |
| AC30 | BR23 | Given an approved Permohonan request "lupa Clock Out" with the proposed out time 17:35, when the Atasan approves, then a correction exists with the source "request", the effective out 17:35, and the original out empty. A rejected request changes nothing. | - | service test (fake Permohonan) |
| AC31 | BR23 | Given a request that was rejected once and sent again with more information, when HR decides, then the result is final. A third request for the same day and kind answers 409. | - | service test |
| AC32 | BR24 | Given the port gets the pairs (Reffy, 2027-03-09) and (Ragel, 2027-03-09) and only Reffy has a punch, then the answer lists only Reffy. The call uses one query for the batch. A pair with only a correction counts. | - | service test |
| AC33 | BR24 | Given a roster save and a Clock In for the same pair run in parallel 50 times, then each run ends with either (save passes, clock-in follows, no conflict) or (clock-in wins, save answers 422 `ATTENDANCE_EXISTS`). No run ends with a save that changed a date after attendance exists. | - | service test (parallel) |
| AC34 | BR25 | Given a punch with work date 2026-06-29, when the job runs on 2026-12-29, then the selfie and GPS stay. When it runs on 2026-12-30, then the object and the GPS columns are gone; the times and flags stay. | - | service test |
| AC35 | BR25 | Given an open request that refers to the punch of AC34, when the job runs on 2026-12-30, then the evidence stays. After the request is decided, the next run deletes it. | - | service test |
| AC36 | BR26 | Given the notice requires acknowledgement and Reffy has not read it, when Reffy clocks in, then 422 `PRIVACY_NOT_ACKNOWLEDGED`. After the acknowledgement, 201. | `/me/attendance` | service test |
| AC37 | BR27 | Given an Atasan whose scope lacks Ragel, when the Atasan asks for the evidence of a record of Ragel, then 404. Given HR with `attendance:evidence:read`, then 200 and one activity log line with the actor and the record id. Given Finance, then 403. | - | service test |
| AC38 | BR27 | Given Reffy opens own selfie, then the activity log gets no line. The URL of the selfie is a short presigned URL and does not work after its time to live. | - | service test |
| AC39 | BR28 | Given HR opens the history with a filter that matches 2,001 rows, then the table does not show and the message asks to narrow the filter. With 2,000 rows the table shows. | `/attendance/records` | service + UI test |
| AC40 | BR29 | Given a data pull for 366 days, then 202 and a file with no selfie, GPS, or original time column. Given 367 days, then 422. A cell that starts with `=` is escaped. | `/attendance/export` | service test |
| AC41 | BR30 | Given a search of `apps/api/internal/modules/attendance/` for the numbers 180, 50, 12, 45, 2000 as limits, then none is a literal; each comes from Settings. | - | archtest |
| AC42 | BR31 | Given the phone has no network, when Reffy taps Clock In, then no record is queued. The screen says that the punch was not sent and links to a request. | `/me/attendance` | UI test |
| AC43 | BR32 | Given two punches of one account 30 km apart within 10 minutes (a speed of 180 km/h) and a limit of 120 km/h, then the flag IMPLAUSIBLE_TRAVEL is set on the second punch and it stays accepted. | - | service test |
| AC44 | BR33 | Given an import file with 3 valid rows, when HR runs the review and the execute, then 3 punches exist with the source IMPORT and the flag IMPORTED, and none has a selfie or GPS. A cell `=1+1` gives a row error. | `/attendance/import` | service test |
| AC45 | BR35 | Given a clock-in body with an `employee_id` of another employee, then 422. The record belongs to the token's employee. | - | service test |
| AC46 | BR1 | Given Reffy has exit date 2027-01-04 (reader: OUTSIDE_EMPLOYMENT), when Reffy clocks in on 2027-01-05, then 422. | - | service test |
| AC47 | BR36 | Given a challenge issued at 09:00:00 with a life of 120 seconds, when the punch arrives at 09:01:59, then 201. At 09:02:01 then 422 `CHALLENGE_INVALID`. A second punch with the same challenge gives 422. A challenge that belongs to Ragel, sent by Reffy, gives 422. | - | service test (fake clock) |
| AC48 | BR36 | Given a challenge issued at 09:00:10, when the position time is 09:00:00, then the flag STALE_LOCATION is set. When the position time is 09:00:15, then no flag. Given the server time 09:00:20 and a position time 09:02:00 with a skew of 60 seconds, then the flag is set. | - | service test |
| AC49 | BR37 | Given Reffy and Ragel send punches with the same photo checksum, when the second is stored, then only the second punch has DUPLICATE_PHOTO and both stay stored. The capture page has no `input type="file"`. | `/me/attendance` | service test + UI test |
| AC50 | BR38 | Given the first punch of Reffy from device id D1, then NEW_DEVICE is set. The second punch from D1 has no flag. Given Ragel punches from D1 on the same day, then SHARED_DEVICE is set on the punches of Reffy and Ragel. The stored value is a hash, not D1. | - | service test |
| AC51 | BR39, BR40 | Given a Windows desktop user agent and the action FLAG, when Reffy punches, then 201 with NON_MOBILE_AGENT. With the action REFUSE, then 422 `SUSPICIOUS_PUNCH` naming the flag. | - | service test |
| AC52 | BR40, BR41 | Given IMPLAUSIBLE_TRAVEL = REFUSE and two punches 30 km apart within 10 minutes (limit 120 km/h), when the second arrives, then 422, an attempt row exists with the reason, and no selfie object exists. With FLAG, then 201 and the flag. A fourth refused attempt in one day shows the count 4 to the Atasan in scope. | `/attendance/anomalies` | service test |
| AC53 | BR40 | Given LOW_ACCURACY (accuracy 51 m) with every action set to FLAG, when Reffy punches, then 422 still. Given an expired challenge with every action set to FLAG, then 422 still. | - | service test |
| AC54 | BR42 | Given a record at row version 3, when two HR users send a correction with version 3 in parallel, then one answers 200 (version 4) and one answers 409 `STALE_VERSION`. One correction row exists. | - | service test (parallel) |
| AC55 | BR42, BR25 | Given a record whose evidence is due for deletion, when a correction and the retention job run in parallel 30 times, then no correction fails and no job deletes the evidence of a record with an open request. | - | service test (parallel) |
| AC56 | BR43 | Given the application database role, when a test runs `UPDATE` on the original time of a punch, then it fails. No route updates or deletes a correction row: the call answers 404 or 405. | - | DB test + route test |
| AC57 | BR44 | Given the threshold 20, when one HR user saves the 21st correction on one local day, then it saves and Admin gets one notification. The 22nd gives no second notification. | - | service test |
| AC58 | BR45 | Given a selfie of 2 MiB plus 1 byte, then 413. Given 21 punch requests in one minute from one account with the limit 20, then the 21st answers 429. | - | service test + QA black box (rate limit is off under test) |
| AC59 | BR46 | Given a punch body with the field `inside_zone` or any other unknown field, then 422. Given a correction body with `original_time`, then 422. | - | service test |
| AC60 | BR47 | Given a stored selfie, then its object key holds no employee id and no name. A presigned URL answers 200 within 60 seconds and 403 after 61 seconds. | - | service test + QA black box |
| AC61 | BR27, BR22 | Given HR holds `attendance:correct` and not `attendance:evidence:read`, when HR opens evidence, then 403. When HR corrects a record, then 200. | - | service test |
| AC62 | BR27 | Given a record id that does not exist and a record id out of scope, when an Atasan asks for each, then both answers are 404 with the same body. | - | service test |
| AC63 | BR2 | Given the server instant 2027-01-05T02:12:00Z, the location in `Asia/Jakarta`, and a device that reports `Asia/Tokyo` (11:12), when Reffy clocks in, then the stored time is 02:12:00Z, the local time shown is 09:12, the work date is 2027-01-05, and the late minutes are 12. | - | service test |
| AC64 | BR41 | Given attempt rows older than 90 days, when the job runs, then they are deleted. Rows of 89 days stay. | - | service test |

QA scope (mandatory for this module, see "QA and verification are mandatory"): black box AC1 to AC64, white box BR1 to BR47, every abuse case AB1 to AB24, and the QA report in `docs/qa/`. AC rows for 401 and 403 follow the endpoint list at design time (each route gets a 401 test, a 403 test where a key exists, and an own-row test for self-service). A 429 case is a QA black-box case (`middleware.RateLimit` is off under NODE_ENV=test).

## Abuse cases

The module touches scoped data, personal data, uploads, exports, and possibly imports.

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Forged time | Client sends a time or a zone result in the body | 422; the server uses its own clock and its own zone check | S10 | AC3, AC6 | planned |
| AB2 | Double submit and race | Same request twice, or 20 in parallel | One record; the others 409 or the first result | S11, D03 | AC4, AC5 | planned |
| AB3 | Punch for another employee | Body or path names another employee id | 422 or 404; own token only | S01, S05 | AC45 | planned |
| AB4 | Cross-scope read | Atasan or HR out of the access list asks a record or evidence id | 404 | S09 | AC37 | planned |
| AB5 | Evidence leak | A person opens a selfie URL after its time, or shares it | The URL expires; each opening is audited | S08 | AC37, AC38 | planned |
| AB6 | Bad upload as selfie | A script, an oversize file, or a file with a false type | 422 by size and magic bytes; never executed | S07 | AC7 | planned |
| AB7 | Self-correction | HR corrects the own record, or edits the original time | 403 or 422 | S01 | AC25, AC28 | planned |
| AB8 | Roster change after clock-in | A roster save after the punch, or in parallel | 422 `ATTENDANCE_EXISTS`; one winner | D12 to D14 | AC33 | planned |
| AB9 | Fake GPS or virtual camera | A user fakes the location (mock app, emulator, rooted phone, DevTools) or injects video | Not blocked by default (a browser cannot know). The signals set flags, and the policy of BR40 decides FLAG or REFUSE. A refused attempt is logged | S11 | AC43, AC51, AC52, AC53 | planned, accepted residual (Q3, Q11) |
| AB13 | Location replay | Old coordinates, or an old challenge, sent again | 422 `CHALLENGE_INVALID`; STALE_LOCATION flag | S11 | AC47, AC48 | planned |
| AB14 | Photo replay | The same photo for two punches, or a photo of another employee | DUPLICATE_PHOTO flag on the later punch; HR review | S11 | AC49 | planned, accepted residual for a photo of a photo |
| AB15 | Buddy punching | A colleague punches with the shared login or phone | NEW_DEVICE and SHARED_DEVICE flags; selfie review | S11 | AC50 | planned, accepted residual |
| AB16 | Desktop browser spoof | A desktop browser with a geolocation override | NON_MOBILE_AGENT flag, or a refusal by policy | S11 | AC51 | planned, accepted residual |
| AB17 | Concurrent corrections | Two HR users correct one record in parallel | One 200, one 409 `STALE_VERSION`; one correction row | D12 to D14 | AC54 | planned |
| AB18 | Correction against the retention job | A correction and the evidence deletion run together | No failed correction; evidence of an open request stays | D12 to D14 | AC55 | planned |
| AB19 | Insider edit without trace | HR changes an original time, deletes a correction, or corrects many records | The database refuses the edit; no route exists; one alert at the threshold | S02 | AC56, AC57 | planned, accepted residual for database access |
| AB20 | Extra field | A body with `inside_zone`, `original_time`, or `employee_id` | 422 | S10 | AC45, AC59 | planned |
| AB21 | Photo or request flood | A 2 MiB plus photo, or 21 punches in a minute | 413 or 429 | S11 | AC58 | planned (QA black box for 429) |
| AB22 | Id enumeration | An Atasan probes record ids | The same 404 for a missing id and an out-of-scope id | S09 | AC62 | planned |
| AB23 | Time zone tamper | The device reports another zone or time | The server instant and the location zone decide | S10 | AC63, AC3 | planned |
| AB24 | Key separation | HR with only the correct key reads evidence | 403 | S01 | AC61 | planned |
| AB10 | Export abuse | A range above 366 days, a formula cell, an account without the key | 422 or 403; the cell is escaped | S18 | AC40 | planned |
| AB11 | Import abuse | A formula cell, a file above the cap, another actor's `import_id` | Row error, 413, 404 | import-common | AC44 | planned (if Q1 = import) |
| AB12 | Retention bypass | An old request is opened to keep evidence for ever | Evidence stays only while a request is open; the request has a decision deadline | S02 | AC35 | planned |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| D11 | A punch and a correction are never deleted. The retention job removes only the selfie object and the GPS columns. | Payroll and audit need the times; privacy needs the evidence removed (legacy §15.3) |
| D12 to D14 | One unique key per (employee, work date, kind) and a lock with its own namespace for the port and the clock-in race | AC5, AC33 |
| S02 | Every mutation writes the activity log in the same transaction | BR34 |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | This file, "Problem and impact"; user decision 2026-12-23 |
| C2 | Actors, permissions, scope | Partial | Key names are proposals. The Atasan evidence scope waits for Q9. ADR 0035 applies |
| C3 | Scope and non-goals | Partial | Methods (Q1), reconciliation (A3), overtime split (Q5) |
| C4 | Rules and examples | Partial | BR1 to BR47 with AC1 to AC64. Rules marked proposed wait for answers |
| C5 | Data, lifecycle, delete strategy | Partial | Retention waits for Q9. Geofence home waits for Q2 |
| C6 | States and transitions | Partial | Daily status and anomaly kinds are named. Their transitions come at design |
| C7 | UX flow and list mode | Partial | Employee pages are mobile only (user). List mode per screen waits for Q12 |
| C8 | Edge, failure, and abuse cases | Partial | AB1 to AB24 and the threat model T1 to T16. Offline (Q10) and the refuse-or-flag policy (Q3, Q11) wait |
| C9 | Integrations and background work | Partial | River jobs, S3, Permohonan, port: named. Permohonan has no design yet |
| C10 | Non-functional, privacy, compliance | Partial | UU 27/2022 reading is a practitioner source. Legal review is advised before production (Q9) |
| C11 | Impact on modules and the contract | Partial | List in "Dependencies". The contract comes at design |
| C12 | Terminology | Partial | New terms proposed: punch, work date, geofence zone, attendance record. They need approval for `docs/product-context.md` |
| C13 | Completion signal | Clear | AC1 to AC64; QA is mandatory (see "QA and verification are mandatory") |

## Dependencies

| Dependency | Source | State | What attendance needs |
|---|---|---|---|
| Schedule reader `platform/plannedwork` | `feature/schedule` BR19, BR47 | designed, partly built | Planned start and end, break minutes, work mode, area id, ids to store. **The build waits for its contract lock.** |
| Attendance port | schedule BR34 | designed | Attendance implements it (BR24) |
| Calendar reader | `feature/calendar-privacy` BR12, BR13, BR28 | designed | Day effect OFF, WORK, HALF with bounds (through the schedule reader, schedule BR8 to BR10) |
| Employee shell | ADR 0039 | designed on `feature/schedule` | Route group `(employee)`, bottom navigation, banner slot. The service worker belongs here (Q10) |
| Location geofence | none | **missing** | Zones with coordinates and radius, per location and per WFA area (Q2) |
| WFA area list | schedule BR49 | designed | A reference-list item id that a zone can point to |
| Permohonan | schedule UX-Q7 | **no design, no PRD row on this branch** | Requests for a correction, a late reason, a forgotten punch, a device failure |
| Overtime | PRD `overtime` rows | idea | Orders; attendance gives the worked time (Q5) |
| Leave | PRD `leave` rows | idea | A day with approved leave is not an anomaly. Until `leave` exists, the day is judged by the schedule only (A4) |
| Privacy notice | PRD row at `docs/prd/README.md:82` | idea | The acknowledgement state (BR26) |
| CSV import platform | `feature/csv-import-platform` | designed | Reader, template, import run, components (Q1) |
| Settings | `docs/modules/settings/` | implemented | A category "Absensi"; scope levels company, location, division, employee |
| Storage, River, activity log, notification | `apps/api/internal/platform/` | implemented | Selfie, jobs, audit, notices |

## Clarifications

### Session 2026-12-23

User decisions already on record (not asked again):

- The geofence stays per work location, with a per-employee exception (`docs/prd/README.md:83`; `docs/prd/legacy-alignment.md:107`).
- The Atasan decides an employee request; HR corrects directly with a reason; no maker-checker (`docs/prd/README.md:90`).
- Employee pages are mobile only in the employee shell. A PWA manifest now. The service worker later (`docs/prd/legacy-alignment.md:35`).
- Corrections and one-day changes of an employee go through the Permohonan module (`/tmp/next/schedule-ux-answers.md` UX-Q7).
- Cross-midnight shifts are kept in `schedule` (`/tmp/next/decisions-2026-12-23.md`).
- Selfie and GPS retention of 6 months and the data pull are backlog rows (`docs/prd/README.md:96`, `:97`).
- Every import needs a review step, a River job, a template, and a loader (`/tmp/next/import-common.md`).

Assumptions that apply until the user says otherwise (the start bundle shows them):

- ASSUMPTION A1: Clock In needs a planned work day and a geofence for WFO (legacy OD-18 stays open) → no clock-in without a schedule.
- ASSUMPTION A2: The privacy notice blocks clock-in until acknowledged (BR26).
- ASSUMPTION A3: Reconciliation with the legacy attendance system and pilot monitoring (PRD row `docs/prd/README.md:91`) wait for a cutover plan.
- ASSUMPTION A4: Until `leave` exists, an approved leave does not change the daily status.

Round 1 waits for the user. See "Open questions".

## Ready

Not ready. Round 1 is open.

## Open questions

Round 1 (12 questions in 5 groups). Each has options. The first option is the recommendation. Labels: **[Certain]**, **[Likely]**, **[Guessing]**.

### Group A: how an employee clocks in

**Q1: Which clock-in methods does the first slice support?**
Kenapa penting: QR and machine import add hardware and a second data path (source, no selfie, no GPS).
1. GPS + live selfie only (recommended). It matches the legacy (§7.1), the user decision to drop the single primary device (#22), and a web app. A CSV import of punches is not in slice 2. [Likely]
2. Option 1, plus a CSV import of punches (for example from a machine export or Talenta history). It follows `/tmp/next/import-common.md`. The rows get no selfie and no GPS (BR33).
3. Option 1, plus a QR code per location that the employee scans. [Guessing] on fraud value: a photo of the QR works from home.

**Q2: What is the WFA rule, and where does a zone live?**
Kenapa penting: Schedule stores only an area id (BR49). The rule and the data home change the table design and every WFA check.
1. WFA with an area must be inside a zone of that area. WFA without an area has no zone check but GPS and selfie are stored. A zone is a new table that points to a location or to a Data Master `wfa_area` item (recommended). It fits the Thursday rule of FRM-IT-07 ("near Office 1 and Manukan") and legacy flexible mode. [Likely]
2. WFA is always anywhere. The area is only a label for the employee. Simplest; the form rule "near Office" is not checked.
3. WFA always needs an area. A WFA cell without an area is a schedule warning and attendance refuses the punch. Strictest; it blocks field staff.
Sub-choice inside option 1: zone radius range. 1 to 10,000 m (legacy §6.1) or 50 to 1,000 m (Talenta). Default: legacy range, with a Settings maximum. [Guessing] on Talenta's real limits (two pages disagree).

**Q3: Does a suspicious punch get refused or flagged?**
Kenapa penting: This is the main security choice. The signals are: outside the zone, a location older than the challenge, impossible travel between two punches, a photo that was used before, a new or shared device, and a non-mobile browser (BR36 to BR41). A refusal blocks an honest employee who has GPS drift. A flag lets a cheater work until someone reads it. A web app cannot prove a fake GPS (see "Threat model").
1. Flag every signal and never refuse, except a bad accuracy (over 50 m) and a bad challenge (reused or expired), which are always refused. OUT_OF_ZONE also opens a request to the Atasan. Each flag has a Settings action, so HR can change one flag to REFUSE later without a new release (recommended). Legacy §7.1 and Talenta flag an out-of-zone punch; Eddy and Deputy mark a bad record instead of hiding it. [Likely]
2. Refuse every signal. The employee must ask for a correction. Fewer false records; many more requests, and a refused honest employee has no punch at all. [Guessing] on the volume.
3. Refuse OUT_OF_ZONE and IMPLAUSIBLE_TRAVEL (location signals), flag the rest (photo, device, browser). A middle way; GPS drift in a mall or a basement refuses honest people.
Sub-choice: a refused attempt is stored in an attempt row with no selfie, kept 90 days (BR41). Default yes; the alternative is no record of a refusal.

### Group B: time rules

**Q4: Is there a late tolerance or an early-leave tolerance?**
Kenapa penting: It defines "late" for every report. Legacy has none and OD-17 (flexible window) is open there.
1. One Settings number of minutes for each, first value 0, so the legacy behavior holds until HR sets a value. Judging uses the flexible start window that the reader returns for a FLEXIBLE pattern (recommended). [Likely]
2. Strict, no tolerance and no Settings number (legacy §7.3, "no grace period").
3. A tolerance with a monthly allowance (for example 3 late arrivals of 5 minutes). More HR value; more rules and no source.

**Q5: Where does overtime come from?**
Kenapa penting: It decides whether attendance needs a link to an order and whether a day off can open clock-in.
1. An order made by the Atasan (through Permohonan or the `overtime` module). HR verifies the intersection of the order and the punches. A day off opens clock-in only with an order. Attendance gives effective times only (recommended). Legacy §10; PRD rows `overtime`. Check PP 35/2021 Pasal 26: 4 h a day, 18 h a week; the check is a warning. [Likely]
2. Derived from the schedule: any time after the planned end counts. No order. Fast; it pays late workers and breaks the legacy rule "a late clock-out without an order is not overtime".
3. Both: a derived draft that the Atasan confirms after the fact. [Guessing] on the demand.

**Q6: What closes a day without a clock-out, and until when can an employee clock out?**
Kenapa penting: The legacy "06:00 next day" rule refuses a clock-out at 06:10 for a night shift 22:00 to 06:00 (Weak point 4).
1. The cut-off is the planned end plus a Settings number of hours (first value 12). A day without a clock-out gets MISSING_CLOCK_OUT. No auto-close. Fix through a request or an HR correction (recommended). The 12 hours is [Guessing]: it approximates the legacy 06:00 for a day shift. Eddy moved from auto-close to a "missing" mark (practice).
2. Keep the legacy rule: until 06:00 the next day, for every shift. A 22:00 to 06:00 shift needs a special case.
3. Auto-close at the planned end plus the cut-off, with the planned end as the time. The record then looks complete; the bad hour data hides in payroll.

**Q7: How do breaks work?**
Kenapa penting: Legacy gives 45 minutes to everyone with buttons. Schedule gives break minutes per pattern.
1. Keep the buttons. The allowance is the break minutes of the planned work answer, or a Settings fallback of 45 when the pattern has none. Above it, a flag and no deduction (recommended). UU 13/2003 Pasal 79 asks at least 30 minutes after 4 hours of work (verify the article before design). [Likely]
2. No buttons. A break is the pattern value and attendance does not track it. Simplest; the break-over flag is gone.
3. Buttons and a fixed 45 minutes for all (legacy as is). Conflicts with a pattern of 60 minutes.

### Group C: corrections

**Q8: Which corrections go through Permohonan, and how long can an employee ask?**
Kenapa penting: Attendance applies the result. The kinds and the deadline set the service contract with Permohonan.
1. Permohonan carries: forgot Clock In, forgot Clock Out, device or network failure (with proposed times), and a reason for a late or early punch. OUT_OF_ZONE opens by itself. Field work uses `travel` and the leave type "tugas luar" (PRD `travel` row). The deadline is a Settings number of days from the work date (first value 7) until payroll has a period lock (recommended). Legacy §8.1 kinds; legacy deadline "until the period locks" has no meaning without payroll. The 7 days is [Guessing].
2. Same kinds, no deadline. HR can always correct directly anyway. Risk: very old requests need old evidence that the retention job already removed.
3. Only HR direct correction in the first slice. The employee asks HR by another channel. Permohonan comes later.

### Group D: privacy

**Q9: How long is the evidence kept, and who sees it?**
Kenapa penting: A selfie is biometric data (UU 27/2022). Retention and access are the main privacy controls.
1. Delete selfie and GPS 6 months after the work date unless an open request refers to it. The employee, HR, and Admin read it by permission. The Atasan reads it only for a request or an anomaly of an employee in scope. Each opening by another person is audited. No face matching (recommended). Legacy §15.3, §7.7, PRV-03, PRV-06, CAS-11. [Likely] Ask Legal to review the biometric reading before production (same practice as the employee sensitive data).
2. Same, but 3 months. Less data; less time to dispute a record.
3. Same, but 12 months. [Guessing] No source; longer exposure.
Sub-choice: the Atasan sees all selfies of the team in the history. Not recommended: it is not in the legacy.

### Group E: offline, fraud signals, reports

**Q10: What does the app do without a network, and does the service worker ship with attendance?**
Kenapa penting: The user removed offline packages (#54) and also said the service worker comes with attendance. Both cannot hold in full.
1. No offline queue. A failed punch shows an error and a link to a request. The service worker, if built, only caches the shell (recommended). Reason: server time is official (legacy §17); GPS needs a connection (Talenta); Safari on iOS has no Background Sync (caniuse). Matches the removal of #54. [Likely]
2. A short offline queue: store the punch (selfie and GPS) on the phone and send when the app is open again. The server marks it LATE_SYNC and the time is the receive time, not the press time. Needs a rule for the real time (the device clock is not trusted) and a service worker.
3. Full offline with the device time as a claim, reviewed by the Atasan. Highest fraud risk; [Guessing] on demand.

**Q11: How do we handle buddy punching, a fake camera, and an HR insider?**
Kenapa penting: A browser cannot detect mock location, a virtual camera, or who holds the phone (see "Threat model", T1, T4, T5, T11). Legacy OD-02 is open. A native app is out of scope.
1. Device id with NEW_DEVICE and SHARED_DEVICE flags (BR38), a duplicate-photo flag (BR37), manual review of selfies by HR and the Atasan, no machine face matching, and an Admin alert when one HR user passes 20 corrections in a day (BR44) (recommended). Shopl and Timeero practice: device binding plus a manager review. [Likely] The 20 is [Guessing].
2. Option 1, and HR must approve each new device before its first punch counts. Safer against sharing; more HR work and a delay for a lost or new phone.
3. Option 1, plus a browser liveness SDK. A vendor claim, a cost, and a privacy review (biometric processing under UU 27/2022); it does not stop a virtual camera. [Guessing]
4. Option 1, and a plan for a native wrapper (TWA or Capacitor) with a signed device verdict in a later project. The only route to detect mock location. Not part of this module; the user decides whether to start it.

**Q12: Which reports and list modes does the first release need?**
Kenapa penting: `AGENTS.md` asks for the list mode per screen. The data pull is a payroll input.
1. Monthly history with filters (paged, 20 rows, 2,000-row cap), the anomaly queue (paged), and the data pull XLSX and PDF for HR and Admin (366 days, no evidence). No dashboard in slice 2 (recommended). Legacy §7.7, §11.5; HR lists are paged (user decision 2026-12-23). The employee month view on the phone is a list with a month switch.
2. Option 1 plus a CSV export of the history (table reports). Needs the `table-reports` rules and the row cap.
3. Option 1 plus a team dashboard (who is in today). [Guessing] on demand; Gadjian and Talenta have one.

After round 1, the open Coverage rows and the design questions (zone table shape, lock namespace, Permohonan contract, Settings parameter keys) come in round 2.

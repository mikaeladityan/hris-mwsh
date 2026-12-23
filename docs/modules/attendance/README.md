# Attendance

Status: implemented (2026-12-23, solo mode; the `be` and `fe` tracks are merged into `feature/attendance`; the QA final review is pending). The Ready stop passed on 2026-12-23 (user: go to design, A10 accepted, A9 changed). The design files are `ui.md`, `data.md`, `api.md`, and `flow.md`. The plan is [2026-12-23-attendance](../../plans/2026-12-23-attendance.md). Deferred: the shell cache of BR49 (plan N12) and the Permohonan and overtime owners of the ports (plan N6, N9).
**QA is mandatory for this module** (user decision 2026-12-23): black box per AC, white box per BR, every abuse case, and the full local verify before the merge. Security and best practice are mandatory too. See "Threat model".
Owner modules (target): backend `apps/api/internal/modules/attendance/`, contract `packages/contract/openapi/paths/attendance.yaml`, form schemas `packages/shared/src/attendance/`, frontend `apps/web/src/features/attendance/`
Base path (target): `/api/app/attendance`. The self-service routes of an employee go in module `me` (same rule as `GET /api/app/me/schedule`).
Plans: [2026-12-23-attendance](../../plans/2026-12-23-attendance.md) (planned). The build waits for the contract lock of `schedule` (user decision 2026-12-23).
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
  - Hardware machines, QR codes, and a CSV import of punches (user answer Q1, 2026-12-23).
  - A check that a WFA employee is "near the office". WFA is anywhere (user answer Q2).
  - An offline punch queue (user answer Q10).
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

1. **[Certain]** Offline conflicts with a user decision. Backlog row #54 was removed on 2026-12-23 ("a network failure goes through a manual attendance request", legacy ATT-17). The same day, the user wrote that the service worker comes with attendance. Answered by the user (Q10): no offline queue, and the service worker caches only the shell.
2. **[Certain]** The geofence has no home. `locations` has no coordinates. The user decided "per work location", and the WFA area is a reference-list item that stores only an id (schedule BR49). Answered by the user (Q2): WFA is anywhere, so only a WFO location needs zones. The table shape is R2-Q1.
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
| Admin | Same as HR; corrects the attendance of HR; reads the correction report and gets the alert of BR44 | the keys of HR, plus `attendance:audit:read` (A14) | company access list | planned |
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
| T1 | S | Mock location app, emulator, or rooted device gives false GPS | Accuracy limit (BR6); zone check for WFO only (BR7); impossible-travel flag (BR32); stale-location flag (BR36); mandatory note on a flag (BR48); review queue (BR20); evidence kept for review (BR25) | A web app cannot see the mock flag or the device state. WFA is anywhere (user answer Q2), so a WFA day has no location check at all: GPS and selfie are evidence only. Residual **High** for a determined user | (1) Flag and review (recommended). (2) Refuse on a signal: more false refusals from GPS drift. (3) Native wrapper with a device verdict: a later project |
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

Rows added after round 1 (2026-12-23):

| ID | STRIDE | Threat | Control (rules) | PWA limit and residual | Options and recommendation |
|---|---|---|---|---|---|
| T17 | I | Probing: an attacker sends many punches to learn the detection thresholds from the answers | A generic `NOTE_REQUIRED` answer that names no hidden flag; the note stops a quiet retry; rate limit and attempt log (BR41, BR45, BR48) | An attacker can still compare the result across tries. Residual **Medium** | Generic answer (user answer Q3 adds the mandatory note); show the zone result only for OUT_OF_ZONE |
| T18 | I | The service worker caches personal data, or one account sees the cache of another on a shared phone | The cache holds only the static shell; logout clears it (BR49); no punch is queued (BR31) | The browser owns Cache Storage; a bug in the worker source can leak. Residual **Low** | Shell-only cache (user answer Q10) |
| T19 | T | A mandatory note is abused as a free text channel (script, very long text, a personal data dump) | Length range, escape on display, no HTML (BR48) | No limit. Residual **Low** | Text only |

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
| BR3 | Clock-in opens a Settings number of minutes before the planned start (first value 180) and closes at the planned end. The key belongs to attendance; schedule BR20 drops it (change request S1). Outside the window the answer is 422 and the screen points to a request. | legacy §7.1 (user decision); schedule BR20 | service + Settings | planned |
| BR4 | One Clock In and one Clock Out per employee per occurrence (work date and occurrence number; a normal day has one occurrence, a split day has two or three: at most 3 occurrences for a date, the cap of the schedule reader, schedule BR62; A11). The same idempotency key returns the first result. A second Clock In with another key answers 409 with the first time. Parallel requests give one record. | legacy §7.1, §17; S11, D03 | DB unique + service | planned |
| BR5 | A punch stores: server time, latitude, longitude, accuracy, a selfie object key and its checksum, the ids of the planned work answer that it used (schedule BR19), the geofence version, the work mode, and the zone result. The client sends coordinates and the photo only. It never sends a time or a result. | legacy §7.1; PRD row #23 (checksum) | service | planned |
| BR6 | A punch needs GPS accuracy at or below a Settings limit (first value 50 m) and a selfie taken live. A gallery file is refused. The selfie is a private S3 object. | legacy §6.1, §7.1; `file-upload`; user answer Q1 | service + FE | planned |
| BR7 | Work mode WFO: the GPS point must lie inside a zone of the active geofence version of the work location. A point exactly at the radius counts inside. | legacy §6.1; schedule BR47 | service | planned |
| BR8 | Work mode WFA: no zone check, anywhere. Selfie and GPS are still stored, and the checks of BR6 and BR36 to BR39 still run. | schedule BR47; user answer Q2 | service | planned |
| BR9 | The Area WFA of the planned work answer (schedule BR49) is a label only. The punch stores the area id for history. The system never checks "near Office 1 and Manukan" and no zone belongs to an area. | schedule BR47, BR49; user answer Q2 | service | planned |
| BR10 | A WFO punch outside the zone is stored with the flag OUT_OF_ZONE and a request to the Atasan opens by itself, unless the Settings action of BR40 is REFUSE. The note of BR48 is required. | legacy §7.1; Talenta help center; user answer Q3 | service | planned |
| BR11 | A geofence belongs to one work location with WFO use. It is a list of zones (name, latitude, longitude, radius in whole meters, 1 to 10,000, at most 100 per version), versioned by start date. A version that a punch used is locked. HR may give one employee another mode for a date range with a reason (for example no zone check). An active exception wins. Three tables: a version per location (valid from and until, no overlap by `EXCLUDE USING gist`), a zone per version, and an exception per employee (one mode: no zone check). Latitude and longitude are `NUMERIC(9,6)` with range checks; the distance is computed in Go (haversine), with no PostGIS. The radius range 1 to 10,000 m is a code invariant. | legacy §6.1, §6.2; user decision 2026-12-23; ARC decision R2-Q1 | service + DB | planned |
| BR12 | Without a planned work answer, Clock In is not available. A WFO day also needs a geofence version of the location, or an active exception. A WFA day needs no geofence. The screen says why. | legacy §7.1; OD-18 open; user answer Q2 | service | planned |
| BR13 | Late minutes = minutes from the reference start to the Clock In, rounded up, minus the late tolerance. Early-leave minutes = minutes from the Clock Out to the reference end, rounded up, minus the early-leave tolerance. A negative result is zero. The two tolerances are two Settings numbers in minutes (first value 0 for both). For a FIXED or SHIFT answer the reference times are the planned start and end. For a FLEXIBLE pattern the reference start is the latest start of the start window that the reader gives, and the reference end is the Clock In plus the required hours (ASSUMPTION A5). | legacy §7.3; schedule BR20; user answer Q4 | service | planned (flexible detail: A5) |
| BR14 | A break uses Start Break and End Break after Clock In and before Clock Out. One break is open at a time. The total is shown. The allowance is the break minutes of the planned work answer, or a Settings fallback (first value 45) when the pattern has none. HR can change the fallback and the pattern value in Settings and in the pattern. A total above the allowance sets the flag BREAK_OVER. Nothing is deducted. | legacy §7.4; schedule BR19, BR59; user answer Q7 | service | planned |
| BR15 | The cut-off of a Clock Out = the later of (the planned end) and (the earlier of (the next window opening) and (the planned end plus a Settings number of hours, first value 12)). The next window opening is the next planned start of the same employee minus the Clock In window of BR3, searched in the next 14 days (a code invariant: the horizon of the schedule reader). With no next planned work, only the planned end plus the hours counts. A Clock Out is accepted while the server time is before the cut-off. From the cut-off, the day has the anomaly MISSING_CLOCK_OUT. Nothing closes the day by itself. A request through Permohonan or an HR correction fixes the day. A Clock In for the next occurrence is allowed while the earlier occurrence has a Clock In, has no Clock Out, and its cut-off has not passed (this happens only when the planned times overlap, for example a split day). At that moment the same transaction closes the earlier occurrence as MISSING_CLOCK_OUT: it gets no Clock Out time. A request through Permohonan or an HR correction sets the time later. A Clock Out for a closed occurrence gives 422. A break that is open in the closed occurrence stays open and shows BREAK_OPEN (user answer at the Ready stop, 2026-12-23, replaces A9). | legacy §7.2; Eddy practice; user answers Q6, R2-Q5, and the Ready stop | service + job | planned |
| BR16 | A shift that crosses midnight is one occurrence on its start work date. Its Clock Out may have the next calendar date. Durations use UTC instants. | schedule BR7 | service | planned |
| BR17 | When the calendar effect of the date is HALF, the planned window is the one that the reader gives. Late and early-leave are judged against it. | schedule BR10; calendar BR28 | reader | planned |
| BR18 | On a day off, Clock In is not available. An approved overtime order opens it. The order and its approval belong to `overtime`: an approver is a holder of a permission key (RBAC), and HR only reviews. Attendance reads the answer and gives effective times only. | legacy §10; user answer Q5 | service | planned |
| BR19 | The daily status is a projection. A River job rebuilds it every 15 minutes (a code invariant, the legacy value) and on each change of the day. A rebuild gives the same result as the live write. | legacy §7.6; issue #24 | job + service | planned |
| BR20 | An anomaly has a kind (NOT_CLOCKED_IN, MISSING_CLOCK_OUT, OPEN_PAST_END (soft, A10), LATE, EARLY_LEAVE, OUT_OF_ZONE, BREAK_OVER, BREAK_OPEN, ABSENT). It shows to the Atasan in scope and to HR until it is resolved. ABSENT is set by HR by hand. An anomaly never makes a deduction or a sanction. | legacy §7.6; issue #25 | service | planned |
| BR21 | The original time of a punch never changes. The effective time starts equal and changes only by a correction. Every calculation uses the effective time. | legacy §7.5 | DB + service | planned |
| BR22 | HR corrects the effective time, sets an absence, or closes a break, with a reason of 10 to 1,000 characters. The correction stores the value before, the value after, the reason, the actor, and the time. The out time must be after the in time. A break lies between in and out. No time lies in the future. HR cannot correct own attendance; Admin does. | legacy §8.3; user decision 2026-12-23 (#26) | service | planned |
| BR23 | An employee request for a correction goes through Permohonan. The Atasan decides. A rejected request may be sent once more with more information; HR decides last. An approved request calls an attendance service that writes a correction with the source "request". A request is accepted until a Settings number of days after the work date (first value 7). | legacy §8.1, §8.2; user decision 2026-12-23; user answer Q8 | Permohonan + service | planned (contract: R2-Q3) |
| BR24 | Attendance implements the port of `schedule`: for a batch of employee-and-date pairs, it answers which pairs have attendance. A pair has attendance when a punch or a correction exists. One call for a whole batch. A clock-in that runs in parallel with a roster save for the same pair gives one winner under a lock (the design assigns a namespace in the lock registry). | schedule BR34, AC69, AC70, A10 | port + lock | planned |
| BR25 | A daily job deletes the selfie object and the GPS columns of a punch when its work date is more than 6 months ago (Settings value), unless an open request refers to the punch. Times, flags, and corrections stay. The job writes the activity log. | legacy §15.3; PRV-03, PRV-06; user answer Q9 | River job | planned |
| BR26 | An employee with an unacknowledged privacy notice that requires it cannot clock in. The answer is 422 `PRIVACY_NOT_ACKNOWLEDGED` and the shell banner links to the notice. | PRD row `privacy-notice`; UU 27/2022 | service (reads `privacynotice.Reader.Status`, `apps/api/internal/platform/privacynotice/status.go`; the gate is `Compliant`, which includes the grace period of privacy-notice BR11) | planned |
| BR27 | An employee reads own selfie and GPS. HR and Admin read them by permission. The Atasan reads them for the requests and anomalies of employees in scope. Finance and IT never read them. Each opening by a person other than the owner writes the activity log. Another scope gives 404. | legacy §7.7, CAS-11; ADR 0035; S05; user answer Q9 | service | planned |
| BR28 | History is per month. Filters: employee, division, work mode, location, month. A manager sees the team in scope. HR and Admin see the company access list. A result above 2,000 rows shows a message to narrow the filter. | legacy §7.7; user decision (HR lists are paged) | service + FE | planned |
| BR29 | The data pull covers up to 366 days and an optional division, for HR and Admin. The file format is CSV only (UTF-8 BOM, CRLF, formula escape; skill `export-csv`). A print PDF stays (skill `print-report`, grayscale rule DS-P01). Neither holds a selfie, GPS, or an original time. The export follows S18 (row cap, activity log). There is no XLSX. | legacy §11.5 (format changed by user answer Q12); S18 | service | planned |
| BR30 | The code holds no business value. Settings category "Absensi" holds exactly these keys: `attendance.clock_in.window_before_minutes`, `attendance.late.tolerance_minutes`, `attendance.early_leave.tolerance_minutes`, `attendance.break.fallback_allowance_minutes`, `attendance.clock_out.cutoff_hours_after_end`, `attendance.request.deadline_days`, `attendance.evidence.retention_months`, `attendance.gps.max_accuracy_meters`, `attendance.flag.action`, and `attendance.anomaly.not_clocked_in_after_minutes` (the tenth key: the grace after the planned start before NOT_CLOCKED_IN, ARC decision on AC23, 2026-12-23). Every other number in this file is a code invariant with a reason (table "Code invariants"). A new key needs the user's word (the user plans a Settings cleanup and wants no extra knobs). | user decision "no hardcode"; ARC decision R2-Q4 | catalog + archtest | planned |
| BR31 | Network failure at clock-in: the employee sees the error and a link to a request. No offline queue exists. Server time is official. | PRD row #54 removed; legacy ATT-17, §17; user answer Q10 | FE | planned |
| BR32 | Each punch also stores the client IP and the user agent. A job flags a pair of punches whose distance and time imply a speed above 120 km/h (a code invariant, [Guessing] on the value). The flag follows the action of BR40 (first value FLAG). | practice (consistency signals); user answer Q3 | service + job | planned |
| BR33 | WITHDRAWN (user answer Q1, 2026-12-23): no CSV or machine import of punches in this release. The number stays so that other rows keep their ids. | user answer Q1 | - | withdrawn |
| BR34 | The activity log gets one line for every mutation: a correction, an absence, a geofence change, an exception, an evidence opening, a retention run. | S02 | handlers | planned |
| BR35 | The employee clocks in for the own account only. The company access list limits the read side. A client cannot name another employee. | S01, S05 | handlers | planned |
| BR36 | Before a punch, the client asks the server for a challenge: a random one-time value bound to the account, with a life of 120 seconds (a code invariant). The punch must carry it. A reused, expired, or foreign challenge gives 422 `CHALLENGE_INVALID`. The client reads the GPS after it got the challenge. A position time older than the challenge time, or more than 60 seconds in the future (a code invariant), sets the flag STALE_LOCATION. | Threat T3, T7; practice (consistency signals); user answer Q3 | service + Redis | planned |
| BR37 | The selfie comes from the camera only; the capture page has no file input. The server stores the SHA-256 checksum. A checksum that already exists on another punch (the same or another account) sets the flag DUPLICATE_PHOTO on the later punch. No face matching runs. | Threat T4; legacy ATT-16, PRD #23 (checksum); UU 27/2022; user answer Q11 | service + FE | planned |
| BR38 | The client keeps a random device id and sends it with each punch. The server stores its hash, the first and last time seen, and the user agent. A device id not yet seen for the account sets NEW_DEVICE. A device id used by more than one account sets SHARED_DEVICE on the punches of both accounts. The id is not a device fingerprint and is not read from the hardware. | Threat T5; Shopl and Timeero practice; user answer Q11 | service | planned |
| BR39 | A punch whose user agent is not a mobile browser sets the flag NON_MOBILE_AGENT. | Threat T2; ADR 0039; user answer Q3 | service | planned |
| BR40 | Each flag has a Settings action: FLAG or REFUSE. First value FLAG for every flag. REFUSE returns 422 `SUSPICIOUS_PUNCH` with the flag name. The flags are OUT_OF_ZONE, STALE_LOCATION, IMPLAUSIBLE_TRAVEL, DUPLICATE_PHOTO, NEW_DEVICE, SHARED_DEVICE, NON_MOBILE_AGENT. LOW_ACCURACY (BR6) and CHALLENGE_INVALID (BR36) are always refused. | Threat T1 to T5; user answer Q3 | service + Settings | planned |
| BR41 | A refused punch writes an attempt row: account, time, reason, flag, IP, device hash. It stores no selfie. HR and the Atasan in scope see the count of refused attempts per employee and day. Attempt rows are kept 90 days (a code invariant). | Threat T1, T13; S11; user answer Q3 | service + job | planned |
| BR42 | A correction sends the row version of the record. A stale version gives 409 `STALE_VERSION`. Two parallel corrections of one record give one winner. The retention job never deletes the evidence of a record with an open request or a running correction. A correction never fails because the evidence is gone. | Threat T8; D12 to D14 | service + DB lock | planned |
| BR43 | The original columns of a punch are written once. The database refuses an UPDATE of them from the application role. A correction row is never updated or deleted. No route exists for either. | Threat T11; legacy §7.5 | DB + service | planned |
| BR44 | A count of 20 corrections per actor per local day (a code invariant) raises one notification to Admin when it is passed. The correction still saves. Admin reads a report of corrections by actor and month: count, reasons, and kinds. | Threat T11; user answer Q11 | service + job | planned |
| BR45 | A selfie above 2 MiB gives 413. A route for punches has a rate limit of 20 requests a minute per account (a code invariant). Above it, 429. | legacy §7.1; Threat T13 | middleware | planned |
| BR46 | The API refuses an unknown field in every attendance body with 422. The BFF sends only the fields of the contract. | Threat T9; OpenAPI contract (ADR 0032) | validator | planned |
| BR47 | An object key is random and holds no employee id and no name. A presigned URL lives 60 seconds (a code invariant). The selfie and the GPS follow the data class of the platform row "Sensitive data protection" when it ships. Until then the bucket is private and no public URL exists. | Threat T10, T12; `file-upload`; UU 27/2022 | storage + Settings | planned |
| BR48 | When a punch carries at least one flag whose Settings action is FLAG (BR40), the employee must type a note before the punch is stored (mandatory note, as in Talenta). The first submit answers 422 `NOTE_REQUIRED`, stores no punch, and keeps the challenge unused. The employee types the note (10 to 500 characters, a code invariant, ASSUMPTION A6) and sends again with the same idempotency key and challenge. The note is stored with the punch and shows to the Atasan, HR, and in the request of OUT_OF_ZONE. A punch with no flag may carry an optional note up to 500 characters. The answer names no flag except the location result that the screen already shows (the zone result, the map). It never names DUPLICATE_PHOTO, SHARED_DEVICE, NEW_DEVICE, or IMPLAUSIBLE_TRAVEL. | user answer Q3 (2026-12-23); Talenta help center; Threat T17 | service + FE | planned |
| BR49 | The service worker caches only the static app shell (scripts, styles, icons, the manifest). It never caches an API response, a punch, a selfie, a GPS value, a challenge, or any page with personal data. A logout clears every cache of the origin. A cached shell never shows data of an earlier account. | user answer Q10; ADR 0039 §8; Threat T18 | FE + archtest | planned |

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
| AC9 | BR8 | Given WFA with no area and a point 40 km from Office 1, when Reffy clocks in, then 201, zone result NOT_CHECKED, and GPS and selfie are stored. The checks of accuracy and challenge still run: accuracy 51 m gives 422. | - | service test |
| AC10 | BR9 | Given WFA with the area "Dekat Office 1 dan Manukan" and a point 40 km from both places, when Reffy clocks in, then 201 with no OUT_OF_ZONE flag and no note required. The record holds the area id. No zone exists for the area. | - | service test |
| AC11 | BR10, BR48 | Given WFO and a point outside the zone, when Reffy clocks in with a note of 12 characters, then 201 with the flag OUT_OF_ZONE, the note is stored, and the Atasan gets one request and one notification. Two punches of the same day outside the zone (Clock In, Clock Out) give one request per punch, not more. | `/me/attendance` | service test |
| AC12 | BR11 | Given a geofence version V1 that one punch used, when HR changes V1, then 409 and the message asks for a new version. Given V2 with a start date in the past, then 422. Given an exception with an end date before the start date, then 422. | `/attendance/geofences` | service test |
| AC13 | BR11 | Given an active exception "flexible" for Reffy from 2027-01-04 to 2027-01-08 with a reason, when Reffy clocks in WFO 5 km away, then no zone check applies. On 2027-01-08 the exception is over at 00:00 of the end date, so the check applies again. | - | service test |
| AC14 | BR12 | Given Reffy has no geofence version at the location and the work mode is WFO, when Reffy opens the clock-in screen, then the button is off and the text says that the location policy is missing. Given the work mode is WFA at the same location, then the button is on. | `/me/attendance` | UI test + service test |
| AC15 | BR13 | Given late tolerance 0, start 09:00, when Reffy clocks in at 09:00:00 then on time; at 09:00:30 then late 1 minute; at 09:12:00 then late 12 minutes. Given late tolerance 5, then 09:12:00 gives late 7 minutes and 09:04:00 gives 0. | - | service test |
| AC16 | BR13 | Given end 17:30 and early-leave tolerance 0, when Reffy clocks out at 17:00:00, then early-leave 30 minutes. At 17:30:00 then none. Given early-leave tolerance 10, then 17:00:00 gives 20 and 17:25:00 gives 0. The two tolerances are separate Settings values. | - | service test |
| AC17 | BR14 | Given the allowance 60 minutes, when Reffy takes breaks of 35 and 30 minutes, then the total is 65 and BREAK_OVER shows 5 minutes. Given total 60, then no flag. | `/me/attendance` | service test |
| AC18 | BR14 | Given a break is open, when Reffy starts another break, then 409. Given no Clock In, when Reffy starts a break, then 422. | - | service test |
| AC19 | BR15 | Given end 17:30 on 2027-01-05, no planned work in the next 14 days, and the cut-off 12 hours (05:30 on 2027-01-06), when Reffy clocks out at 05:29:59, then 201. At 05:30:00 then 422 and the day has MISSING_CLOCK_OUT. | - | service test |
| AC65 | BR15 | Given end 17:30 on 2027-01-05 and the next planned start 2027-01-06 09:00 with the Clock In window 180 minutes (it opens 06:00:00) and the hours 12 (end plus 12 h is 05:30:00), then the cut-off is the earlier one, 05:30:00. Reffy clocks out at 05:29:59: 201. At 05:30:00: 422 and the day has MISSING_CLOCK_OUT. A Clock In at 06:00:00 for the occurrence of 2027-01-06 gives 201. | - | service test (fake reader) |
| AC66 | BR15, BR16 | Given a night shift 22:00 on 2027-01-04 to 06:00 on 2027-01-05, the next planned start 2027-01-05 22:00 (the window opens 19:00) and the hours 12 (end plus 12 h is 18:00), then the cut-off is 18:00 on 2027-01-05. Reffy clocks out at 06:10: 201. At 18:00:00: 422. The legacy rule "until 06:00 next day" would refuse 06:10. | - | service test (fake reader) |
| AC79 | BR15 | Given a split day: occurrence A 08:00 to 12:00 and occurrence B 13:00 to 17:00 on 2027-01-05, window 180 (B opens 10:00), then the cut-off of A is 12:00 (never before the planned end). Reffy clocks out of A at 11:59:59: 201. At 12:00:00: 422 and A has MISSING_CLOCK_OUT. | - | service test (fake reader) |
| AC80 | BR15 | Given end 17:30 on Friday 2027-01-08 and the next planned start Monday 2027-01-11 09:00 (the window opens 06:00 Monday), then the cut-off is Saturday 2027-01-09 05:30, not Monday. A Clock Out on Saturday at 10:00 gives 422. The anomaly MISSING_CLOCK_OUT exists from Saturday 05:30. | - | service test (fake reader) |
| AC81 | BR15 | Given occurrence A (08:00 to 12:00) has a Clock In and no Clock Out, when Reffy clocks in for occurrence B at 11:00 (its window is open), then 201 for B, and in the same transaction A gets MISSING_CLOCK_OUT with no Clock Out time. A Clock Out for A at 11:30 then gives 422. Given A was clocked out at 10:50 before, a Clock In for B at 11:00 gives 201 and A is unchanged. | `/me/attendance` | service test |
| AC82 | BR15, BR20 | Given the case of AC81, when HR or an approved request later sets the Clock Out of A to 11:55, then A is complete, the anomaly MISSING_CLOCK_OUT of A is resolved, and B is unchanged. Given a break of A was open at 11:00, then BREAK_OPEN of A stays until a correction closes the break. | `/attendance/records/$id` | service test |
| AC84 | BR4, BR15, BR28 | Given a date with three periods (08:00 to 10:00, 11:00 to 13:00, 15:00 to 17:00, window 60 minutes), when Reffy opens the screen at 10:30, then the status header lists the three periods, period 1 is complete, period 2 is next (its window opened at 10:00), and the sticky button reads `Absen Masuk` for period 2. After Reffy clocks in for period 2 and clocks out, then the button is off until 14:00 and the reason says "Periode 3 dibuka pukul 14:00". The month history shows one row for the date with the three periods and their times. HR sees three records of that date in `/attendance/records`. | `/me/attendance`, `/me/attendance/history`, `/attendance/records` | service test + UI test |
| AC85 | BR24, BR4 | Given a roster save for the employees A and B (ids in ascending order, as the helper sorts them) and a Clock In of A and a Clock In of B, all in parallel 50 times, then every run ends: no deadlock, and for each employee exactly one winner per pair (the save passes and the Clock In follows, or the Clock In wins and the save answers 422 `ATTENDANCE_EXISTS`). | - | service test (parallel, real lock helper) |
| AC86 | BR15, BR4 | Given A (08:00 to 10:00) is open and the periods B (09:00 to 11:00) and C (10:30 to 12:00) have open windows, when Clock In for B, Clock In for C, and Clock Out for A run in parallel 30 times, then each run gives a consistent result: at most one record is open at the end, every record that was closed by a later Clock In has MISSING_CLOCK_OUT and no out time, and no record has an out time together with MISSING_CLOCK_OUT. The server picks one period for each Clock In (the first with no Clock In and an open window), so two Clock In requests never create two punches for one period. | - | service test (parallel) |
| AC87 | BR35, BR34 | Given an HR account that holds an act-as grant for the employee Reffy and works with an act-as token, when it posts a challenge, a Clock In, a Clock Out, a Start Break, an End Break, a correction, or an absence, then each answers 403 `ACT_AS_BLOCKED` and no attendance row, punch, correction, or object is written. A read of `GET /me/today` with the same token is not part of this rule. Reffy with a normal token punches as before. | - | service test + contract test (guard `forbid-act-as`, `internal/parity` TestGuards) |
| AC83 | BR15, BR4 | Given A is open, when a Clock Out for A and a Clock In for B run in parallel 30 times, then each run ends with exactly one of: (Clock Out of A first, then B, A complete) or (B first and A MISSING_CLOCK_OUT, the Clock Out of A answers 422). No run gives A a Clock Out time and MISSING_CLOCK_OUT together. | - | service test (parallel) |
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
| AC40 | BR29 | Given a data pull for 366 days, then a CSV file (UTF-8 BOM, CRLF) with no selfie, GPS, or original time column. Given 367 days, then 422. A cell that starts with `=` is escaped. A request for the format XLSX gives 422. | `/attendance/export` | service test |
| AC74 | BR29 | Given the print PDF of the same pull, then it holds the same columns, prints in grayscale (DS-P01), and has no selfie, GPS, or original time. An account without `attendance:export` gets 403 for both. | `/attendance/export` | service test + visual |
| AC41 | BR30 | Given the module code of `apps/api/internal/modules/attendance/`, then the ten Settings keys of BR30 are read only through the Settings reader and their first values appear only in the catalog seed. Every code invariant is a named constant in one file with a reason comment (table "Code invariants"). An eleventh key in the catalog fails the archtest. | - | archtest |
| AC42 | BR31 | Given the phone has no network, when Reffy taps Clock In, then no record is queued. The screen says that the punch was not sent and links to a request. | `/me/attendance` | UI test |
| AC43 | BR32 | Given two punches of one account 30 km apart within 10 minutes (a speed of 180 km/h) and a limit of 120 km/h, then the flag IMPLAUSIBLE_TRAVEL is set on the second punch and it stays accepted. | - | service test |
| AC44 | BR33 | WITHDRAWN (user answer Q1). The number stays. | - | - |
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
| AC67 | BR13 | Given a FLEXIBLE pattern with the start window 08:00 to 10:00 and 8 required hours (ASSUMPTION A5), when Reffy clocks in at 10:10, then late 10 minutes. Given Clock In 08:30 and Clock Out 16:00, then early-leave 30 minutes (reference end 16:30). | - | service test (fake reader) |
| AC68 | BR48 | Given WFO and a point outside the zone, when Reffy punches with no note, then 422 `NOTE_REQUIRED`, no punch row exists, and the challenge is still unused. When Reffy sends again with the same key and challenge and a note of 10 characters, then 201 and the note is stored. | `/me/attendance` | service test |
| AC69 | BR48 | Given a flagged punch, when the note has 9 characters, then 422. At 500 characters then 201. At 501 then 422. Given an unflagged punch with no note, then 201. A note with `<script>` is stored as text and shown escaped. | `/me/attendance` | service test + UI test |
| AC70 | BR48 | Given a punch whose only flag is DUPLICATE_PHOTO, when it is sent with no note, then 422 `NOTE_REQUIRED` and the body names no flag and no word "duplikat". Given IMPLAUSIBLE_TRAVEL, SHARED_DEVICE, or NEW_DEVICE, then the same body. The screen shows the zone result only for OUT_OF_ZONE. | - | service test |
| AC71 | BR48, BR40 | Given the action of DUPLICATE_PHOTO is REFUSE, when a punch has that flag, then 422 `SUSPICIOUS_PUNCH`, no note path, one attempt row. | - | service test |
| AC72 | BR49 | Given Reffy punches and logs out, when a test lists the Cache Storage of the origin, then it holds no entry for any `/api` or `/me` data request and no selfie, and the list is empty after logout. A second account that logs in on the same phone sees none of the data of Reffy. | `/me/attendance` | QA black box (browser) + archtest of the service worker source |
| AC73 | BR31 | Given the phone is offline and the service worker serves the shell, when Reffy taps Clock In, then no request is queued, nothing is stored on the phone, and the screen says that the punch was not sent. | `/me/attendance` | QA black box (browser) |
| AC75 | BR14 | Given the pattern has no break minutes and the Settings fallback is 45, when Reffy takes a break of 46 minutes, then BREAK_OVER shows 1 minute. Given the fallback is changed to 60 by HR in Settings, then 46 minutes gives no flag. | - | service test |
| AC76 | BR18 | Given a day off with no approved order (fake overtime reader), when Reffy clocks in, then 422. Given an approved order 18:00 to 20:00, then Clock In opens 180 minutes before 18:00 (15:00:00) and 14:59:59 gives 422. | - | service test (fake reader) |
| AC77 | BR23 | Given a work date 2027-01-05 and the deadline 7 days, when a request is sent on 2027-01-12 (zone of the location), then it is accepted. On 2027-01-13 then 422 `DEADLINE_PASSED`. HR may still correct directly. | - | service test (fake Permohonan) |
| AC78 | BR9, BR12 | Given Reffy has WFA at Office 1 and the location has no geofence, when Reffy clocks in 30 km away with a selfie, then 201 with no flag and no note required. | - | service test |

QA scope (mandatory for this module, see "QA and verification are mandatory"): black box for each of the 86 active AC (AC1 to AC87 without the withdrawn AC44), white box for each of the 48 active BR (BR1 to BR49 without the withdrawn BR33), a case for each of the 28 active abuse cases (AB1 to AB29 without the withdrawn AB11), and the QA report in `docs/qa/`. AC rows for 401 and 403 follow the endpoint list at design time (each route gets a 401 test, a 403 test where a key exists, and an own-row test for self-service). A 429 case is a QA black-box case (`middleware.RateLimit` is off under NODE_ENV=test).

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
| AB10 | Export abuse | A range above 366 days, a formula cell, an account without the key, a request for XLSX | 422 or 403; the cell is escaped | S18 | AC40, AC74 | planned |
| AB11 | Import abuse | WITHDRAWN (no import in this release, user answer Q1) | - | - | - | withdrawn |
| AB25 | Note bypass | A client omits the note on a flagged punch, sends a one-character note, or sends a note on a punch that the server did not flag to hide the flag | 422 `NOTE_REQUIRED` or 422 on the length; the server decides the flags, not the client | S10 | AC68, AC69 | planned |
| AB26 | Flag probing | An attacker sends many punches to learn the thresholds from the answers | The answer is generic (`NOTE_REQUIRED`), names no hidden flag, and each refused or noted attempt is counted and rate limited | S11 | AC70 | planned, accepted residual |
| AB27 | Service worker cache leak | A shared phone shows data of the earlier account from a cache, or the cache holds an API response | The cache holds only the static shell; logout clears it | S08 | AC72 | planned |
| AB28 | Deadline bypass | A request for a punch 8 days after the work date | 422 `DEADLINE_PASSED`; HR corrects directly with a reason | S02 | AC77 | planned |
| AB29 | Punch through act-as | An HR or Admin account that holds an act-as grant for an employee uses the act-as token to clock in, clock out, take a break, correct a record, or set an absence "as" that employee, so the data looks like the employee made it | Every writing `/me/` route, the correction route, and the absence route carry the guard `forbid-act-as`: an act-as token gets 403 `ACT_AS_BLOCKED` before any write. The contract test `packages/contract/src/attendance.test.ts` fails when one of the seven operations loses `x-guards: [forbid-act-as]`, and `internal/parity` `TestGuards` sends an act-as token to each guarded route and fails when the route lets it through | S01, S10 | AC87 | planned |
| AB12 | Retention bypass | An old request is opened to keep evidence for ever | Evidence stays only while a request is open; the request has a decision deadline | S02 | AC35 | planned |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| D11 | A punch and a correction are never deleted. The retention job removes only the selfie object and the GPS columns. | Payroll and audit need the times; privacy needs the evidence removed (legacy §15.3) |
| D12 to D14 | One unique key per (employee, work date, kind). A clock-in and a roster save wait for each other through one advisory lock pair per employee, in the namespace `7_311_001` (provisional, see "Lock registry request") | AC5, AC33 |
| S02 | Every mutation writes the activity log in the same transaction | BR34 |

### Lock registry request (ARC decision R2-Q2)

- Namespace: the next free one after calendar `7_308`, schedule `7_309`, and announcement `7_310` (user and ARC, 2026-12-23) is `7_311_001`. The registry at `.agents/skills/backend-database/references/queries.md:157` on this branch still ends at `7_307_001`. Confirm the number against the registry at the merge and register it in the same commit as the code.
- Holder: `platform/plannedwork` only (one holder; a helper that both modules call). Purpose: "planned work of one employee". Second key: the employee id.
- Clock-in: takes the shared lock of its employee through `plannedwork.LockEmployeeShared` (`pg_advisory_xact_lock_shared`), then reads the planned work and inserts the punch in the same transaction. It takes no other lock of this list.
- Roster save, lock of a revision, and correction (schedule): take the exclusive lock of every affected employee through `plannedwork.LockEmployeesExclusive` (one statement over the ascending, de-duplicated id list), after the company and chain locks and before the call to the attendance port. The port then reads committed data. One winner per pair (BR24, AC33). Every caller uses these helpers and this order: a clock-in holds one shared lock and waits for no other lock, so no wait cycle exists across several employees (schedule AC144, AC145, T79, T80; attendance AC85).
- Redis: the one-time challenge and the idempotency key use a `SET NX` marker with compare-and-delete (lesson L364). No advisory lock.

### Change requests for `feature/schedule` (do not edit that branch; the coordinator relays them)

| ID | Schedule item | Request | Why |
|---|---|---|---|
| S1 | BR20 (Settings list) | Remove "attendance time window before and after the planned start" from the schedule Settings list. Attendance owns `attendance.clock_in.window_before_minutes` (BR3, BR30). The "after the start" part is not a setting: the window closes at the planned end (BR3) | One owner per key; the schedule catalog names no such key  (applied on `feature/schedule`, 4f71d5d8) |
| S2 | Locks (data.md "Locks", flow.md "Attendance port") | After the company and chain locks, the save, the lock of a revision, and a correction take the exclusive employee lock of `platform/plannedwork` for every affected employee in ascending id order, then call the port. Add the lock step to the lock order document | AC69, AC70 of schedule must hold under a parallel clock-in (assumption A10 of schedule)  (applied on `feature/schedule`, 4f71d5d8) |
| S3 | `platform/plannedwork` | Export the employee lock helper (shared and exclusive) and the namespace `7_311_001` | A single holder owns the namespace  (applied on `feature/schedule`, 4f71d5d8) |
| S4 | Reader answer (BR19, BR47) | Confirm the fields that attendance reads (one answer for each entry of `occurrences`, `occurrence_no` 1 to 3): planned start, end, break minutes, work mode, area id, FLEXIBLE start window and required hours (assumption A5), and the next planned start of an employee within 14 days (BR15) | BR13, BR15  (applied on `feature/schedule`, 4f71d5d8) |

### Ports for Permohonan (ARC decision R2-Q3; a proposal that the Permohonan pipeline must accept)

Both ports are interfaces in `apps/api/internal/platform/`, wired in `internal/app` (A03, A08).

| Port | Declared by | Implemented by | Call |
|---|---|---|---|
| `AttendanceRequestApplier` | attendance | attendance | Permohonan calls it inside its approval transaction. Input: employee, work date, kind, proposed in and out times, reason, request id. Output: the correction id. Kinds (an enum owned by attendance): `FORGOT_CLOCK_IN`, `FORGOT_CLOCK_OUT`, `DEVICE_OR_NETWORK_FAILURE`, `LATE_REASON`, `EARLY_LEAVE_REASON`, `OUT_OF_ZONE_REVIEW` (opened by attendance itself, BR10). A day with MISSING_CLOCK_OUT (BR15) is fixed with the kind `FORGOT_CLOCK_OUT`. One open request per employee, work date, and kind. Attendance checks the deadline (BR23) |
| `OpenRequestReader` | attendance | Permohonan | For a batch of punch ids, which have an open request (BR25). One call per retention run |
| `RequestOpener` (added by design, 2026-12-23) | attendance | Permohonan | Attendance opens the request `OUT_OF_ZONE_REVIEW` for the Atasan (BR10) inside the punch transaction. Until Permohonan ships, the wired implementation is a no-op: the anomaly queue still shows the punch (BR20) |

Approval and correction commit together. No state exists where a request is approved and the correction is missing (AC30).

### Code invariants (not Settings)

The user plans a Settings cleanup and wants no extra knobs (ARC decision R2-Q4). These values are fixed in one constants file. Each has a reason. A change is a code change with a review, not an HR action.

| Value | Where | Reason it is not a Settings value |
|---|---|---|
| Occurrences per date: at most 3 | BR4 | The cap of the schedule reader (schedule BR62). Attendance stores the reader value and refuses a larger one by a CHECK |
| Next-work look-ahead 14 days | BR15 | Same horizon as the schedule reader (schedule BR22). A second horizon would give two answers |
| Challenge life 120 s, position skew 60 s | BR36 | Security timing. HR has no business reason to lengthen them, and a long life weakens replay protection |
| Maximum speed 120 km/h, flag IMPLAUSIBLE_TRAVEL | BR32 | A fraud heuristic, not a business rule. The flag action is the Settings value |
| Mandatory note 10 to 500 characters | BR48 | A form rule, like the correction reason of 10 to 1,000 (legacy §8.3). The 500 comes from legacy §7.1 |
| Attempt rows kept 90 days | BR41 | Operational log of refused punches; no personal evidence is stored in it |
| Admin alert at 20 corrections per actor per day | BR44 | A control against insider edits. A user-editable threshold would let an insider raise it. [Guessing] on the value |
| Presigned URL life 60 s | BR47 | Security timing of evidence access |
| Photo size 2 MiB, rate limit 20 punches a minute | BR45 | Abuse limits (legacy §7.1 for the size) |
| Radius range 1 to 10,000 m, at most 100 zones per version | BR11 | Legacy §6.1 data limits; a bound on the data model |
| Status job every 15 minutes | BR19 | Legacy §7.6; an operational interval |
| History cap 2,000 rows, data pull cap 366 days | BR28, BR29 | Legacy §7.7, §11.5; response size limits that the export rules (S18) ask for |
| Flags that are always refused: LOW_ACCURACY (the limit itself is a Settings key), CHALLENGE_INVALID | BR40 | A protocol error is never a business choice |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | This file, "Problem and impact"; user decision 2026-12-23 |
| C2 | Actors, permissions, scope | Clear | User answers Q5, Q9; the key names are design work (not a question). ADR 0035 applies |
| C3 | Scope and non-goals | Clear | User answers Q1, Q2, Q10, Q12; assumption A3 |
| C4 | Rules and examples | Clear | BR1 to BR49 with AC1 to AC87; every rule has an example and every rejecting rule a negative one |
| C5 | Data, lifecycle, delete strategy | Clear | Retention (Q9); three zone tables (R2-Q1); D11 in "SOP decisions" |
| C6 | States and transitions | Clear | Daily status, anomaly kinds, and the cut-off (BR15, R2-Q5). The state diagrams come at design |
| C7 | UX flow and list mode | Clear | Mobile only (user); all lists paged (Q12, assumption A8). Screens come at design (`frontend-design`) |
| C8 | Edge, failure, and abuse cases | Clear | AB1 to AB29; the threat model T1 to T19; user answers Q3, Q10, Q11 |
| C9 | Integrations and background work | Clear | River jobs, S3, the port and the lock (R2-Q2), the Permohonan ports (R2-Q3: a proposal to confirm by that pipeline) |
| C10 | Non-functional, privacy, compliance | Clear with one gate | Retention and access (Q9). The reading of UU 27/2022 is a practitioner source: Legal reviews it before production (a release gate, not a design question) |
| C11 | Impact on modules and the contract | Clear | "Dependencies"; change requests S1 to S4 for `feature/schedule`; nine Settings keys (R2-Q4). The contract comes at design |
| C12 | Terminology | Clear (assumption A7) | New terms go into `docs/product-context.md` in the design commit |
| C13 | Completion signal | Clear | AC1 to AC87; QA is mandatory (see "QA and verification are mandatory") |

## Dependencies

| Dependency | Source | State | What attendance needs |
|---|---|---|---|
| Schedule reader `platform/plannedwork` | `feature/schedule` BR19, BR47 | change requests S1 to S4 applied on `feature/schedule` (4f71d5d8); the list of occurrences per date (`occurrences`, `occurrence_no` 1 to 3) is in the contract, Contract SHA 02a8835b | Planned start and end, break minutes, work mode, area id, ids to store. **The build waits for its contract lock.** |
| Attendance port | schedule BR34 | designed | Attendance implements it (BR24) |
| Calendar reader | `feature/calendar-privacy` BR12, BR13, BR28 | designed | Day effect OFF, WORK, HALF with bounds (through the schedule reader, schedule BR8 to BR10) |
| Employee shell | ADR 0039 | designed on `feature/schedule` | Route group `(employee)`, bottom navigation, banner slot. The service worker (static shell cache only, BR49) belongs here |
| Location geofence | none | **missing** | Zones with coordinates and radius, for WFO locations only (user answer Q2). Three tables (ARC decision R2-Q1, BR11) |
| WFA area list | schedule BR49 | designed | A reference-list item id that the punch stores as a label. No zone |
| Permohonan | schedule UX-Q7 | **no design, no PRD row on this branch** | Requests for a correction, a late reason, a forgotten punch, a device failure. Two ports (see "Ports for Permohonan"): a proposal that the Permohonan pipeline must accept |
| Overtime | PRD `overtime` rows | idea | Orders; attendance gives the worked time (Q5) |
| Leave | PRD `leave` rows | idea | A day with approved leave is not an anomaly. Until `leave` exists, the day is judged by the schedule only (A4) |
| Privacy notice | `platform/privacynotice` on `staging` (PR #91), [`privacy-notice`](../privacy-notice/README.md) BR9 to BR11, BR15 | implemented | `Reader.Status(ctx, db, employeeID, businessDate)` answers `Compliant` (BR26) |
| CSV export and print | skills `export-csv`, `print-report` | implemented pattern | The data pull: CSV and a print PDF (BR29). No import platform is needed (user answer Q1) |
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
- The shared import rules (`/tmp/next/import-common.md`) do not apply: this release has no import (answer Q1).

### Session 2026-12-23, round 1 answers (user; source `/tmp/next/decisions-2026-12-23.md`, section "Attendance round 1 answers")

- Q1 Clock-in methods → GPS and a live selfie only. No machine CSV and no QR in this release. (user) → BR6, BR33 withdrawn.
- Q2 WFA rule → WFA is always anywhere. The area is a label only; the system does not check "near office". (user) → BR8, BR9, BR11, BR12; the WFA zone is removed.
- Q3 Suspicious punch → flag every signal; refuse only an accuracy over 50 m and a bad or reused challenge; OUT_OF_ZONE opens a request to the Atasan; each flag action is a Settings value. The user adds: when a punch is suspicious, the employee must type a note before the punch is sent, as in Talenta. (user) → BR10, BR36 to BR41, new BR48.
- Q4 Tolerance → Settings minutes for late and for early leave, first value 0. A flexible pattern uses the start window. (user) → BR13, ASSUMPTION A5.
- Q5 Overtime → from an order that the head approves through RBAC (the approver holds a permission key). HR only reviews. (user) → BR18.
- Q6 Clock-out cut-off → the user asked "isn't it better at the time the clock-in opens?". ARC reading: Clock Out stays open until the Clock In window of the next planned work opens; with no next planned work, the planned end plus a Settings number of hours (first value 12). The user confirms in round 2. (user question and ARC reading) → BR15 (proposed), R2-Q5.
- Q7 Breaks → break buttons. The allowance is the pattern break minutes with a Settings fallback of 45. HR changes these in Settings. Over the allowance: a flag, no deduction. (user) → BR14.
- Q8 Corrections → Permohonan with a Settings deadline of 7 days. (user) → BR23.
- Q9 Evidence → 6 months retention, restricted access, audited opening. (user) → BR25, BR27.
- Q10 Offline → no offline queue. Server time is official. The service worker caches only the app shell. (user) → BR31, new BR49.
- Q11 Fraud controls → device id and flags, manual review, an Admin alert above 20 HR corrections per day, no face matching. (user) → BR37, BR38, BR44.
- Q12 Reports → monthly history, anomaly queue, and the data pull. The data pull is CSV only (no XLSX) and a print PDF stays. All lists are paged. (user) → BR28, BR29.

Assumptions that apply until the user says otherwise (the start bundle shows them):

- ASSUMPTION A1: Clock In needs a planned work day (legacy OD-18 stays open) → no clock-in without a schedule. A WFO day also needs a geofence.
- A2 (confirmed by ARC 2026-12-23): the privacy notice blocks clock-in until acknowledged (BR26). `privacy-notice` is on `staging` (PR #91), so attendance wires the real reader from the start. There is no "not required" default. The gate follows the notice status.
- ASSUMPTION A3: Reconciliation with the legacy attendance system and pilot monitoring (PRD row `docs/prd/README.md:91`) wait for a cutover plan.
- ASSUMPTION A4: Until `leave` exists, an approved leave does not change the daily status.
- ASSUMPTION A5: For a FLEXIBLE pattern, late is judged from the latest start of the start window, and early leave from the Clock In plus the required hours (AC67). The reader fields are checked at design. [Guessing] on the exact fields.
- ASSUMPTION A6: The mandatory note has a fixed range of 10 to 500 characters (a code invariant), as the legacy note limit (§7.1, 500) and the correction reason minimum (§8.3, 10). [Guessing] on the minimum.

### Session 2026-12-23, design decisions (ARC)

- D1 to D7, D9, D10: option 1 of each (recommendation of the plan). D1 self-service routes in `modules/attendance` with a second S01 exception (A13). D2 month history without paging. D3 light break punches (A12). D4 number fields for zones. D5 idempotency key in the database only. D6 Indonesian words ("Absen Masuk", "Absen Pulang", "Titik Absen"). D7 the note step follows the first send. D9 the speed check runs inline at the punch (the word "job" in BR32 means the inline check). D10 `attendance.flag.action` is one Settings key of type `object`.
- D8 changed: `privacy-notice` is on `staging`, so attendance reads the real `privacynotice.Reader.Status` from the start (BR26, A2). No "not required" default.
- Confirmed: migrations `00030` to `00033` (renumbered to `00037` to `00040` when `origin/staging` was merged) and Redis test slot `24` are reserved for attendance. Schedule change requests S1 to S4 are applied on `feature/schedule` (commit 4f71d5d8): reader fields `pattern_type`, `start_window_earliest`, `start_window_latest`, `required_minutes`, `NextPlannedStart`, and the lock helper of `platform/plannedwork` (`LockEmployeeShared`, `LockEmployeeExclusive`, `LockEmployeesExclusive`, namespace `7_311_001`). The list of occurrences per date is being added there (A11).

### Session 2026-12-23, round 2 answers (user and ARC; source: task of the coordinator, 2026-12-23)

- R2-Q1 Zone table shape → three tables: a version per location with no overlap by `EXCLUDE`, a zone per version, and an exception per employee. Distance in Go, no PostGIS. (ARC, my option 1) → BR11.
- R2-Q2 Lock between a clock-in and a roster save → a shared and exclusive advisory lock pair per employee, owned by `platform/plannedwork`. The number is the next free namespace of the registry, not `7_310_xxx` (announcement). The schedule changes are change requests S1 to S4 for `feature/schedule`; that branch is not edited. (ARC, my option 1, with the namespace correction) → "Lock registry request", BR24.
- R2-Q3 Permohonan contract → two ports in `platform/`, wired by `internal/app`. A proposal for the Permohonan pipeline. (ARC, my option 1) → "Ports for Permohonan", BR23.
- R2-Q4 Settings keys → a small set: late tolerance, early-leave tolerance, break fallback, correction deadline, clock-out cut-off hours, retention months, per-flag action, accuracy limit. Attendance also owns the clock-in window key (schedule BR20 drops it). Everything else is a code invariant with a reason. (ARC and user plan of a Settings cleanup) → BR30, "Code invariants". Nine keys.
- R2-Q5 Clock-out cut-off → the earlier of the next clock-in window and the planned end plus 12 hours (Settings), never before the planned end. After it the day has MISSING_CLOCK_OUT. A request through Permohonan fixes it. (user) → BR15, AC19, AC65, AC66, AC79 to AC81.

Assumptions added by round 2 (they were sub-points that the answers did not cover; the start bundle shows them):

- A9 (user answer at the Ready stop, 2026-12-23, CHANGED): a Clock In for the next occurrence is allowed while the earlier one is open. The earlier one closes as MISSING_CLOCK_OUT at that moment, with no Clock Out time. A request or an HR correction fixes it (BR15, AC81 to AC83). The first A9 (refuse with 409) is withdrawn.
- A10 (user answer at the Ready stop, 2026-12-23, ACCEPTED): the soft anomaly `OPEN_PAST_END` shows to the Atasan 2 hours after the planned end of an occurrence with no Clock Out (the legacy trigger, §7.6, a code invariant). The hard anomaly `MISSING_CLOCK_OUT` appears at the cut-off or at the Clock In of the next occurrence.
- A11 (design, 2026-12-23; user decision the same day: split shifts are supported, two or more work periods on one date): BR4 says "per work date", but AC79 and AC81 have two occurrences on one work date. The unique key is (employee, work date, occurrence number). The occurrence number is the `occurrence_no` of the reader (1 to 3, in time order; schedule BR62). The reader answers `occurrences`, one entry per work period of the date, and `planned` equals the first (schedule api.md, `GET /api/app/me/schedule`; Contract SHA 02a8835b on `feature/schedule`). A date has at most 3 periods. The `period_no` of schedule rows is a schedule key and attendance does not store it. BR4, BR13 to BR16, and AC79 to AC83 apply to each period. The server, not the client, picks the period of a punch (S10): Clock In goes to the first period of the date with no Clock In whose window is open; Clock Out and breaks go to the open period. The screens show every period of a date (AC84).
- A12 (design, decided by ARC 2026-12-23, D3 option 1): Start Break and End Break are light punches. They carry the idempotency key and use the server time only: no selfie, no GPS, no challenge, no zone check. BR6 and BR36 to BR39 apply to Clock In and Clock Out. A break is bounded by BR14 (BREAK_OVER) and BR45 (rate limit).
- A13 (design, decided by ARC 2026-12-23, D1 option 1): the self-service routes of attendance live in the module `attendance` under `/api/app/attendance/me/`. A module never imports another module (A03), and `modules/me` would need the attendance store. The rule S01 and its check BSEC001 get a second exception for these routes (`x-permission: "-"`). The plan has a task for the rule change.- ASSUMPTION A14 (design, 2026-12-23): attendance adds one key `attendance:audit:read` for the correction report and the alert of BR44 (Admin). It is not a Settings key.

## Ready

Ready: ya (user, 2026-12-23). Answers: go to design; A10 accepted; A9 changed (a Clock In for the next occurrence is allowed, the open earlier one closes as MISSING_CLOCK_OUT). The summary below is the text of the stop.

Summary for the stop message:

- Problem: HRIS has no attendance record. Attendance records Clock In, Clock Out, and breaks with server time, GPS, and a live selfie; it judges each day against the planned work of `schedule`; HR and the Atasan review the exceptions. The employee uses a phone (mobile employee shell, PWA).
- Size: 48 active rules (BR1 to BR49, BR33 withdrawn), 86 examples (AC1 to AC87, AC44 withdrawn), 28 abuse cases (AB1 to AB29, AB11 withdrawn), 19 threats (T1 to T19). The module is Full tier and is too big for one plan: the four slices of "Recommendation" each get a plan. The build waits for the contract lock of `schedule`.
- Coverage: C1 to C9, C11, C12, C13 are Clear. C10 is Clear with one release gate: the reading of UU 27/2022 for the selfie (biometric data) and the 6-month retention is a practitioner source, so Legal reviews it before production. It is not a design question.
- Assumptions: A1 clock-in needs a planned work day; A2 the privacy notice blocks clock-in until acknowledged; A3 reconciliation with the legacy attendance system waits for a cutover plan; A4 approved leave does not change the daily status until `leave` exists; A5 the FLEXIBLE pattern rule for late and early leave; A6 the note range 10 to 500; A7 new terms go into `docs/product-context.md`; A8 all new lists are paged; A9 (changed at the stop) a Clock In for the next occurrence is allowed and closes the earlier one as MISSING_CLOCK_OUT; A10 (accepted) the `OPEN_PAST_END` soft anomaly at 2 hours. Added by design: A11 to A14.
- Dependencies that need another pipeline before the build: `feature/schedule` (change requests S1 to S4 and the contract lock), Permohonan (accepts the two ports), `overtime` (orders and the approver key), `privacy-notice` (the acknowledgement state).
- Mandatory for this module (user decision 2026-12-23): QA black box per AC, white box per BR, every abuse case, the security reviews, and the full local verify before the merge.

## Open questions

The design decisions D1 to D10 are closed in the plan (`## Design decisions`). Two items wait for other pipelines and do not block the Ready stop:

- Permohonan accepts or changes the two ports (owner: the Permohonan pipeline, blocks: the plan of slice 3).
- `feature/schedule` accepts the change requests S1 to S4 (owner: the schedule pipeline, blocks: the plan of slice 2).

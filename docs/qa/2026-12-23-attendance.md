# QA report — attendance

- Branch: `feature/attendance`
- Plan: `docs/plans/2026-12-23-attendance.md`
- Module docs: `docs/modules/attendance/`
- Tested code commit: `5684a252` (head of the branch; the report commit is later, L384). Round 1 tested `27d90f25` (FAIL); this is rerun 1.
- QA holder: Claude Sonnet 5.5 (QA position) · Mode: solo
- Result: PASS (no high or medium finding open; Q5 and Q7 stay as low items; black box signed by Mikael Aditya N on 2026-12-23, see Sign-off)
- Counts: black box   53 NOT RUN   40 PASS    1 N/A    0 FAIL ; white box   73 PASS    0 FAIL 

## Black box

One row per case, from an `AC` row of the module README. NOT RUN rows name the white-box test that covers the AC.

Round 1 setup (head `27d90f25`): dev API and worker, own S3 store (127.0.0.1:9010), test location with zone Pacific/Kiritimati (UTC+14), so planned work date 2026-12-24 starts at 10:00 UTC. Employees: Reffy, Ragel, Wati, Rani, Dito (employees), Hana (HR, all keys), Hesti (HR, correct key only), Budi (Atasan), Fani (Finance), Zed (company QA2), Super Admin. `results.tsv` holds one PASS or FAIL line per assertion. Evidence IDs name files under `.design-board/qa/attendance/evidence/<ID>.json` (local, not committed).

Rerun 1 (head `5684a252`): the dev database is new (migrated by `bun run migrate`, Super Admin only). Data made through the API: company PT QA Dua with the location `APIA2` (zone Pacific/Apia, UTC+13; local 23:2x on 2026-12-23 during the run), geofence radius 100 m, FIXED pattern 00:30 to 23:30 valid from 2026-12-24, employees Reffy (arrangement `UNMAPPED_QA`), Wati, Rani, Dito, Tika (no assignment). Every employee has the first Settings value `schedule.work_mode.by_arrangement = {}`, so the reader answers `work_mode` null for each of them. A new Settings version can start on 2026-12-25 at the earliest, so no mapped WFO or WFA employee exists in this run. Rerun evidence IDs are in `/tmp/qa-rerun/evidence/` and `.design-board/qa/attendance/evidence/` (local, not committed). Rows BB90 to BB94 are new.

Result NOT RUN means no saved live assertion checks every Expected clause. The covering white-box test is named in the Actual column.

| ID | AC | Steps | Expected | Actual | Result | Evidence |
|---|---|---|---|---|---|---|
| BB1 | AC1 | Reffy sends Clock In before the window opens. | 422 and a message that points to a request. | 422 `OUTSIDE_WINDOW` before the window (BB_AC2_noplan). The exact second of the boundary needs a clock control. Covered by `TestClockInWindowAC1`. | NOT RUN | BB_AC2_noplan |
| BB2 | AC2 | Reffy sends Clock In with no planned work today. | 422, no record, reason shown. | Round 1: 422 `OUTSIDE_WINDOW`, tomorrow's occurrence is a candidate. Rerun 1: Tika has no assignment. Clock In: 422 `NO_PLANNED_WORK` with the message "Tidak ada jadwal kerja untuk hari ini". Tika has no record. DAY_OFF and NO_SCHEDULE_MATCH were not set up (`TestClockInWithoutPlannedWorkAC2AndAC46`). | PASS | BB2_noplan |
| BB3 | AC3 | Send a Clock In body with a `time` field. Read the stored time of a normal Clock In. | 422 for `time`. The stored time is the server time. | `time` refused 422. Stored time of a valid punch (Vina, new pattern) equals the server clock: difference 0 s. The API has no device clock field. | PASS | BB_AB20_time, BB4_AC6_in, BB11_AC3_servertime |
| BB4 | AC4 | Send Clock In with key K1, again with K1, then with K2. Change the payload with K1. | Same key: first result, one record. K2: 409 naming the first time. | K1 replay: 200, `replayed:true`, same `punch_id`, one record. K2: 409 `ALREADY_CLOCKED_IN` with the first local time. Changed payload: 409 `IDEMPOTENCY_CONFLICT`. | PASS | BB8_AC4_first, BB8_AC4_replay, BB8_AC4_onerecord, BB8_AC4_second, BB4_S11_changed |
| BB5 | AC5 | Hana sends 9 parallel Clock In requests with 9 keys. | One 201, the others 409, one record. | 1 × 201 and 8 × 409. One record. | PASS | BB4_AC5_race, BB4_AC5_onerecord |
| BB6 | AC6 | Send Clock In with coordinates and a photo. Send unknown fields `inside_zone`, `employee_id`, `original_time`. | Record holds time, accuracy, key, checksum, zone result. Unknown field gives 422. | Unknown fields 422. Record detail holds accuracy, zone result, evidence. The checksum and the pattern version id are not in the API answer (HR must not see them), so I checked them only in the white-box test `TestStoredPunchHoldsTheEvidenceAC6`. | NOT RUN | BB_AB20_inside_zone, BB_AB20_employee_id, BB_AB20_original_time, BB4_AC6_in |
| BB7 | AC7 | Clock In with accuracy 50, 51, no photo, a script file with a JPEG type. | 50: 201. 51: 422. Not an image: 422. | 50: 201. 51: 422. No photo: 422. `evil.jpg`: 422 `photo_type`. | PASS | BB4_AC6_in, BB4_AC7_acc51, BB_AC7_nophoto, BB_AB6_evil |
| BB8 | AC8 | Judge a point 100.0 m and 100.5 m from the zone centre. | IN_ZONE at 100.0 m, OUT_OF_ZONE at 100.5 m. | A live point at an exact distance is not repeatable with a phone. Covered by `TestJudgeZonesAC8`. | NOT RUN | - |
| BB9 | AC9 | WFA with no area, point far away, accuracy 51. | 201 with NOT_CHECKED. Accuracy 51 still gives 422. | The work-mode mapping used here returns WFO only. WFA was not set up. Covered by `TestWorkFromAnywhereAC9AC10AC78`. | NOT RUN | - |
| BB10 | AC10 | WFA with an area, point far away. | 201, no OUT_OF_ZONE flag, no note. | Not set up. Covered by `TestWorkFromAnywhereAC9AC10AC78`. | NOT RUN | - |
| BB11 | AC11 | WFO, point outside the zone, no note, then a note of 15 characters. | No note: 422 `NOTE_REQUIRED`. With note: 201 with OUT_OF_ZONE and the note stored. | No note: 422 `NOTE_REQUIRED`. With note: 201, flag OUT_OF_ZONE. The Atasan request and notification are not part of this release (Permohonan is deferred). | PASS | BB4_AC11_ooz_nonote, BB4_AC11_ooz |
| BB12 | AC12 | HR creates a version with a past start, an overlapping version, a version used by a punch, an exception with end ≤ start. | Past start 422. Used version: 409 with a message to make a new version. Bad exception 422. | Past start 422. Overlap 409. Cancel of a begun version 409 `STALE_VERSION`. Exception end before start 422 and end equal to start 422. Bad zones (×5) 422, radius 1 and 10000 accepted. Cancel of an unused version 200. | PASS | BB_AC12_past, BB_AC12_overlap, BB_AC12_exc_reverse, BB_AC12_exc_equal, BB_BR11_bad_58e049, BB_BR11_bounds, BB_AC12_cancel |
| BB13 | AC13 | HR creates an exception for Reffy, then Reffy punches far away. HR lists and cancels the exception. | Exception stored, no zone check while active, over at 00:00 of the end date. | Exception create 201, overlap 409, list, cancel 200, unknown employee 404. Rerun 1: exception for Dito from 2026-12-23 to 2026-12-27 created (201). Dito punches 11 km from the zone with no zone check: 201, `zone_result` NOT_CHECKED (BB13_punch_in_exception). The end-date boundary was not run (needs a clock control). Covered by `TestResolveZoneRuleExceptionWinsAndTheEndDateIsExclusive`. | NOT RUN | BB_AC13_exc_create, BB_exc_overlap, BB_exc_list, BB_exc_cancel, BB13_punch_in_exception |
| BB14 | AC14 | Open `/me/attendance` as an employee with no planned work, at 390 px. | The screen shows an empty state and no Clock In button. | `/me/today` NONE with `NO_PLANNED_WORK`. The screen shows "Belum ada jadwal untuk hari ini" and no button. The missing-geofence variant was not set up. Q2 (early shift) is closed: see BB90. Rerun 1 read the API for Tika again: NONE with `NO_PLANNED_WORK` (BB14_today_none); the 390 px screen was not opened again. | NOT RUN | BB_AC14_today, shot-bb-ac14-empty-390.png |
| BB15 | AC15 | Clock In late with tolerance 0. | Late minutes follow the rule. | No planned start could be reached. The API refuses a pattern that starts today (422 `START_BEGUN`), so the earliest start is 2026-12-24 00:00 local (10:00 UTC), after this run. Rerun 1: the same refusal on a new pattern valid from today (422 `START_BEGUN`, START_BEGUN_today). With the zone Pacific/Apia the earliest planned start is 2026-12-24 00:30 local = 11:30 UTC, after this run. QA does not wait for a clock time. Covered by `TestLateMinutesAC15`. | NOT RUN | - |
| BB16 | AC16 | Clock Out before the planned end. | Early-leave minutes follow the rule. | Round 1: Clock Out stored with EARLY_LEAVE, the minute value was not asserted. Rerun 1: Reffy punches out at 2026-12-23 10:22 UTC against a planned end of 2026-12-24 10:30 UTC (tolerance 0): `early_leave_minutes` 1448 = 24 h 8 min, as the rule says. Wati: 1448 as well. | PASS | BB89_clockout_nomode, BB89_clockout_inzone |
| BB17 | AC17 | Two breaks of 35 and 30 minutes with allowance 60. | Total 65, BREAK_OVER 5 minutes. | A live break of 35 minutes is not practical. Covered by `TestBreakOverAC17` (rerun on `27d90f25`). | NOT RUN | - |
| BB18 | AC18 | Start a second break while one is open. Start a break with no Clock In. End with no open break. 6 parallel Start Break. | Second start 409. No Clock In: 422. | Start 201, second start 409 `BREAK_ALREADY_OPEN`, end 200, end with none open 422 `NO_OPEN_BREAK`, 6 parallel starts: 1 × 201 and 5 × 409. The no-Clock-In case was refused by the rate limit (429), not asserted. | PASS | BB5_AC18_start, BB5_AC18_second, BB5_AC18_end, BB5_AC18_end2, BB5_AB2_break_race |
| BB19 | AC19 | Clock Out after the cut-off. | 201 before the cut-off, 422 at the cut-off. | A 12-hour wait is not practical. Covered by `TestClockOutCutoffAC19`. | NOT RUN | - |
| BB20 | AC20 | Night shift Clock In and Clock Out. | Both punches have the same work date. | No night-shift pattern was set up. Covered by `TestNightShiftAC20`. | NOT RUN | - |
| BB21 | AC21 | Calendar effect HALF, Clock Out early. | Early-leave minutes against the work-until time. | Not set up. Covered by `TestEarlyLeaveMinutesAC16AndAC21`. | NOT RUN | - |
| BB22 | AC22 | A day with a Clock In and no Clock Out, status job runs. | MISSING_CLOCK_OUT. Same result on a second run. | The job runs after the cut-off, 12 hours after the planned end. A live run needs a past day and a clock control. Covered by `TestStatusRebuildAC22`. | NOT RUN | - |
| BB23 | AC23 | The anomaly queue, before and after the status job. | NOT_CLOCKED_IN shows for the Atasan in scope after the grace. | Empty queue before the job, rows after the 15-minute job. NOT_CLOCKED_IN not asserted. See Q4. Covered by `TestStatusRebuildMakesNotClockedInAC23`. | NOT RUN | BB_AC23_anomalies |
| BB24 | AC24 | Read the anomaly list and the page text. | No deduction, fine, or sanction word. | The UI test covers the words. The live list shows flags only. Covered by `TestAnomalyListAC23AndAC24`. | NOT RUN | - |
| BB25 | AC25 | HR corrects the in-time. Send a correction that changes the original time. | Original and effective times show. Original time change gives 422. | Original 09:40-style value kept, effective time changed, one correction row. `original_time` in the body: 422. | PASS | BB6_AC25_effective, BB6_AC59_original |
| BB26 | AC26 | Correction with reasons of 9, 10, 1001 characters. | 422, 201, 422. | 422, 201, 422. | PASS | BB6_AC26_r9, BB6_AC26_r10, BB6_AC26_r1001 |
| BB27 | AC27 | Correction with out = in, out before in, a future time. | 422 for each. | 422 for each. | PASS | BB6_AC27_equal, BB6_AC27_before, BB6_AC27_future |
| BB28 | AC28 | HR corrects the own record. Admin corrects the record of HR. | 403, then success. | 403. Admin: 201. | PASS | BB6_AC28_own, BB6_AC28_admin |
| BB29 | AC29 | HR saves a correction. Read the activity log. | One line with actor, before, after, reason. | The activity log holds the line with before, after, and reason. | PASS | BB10_AC29_log |
| BB30 | AC30 | Approve a Permohonan request "lupa Clock Out". | A correction with the source "request". | Permohonan is deferred (N6, N9). Covered by `TestApplierAC30AndAC77`. | NOT RUN | - |
| BB31 | AC31 | Resend a rejected request. | Third request answers 409. | Permohonan is deferred. No test exists for AC31 (Q7). | NOT RUN | - |
| BB32 | AC32 | The port reads a batch of pairs. | One query, only pairs with punches. | Internal port, no HTTP route. Covered by `TestThePortAnswersWithOneQueryForTheBatch`. | NOT RUN | - |
| BB33 | AC33 | A roster save and a Clock In in parallel. | One winner, no conflict, or `ATTENDANCE_EXISTS`. | Round 1: roster create returned 500 when the period starts before the Settings effective date (Q8). Rerun 1: it answers 422 now (BB94); the parallel run was not repeated. Covered by `TestParallelSaveAndClockInGiveOneWinnerPerPair`. | NOT RUN | - |
| BB34 | AC34 | Retention job on day 181 and 182. | Evidence stays, then it is deleted. | Needs a 180-day clock. Covered by `TestEvidenceRetentionAC34AndAC35`. | NOT RUN | - |
| BB35 | AC35 | An open request keeps the evidence. | The evidence stays while a request is open. | Needs Permohonan. Covered by `TestEvidenceRetentionAC34AndAC35`. | NOT RUN | - |
| BB36 | AC36 | Clock In with an unread privacy notice that needs acknowledgement. | 422 `PRIVACY_NOT_ACKNOWLEDGED`, then 201. | The notice is not required in the dev data. Covered by `TestPrivacyGateAC36`. | NOT RUN | - |
| BB37 | AC37 | Atasan out of scope asks evidence. HR with the key asks evidence. Read the activity log. | 404 out of scope. HR 200 and a log line. | Out of scope: 404. HR and Atasan in scope: 200. The log holds one line per opening. | PASS | BB5_AC37_hr_evidence, BB5_AC37_budi_evidence, BB5_AB4_budi_scope, BB5_AB4_evidence_scope, BB5_AC37_fin |
| BB38 | AC38 | Reffy opens the own selfie. Use the URL after 62 s. | No activity line. The URL expires. | Own evidence 200, no log line. Fetch within life: 200 `image/jpeg`. After 62 s: 403. Tampered URL: 403. | PASS | BB5_AC38_own, BB5b_AC60_within, BB5b_AC60_after |
| BB39 | AC39 | HR lists records with a filter. Ask `take` 101. | The table shows. A cap of 2,000 rows needs a narrow filter. | Records empty state 200. `take` 101: 422. The 2,001-row cap was not run (needs 2,001 rows). Covered by `TestRecordListCapAC39`. | NOT RUN | BB_AC39_records, BB_records_take101 |
| BB40 | AC40 | Export 365, 366, 367 days, XLSX. Read the CSV. | CSV with BOM, CRLF, no selfie, GPS, or original time. 367: 422. Formula cell escaped. XLSX: 422. | 365 and 366: 200. 367: 422 `RANGE_TOO_LONG`. XLSX 422. BOM, CRLF, 14 columns without selfie, GPS, original time. Formula cell `=1+1` starts with `'`. | PASS | BB_AC40_366, BB_AC40_367, BB_AC40_xlsx, BB7_AC40_columns |
| BB41 | AC41 | Read the Settings keys of the module. | Values only through the Settings reader. | Static check by the archtest. The catalog holds ten keys. Rerun 1: README BR30 and AC41, `data.md`, `flow.md`, `api.md` say ten (Q6 closed); `TestAttendanceCatalogHoldsExactlyTheTenKeys` PASS on `5684a252`. Covered by that test. | NOT RUN | - |
| BB42 | AC42 | Phone offline, tap Clock In, at 390 px. | No queue. "Belum terkirim" and a link. | Not run. A browser check needs a phone, an emulator, or devtools control of the network and Cache Storage. This session had none. The covering automated test is named in WB31, WB49, and WB70. Covered by the UI test in WB31. | NOT RUN | - |
| BB43 | AC43 | Two punches 30 km apart in minutes. | IMPLAUSIBLE_TRAVEL on the second, accepted. | Clock Out 30 km away: first 422 `NOTE_REQUIRED`, then 201 with the flag. | PASS | BB5_AC43_travel_nonote, BB5_AC43_travel |
| BB44 | AC44 | - | Withdrawn. | Withdrawn. | N/A | - |
| BB45 | AC45 | Clock In with another `employee_id`. IDOR on `/me/punches/{id}`. | 422. 404 for another's id. | `employee_id`: 422. IDOR: 404. | PASS | BB_AB20_employee_id, BB5_AB4_idor_me, BB5_AB4_idor_me2 |
| BB46 | AC46 | Clock In after the exit date. | 422. | Needs an employee with an exit date. Covered by `TestClockInWithoutPlannedWorkAC2AndAC46`. | NOT RUN | - |
| BB47 | AC47 | Challenge life 120 s. Reuse. Foreign challenge. | Expired: 422 `CHALLENGE_INVALID`. Reuse: 422. | Challenge aged 128 s: 422 `CHALLENGE_INVALID`. Challenge of Fani used by Budi: refused. Reuse hit `ALREADY_CLOCKED_IN` first (my order of steps). The 119-second success case was not run. | NOT RUN | BB5b_AC47_expired, BB4_AC47_foreign |
| BB48 | AC48 | Position 1 h old and 5 min in the future. | STALE_LOCATION, note required, generic answer. | Both: 422 `NOTE_REQUIRED`, generic body. | PASS | BB4_AC48_stale, BB4_AC48_future |
| BB49 | AC49 | Same photo from two accounts. Look for a file input at 390 px. | Both stay, second flagged, no file input. | Same photo and device: `NOTE_REQUIRED`, then 201, both stored. The UI test checks "has no file input at the step Foto (AC49)". The file-input check was not run in a browser. Covered by the UI test above. | NOT RUN | BB4_AC49_dup_nonote, BB4_AC49_dup |
| BB50 | AC50 | First punch of a device. Same device for two accounts. | NEW_DEVICE, then SHARED_DEVICE. | First punch of a new device: `NOTE_REQUIRED` (NEW_DEVICE). Shared device with the duplicate photo: flagged and stored. | PASS | BB4_AC68_nonote, BB4_AC49_dup |
| BB51 | AC51 | Desktop user agent with action FLAG. | 201 with NON_MOBILE_AGENT. REFUSE gives 422. | FLAG: 422 `NOTE_REQUIRED`, then 201. REFUSE needs a Settings version effective tomorrow. | NOT RUN | BB4_AC51_desktop, BB4_AC51_desktop2 |
| BB52 | AC52 | Action REFUSE for travel. | 422 and an attempt row. | Needs a Settings version effective tomorrow. Covered by `TestImplausibleTravelAC52`. | NOT RUN | - |
| BB53 | AC53 | Accuracy 51 with every action FLAG. | 422 still. | Accuracy 51: 422. The "every action FLAG" part is the default. Covered by `TestProtocolRefusalsIgnoreTheFlagActionsAC53`. | NOT RUN | BB4_AC7_acc51 |
| BB54 | AC54 | Parallel corrections with one row version. | One 200, one 409 `STALE_VERSION`. | 2 parallel: 201 and 409. 5 rounds of 3 parallel: one winner each. One correction row. | PASS | BB6_AC54_race, BB6_AC54_onerow, BB6_AC54_race5, BB6_AC54_stale |
| BB55 | AC55 | Correction against the retention job in parallel. | No failed correction. | Needs expired evidence. Covered by `TestCorrectionAndRetentionInParallelAC55`. | NOT RUN | - |
| BB56 | AC56 | `PUT`, `PATCH`, `DELETE` on records and corrections. | 404 or 405. | 404 for each method. The database trigger is white-box only. | PASS | BB10_AC56_rec_PUT, BB10_AC56_rec_PATCH, BB10_AC56_rec_DELETE, BB10_AC56_corr_PUT, BB10_AC56_corr_PATCH, BB10_AC56_corr_DELETE, BB10_AC56_clockin_delete |
| BB57 | AC57 | 22 corrections by one HR user in one day. | One notification at the 21st, none at the 22nd. | 22 corrections: exactly one notification "Koreksi absensi melebihi batas harian" to Hana (holder of the audit key). The correction report lists the actors. | PASS | BB10_AC57_notif, BB10_AC57_sa_none, BB6_AC57_report |
| BB58 | AC58 | Photo of 2 MiB plus 1 byte. 21 punch requests in one minute. | 413. The 21st: 429. | 2 MiB + 1: 413. Requests 1 to 20: 201. Requests 21 and 22: 429. | PASS | BB_AC58_big, BB7_AC58_429 |
| BB59 | AC59 | Unknown field `inside_zone`. `original_time` in a correction. | 422. | 422 for each. | PASS | BB_AB20_inside_zone, BB6_AC59_original |
| BB60 | AC60 | Object key of a selfie. URL at 60 s and after 61 s. | No employee id or name. 200, then 403. | Key is random hex. URL: 200 within life, 403 after 62 s, 403 with no signature. | PASS | BB5b_BR47_key, BB5b_AC60_within, BB5b_AC60_after, BB5b_BR47_private |
| BB61 | AC61 | HR with `correct` and without `evidence:read`. | Evidence 403, correct 200. | Evidence 403. Correct allowed. Evidence reader cannot correct. | PASS | BB5_AC61_hesti, BB_AC61_evidence, BB_AC61_budi_corr |
| BB62 | AC62 | Atasan asks a missing id and an out-of-scope id. | Same 404 body. | Both 404. Bodies equal apart from `requestId`. | PASS | BB5_AC62_scope, BB5_AC62_same_body, BB_AC62_missing |
| BB63 | AC63 | Device zone differs from the location zone. | Server instant and location zone decide. | The device sends no zone field in this API. The server stores its own time. Covered by `TestServerTimeIsTheOnlyTimeAC3AndAC63`. | NOT RUN | - |
| BB64 | AC64 | Attempt rows older than 90 days. | Deleted. | Needs old rows. Covered by `TestAttemptsCleanupAC64`. | NOT RUN | - |
| BB65 | AC65 | Cut-off with the next start. | Earlier of the two. | Covered by `TestClockOutCutoff`. | NOT RUN | - |
| BB66 | AC66 | Night shift cut-off. | Earlier of the two. | Covered by `TestClockOutCutoff`. | NOT RUN | - |
| BB67 | AC67 | FLEXIBLE pattern late minutes. | Late 10 at 10:10. | No FLEXIBLE pattern set up. Covered by `TestFlexibleWindowAC67`. | NOT RUN | - |
| BB68 | AC68 | Out of zone with no note, then the same key and challenge with a note. | 422 `NOTE_REQUIRED`, no row, challenge unused. | No note: 422, then 201 with the note. | PASS | BB4_AC11_ooz_nonote, BB4_AC11_ooz |
| BB69 | AC69 | Notes of 5, 9, 500, 501 characters. A `<script>` note. | 422, 201, 422. Script shown as text. | 5 and 501: 422. Script note stored as text and shown escaped in the record detail at 1440 px. | PASS | BB4_AC69_note9, BB4_AC69_note501, BB4_AC6_in, shot-hr-record-detail-1440.png |
| BB70 | AC70 | Only DUPLICATE_PHOTO flagged, no note. | 422 `NOTE_REQUIRED`, no flag name in the body. | 422, generic body. Checked for the words "duplikat", "foto", flag names. | PASS | BB4_AC49_dup_nonote, BB4_AC70_generic2 |
| BB71 | AC71 | Action REFUSE for DUPLICATE_PHOTO. | 422 `SUSPICIOUS_PUNCH`. | Needs a Settings version effective tomorrow. Covered by `TestDuplicatePhotoRefusedAC71`. | NOT RUN | - |
| BB72 | AC72 | Log out, list the Cache Storage of the origin. | No `/api` or `/me` entry. | Not run. A browser check needs a phone, an emulator, or devtools control of the network and Cache Storage. This session had none. The covering automated test is named in WB31, WB49, and WB70. Covered by WB49 and WB70. | NOT RUN | - |
| BB73 | AC73 | Offline, tap Clock In. | No queue, nothing stored. | Not run. A browser check needs a phone, an emulator, or devtools control of the network and Cache Storage. This session had none. The covering automated test is named in WB31, WB49, and WB70. Covered by WB49. | NOT RUN | - |
| BB74 | AC74 | Print data. 367 days. No `export` key. | Same columns. 422. 403. | Print data 200. 367 days 422. Hesti (no key) 403. The print layout (grayscale) was not run in the browser. | NOT RUN | BB_AC74_print, BB_AC74_print367, BB_AC74_export_hesti |
| BB75 | AC75 | Break fallback of 45 minutes. | BREAK_OVER 1 minute at 46. | Covered by `TestBreakFallbackAC75` (rerun on `27d90f25`). | NOT RUN | - |
| BB76 | AC76 | Day off with an overtime order. | 422, then window by the order. | Needs the overtime reader. Covered by `TestDayOffWithAnOvertimeOrderAC76`. | NOT RUN | - |
| BB77 | AC77 | Request deadline 7 days. | 201, then `DEADLINE_PASSED`. | Needs Permohonan. Covered by `TestApplierAC30AndAC77`. | NOT RUN | - |
| BB78 | AC78 | WFA at a location with no geofence. | 201, no flag, no note. | Not set up. Covered by `TestWorkFromAnywhereAC9AC10AC78`. | NOT RUN | - |
| BB79 | AC79 | Split day cut-off. | Not before the planned end. | Covered by `TestClockOutCutoff`. | NOT RUN | - |
| BB80 | AC80 | Weekend cut-off. | Saturday 05:30. | Covered by `TestClockOutCutoff`. | NOT RUN | - |
| BB81 | AC81 | Clock In of occurrence B while A is open. | 201 for B, A gets MISSING_CLOCK_OUT. | Second Clock Out of a closed record: 422 `NOT_CLOCKED_IN`. Occurrence B live case not set up. Covered by `TestClockInOfTheNextOccurrenceLeavesACompleteRecordAC81`. | NOT RUN | BB5_AC81_closed |
| BB82 | AC82 | Correct A after AC81. | A complete, anomaly resolved. | Covered by `TestCorrectionOfAClosedRecordAC82`. | NOT RUN | - |
| BB83 | AC83 | Clock Out of A and Clock In of B in parallel. | One of two orders, no deadlock. | Covered by `TestClockOutAndNextClockInInParallelAC83` and `TestParallelEndBreakAndClockInDoNotDeadlock`. | NOT RUN | - |
| BB84 | AC84 | Read the history and the screen with three periods. | Three periods listed. | History of the month 200. The three-period screen was not set up. Covered by `TestTodayThreePeriodsAC84`. | NOT RUN | BB_AC84_history |
| BB85 | AC85 | Roster save and Clock In in parallel, 50 times. | No deadlock. | Covered by `TestTwoSavesWithTheIdsInOppositeOrderFinish`. | NOT RUN | - |
| BB86 | AC86 | Three punches in parallel, 30 times. | Each run ends in a legal state. | Covered by `TestThreePunchesInParallelAC86`. | NOT RUN | - |
| BB87 | AC87 | Act-as token for Reffy: challenge, Clock In, Clock Out, Start Break, End Break, correction, absence. Read `/me/today`. | 403 `ACT_AS_BLOCKED` for each write. The read works. | Challenge, Clock In, Clock Out, Start Break, End Break, correction, absence: 403 `ACT_AS_BLOCKED`. `/me/today` 200. Geofence writes carry no guard (Q5). | PASS | BB_AC87_challenge2, BB_AC87_clockin2, BB_AC87_clockout2, BB_AC87_break_start2, BB_AC87_break_end2, BB_AC87_correction, BB_AC87_absence, BB_AC87_actas_read2 |
| BB88 | Permissions | 401, 403, 200 for every route and role. | 401 with no session. 403 without the key. | 113 assertions PASS: no session 401, Finance 403, Reffy 403 on HR routes, HR 200. Validate runs before the employee-link check (422 before 403 for an invalid body). | PASS | `results.tsv` rows `M401_*`, `M403_*`, `M200_*`, `S403_*` |
| BB89 | Q1 | Clock In when the reader answers `work_mode` null. | 201 or a clear 4xx. | Round 1: 500 (see Q1). Rerun 1: the reader answers `work_mode` null for Reffy (arrangement with no entry) and for Wati (Settings value `{}`). Clock In in zone with a note: 201, `work_mode` WFO. Clock In 11 km outside the zone with no note: 422 `NOTE_REQUIRED`; with a note: 201, `zone_result` OUT_OF_ZONE, `work_mode` WFO, so the missing mode is judged as WFO. Clock Out of Reffy (outside) and Wati (inside): 201 each. The first attempts of Wati (Clock In and Clock Out) answered `NOTE_REQUIRED` for a new device and a duplicate photo; they are my test data, not a fault. The WFA branch (no zone check) could not run live: a mapping version can start on 2026-12-25 at the earliest. `TestWorkModeRulesOfTheQAFix` (subtest "WFA keeps no zone check") and `TestMissingWorkModeIsTreatedAsWFOQ1` PASS. | PASS | BB89_nomode_ooz_nonote, BB89_nomode_ooz_note, BB89_clockout_nomode, BB89_clockout_inzone, Q3_clockin |
| BB90 | Q2 | Reffy (shift 00:30 local, now 23:21 local of the day before) opens `/me/today`. | The screen shows the occurrence that Clock In targets. | `/me/today`: `work_date` 2026-12-24, `next_action` CLOCK_IN occurrence 1, period state NEXT, `planned_start_at` 2026-12-23T11:30Z, window opens 08:30Z. Wati then clocked in on the same occurrence (201). | PASS | today-reffy.json, Q3_clockin |
| BB91 | Q3 | Wati sends a Clock In with accuracy 51 at 23:22 local (refused), then a valid Clock In for work date 2026-12-24. HR reads the record. | `refused_attempts` counts the refusal on the occurrence work date. | Accuracy 51: 422. Valid Clock In: 201. Record detail: `work_date` 2026-12-24, `refused_attempts` 1. | PASS | Q3_refused_acc51, Q3_clockin, Q3_record.json |
| BB92 | Q4 | Reffy punches outside the zone with a note. HR reads the record at once. | The record shows OUT_OF_ZONE with no wait for the 15-minute job. | The record read right after the 201 (same second) holds `anomalies` with kind OUT_OF_ZONE, `resolved_at` null. | PASS | Q4_record_right_after |
| BB93 | Q6 | Super Admin saves a correction. Open the correction report. Open a record with a 490-character note at 1440 px. | The report shows "Akun tanpa nama" for the nameless actor. The CATATAN column wraps inside the card. | The API answers `actor_name` null; the screen shows "Akun tanpa nama" in the actor cell. Record detail at 1440 px: the note wraps over 4 lines (white-space pre-wrap, overflow-wrap break-word), the unbroken `xxx` part wraps, the cell ends inside the card edge, no horizontal scroll. | PASS | Q6_correction_sa, Q6_report, Q6-catatan-1440.png |
| BB94 | Q8 | HR creates a roster for a period before the Settings date (2026-12-21, 2026-12-14). | 422, no 500. | 422 `VALIDATION_ERROR` on `period_start` with the message "Tanggal mulai periode belum tercakup pengaturan roster yang berlaku", both dates. Control: period 2026-12-28 answers 201. | PASS | Q8_before_2026-12-21, Q8_before_2026-12-14, Q8_after_ctl |

## White box

One row per `BR` row and per abuse case.

Rerun 1 on `5684a252`: I reran `TestMissingWorkModeIsTreatedAsWFOQ1`, `TestWorkModeRulesOfTheQAFix`, `TestWorkFromAnywhereAC9AC10AC78` (attendance package) and `TestAttendanceCatalogHoldsExactlyTheTenKeys` (archtest): all PASS. I did not rerun the full suites; the other white-box rows keep the round 1 result and the CI result of the branch. Rows WB1 to WB72 keep their code locations from round 1; line numbers may have moved.

Round 1, run on `27d90f25`: `go test -race -count=1 ./internal/modules/attendance/... ./internal/archtest/... ./internal/parity/... ./internal/platform/plannedwork/... ./internal/platform/hrsettings/...` all `ok`; web `test:logic src/test/attendance` 292 passed; `test:ui src/test/attendance` 139 passed (10 files). Paths are relative to `apps/api/internal/modules/attendance/` unless noted. Tests are in the same folder.

| ID | BR or X | Code location (path:line) | Test that proves it | Result | Note |
|---|---|---|---|---|---|
| WB1 | BR1 | `punch_target.go:76`, `minutes.go:82` | `TestClockInWindowAC1` (`punch_test.go`); `TestClockInWithoutPlannedWorkAC2AndAC46` (`punch_test.go`) | PASS | Window, day off, no schedule, outside employment. |
| WB2 | BR2 | `punch.go:67` | `TestServerTimeIsTheOnlyTimeAC3AndAC63` (`punch_test.go`) | PASS | |
| WB3 | BR3 | `challenge.go:28`, `challenge.go:67` | `TestChallengeIsRandomAndBoundToTheAccount` (`punch_test.go`) | PASS | |
| WB4 | BR4 | `punch.go:170`, `punch_target.go:76` | `TestClockInIdempotencyAC4`; `TestParallelClockInGivesOnePunchAC5`; `TestThreePunchesInParallelAC86` (`punch_test.go`, `clockout_test.go`) | PASS | |
| WB5 | BR5 | `punch.go:384` | `TestStoredPunchHoldsTheEvidenceAC6` (`punch_test.go`) | PASS | |
| WB6 | BR6 | `evidence.go:41` | `TestAccuracyAndPhotoRulesAC7` (`punch_test.go`) | PASS | |
| WB7 | BR7 | `distance.go:31` | `TestJudgeZonesAC8` (`rules_internal_test.go`) | PASS | |
| WB8 | BR8 | `punch.go:303` | `TestWorkFromAnywhereAC9AC10AC78` (`punch_test.go`) | PASS | |
| WB9 | BR9 | `punch.go:303` | `TestWorkFromAnywhereAC9AC10AC78` (`punch_test.go`) | PASS | |
| WB10 | BR10 | `punch.go:303` | `TestOutOfZoneNeedsANoteAC11AC68` (`punch_test.go`) | PASS | |
| WB11 | BR11 | `geofence.go:57` | `TestResolveZoneRuleExceptionWinsAndTheEndDateIsExclusive` (`geofence_resolve_test.go`); `TestCreateExceptionRules` (`geofence_test.go`) | PASS | |
| WB12 | BR12 | `today.go:26` | `TestTodayNextActionAC14` (`self_test.go`) | PASS | |
| WB13 | BR13 | `minutes.go:70`, `minutes.go:76` | `TestLateMinutesAC15`; `TestEarlyLeaveMinutesAC16AndAC21`; `TestFlexibleWindowAC67` (`rules_internal_test.go`) | PASS | |
| WB14 | BR14 | `breaks.go:39`, `breaks.go:44` | `TestBreakOverAC17`; `TestBreakStateRulesAC18`; `TestBreakFallbackAC75`; `TestEndBreakClosesOnlyTheLatestOpenBreak` (`self_test.go`) | PASS | Rerun on the head `27d90f25`: 8 break tests PASS. |
| WB15 | BR15 | `cutoff.go:22`, `punch.go:423` | `TestClockOutCutoffAC19` (`clockout_test.go`); `TestClockOutCutoff` (`rules_internal_test.go`); `TestClockInOfTheNextOccurrenceClosesTheEarlierOneAC81` (`clockout_test.go`) | PASS | |
| WB16 | BR16 | `cutoff.go:42` | `TestNightShiftAC20` (`clockout_test.go`) | PASS | |
| WB17 | BR17 | `minutes.go:76` | `TestEarlyLeaveMinutesAC16AndAC21` (`rules_internal_test.go`) | PASS | |
| WB18 | BR18 | `punch_target.go:76` | `TestDayOffWithAnOvertimeOrderAC76` (`punch_test.go`) | PASS | |
| WB19 | BR19 | `jobs.go:89` | `TestStatusRebuildAC22` (`jobs_test.go`) | PASS | Q4 closed: the record shows OUT_OF_ZONE at once after the punch (BB92). The anomaly queue still fills at the 15-minute job. |
| WB20 | BR20 | `jobs.go:89`, `records.go:286` | `TestStatusRebuildMakesNotClockedInAC23` (`jobs_test.go`); `TestAnomalyListAC23AndAC24` (`records_test.go`) | PASS | |
| WB21 | BR21 | `correction.go:68` | `TestCorrectionRulesAC25ToAC29` (`corrections_test.go`) | PASS | |
| WB22 | BR22 | `correction.go:113` | `TestCorrectionRulesAC25ToAC29`; `TestCorrectionOwnRecordAndScopeAC28` (`corrections_test.go`) | PASS | |
| WB23 | BR23 | `absence.go:70`, `applier.go:44` | `TestApplierAC30AndAC77`; `TestAbsenceRules` (`corrections_test.go`) | PASS | AC31 (resend rule) has no test: Permohonan is deferred (Q7). |
| WB24 | BR24 | `port.go` | `TestThePortAnswersWithOneQueryForTheBatch`; `TestParallelSaveAndClockInGiveOneWinnerPerPair` (`port_test.go`) | PASS | |
| WB25 | BR25 | `jobs.go:286` | `TestEvidenceRetentionAC34AndAC35` (`jobs_test.go`) | PASS | |
| WB26 | BR26 | `punch.go:170` | `TestPrivacyGateAC36` (`punch_test.go`) | PASS | |
| WB27 | BR27 | `records.go:240`, `history.go:82` | `TestManagerScopeAC37AndAC62` (`records_test.go`); `TestOwnEvidenceAC38` (`self_test.go`) | PASS | |
| WB28 | BR28 | `records.go:63` | `TestRecordListCapAC39` (`records_test.go`) | PASS | |
| WB29 | BR29 | `export.go:151` | `TestExportCSVShapeAC40`; `TestExportRangeAndFormatAC40`; `TestExportPrintAC74` (`export_csv_test.go`) | PASS | |
| WB30 | BR30 | `settings.go`, `constants.go` | `TestAttendanceCatalogHoldsExactlyTheTenKeys` (`internal/archtest/attendance_test.go`) | PASS | Catalog holds ten keys; README, docs, and the test name say ten now (Q6 closed). Rerun on `5684a252`: PASS. |
| WB31 | BR31 | `apps/web/src/features/attendance/` | `an offline phone shows 'belum terkirim' and also offers Kirim Ulang (AC42)` (`apps/web/src/test/attendance/use.attendance-punch-flow.test.tsx`) | PASS | UI rule only; no Go test is needed. |
| WB32 | BR32 | `flags.go:20` | `TestImplausibleTravelAC43` (`rules_internal_test.go`); `TestImplausibleTravelAC52` (`punch_test.go`) | PASS | |
| WB33 | BR33 | - | - | PASS | Withdrawn. Nothing to test. |
| WB34 | BR34 | `correction.go:113` | `TestCorrectionRulesAC25ToAC29` (`corrections_test.go`) | PASS | Activity line has actor, before, after, reason. |
| WB35 | BR35 | `punch.go:67` | `TestUnknownFieldsAreRefusedAC6AC45AC59` (`punch_test.go`) | PASS | |
| WB36 | BR36 | `challenge.go:67`, `flags.go:8` | `TestChallengeRulesAC47` (`punch_test.go`); `TestStaleLocationFlagAC48` (`punch_test.go`) | PASS | |
| WB37 | BR37 | `punch.go:303` | `TestDuplicatePhotoAC49AC70` (`punch_test.go`) | PASS | |
| WB38 | BR38 | `evidence.go:84` | `TestDeviceFlagsAC50` (`punch_test.go`) | PASS | |
| WB39 | BR39 | `punch.go:303` | `TestNonMobileAgentAC51` (`punch_test.go`) | PASS | |
| WB40 | BR40 | `punch.go:303` | `TestProtocolRefusalsIgnoreTheFlagActionsAC53` (`punch_test.go`); `TestNonMobileAgentRefusedAC51` (`punch_test.go`) | PASS | |
| WB41 | BR41 | `jobs.go` | `TestImplausibleTravelAC52` (`punch_test.go`); `TestAttemptsCleanupAC64` (`jobs_test.go`) | PASS | |
| WB42 | BR42 | `correction.go:113` | `TestParallelCorrectionsAC54` (`corrections_test.go`); `TestCorrectionAndRetentionInParallelAC55` (`jobs_test.go`) | PASS | |
| WB43 | BR43 | `apps/api/migrations/00038` (guard trigger), `00039` (append-only trigger) | `TestCorrectionsAreAppendOnlyAC56` (`corrections_test.go`) | PASS | Enforced by DB triggers, not by role privilege. |
| WB44 | BR44 | `correction.go:319` | `TestCorrectionAlertAC57` (`corrections_test.go`) | PASS | |
| WB45 | BR45 | `constants.go`, `punch_handler.go` | `TestCodeInvariantsEqualTheReadmeTable` (`constants_internal_test.go`); `TestAccuracyAndPhotoRulesAC7` (`punch_test.go`, 413) | PASS | 429 has no Go test (rate limit off under test). QA black box BB58 proves 429. |
| WB46 | BR46 | `punch.go:67`, `correction.go:68` | `TestUnknownFieldsAreRefusedAC6AC45AC59` (`punch_test.go`) | PASS | |
| WB47 | BR47 | `evidence.go:70` | `TestOwnEvidenceAC38` (`self_test.go`) | PASS | |
| WB48 | BR48 | `punch.go:303` | `TestOutOfZoneNeedsANoteAC11AC68`; `TestNoteLengthAC69`; `TestDuplicatePhotoRefusedAC71` (`punch_test.go`) | PASS | |
| WB49 | BR49 | `apps/web/src/features/auth/` (logout cache clear) | `holds nothing in browser storage... (BR49, AC73)` (`use.attendance-punch-flow.test.tsx`); `apps/web/src/test/auth/use.auth.logout-caches.test.tsx` | PASS | Shell cache is not shipped (ARC N12). Only the logout clear exists. |
| WB50 | AB1, AB20 | `punch.go:67` | `TestUnknownFieldsAreRefusedAC6AC45AC59` (`punch_test.go`) | PASS | Unknown field gives 422. |
| WB51 | AB2 | `punch.go:170`, `breaks.go:39` | `TestParallelClockInGivesOnePunchAC5` (`punch_test.go`); `TestBreakIdempotencyAndRaceAB2` (`self_test.go`) | PASS | |
| WB52 | AB3 | `punch.go:67` | `TestUnknownFieldsAreRefusedAC6AC45AC59` (`punch_test.go`) | PASS | |
| WB53 | AB4, AB22 | `records.go:137` | `TestManagerScopeAC37AndAC62` (`records_test.go`) | PASS | |
| WB54 | AB5 | `records.go:240` | `TestRecordEvidenceAC37` (`records_test.go`); `TestOwnEvidenceAC38` (`self_test.go`) | PASS | |
| WB55 | AB6 | `evidence.go:41` | `TestAccuracyAndPhotoRulesAC7` (`punch_test.go`); `TestTheStoredSelfieHasNoEXIFMetadata` | PASS | |
| WB56 | AB7 | `correction.go:68` | `TestCorrectionOwnRecordAndScopeAC28` (`corrections_test.go`) | PASS | |
| WB57 | AB8 | `port.go` | `TestParallelSaveAndClockInGiveOneWinnerPerPair` (`port_test.go`) | PASS | |
| WB58 | AB9 | `flags.go` | none (accepted residual) | PASS | Browser cannot detect a fake GPS. Signals only set flags. Black box BB-AB9 ran the fake-position cases. |
| WB59 | AB10 | `export.go:151` | `TestExportRangeAndFormatAC40` (`export_csv_test.go`) | PASS | |
| WB60 | AB12 | `jobs.go:286` | `TestEvidenceRetentionAC34AndAC35` (`jobs_test.go`) | PASS | |
| WB61 | AB13 | `challenge.go:67` | `TestChallengeRulesAC47` (`punch_test.go`) | PASS | |
| WB62 | AB14, AB15, AB16 | `punch.go:303` | `TestDuplicatePhotoAC49AC70`; `TestDeviceFlagsAC50`; `TestNonMobileAgentAC51` (`punch_test.go`) | PASS | Residual accepted. |
| WB63 | AB17 | `correction.go:113` | `TestParallelCorrectionsAC54` (`corrections_test.go`) | PASS | |
| WB64 | AB18 | `jobs.go:286` | `TestCorrectionAndRetentionInParallelAC55` (`jobs_test.go`) | PASS | |
| WB65 | AB19 | `apps/api/migrations/00038`, `00039` | `TestCorrectionsAreAppendOnlyAC56` (`corrections_test.go`) | PASS | |
| WB66 | AB21 | `punch_handler.go` | `TestAccuracyAndPhotoRulesAC7` (`punch_test.go`) | PASS | 413 in test; 429 in black box. |
| WB67 | AB23 | `punch.go:67` | `TestServerTimeIsTheOnlyTimeAC3AndAC63` (`punch_test.go`) | PASS | |
| WB68 | AB24 | `routes.go` | `TestRecordRoutesAnswer401And403` (`records_test.go`) | PASS | |
| WB69 | AB25, AB26 | `punch.go:303` | `TestNoteLengthAC69`; `TestDuplicatePhotoAC49AC70` (`punch_test.go`) | PASS | Generic `NOTE_REQUIRED`. |
| WB70 | AB27 | `apps/web/src/features/auth/` | `clear-origin-caches.test.ts` (`apps/web/src/test/attendance/`); `use.auth.logout-caches.test.tsx` | PASS | |
| WB71 | AB28 | `applier.go:44` | `TestApplierAC30AndAC77` (`corrections_test.go`) | PASS | |
| WB72 | AB29 | `routes.go` (guard `forbid-act-as`) | `TestGuards` (`internal/parity`); `every writing /me/ operation, the corrections, and the absences carry the guard forbid-act-as` (`packages/contract/src/attendance.test.ts`) | PASS | Observation Q5: geofence and exception writes carry no guard. |
| WB73 | Q1 | `punch_target.go:60` (`modeOf`), `punch_target.go:79` | `TestMissingWorkModeIsTreatedAsWFOQ1`; `TestWorkModeRulesOfTheQAFix` (`punch_test.go`) | PASS | Rerun on `5684a252`: both PASS (`go test -race -count=1`). A missing mode maps to WFO, WFA keeps no zone check, an unknown mode is an error. Round 1 had no test (FAIL). |

## Security evidence

| File | Status line | High or medium closed? |
|---|---|---|
| `docs/reviews/2026-12-23-attendance-be-security.md` | `Status: PASS`. Re-review line present. One should-fix fixed in `68a6e21a`. One observation: geofence and exception writes carry no `forbid-act-as` (see Q5). | Yes. No high or medium open. |
| `docs/reviews/2026-12-23-attendance-fe-security.md` | `Status: PASS`. Re-review line present. One must-fix and one should-fix fixed. | Yes. No high or medium open. |

`bun run check:security -- --base "$(git merge-base origin/staging HEAD)" --head HEAD` → `security-quality: PASS (269 changed files, 2 security scope(s))` on `a18092cf`. Rerun on the head `27d90f25` with `git merge-base "$(bun scripts/base-branch.ts)" HEAD`: `security-quality: PASS (269 changed files, 2 security scope(s))`. Rerun 1 on the head `5684a252` (same command): `security-quality: PASS (275 changed files, 2 security scope(s))`.

## Code review

| Record | Target | Verdict | Open items |
|---|---|---|---|
| `docs/reviews/2026-12-23-attendance-code.md` | Codex review rounds, contract, fe track (round 4 APPROVED), be track (round 3 APPROVED), and the QA fixes (rounds 1 and 2, no open high or medium finding). | Every high and medium finding fixed or rejected with evidence | None. Q9 closed in rerun 1 (the file exists at `5684a252`). |

## Findings

| ID | Severity | Finding | Status |
|---|---|---|---|
| Q1 | High | Clock In and Clock Out return **500** when the planned-work reader answers `work_mode` null. An arrangement item with no entry in `schedule.work_mode.by_arrangement` gives a null mode, and the first Settings value is `{}`. So on a fresh install every employee of a FIXED pattern hits it. Steps: employee with arrangement `UNMAPPED_QA`, assigned pattern, send a valid Clock In. Log: `attendance: insert the record: ERROR: invalid input value for enum attendance_work_mode: "" (SQLSTATE 22P02)`. Cause: `punch_target.go:66` writes `string(a.WorkMode)` with no handling of the none value. No test covers it; the schedule module states that null is a valid reader state. Evidence: `Q1-workmode-null-500.log`, `BB_Q1_nullmode`, requestId `580065cb-07f2-4e78-9761-446df786e1d3`. Owner: BE. | closed in rerun 1 (BB89, WB73): Clock In and Clock Out answer 201; a missing mode is judged as WFO; WFA live case not run (Settings date), covered by the test |
| Q2 | Medium | `/me/today` looks only at today's date, while `pickClockInTarget` also accepts tomorrow's occurrence. For an early shift (start 00:30) the API accepts Clock In from 21:30 the day before, but the screen shows "Belum ada jadwal untuk hari ini" and no button. Evidence: `shot-m-today-complete-390.png`. Seen again with the employee Vina: Clock In 201 for the 2026-12-24 occurrence while `/me/today` answered `NO_PLANNED_WORK` for 2026-12-23. Owner: BE or FE. | closed in rerun 1 (BB90): `/me/today` shows the 2026-12-24 occurrence and CLOCK_IN. I read the API answer; I did not open the 390 px screen again |
| Q3 | Low | The refused-attempt count joins on the local calendar date of the attempt = `work_date`. A refusal before local midnight for a 00:30 shift (work date next day) shows `refused_attempts` 0. I did not read the row (no psql). | closed in rerun 1 (BB91): `refused_attempts` 1 on work date 2026-12-24 |
| Q4 | Low | Anomaly rows (for example OUT_OF_ZONE) appear only after the 15-minute job. A record detail read 1 to 5 minutes after a flagged punch shows `anomalies: []`. BR19 says the status follows each change of the day. | closed in rerun 1 (BB92): OUT_OF_ZONE on the record right after the punch |
| Q5 | Low | An act-as token can create and cancel geofence versions and exceptions (201 and 200 as Hana through Super Admin act-as). AB29 lists seven operations only. This is the observation in the BE security record. | open (observation) |
| Q6 | Low | Docs drift. README BR30 and AC41 and the archtest test names say "nine" Settings keys; the catalog, `data.md` and `flow.md` hold ten (`attendance.anomaly.not_clocked_in_after_minutes`). Start Break replay returns 201 (`api.md` is silent). The correction report shows a null actor name for Super Admin. The CATATAN column is clipped at the card edge on the record detail at 1440 px. | closed in rerun 1 (BB93, WB30): ten keys in README, docs, and archtest name; the report shows "Akun tanpa nama"; the CATATAN column wraps at 1440 px; `api.md` line 24 now states the 201 replay of Start Break |
| Q7 | Low | AC31 (resend rule of a rejected request) has no test. Permohonan is deferred (N6, N9). BR49 shell cache is not shipped (ARC N12): only the logout clear exists. | accepted by ARC decision N6, N9, N12 (user to confirm) |
| Q8 | Info | Roster create returns 500 when the period start is before the Settings effective date. This is the schedule module, not attendance. | closed in rerun 1 (BB94): 422 with a field message; fixed on staging (PR 105) and merged |
| Q9 | Low | The branch has no code-review record in `docs/reviews/`. | closed in rerun 1: `docs/reviews/2026-12-23-attendance-code.md` exists and has no open high or medium finding |

## Not run

- Cases that need a Settings version before tomorrow (REFUSE actions, tolerance changes, break fallback): AC51 REFUSE, AC52, AC71, AC75.
- Cases that need old data or a clock control: AC19, AC34, AC35, AC55, AC64, exact boundary seconds of AC1 and AC47.
- Cases for modules not in this release: AC30, AC31, AC77 (Permohonan).
- WFA, FLEXIBLE, night shift, split day, day off with overtime, and the three-period screen: not set up. Each has a named white-box test.
- Real device checks (a phone camera, a real GPS), the offline check (AC42, AC73), the Cache Storage check (AC72), and the file-input check of AC49.
- A planned day that starts today: `POST /schedule/patterns` refuses a start date of today (422 `START_BEGUN`, tried again in rerun 1). The nearest planned start is 2026-12-24 00:30 local of the zone used (11:30 UTC for Pacific/Apia), after the run. QA never waits for a clock time, so late minutes (AC15) and the status job (AC22) rely on their tests unless the table above says otherwise.
- Rerun 1: a Settings version for `schedule.work_mode.by_arrangement` can start on 2026-12-25 at the earliest. WFA and mapped WFO cases (AC9, AC10, AC78) stay NOT RUN; `TestWorkFromAnywhereAC9AC10AC78` and `TestWorkModeRulesOfTheQAFix` PASS. The same date limit keeps AC51 REFUSE, AC52, AC71, and AC75 NOT RUN.
- Rerun 1 did not open the 390 px screens, the offline check, or the Cache Storage check again.

## Sign-off

- QA: Claude Sonnet 5.5 (QA position, worker), 2026-12-23. Round 1: FAIL (Q1 high open). Rerun 1 on `5684a252`: PASS. Q1, Q2, Q3, Q4, Q6, Q8, and Q9 are closed with evidence (BB89 to BB94, WB73). No high or medium finding is open. Open low items: Q5 (observation, geofence and exception writes carry no `forbid-act-as`) and Q7 (accepted by ARC decision N6, N9, N12; the user confirms).
- Black box (solo mode: the user): SIGNED by Mikael Aditya N on 2026-12-23 (chat answer at the end stop: merge after CI is green). The NOT RUN cases run on the staging server with a real phone after the merge; each failure there becomes a bugfix branch. Q5 and Q7 stay accepted as low.

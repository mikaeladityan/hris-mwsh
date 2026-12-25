# QA report — notification quiet hours

- Branch: `feature/notification-quiet-hours`
- Plan: `docs/plans/2026-12-24-notification-quiet-hours.md`
- Module docs: `docs/modules/notification/quiet-hours.md` (BR49–BR60, AC78–AC101, AB13–AB16), `ui.md`, `data.md`, `flow.md`, `api.md`
- Tested code commit: `8c2c2742` — the last commit that changes code, and the head of CI run 51660947449. It holds the product code of `5024aafc` plus two test-only CI fixes (see Evidence).
- QA holder: claude:claude-sonnet-5-5 (position QA, solo) · Mode: solo
- Result: PENDING (user black box sign-off; BB24, BB43, and BB44 need the user's yes for a browser check)

Verification is CI only (user decision 2026-12-23, temporary deviation, re-confirmed 2026-12-24). No
test ran in this QA session. Each `Actual` and `Result` cell below holds the result of the CI run on
the tested code commit. A case that needs a running app is marked "needs browser check
(user yes)"; it runs only after the user says yes (`AGENTS.md` → Testing policy).

Test names are quoted from the test files at `a39a1eff`. The two later fixes change only
`quiet_hours_catalog_test.go` and `jobs_quiet_test.go`; no test title changed. Paths:

- `jobs_quiet_test.go` = `apps/api/internal/modules/me/jobs_quiet_test.go`
- `quiethours_test.go` = `apps/api/internal/platform/notify/quiethours_test.go`
- `me/catalog_test.go` = `apps/api/internal/modules/me/catalog_test.go`
- `quiet_hours_catalog_test.go` = `apps/api/internal/app/quiet_hours_catalog_test.go`
- `quiet-hours-page.test.tsx`, `quiet-hours.service.test.ts`, `quiet-hours-route-guard.test.ts`, `settings-tabs.test.ts` = `apps/web/src/test/settings/`
- `quiet-hours.schema.test.ts` = `packages/shared/src/settings/quiet-hours.schema.test.ts`

## Black box

Each case names the AC it proves and the CI test that holds the assertion. Setup of AC78–AC83:
window 22:00 to 06:00, `Asia/Jakarta` (UTC+7), TTL 86,400 s.

| ID | AC | Steps | Expected | Actual | Result | Evidence |
|---|---|---|---|---|---|---|
| BB1 | AC78 | Main case. Notification written at 2026-12-24 23:30 WIB. Run the send job at age 0, then again at age 6.5 h | Run 1 sends no request and snoozes 6 h 30 min (to 06:00 WIB). Run 2 sends one request with TTL header 63,000 s | CI run 51660947449 green: the named tests pass | PASS | `jobs_quiet_test.go`: `TestAPushInsideQuietHoursWaitsForTheWindowEndAndThenSends` |
| BB2 | AC78 | Boundary. End of a window that starts before 23:30 and ends after 23:30 WIB, run at 16:30 UTC | Wake time is 2026-12-24 23:00 UTC (06:00 WIB next day) | CI run 51660947449 green: the named tests pass | PASS | `quiethours_test.go`: `TestWindowEnd` case `AC78 after 23:30` |
| BB3 | AC79 | Negative. TTL 3,600 s, run at 23:30 WIB (window end is after the deadline) | Job is cancelled, no request, notification row stays unread | CI run 51660947449 green: the named tests pass | PASS | `jobs_quiet_test.go`: `TestAPushIsSuppressedWhenTheWindowEndIsNotBeforeTheDeadline` (subtest `ttl 3600`) |
| BB4 | AC79 | Boundary. TTL 23,400 s (deadline equals window end 06:00 WIB) | Job is cancelled, no request | CI run 51660947449 green: the named tests pass | PASS | `jobs_quiet_test.go`: `TestQuietWaitBoundaryOfTheDeadline` |
| BB5 | AC79 | Boundary. TTL 23,401 s (one second past the window end) | Job defers, no cancel | CI run 51660947449 green: the named tests pass | PASS | `jobs_quiet_test.go`: `TestQuietWaitBoundaryOfTheDeadline`; `TestThePushDeadlineIsExactToTheMicrosecond` |
| BB6 | AC79 | Negative. Row read or job resume after the deadline | No request leaves | CI run 51660947449 green: the named tests pass | PASS | `jobs_quiet_test.go`: `TestAJobThatResumesAfterTheDeadlineSendsNothing`, `TestARowThatArrivesAfterTheDeadlineSendsNothing` |
| BB7 | AC80 | Main and boundary. Window 13:00–15:00. Runs at 12:59, 13:00:00, 14:00, 14:59:59, 15:00:00 | 12:59 sends at once; 13:00:00 and 14:00 defer to 15:00; 14:59:59 is inside; 15:00:00 sends at once | CI run 51660947449 green: the named tests pass | PASS | `quiethours_test.go`: `TestInWindowBoundaries` (`same day 12:59`, `same day 13:00:00`, `same day 14:00`, `same day 14:59:59`, `same day 15:00:00`); `TestWindowEnd` (`AC80 at start`, `AC80 mid window`) |
| BB8 | AC81 | Boundary. Window 22:00–06:00. Runs at 21:59, 22:00, 23:59, 00:00, 05:59, 06:00 | 21:59 and 06:00 send at once; the others are inside; 05:59 defers to 06:00 the same day | CI run 51660947449 green: the named tests pass | PASS | `quiethours_test.go`: `TestInWindowBoundaries` (`across 21:59` to `across 06:00`); `TestWindowEnd` (`AC81 05:59`) |
| BB9 | AC82 | Main. `Asia/Jayapura`, run at 2026-12-24 14:00 UTC (23:00 WIT) | Inside the window; wake is 21:00 UTC (06:00 WIT) | CI run 51660947449 green: the named tests pass | PASS | `quiethours_test.go`: `TestWindowEnd` case `AC82 Jayapura` |
| BB10 | AC83 | Negative. Job deferred, account moves or unsubscribes before the wake | Owner check fails, job cancelled, no request | CI run 51660947449 green: the named tests pass | PASS | `jobs_quiet_test.go`: `TestAWakeAfterQuietHoursChecksTheOwnerAndTheKeyAgain` (subtest `owner moved`) |
| BB11 | AC83 | Negative. VAPID key changed before the wake | Stale subscription deleted, no request | CI run 51660947449 green: the named tests pass | PASS | `jobs_quiet_test.go`: `TestAWakeAfterQuietHoursChecksTheOwnerAndTheKeyAgain` (subtest `key changed`) |
| BB12 | AC84 | Main. `enabled` false, and no version of the key, run at 23:30 WIB | Push sent at once, no snooze | CI run 51660947449 green: the named tests pass | PASS | `jobs_quiet_test.go`: `TestAPushIsSentAtOnceWhenNoValidWindowApplies`; `quiethours_test.go`: `TestADisabledValueIsNeverInsideTheWindow` |
| BB13 | AC84 | Negative. Stored value with a valid window plus `"extra": 1`, run at 23:30 WIB | Worker calls the push service once, defers nothing; a worker that skips the parse would defer | CI run 51660947449 green: the named tests pass | PASS | `jobs_quiet_test.go`: `TestAPushIsSentAtOnceWhenNoValidWindowApplies`; `quiethours_test.go`: `TestParseQuietHours` (`extra property`, `property name in another case`) |
| BB14 | AC84 | Negative, screen. The page reads a stored value that breaks the rules | The page says "Nilai tersimpan tidak valid. Jam tenang tidak berlaku." State shows Tidak aktif, Belum diatur, and the retry state | CI run 51660947449 green: the named tests pass | PASS | `quiet-hours-page.test.tsx`: `says that quiet hours do not apply when the stored value breaks the rules`, `shows Tidak aktif for a disabled value`, `shows Belum diatur and the sentence that push has no quiet hours`; `quiet-hours.service.test.ts`: `treats a stored value that breaks the rules as not applied and flags it`, `flags a stored value with an extra property` |
| BB15 | AC84 | Boundary, summary. Active value "22.00 sampai 06.00 (Asia/Jakarta)"; loading and error states | Summary text matches; skeleton while loading; retry action on error | CI run 51660947449 green: the named tests pass | PASS | `quiet-hours-page.test.tsx`: `shows an active window with times and zone`, `shows a skeleton while loading`, `shows a retry action on error`, `shows the fixed explanation in an Alert` |
| BB16 | AC85 | Main. Catalog sync on an empty store | `notification.quiet_hours` is global, not sensitive, first value `enabled` false; the first value passes schema and `Check`; no pending change | CI run 51660947449 green: the named tests pass | PASS | `me/catalog_test.go`: `TestQuietHoursEntryIsGlobalNotSensitiveAndFirstValueIsOff`; `quiet_hours_catalog_test.go`: `TestAMakerSavesAQuietHoursVersionThroughTheRealCatalog` |
| BB17 | AC85 | Negative. A catalog first value that fails `Check`; a sensitive key with a first value | Registry refuses both | CI run 51660947449 green: the named tests pass | PASS | `platform/settings/catalog_test.go`: `TestRegistryRefusesAFirstValueThatFailsTheCheck`, `TestRegistryRefusesAFirstValueOnASensitiveKey` |
| BB18 | AC86 | Main. Maker with `settings:manage` and `company:access:all` saves `enabled` true, 22:00, 06:00, `Asia/Jakarta` | Initial version stays and ends at the new start; new version `scheduled`; no pending change; one history row | CI run 51660947449 green: the named tests pass | PASS | `quiet_hours_catalog_test.go`: `TestAMakerSavesAQuietHoursVersionThroughTheRealCatalog` |
| BB19 | AC86 | Negative, resend. A lost answer then "Kirim Ulang" | Same `idempotency_key` and body on both calls; fields locked while uncertain | CI run 51660947449 green: the named tests pass | PASS | `quiet-hours.service.test.ts`: `sends the same idempotency_key on both calls of a resend, for the global scope of the quiet hours key`; `quiet-hours-page.test.tsx`: `shows the uncertain state after a lost answer and resends with the same key (DS-M07)`, `locks the fields and Setel Ulang while the answer is uncertain`, `locks the fields while the first save is pending and unlocks them after a refusal`, `keeps the attempt and its key when the detail read fails and recovers`, `resets the form from the sent payload after a resend succeeds` |
| BB20 | AC87 | Negative. Maker proposes the value for one company scope | Settings refuses it (not 2xx) and no version exists | CI run 51660947449 green: the named tests pass | PASS | `apps/api/internal/app/catalog_test.go`: `TestAMakerCannotProposeACompanyScopeValueOfAPushParameter` (case `notification.quiet_hours`, marked AC87) |
| BB21 | AC88 | Negative, API. Equal times, `Mars/Base`, `Local`, `24:00`, `6:5` | 422 `VALIDATION_ERROR`, location `value`, no version written | CI run 51660947449 green: the named tests pass | PASS | `me/catalog_test.go`: `TestQuietHoursSchemaAndCheckAcceptAndRefuse` (`equal times`, `Local`, `unloadable zone`, `24:00`, `short time`); `service_version_check_test.go`: `TestANewVersionThatFailsTheCheckAnswers422`, `TestACorrectionThatFailsTheCheckAnswers422`; `quiethours_test.go`: `TestParseQuietHours` |
| BB22 | AC88 | Negative, form. Equal times, empty time, blank reason, `Local`, name that breaks the pattern | Error under the field, no request sent | CI run 51660947449 green: the named tests pass | PASS | `quiet-hours.schema.test.ts`: `quiet hours: equal start and end are refused under end (AC88, BR50)`, `quiet hours: a bad time format is refused under its field (AC88)`, `quiet hours: Local is refused before the call, in any letter case (AC88, AC95)`, `quiet hours: a name that breaks the pattern is refused under time_zone (AC88)`, `quiet hours: an empty reason is refused under reason`; `quiet-hours-page.test.tsx`: `refuses equal start and end times and sends nothing`, `refuses an empty time and sends nothing`, `refuses a blank reason`, `does not let the maker pick the name Local`, `does not let the maker pick a name that breaks the pattern` |
| BB23 | AC88 | Negative, server answer on the page. Form sends `Mars/Base`; server answers 422 on `value` | Message shows in the form-level `Alert`; no error under `time_zone`; a 422 on `reason` maps to that field | CI run 51660947449 green: the named tests pass | PASS | `quiet-hours-page.test.tsx`: `shows a 422 on \`value\` in the form-level Alert and under no field`, `maps a 422 on reason to that field`; `quiet-hours.service.test.ts`: `shows a 422 on \`value\` at form level and under no field`, `maps a 422 on effective_from or reason to that field`, `sends a location that names no form field to the form level`, `returns null for an error that holds no issue`; `quiet-hours.schema.test.ts`: `quiet hours: Mars/Base matches the pattern, so the form lets the server decide (AC88, BR60)` |
| BB24 | AC88 | Boundary, browser. The time input gives 24-hour `HH:MM` (A21) in the supported browsers | No AM/PM clock; value reads `22:00` | – | needs browser check (user yes) | Screenshot to `.design-board/qa/notification-quiet-hours/` after the user says yes |
| BB25 | AC89 | Main. Push inside the window on a Saturday night | Defers like a weekday | CI run 51660947449 green: the named tests pass | PASS | `jobs_quiet_test.go`: `TestAPushOnASaturdayNightIsDeferred` |
| BB26 | AC90 | Negative. Deferred job wakes outside the window and the push service answers 410 | Subscription deleted, no retry | CI run 51660947449 green: the named tests pass | PASS | `jobs_quiet_test.go`: `TestA410AfterTheWakeDeletesTheSubscription` |
| BB27 | AC91 | Main. Window active, push defers or is suppressed | In-app row exists, unread count is 1 | CI run 51660947449 green: the named tests pass | PASS | `jobs_quiet_test.go`: `TestQuietHoursNeverChangeTheInAppRow` (subtests `suppress`, `defer`) |
| BB28 | AC92 | Main and negative. One defer and one suppress | One log line each; no activity row; no endpoint, `p256dh`, `auth`, or VAPID key in any attribute | CI run 51660947449 green: the named tests pass | PASS | `jobs_quiet_test.go`: `TestQuietHoursLogsOneLineAndNoSecret`, `TestTheLogCheckNamesALeakedAttribute` (the check itself catches a leak) |
| BB29 | AC93 | Permissions. Viewer (`settings:read`), maker without `company:access:all`, account with `company:access:all` but no `settings:manage`, full maker | First three see the read-only value and no "Simpan"; the maker sees the form and "Simpan" | CI run 51660947449 green: the named tests pass | PASS | `quiet-hours-page.test.tsx`: `shows the form and Simpan only with settings:manage and company:access:all`, `shows the read-only value and no Simpan to %s` (3 cases); `settings-tabs.test.ts`: `needs settings:manage and company:access:all, because the value is global` |
| BB30 | AC94 | Main and boundary. Two scheduled versions (2026-12-30 and 2026-12-28), `take=1`; one version; none | "Versi berikutnya" shows 2026-12-28 from page 2; one version shows it; none hides the line; default `take` is 100 | CI run 51660947449 green: the named tests pass | PASS | `quiet-hours.service.test.ts`: `reads the effective version of the global scope and every page of the scheduled versions`, `uses take 100 by default and stops after one page when the total fits`, `answers no current value and no next version when none exists`; `quiet-hours-page.test.tsx`: `shows the line of the next version with its date` |
| BB31 | AC95 | Main. `UTC` window 22:00–06:00, run at 2026-12-24 23:00 UTC | Accepted; inside the window; wake 2026-12-25 06:00 UTC | CI run 51660947449 green: the named tests pass | PASS | `quiethours_test.go`: `TestWindowEnd` (`AC95 UTC`, `AC95 GMT`, `AC95 EST5EDT`); `me/catalog_test.go`: `TestQuietHoursSchemaAndCheckAcceptAndRefuse` (`UTC`, `EST5EDT`, `GMT`) |
| BB32 | AC95 | Negative. `Local` in any letter case; a path-like name | Refused by form schema, schema pattern, `Check`, and submit | CI run 51660947449 green: the named tests pass | PASS | `quiethours_test.go`: `TestParseQuietHours` (`Local`, `local lower case`, `path in zone`); `quiet-hours.schema.test.ts`: `quiet hours: Local is refused before the call, in any letter case (AC88, AC95)` |
| BB33 | AC95 | Boundary, picker. Indonesian zones first, area-less names last; free entry `GMT` is sent | Order as in `ui.md`; `GMT` accepted and sent | CI run 51660947449 green: the named tests pass | PASS | `quiet-hours-page.test.tsx`: `suggests the Indonesian zones first and the area-less names at the end`, `sends a typed name that is not in the suggestions, such as GMT`; `quiet-hours.schema.test.ts`: `quiet hours: UTC, EST5EDT, and GMT pass the form schema (AC95)`, `quiet hours: the zone pattern equals the catalog pattern of data.md` |
| BB34 | AC96 | Main. Open-ended global version from 2026-12-01; maker picks start 2026-12-28 | Section "Dampak" lists "Diakhiri" with end date 2026-12-28; reloads after a date change; "Simpan" stays enabled | CI run 51660947449 green: the named tests pass | PASS | `quiet-hours-page.test.tsx`: `asks the impact for the start date and keeps Simpan enabled`, `shows the impact of the new date and drops the impact of the old date after the maker changes the start date`, `shows Diakhiri with the end date of the version that the change ends`; `quiet-hours.service.test.ts`: `asks the impact of the global scope for the start date (AC96)` |
| BB35 | AC96 | Negative. The impact call fails | "Simpan" stays enabled | CI run 51660947449 green: the named tests pass | PASS | `quiet-hours-page.test.tsx`: `keeps Simpan enabled when the impact fails to load` |
| BB36 | AC96 | States, "Setel Ulang". With and without changes | With changes it asks before it drops them; with none it resets at once | CI run 51660947449 green: the named tests pass | PASS | `quiet-hours-page.test.tsx`: `asks before it drops changes and then restores the current value`, `resets at once when nothing changed` |
| BB37 | AC97 | Boundary. `America/New_York`: skipped end (2026-03-08 06:30 UTC), repeated end first occurrence (2026-11-01 04:30 UTC), repeated end second occurrence (2026-11-01 06:10 UTC) | Wake 07:00 UTC (30 min), 05:30 UTC (1 h), 06:30 UTC (20 min); every wake is after the run | CI run 51660947449 green: the named tests pass | PASS | `quiethours_test.go`: `TestWindowEnd` (`AC97 skipped end`, `AC97 repeated first`, `AC97 repeated second`), `TestWindowEndSnoozeLengths` (`skipped end`, `repeated first`, `repeated second`), `TestWindowEndAfterASubSecondRun` |
| BB38 | AC97 | Main, worker. First DST case through the worker | Job returns a snooze of exactly 30 minutes | CI run 51660947449 green: the named tests pass | PASS | `jobs_quiet_test.go`: `TestTheSnoozeEndsAtTheInstantOfASkippedWindowEnd` |
| BB39 | AC98 | Permissions. No token, `GET` and `POST` of `/api/app/settings/parameters/{key}/versions` | 401 for both | CI run 51660947449 green: the named tests pass | PASS | `modules/settings/parameter_routes_auth_test.go`: `TestTheParameterVersionRoutesAnswer401And403` |
| BB40 | AC99 | Permissions. Account without `settings:read`, `GET` | 403 | CI run 51660947449 green: the named tests pass | PASS | `TestTheParameterVersionRoutesAnswer401And403` |
| BB41 | AC100 | Permissions. `settings:read` only, `POST`; `settings:manage` without `company:access:all`, global value | 403 for both | CI run 51660947449 green: the named tests pass | PASS | `TestTheParameterVersionRoutesAnswer401And403` |
| BB42 | AC101 | No session. Open `/system-settings/quiet-hours` directly; session without `settings:read` | No session redirects to login with the path as `next`; a session without `settings:read`, with only `settings:manage`, or with no keys is refused; before the user loads, the shell guard decides | CI run 51660947449 green: the named tests pass | PASS | `quiet-hours-route-guard.test.ts`: `sends a direct visit with no session to the login page with the path as next`, `lets a session with settings:read in`, `refuses %s` (3 cases), `stays silent before the user is loaded, so the shell guard decides (FQ04)`; `settings-tabs.test.ts`: `lists the tab Jam Tenang last, for settings:read, on its own route`, `keeps Parameter as the first tab that an account with settings:read opens` |
| BB43 | AC101 | Browser. The real redirect and the real tab in the running app | Redirect to login with no session; tab "Jam Tenang" shows for `settings:read` | – | needs browser check (user yes) | Screenshot to `.design-board/qa/notification-quiet-hours/` after the user says yes |
| BB44 | AC78–AC101 | Browser, full flow in the running app: a maker saves a window, the page shows the summary and "Versi berikutnya", a viewer sees the read-only view | Matches `ui.md` → Quiet hours page; no push on a real device is checked (the CI test sees only the fake push service) | – | needs browser check (user yes) | Screenshots to `.design-board/qa/notification-quiet-hours/` after the user says yes |

## White box

One row per `BR` row. Code locations are at `a39a1eff`. Each test title is the exact name in the test file.

| ID | BR or X | Code location (path:line) | Test that proves it | Result | Note |
|---|---|---|---|---|---|
| WB1 | BR49 | `apps/api/internal/modules/me/catalog.go:60` (entry, `Check` at `:74`); `apps/api/internal/platform/notify/push.go:31` (`KeyQuietHours`) | `me/catalog_test.go`: `TestKeyQuietHoursIsTheCatalogKey`, `TestQuietHoursEntryIsGlobalNotSensitiveAndFirstValueIsOff`, `TestRegisterCatalogDeclaresThePushKeysAndQuietHours`; `quiet_hours_catalog_test.go`: `TestAMakerSavesAQuietHoursVersionThroughTheRealCatalog`; `apps/api/internal/app/catalog_test.go`: `TestAMakerCannotProposeACompanyScopeValueOfAPushParameter` | PASS (CI run 51660947449) | Global scope, not sensitive, company scope refused (AB15) |
| WB2 | BR50 | `apps/api/internal/platform/notify/quiethours.go:52` (`ParseQuietHours`), `:101` (`CheckQuietHours`), `:136` (`InWindow`); patterns at `:21` and `:24` | `quiethours_test.go`: `TestInWindowBoundaries`, `TestParseQuietHours`, `TestWindowEnd`; `me/catalog_test.go`: `TestQuietHoursSchemaAndCheckAcceptAndRefuse`; `quiet-hours.schema.test.ts`: `quiet hours: equal start and end are refused under end (AC88, BR50)` | PASS (CI run 51660947449) | Both sides of each condition: start included, end excluded, crosses midnight, equal times, `Local`, unloadable zone, 64-character cap |
| WB3 | BR59 | `apps/api/internal/platform/notify/quiethours.go:158` (`WindowEnd`, minute scan, `maxEndScanMinutes` at `:149`) | `quiethours_test.go`: `TestWindowEnd` (`AC97 skipped end`, `AC97 repeated first`, `AC97 repeated second`), `TestWindowEndSnoozeLengths`, `TestWindowEndAfterASubSecondRun`; `jobs_quiet_test.go`: `TestTheSnoozeEndsAtTheInstantOfASkippedWindowEnd` | PASS (CI run 51660947449) | Does not rely on `time.Date`; every wake is after the run |
| WB4 | BR51 | `apps/api/internal/modules/me/jobs.go:170` (call), `:297` (`quietDecision`) | `jobs_quiet_test.go`: `TestAWindowThatStartsDuringTheSettingsReadStillApplies`, `TestTheDecisionUsesTheInstantOfTheRowReadAndNotTheClockOfTheWorker`, `TestAPushInsideQuietHoursWaitsForTheWindowEndAndThenSends` | PASS (CI run 51660947449) | "Now" is read after the Settings read; a wake decides again |
| WB5 | BR52 | `apps/api/internal/modules/me/jobs.go:175` (suppress), `:181` (`JobSnooze`), `:331` (`quietWait`, `!end.Before(deadline)`), `:324` (`pushDeadline`) | `jobs_quiet_test.go`: `TestAPushIsSuppressedWhenTheWindowEndIsNotBeforeTheDeadline`, `TestQuietWaitBoundaryOfTheDeadline`, `TestThePushDeadlineIsExactToTheMicrosecond`, `TestTheSnoozeIsCutAtTheWindowEndAbsolute`, `TestAJobThatResumesAfterTheDeadlineSendsNothing`, `TestARowThatArrivesAfterTheDeadlineSendsNothing` | PASS (CI run 51660947449) | Equal end and deadline suppresses. The user accepted a seconds tolerance at the window edge (2026-12-25, see Findings Q1) |
| WB6 | BR53 | `apps/api/internal/modules/me/jobs.go:297` (no type or weekday input in `quietDecision`) | `jobs_quiet_test.go`: `TestAPushOnASaturdayNightIsDeferred` | PASS (CI run 51660947449) | No type check exists, all notifications are `GENERAL` |
| WB7 | BR54 | `apps/api/internal/modules/me/jobs.go:299` (`ErrNoValue` returns send now), `:307` (parse error logs a fixed reason and sends now); `quiethours.go:52` | `jobs_quiet_test.go`: `TestAPushIsSentAtOnceWhenNoValidWindowApplies`; `quiethours_test.go`: `TestADisabledValueIsNeverInsideTheWindow`, `TestParseQuietHours`; `me/catalog_test.go`: `TestQuietHoursEntryIsGlobalNotSensitiveAndFirstValueIsOff` | PASS (CI run 51660947449) | Fail open on no version, disabled, and a value that breaks the rules (AB14) |
| WB8 | BR55 | `apps/api/internal/modules/me/jobs.go:129` to `:160` (owner, key, and deadline checks run before `quietDecision` at `:170`); `:224` (`judge`) | `jobs_quiet_test.go`: `TestAWakeAfterQuietHoursChecksTheOwnerAndTheKeyAgain`, `TestA410AfterTheWakeDeletesTheSubscription` | PASS (CI run 51660947449) | Checks run on every wake |
| WB9 | BR56 | `apps/api/internal/modules/me/jobs.go:252` (`cancel`, one line), defer log near `:180`, `:307` (fixed `reason`) | `jobs_quiet_test.go`: `TestQuietHoursLogsOneLineAndNoSecret`, `TestTheLogCheckNamesALeakedAttribute` | PASS (CI run 51660947449) | No activity row; every attribute value scanned for the endpoint, `p256dh`, `auth`, and the VAPID key |
| WB10 | BR57 | `apps/web/src/app/(application)/system-settings/quiet-hours/index.tsx:7` (guard); `apps/web/src/features/settings/quiet-hours/components/quiet-hours-page.tsx:16`; `.../quiet-hours.service.ts:8` (`QUIET_HOURS_SCHEDULED_TAKE`); `apps/web/src/features/settings/settings-access.ts:34` (`canSaveQuietHours`); API chain in `apps/api/internal/modules/settings/routes.go` | `quiet-hours-page.test.tsx`: `shows the form and Simpan only with settings:manage and company:access:all`, `shows the line of the next version with its date`, `shows the impact of the new date and drops the impact of the old date after the maker changes the start date`; `quiet-hours-route-guard.test.ts`: `sends a direct visit with no session to the login page with the path as next`; `parameter_routes_auth_test.go`: `TestTheParameterVersionRoutesAnswer401And403` | PASS (CI run 51660947449) | The API stays the authority; `<Can>` and the guard are UX only |
| WB11 | BR58 | `apps/api/internal/modules/me/jobs.go:175` and `:180` (the worker only snoozes or cancels the job; it never writes the notification row) | `jobs_quiet_test.go`: `TestQuietHoursNeverChangeTheInAppRow` | PASS (CI run 51660947449) | See Findings Q2: the "Settings change is committed" half of AC91 has no test in this branch |
| WB12 | BR60 | `apps/api/internal/modules/settings/service_version.go:191` (`validateValue`), `:621` and `:737` (callers); `apps/web/src/features/settings/quiet-hours/quiet-hours.labels.ts:94` (`splitQuietHoursIssues`); `.../quiet-hours-form.schema.ts:6` | `service_version_check_test.go`: `TestANewVersionThatFailsTheCheckAnswers422`, `TestACorrectionThatFailsTheCheckAnswers422`, `TestAKeyWithoutAHookIsUnchanged`; `quiet-hours.service.test.ts`: `shows a 422 on \`value\` at form level and under no field`, `maps a 422 on effective_from or reason to that field`; `quiet-hours-page.test.tsx`: `shows a 422 on \`value\` in the form-level Alert and under no field` | PASS (CI run 51660947449) | The `Check` error text is not sent to the client (be security evidence section 4) |

Error paths: a `Check` error on a new version or a correction answers 422 (WB12); a store error from
`Resolve` returns an error for a River retry (`jobs.go:299`); a refused stored value sends at once (WB7). The
change adds no write path, so no unique-violation or lock mapping applies.

## Security evidence

| File | Status line | High or medium closed? |
|---|---|---|
| `docs/reviews/2026-12-24-notification-quiet-hours-be-security.md` | `Status: PASS` (last line; re-review lines cover CODE r1 to r4 fixes; findings: none, 2 observations) | Yes: no high or medium finding. CI job `SECURITY QUALITY` runs `check:security` on the PR head |
| `docs/reviews/2026-12-24-notification-quiet-hours-fe-security.md` | `Status: PASS` (last line; re-review lines cover CODE r1 to r3 fixes; findings: none, 2 observations) | Yes: no high or medium finding. CI job `SECURITY QUALITY` runs `check:security` on the PR head |

Skills applied to the white-box read: `backend-security-review` and `frontend-security-review` (the
two evidence files above), `backend-code-review` and `frontend-code-review` (the CODE rounds below).
Both evidence files are self-reviews by the track owner. The CODE branch review is by another model family.

## Code review

| Record | Target | Verdict | Open items |
|---|---|---|---|
| CODE branch review r1 | `09cc4b1d` (10 slices) | REVISE: 13 medium, 12 low; all accepted and fixed in `970da8fe`, `1824eb69`, `a300361c` | none |
| CODE branch review r2 | delta `09cc4b1d..a300361c` | REVISE: 5 medium, 2 low; all accepted and fixed in `3f2fb443` | none |
| CODE branch review r3 | delta `a300361c..3f2fb443` | REVISE: 3 medium, 2 low; all accepted and fixed in `76f3e7d9` | none |
| CODE branch review r4 | delta `3f2fb443..76f3e7d9` | REVISE: 3 medium, 1 low; all accepted and fixed in `2bdc9cf2` | none |
| CODE branch review r5 | delta `76f3e7d9..2bdc9cf2` | REVISE: 3 medium, 1 low. F1 and F2 accepted by the user as low risk (2026-12-25, seconds tolerance at the window edge); F3 and F4 fixed in `b6c73273` | none |
| CODE branch review r6 | delta `2bdc9cf2..b6c73273` | REVISE: 1 medium, 1 low; fixed in `5024aafc` | none |
| CODE branch review r7 | delta `b6c73273..5024aafc` | REVISE: 1 medium, rejected with evidence (clock skew is outside the design; the TTL header makes the push service drop a stale message). Plan section "CODE review r7 dispositions" | none |
| CODE review gate | `5024aafc`, rounds r1 to r7 | Closed by the orchestrator: no open high or medium finding. `a39a1eff` adds only the r7 record (docs-only, no new CODE round, `branch-finish` §2) | none |

## Findings

| ID | Severity | Finding | Status |
|---|---|---|---|
| Q1 | low | The quiet hours decision at the window edge may be off by the job latency (seconds: database round trip, log write, scheduler delay). Source: CODE review r5 F1 and F2, r7 F1 | accepted by the user (2026-12-25) |
| Q2 | low | AC91 names a worker test and a route test. Only the worker test exists (`TestQuietHoursNeverChangeTheInAppRow`: row stays, unread count 1). No test in this branch proves that a Settings change commits while the window is active. The worker never writes the notification row, so the risk is low. CI run 51660947449 is green; the gap is unchanged | open (low, no blocker): the user decides at the end stop (accept, or add a test through the `me` or `settings` owner) |
| Q3 | low | The test `TestAMakerCannotProposeACompanyScopeValueOfAPushParameter` carries the comment `AC52`. The quiet hours case inside it carries `AC87`. The title does not name AC87, so a search by AC id finds the case only through the comment | open (low, no blocker): the test passed in CI; no action unless the user wants the title changed |

## Evidence

CI run: GitHub Actions run 51660947449 on PR #127, head `8c2c2742` (the tested code commit). Source: the
orchestrator relayed the result; this session did not read the run log.

| Job | Result | What it proves for this change |
|---|---|---|
| `sop-gate` | green | The repository gates (job content not read by this session) |
| `backend-integration` | green | `go test -race` with Postgres: all Go tests named in the black box and white box |
| `backend-migration` | green | No migration in this change; the migration job stays green |
| `frontend-ui` | green | The UI tests of the quiet hours page |
| `SECURITY QUALITY` | green | `check:security` and both evidence files |
| `positions`, `workflow`, `changes`, `ci-ok` | green | Process checks and the summary job |

Two test-only fixes landed after the first report (`a39a1eff`). Product code did not change.

| Commit | Change | Effect on this report |
|---|---|---|
| `c266d1e6` | `quiet_hours_catalog_test.go` sends `scope_id` in the test body | None: BB18 and WB1 name the same test |
| `8c2c2742` | `quiet_hours_catalog_test.go` uses a GUID account id and syncs the catalog after the account seed; `jobs_quiet_test.go` allows a TTL header tolerance of 1 ms | None: no title changed; BB1 and the AC78 TTL check keep their meaning (63,000 s of TTL left, with the existing slack for the database clock) |

Every BB and WB row whose cell says PASS is proved by the named test inside a green `backend-integration`
or `frontend-ui` job. A PASS here means the job is green and the named test belongs to it. BB24, BB43,
and BB44 are not proved by CI.

## QA self-review (T23)

| Check | Result |
|---|---|
| Every AC78–AC101 has at least one BB case | Yes: BB1–BB44 |
| Every BR49–BR60 has a WB row | Yes: WB1–WB12 |
| Every BB and WB row has a CI result | Yes, except BB24, BB43, and BB44, which wait for the user's yes (browser) |
| Header cell count of every BB and WB row | Checked: 7 cells per BB row, 6 per WB row |
| Both security evidence files end with `Status: PASS` | Yes |
| CODE gate | Closed at `5024aafc` (r1–r7) |
| Every finding has a status | Yes: Q1 accepted by the user; Q2 and Q3 open, low |
| High or medium finding open | None |

## Sign-off

- QA: not written. The black box part belongs to the user in solo mode (`docs/qa/README.md`). The QA holder signs after that answer, before `Ready for PR` (T24).
- Black box (solo mode: the user): PENDING

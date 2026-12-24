# Notification — Quiet hours for Web Push (discovery delta)

Status: implemented 2026-12-25 on branch `feature/notification-quiet-hours` (Ready 2026-12-24; design and plan approved 2026-12-24). Verification is CI only (user decision 2026-12-23).
Job: feature, Standard. One track set (backend worker and catalog, one frontend page), modules `notification` and `settings`. No new table, no new endpoint is required by the rules; design confirms. Branch: `feature/notification-quiet-hours`.
Input: [README](README.md) → Clarifications Q3. PRD row: "Quiet hours for Web Push".
BR, AC, and AB numbers continue those of the [README](README.md) (BR49 and AC78 and AB13 onward).

## Problem and impact

- Problem: a Web Push shows on a device at any hour. An approver can get a push at night.
- Who has it: every account that turned push on for a device.
- Outcome: the deployment sets a daily quiet window. A push that is due inside the window shows when the window ends. The in-app row is never affected (BR33).
- Success signal: with the window 22:00 to 06:00 in `Asia/Jakarta`, a notification written at 23:30 gets no request to the push service before 06:00. The worker defers the job to 06:00 and sends once when it runs again, with 63,000 s of TTL left (AC78). The test sees the request to a fake push service. It does not see the device screen.
- Non-goals: quiet hours per account or per recipient location; windows per weekday; a type of notification that bypasses the window; email or other channels. The last three become follow-up PRD rows (Q9 answer).
- Affected modules and data: `notification` (send worker `apps/api/internal/modules/me/jobs.go`), `settings` (one catalog entry of module `me`, one dedicated page). No new table.

## Weak points of the request

1. [Pasti] The deployment time zone already exists as the environment variable `BUSINESS_TIME_ZONE` (`apps/api/internal/platform/config/config.go:39`, default `Asia/Jakarta`). The README finding "Not found" is outdated for the zone itself. Only the Settings parameter is new.
2. [Pasti] The Settings reader needs a business date to read any parameter (`apps/api/internal/modules/me/jobs.go:223-229`). The environment zone stays the zone for that date. The `time_zone` field of the quiet-hours value only places the window (BR50).
3. [Pasti] A deferred push must fit the TTL deadline. The worker cancels a job when `ttl - age <= 0` (`jobs.go:142-145`). A window end after the deadline makes the push a suppress (BR52).
4. [Pasti] Indonesia has three zones (WIB, WITA, WIT). One deployment zone fits a recipient in another zone badly. The user chose one deployment zone; the per-recipient zone is a follow-up row.
5. [Pasti] Every notification has type `GENERAL` (`apps/api/migrations/00001_hris_init.sql:14`). No type can bypass the window today; the user chose no bypass (BR53).
6. [Kemungkinan Besar] Deferred pushes of one account arrive together when the window ends. The user accepts this (A15).
7. [Pasti] A maker can set a window of almost 24 hours. That hides push for most of the day. The change is audited by the Settings history (BR13) and is a business choice (AB13).

## Codebase findings

- Exists: the send worker reads the TTL setting and cancels past the deadline (`apps/api/internal/modules/me/jobs.go:116-177`). It already defers a job with `river.JobSnooze` after a 429 (`jobs.go:191-199`). [Kemungkinan Besar] A snooze does not use up an attempt in River; the 429 path already relies on it. Design confirms in the River source.
- Exists: the fan-out inserts one send job per subscription, unique by args (`jobs.go:46-80`, `apps/api/internal/platform/notify/push.go:76-81`). A deferred job keeps its unique key while it is `scheduled` (live state), so a second insert is not made.
- Exists: catalog entries `notification.push_types`, `notification.push_content_mode` (sensitive), `notification.push_ttl_seconds`; scope `global`; `FirstValue` only on a non-sensitive key (`apps/api/internal/modules/me/catalog.go:24-55`, Settings BR14).
- Exists: a change to a non-sensitive parameter applies on submit and writes a history row (Settings BR13, AC19). A value version starts on a date after the latest local date (Settings BR9, `docs/modules/settings/flow.md:11`). A global value needs `settings:manage` and `company:access:all` (Settings BR27).
- Exists: web Settings routes under `apps/web/src/app/(application)/settings/` and `apps/web/src/features/settings/`. The generic parameter screens live under `/system-settings/parameters/$key/versions/new` (Settings AC19).
- Not found: a clock-time (HH:MM) Settings value precedent in the catalogs. Design chooses the JSON Schema form for it.
- Legacy: the legacy HRIS had no device push (legacy decision ID-12; PRD §15.2; `docs/prd/legacy-alignment.md:32-33`). It gives no quiet-hour rule. Nothing to combine.
- Practice (external): no source was researched for a standard quiet-hours rule. Operating systems offer a user-level Do Not Disturb; the server rule is a separate layer for the whole deployment. [Menebak]

## Actors and permissions

| Actor | Can | Permission key | Scope | Status |
|---|---|---|---|---|
| Settings maker | See the quiet-hours page and change the value | `settings:read` to view; `settings:manage` and `company:access:all` to change (Settings BR27) | global | implemented |
| Worker (system) | Defer or suppress a push by the value | none | all subscriptions | implemented |

No new permission key (A16).

## Business rules

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR49 | One Settings parameter `notification.quiet_hours`, global scope only, holds an object: `enabled` (boolean), `start` and `end` (time of day `HH:MM`, 24 hours), `time_zone` (IANA name). It is not sensitive: a change applies on submit and writes a history row (Settings BR13). | Q6, Q8 answers | Settings catalog | implemented |
| BR50 | The window runs from `start` (included) to `end` (not included) in `time_zone`, every day. When `end` is earlier than `start`, the window crosses midnight. `start` and `end` must differ. `time_zone` must be an IANA name that the server loads (with or without an area; the name may hold digits, so `UTC` and `EST5EDT` are valid), and not `Local`. The server loads the name with `time.LoadLocation`, the same call and the same host tzdata assumption as `BUSINESS_TIME_ZONE` (`config.go:179`). | Q8 answer; `config.go:179` | catalog schema, `Parameter.Check` | implemented |
| BR59 | The window end is the earliest instant after the time of the run at which the local clock of `time_zone` reads `end`. Two rules cover a zone with daylight saving time. (1) The local time `end` does not exist on that day (the clock skips it): the end is the first valid instant after the skip, which is the instant of the transition. (2) The local time `end` occurs twice (the clock repeats it): the end is the first occurrence that is after the time of the run. A deferral always has a positive length. | A17 (design review r1) | `platform/notify` | implemented |
| BR51 | The send worker decides at run time, with the time of the run and not the time of the notification. A job that wakes again decides again. | Q7 answer | send worker | implemented |
| BR52 | When a run falls inside the window, the worker defers the job to the end of the window. When the window end is at or after the TTL deadline (notification time plus TTL), the worker cancels the job (suppress), logs one line with no endpoint, and keeps the row. | Q7 answer; `jobs.go:142-145` | send worker | implemented |
| BR53 | The rule applies to every push and every day. No notification type and no weekday changes it. | Q9 answer | send worker | implemented |
| BR54 | `enabled` false, a missing version, or a value that does not match the schema means no quiet hours: the push goes out as before. The first value from the catalog sync is `enabled` false, so a deployment does not change until a maker sets a window. | Q8 answer | worker, catalog | implemented |
| BR55 | A defer, a suppress, and a send keep the rules BR33, BR38, BR41, BR42, and BR43. After a wake the worker runs every earlier check again: the owner check, the key check, the TTL, and the status handling. | README BR33 to BR43 | send worker | implemented |
| BR56 | A defer and a suppress write no activity row (like a send, BR48). The worker logs a counter with `log/slog`; the line holds no endpoint and no key. | README BR48; S02 | send worker | implemented |
| BR57 | The notification module has its own Settings page, "Jam Tenang Notifikasi", for this parameter. The page shows the current value, the start date of the earliest coming version, the fields `enabled`, `start`, `end`, and `time_zone`, and the impact of the chosen start date (the versions that the save ends or replaces, Settings BR33). The page saves through the Settings version rules (BR9, BR13, BR27). A user without the change permission sees the value and no save control. | User decision 2026-12-24 (the flat parameter list does not say what a parameter does) | web, Settings | implemented |
| BR60 | The version route answers a failed value check with 422 and the location `value`, and a message that names no inner field. The form schema of the page checks the time format and the difference of `start` and `end`, and the form of the zone name (the schema pattern, and not `Local`), in the browser and shows the error under each field. It cannot load a zone, so a pattern-valid name that the server refuses (for example `Mars/Base`) is sent, and the server 422 shows at form level. A server 422 on `value` shows in an `Alert` at the top of the form, with the server message. The page maps a server error to a field only when its location names that field. | Design review r1 (qh1-s0-F6) | web | implemented |
| BR58 | The in-app notification row, its unread count, and the bell do not change inside the window (README BR33). | README BR33 | worker | implemented |

## Acceptance criteria

Setup of AC78 to AC83: window `22:00` to `06:00`, `time_zone` `Asia/Jakarta` (UTC+7), TTL 86,400 s.

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC78 | BR52 | Given a notification written at 2026-12-24 23:30 WIB (16:30 UTC) and an account with a subscription, when the send job runs at 23:30 WIB (notification age 0), then the worker sends no request and defers the job to 2026-12-25 06:00 WIB (2026-12-24 23:00 UTC). When the job runs again at 06:00 WIB (notification age 6.5 hours, so the test sets the age of the row and the clock for each run), then the worker sends exactly one request, with TTL header 63,000 s (the remaining 17.5 hours). | - | worker test (fake clock, age of the row set for each run, fake push service) |
| AC79 | BR52 | Given TTL 3,600 s and a notification written at 23:30 WIB, when the job runs at 23:30 WIB, then the window end (06:00 WIB) is after the deadline (00:30 WIB), so the job is cancelled, no request leaves, and the notification row stays unread. Given TTL 23,400 s (6.5 hours), the deadline is exactly 06:00 WIB, equal to the window end, so the job is cancelled too (BR52: at or after the deadline). Given TTL 23,401 s, the job defers. | - | decision test (no database) `TestQuietWaitBoundaryOfTheDeadline` (exact boundary, fixed clock), `TestADelayedDecisionKeepsTheDeadlineOfTheRowRead` (slow read), worker test (far cases) in `modules/me/jobs_quiet_test.go` |
| AC80 | BR50 | Given a window `13:00` to `15:00` (same day), then a run at 13:00:00 defers to 15:00, a run at 14:00 defers to 15:00, and a run at 15:00:00 sends at once. A run at 12:59 sends at once. | - | `platform/notify/quiethours_test.go` (time function) |
| AC81 | BR50 | Given the window `22:00` to `06:00`, then a run at 21:59 WIB sends at once, and a run at 05:59 WIB defers to 06:00 of the same day. | - | `platform/notify/quiethours_test.go` (time function) |
| AC82 | BR50 | Given `time_zone` `Asia/Jayapura` (UTC+9) and a run at 2026-12-24 14:00 UTC (23:00 WIT), then the run is inside the window and defers to 2026-12-24 21:00 UTC (06:00 WIT of 12-25). | - | `platform/notify/quiethours_test.go` (time function) |
| AC83 | BR51 | Given a job deferred to 06:00 and the account unsubscribed in the meantime, when the job wakes, then the owner check fails, the job is cancelled, and no request leaves. Given the VAPID key changed, then the stale subscription is deleted (AC65 behavior). | - | worker test |
| AC84 | BR54 | Given `enabled` false, or no version of `notification.quiet_hours`, when a job runs at 23:30 WIB, then the push is sent at once. Given a stored value with a valid window (`enabled` true, `22:00` to `06:00`, `Asia/Jakarta`) and one property that `additionalProperties: false` forbids (for example `"extra": 1`), written into the table by the test because the API would refuse it, when the job runs at 23:30 WIB (inside the window), then the worker treats the value as no quiet hours (BR54): it calls the push service exactly once and defers nothing. A worker that skips the schema check would defer, so the test fails for it. The same holds for a property name in another case (`ENABLED`): the parser checks exact names. The page summary reads the value with the same rules (the zone is checked with the time zone database of the browser, the closest client check to `time.LoadLocation`) and says "Nilai tersimpan tidak valid. Jam tenang tidak berlaku." | - | worker test, `platform/notify/quiethours_test.go` (parser), `quiet-hours.service.test.ts` (summary) |
| AC85 | BR54 | Given a fresh catalog sync on an empty Settings store, then `notification.quiet_hours` has a global version with `enabled` false and no pending change. | - | catalog test |
| AC86 | BR49 | Given the sync of AC85 on an empty store, when a maker with `settings:manage` and `company:access:all` submits `enabled` true, `22:00`, `06:00`, `Asia/Jakarta` from `earliest_effective_from`, then the initial version (`enabled` false) stays, the new version is `scheduled` and ends the open-ended initial version on its start date (Settings BR10), no pending change exists, and exactly one history row exists for the save. | Quiet hours page | service test on the synced catalog |
| AC87 | BR49 | Given a maker proposes the value for the scope of one company, then Settings refuses it (like AC52). | - | route test |
| AC88 | BR50 | Given `start` `22:00` and `end` `22:00`, or `time_zone` `Mars/Base`, or `Local`, or `start` `24:00`, or `end` `6:5`, when a maker submits to the API, then the answer is 422 `VALIDATION_ERROR` with the location `value` (the API names no inner field) and no version exists. On the page, the form schema refuses `start` equal to `end`, `Local`, `start` `24:00`, `end` `6:5`, and a zone name that does not match the schema pattern before the call, and shows the error under the field (`start`, `end`, `time_zone`). The form cannot know which pattern-valid names the server loads, so it sends `Mars/Base`; the server answers 422 and the page shows the message at form level, not under `time_zone` (BR60). `GMT` is sent and succeeds (AC95). | Quiet hours page | service test, form schema test, UI test |
| AC95 | BR50 | Given `time_zone` `UTC` (no area), window 22:00 to 06:00, and a run at 2026-12-24 23:00 UTC, then `UTC` is accepted at submit, the run is inside the window, and the job defers to 2026-12-25 06:00 UTC (7 hours). Given `time_zone` `EST5EDT` (a loadable name with digits and no area), then the form schema, the schema pattern, and `Check` accept it. Given `Local`, then the form schema, the pattern or `Check`, and the submit refuse it with 422. The zone picker of the page suggests the Indonesian zones first, then the zones of `Intl.supportedValuesOf("timeZone")`, then `UTC` and the area-less names `EST5EDT`, `CST6CDT`, `MST7MDT`, `PST8PDT`. The field also takes free entry: given the typed name `GMT` (not in the suggestions), then the form schema accepts it, the submit sends it, and `Check` accepts it; given the typed name `Local`, then the form refuses it before the call. | Quiet hours page | form schema test, service test, worker test, UI test |
| AC96 | BR57 | Given an open-ended global version from 2026-12-01 and a maker who picks `Berlaku Mulai` 2026-12-28, then the section "Dampak" lists that version as "Diakhiri" with its new end date 2026-12-28 (Settings BR10, BR33). The section loads again after each change of the date, and "Simpan" stays enabled. | Quiet hours page | UI test |
| AC97 | BR59 | Given `time_zone` `America/New_York` and the window 22:00 to 02:30, then a run at 2026-03-08 06:30 UTC (01:30 EST, inside) defers to 2026-03-08 07:00 UTC (03:00 EDT, the first valid instant after the skipped 02:30), a snooze of 30 minutes. Given the window 22:00 to 01:30, then a run at 2026-11-01 04:30 UTC (00:30 EDT) defers to 2026-11-01 05:30 UTC (01:30 EDT, the first occurrence), a snooze of 1 hour; and a run at 2026-11-01 06:10 UTC (01:10 EST) defers to 2026-11-01 06:30 UTC (01:30 EST, the next occurrence after the run), a snooze of 20 minutes. Every wake time is after the run time. The unit test proves all three wake times. The worker test proves that the worker passes the duration on: for the first case (skipped end) the job returns a snooze of exactly 30 minutes. | - | `platform/notify` unit test, worker test (first case) |
| AC98 | BR57 | Given no token, when a client calls `GET` or `POST` of `/api/app/settings/parameters/{key}/versions`, then the API answers 401 for both methods. | Quiet hours page | route test `TestTheParameterVersionRoutesAnswer401And403` (new, plan T7) |
| AC99 | BR57 | Given an account without `settings:read`, when it calls `GET` of the versions route, then the API answers 403 (`docs/modules/settings/api.md:33`). | Quiet hours page | same route test |
| AC100 | BR57 | Given an account with `settings:read` and without `settings:manage`, when it calls `POST` of the versions route, then the API answers 403 (`api.md:35`). Given `settings:manage` without `company:access:all` and a global value, then the API answers 403 (Settings AC33). | Quiet hours page | same route test; Settings `scope_permission_test.go` |
| AC101 | BR57 | Given a browser with no session that opens `/system-settings/quiet-hours` directly, then the BFF redirects to login. Given a session without `settings:read`, then the route guard refuses the page. | Quiet hours page | BFF logic test, route guard test (plan T14) |
| AC89 | BR53 | Given any push (type `GENERAL`) inside the window on a Saturday or Sunday, then it defers like on a weekday. | - | worker test |
| AC90 | BR55 | Given a deferred job that wakes outside the window and the push service answers 410, then the subscription is deleted and the job is not retried (AC62). | - | worker test |
| AC91 | BR58 | Given the window is active and a Settings change writes a notification, then the row exists, the unread count is 1, and the Settings change is committed. | Bell popover | worker test, route test |
| AC92 | BR56 | Given a defer and a suppress, then one log line exists for each, no activity row is written, and no attribute of any log line of the run holds the endpoint, the `p256dh` key, the `auth` secret, or the VAPID key (the test scans every attribute value of a capturing log handler for each secret string). | - | worker test |
| AC93 | BR57 | Given a signed-in account with `settings:read` only, when it opens the quiet-hours page, then it sees the value and the fields are read-only with no save control. | Quiet hours page | UI test |
| AC94 | BR57 | Given the current value and two scheduled versions, one from 2026-12-30 and one from 2026-12-28 (the list is ordered by `effective_from` descending), then the page shows "Versi berikutnya" with 2026-12-28, the earliest. Given one scheduled version, it shows that one. Given none, the line is hidden. | Quiet hours page | UI test, logic test |

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB13 | Window that hides push all day | A maker sets `00:00` to `23:59` | Allowed. It is a business value. The history row names the maker. In-app rows stay (BR58) | BR49, BR58 | AC86, AC91 | implemented |
| AB14 | Bad zone or time text | A maker submits a zone or a time that breaks the worker | 422 at submit; a stored value that fails the schema means no quiet hours | BR50, BR54 | AC88, AC84 | implemented |
| AB15 | Scope widening | A company admin submits the value for one company | Refused | BR49 | AC87 | implemented |
| AB16 | Urgent approval hidden at night | An approver misses a night push | Accepted: the bell keeps the row, and a bypass type is a follow-up row | BR53, BR58 | AC91 | implemented |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| S02 | A defer or a suppress writes no activity row; the maker change is in the Settings history | BR56 |
| J03, J05 | A deferred job keeps its unique key while `scheduled`; a suppress is a cancel with one log line | BR52 |
| D13 | The schema, not a table constraint, backs the value rules | BR50 |
| (no hardcode) | The window, the zone, and the switch are Settings values. The bootstrap zone `BUSINESS_TIME_ZONE` stays process configuration | `docs/modules/settings/flow.md:9` |

## UI scope for design (requirements only)

- One new screen: "Jam Tenang Notifikasi" (BR57). It edits one Settings parameter. Fields: `enabled`, `start`, `end`, `time_zone`. It shows the current value and the start date of a coming version.
- Design decides the route, the place in the Settings menu, the time zone picker, the time input, and the floorplan (`frontend-design`). The page is a form, so no list mode is needed.
- Wording is Indonesian and follows DS-W.

## Design (2026-12-24)

Design files: [`ui.md`](ui.md) → Quiet hours page; [`data.md`](data.md) → Settings parameters; [`flow.md`](flow.md) → Quiet hours decision; [`api.md`](api.md) → Contract changes (quiet hours); `docs/modules/settings/README.md` → Catalog entries of other modules; `docs/modules/settings/ui.md` → Delta tab "Jam Tenang".

- Approach: one global Settings parameter, one pure decision function in `platform/notify`, one check in the send worker, one tab in the Settings shell. No table, no migration, no route, no contract change.
- Settings platform change: an optional hook `Parameter.Check`. A JSON Schema cannot compare `start` with `end` or load an IANA zone (BR50, AC88). Without the hook, "Mars/Base" passes the schema pattern. The hook follows `FirstValue` as a catalog extension and does not touch BR14.
- Cost and reversibility: the hook is one optional field and one call after the schema check. A key without a hook behaves as before.

| Rule | Decision | Reason |
|---|---|---|
| S01, S05 | No new route. The page uses the Settings routes with their own keys | BR57 |
| S09 | Global parameter, no company boundary | BR49 |
| D13 | The schema and `Check` back the value rules. No table constraint exists | BR50 |
| J03, J05 | A deferred job keeps its unique key; a suppress is one cancel line | BR52 |
| A08 | `platform/notify/quiethours.go` holds the pure rules; `platform/` imports no module | flow.md |
| F-rules | The page code lives in `apps/web/src/features/settings/quiet-hours/`, uses `createServerFn` through the parameter service, and a form-only Zod schema in `packages/shared/src/settings/` | `frontend-dev-flow` |

### Clarifications (design)

- Q10 Where does the page live? → A: A tab "Jam Tenang" in the Settings shell, route `/system-settings/quiet-hours`, guard `settings:read`. The save keeps the version permission of Settings (user, 2026-12-24, option 1). (BR57)
- Design check: the zone control reuses the IANA combobox of the location form, and the save reuses the Settings version route. No question was needed.
- ASSUMPTION A21: the time input is the shadcn `Input` with `type="time"`; the plan checks that the 24-hour `HH:MM` value comes out in the browsers that HRIS supports. If a browser shows an AM/PM clock, the design falls back to two selects.
- ASSUMPTION A22: `Parameter.Check` is part of this job and not a separate Settings job, because only this key needs it. A second user of the hook moves nothing.

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | Problem and impact; AC78 |
| C2 | Actors, permissions, scope | Clear | Actors table; BR49; A16 |
| C3 | Scope and non-goals | Clear | Problem and impact; Q9 answer |
| C4 | Rules and examples | Clear | BR49 to BR60; AC78 to AC101 |
| C5 | Data, lifecycle, delete strategy | Clear | One Settings parameter; no table; D11 not touched |
| C6 | States and transitions | Clear | A job is sent, deferred, or suppressed (BR51, BR52) |
| C7 | UX flow and list mode | Clear | UI scope; one form page, no list |
| C8 | Edge, failure, and abuse cases | Clear | AC79 to AC83, AC88; AB13 to AB16; DST BR59, AC97 |
| C9 | Integrations and background work | Clear | BR51, BR52; River snooze (verify in design) |
| C10 | Non-functional, privacy, compliance | Clear | BR56; no personal data added |
| C11 | Impact on modules and the contract | Clear | `me` catalog and worker; Settings page; a contract change only if the page needs a new field (design) |
| C12 | Terminology | Clear | "Jam tenang" is new; added to `docs/product-context.md` in design (A18) |
| C13 | Completion signal | Clear | Each AC row names its test |

## Clarifications

### Session 2026-12-24

Source of every answer: user, relayed by the orchestrator, 2026-12-24.

- Q6 Where does the time zone come from? → A: The generic parameter list does not explain what each parameter does, so quiet hours get their own Settings page. `time_zone` is a field of the quiet-hours object, an IANA name, edited on that page. (BR49, BR50, BR57)
- Q7 What is the delivery rule? → A: Defer until the window ends, then send. Suppress when the window end is after the TTL deadline. (BR52)
- Q8 What is the parameter shape? → A: One object key `notification.quiet_hours` (`enabled`, `start`, `end` that may cross midnight, `time_zone`). Not sensitive. First value `enabled` false. A missing version means no quiet hours. (BR49, BR50, BR54)
- Q9 Are there exceptions? → A: None. Every push follows quiet hours every day. Urgent types and per-day windows become follow-up PRD rows. (BR53)
- ASSUMPTION A15: no jitter. All deferred jobs wake at the window end. The bound is the number of subscriptions (3 per account).
- ASSUMPTION A16: no new permission key. The page uses `settings:read`, `settings:manage`, and `company:access:all` (RBAC stays simple; Settings BR27).
- ASSUMPTION A17 (closed in review r1): Indonesian zones have no daylight saving time. For a zone that has it, BR59 fixes the rule for a skipped and for a repeated local time, and AC97 proves both in `America/New_York`. [Pasti] that Go `time.Date` does not guarantee the result in these two cases (its documentation says so), so the code must follow BR59 and not rely on `time.Date` alone.
- ASSUMPTION A18: "Jam tenang" is the Indonesian term. Design adds it to the vocabulary of `docs/product-context.md`.
- ASSUMPTION A19: `start` and `end` must differ (BR50). A window of 24 hours is not allowed; an empty `push_types` list turns push off instead. [Menebak]
- ASSUMPTION A20: the worker reads the value on each run with the business date of `BUSINESS_TIME_ZONE`. A change applies from the start date of its version (Settings BR9), not at once the same day.
- Follow-up rows proposed (the orchestrator adds them; this job does not edit other PRD rows): per-recipient zone from the employee location; bypass types for urgent notifications; windows per weekday.

## Ready

Ready: 2026-12-24, user (answer "1 = Ready" at the Ready stop, through the orchestrator). The Definition of Ready holds. Tier: Standard. Next: `SA` writes `ui.md` (screen "Jam Tenang Notifikasi"), then the SA hand-off to `ARC`.

## Open questions

- None for the user. ASSUMPTION A15 to A20 go to the start bundle.

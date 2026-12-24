# Notification — Quiet hours for Web Push (discovery delta)

Status: discovery DRAFT. Not Ready. Four user questions (Q6 to Q9) have no answer.
Job: feature, Standard (proposed). Branch: `feature/notification-quiet-hours`.
Input: [README](README.md) → Clarifications Q3. PRD row: "Quiet hours for Web Push" (`idea`).

## Problem and impact

- Problem: a Web Push shows on a device at any hour. An approver can get a push at night.
- Who has it: every account that turned push on for a device.
- Outcome: a push does not show on a device during the quiet hours of the deployment. The in-app row stays (BR33).
- Success signal: Missing until Q6 to Q9 are answered.
- Non-goals (proposed): per-account quiet hours; per-weekday windows; email or other channels; a bypass for urgent types.
- Affected modules and data: `notification` (send worker in `modules/me/jobs.go`), `settings` (catalog entry of module `me`). No new table is expected.

## Weak points of the request

1. [Pasti] The deployment time zone is not missing. `BUSINESS_TIME_ZONE` exists (`apps/api/internal/platform/config/config.go:39`, default `Asia/Jakarta`). README → Codebase findings (Not found) is outdated for this point.
2. [Pasti] The Settings reader needs a business date to read any parameter (`apps/api/internal/modules/me/jobs.go:223-229`). A Settings time zone cannot give that date. The environment zone must stay as the bootstrap zone (Q6).
3. [Pasti] A deferred push must fit the TTL deadline. The worker cancels a job when `ttl - age <= 0` (`jobs.go:142-145`). A window longer than the TTL turns "defer" into "suppress" (Q7).
4. [Pasti] Indonesia has three zones (WIB, WITA, WIT). Locations store an IANA zone (`docs/modules/settings/README.md` BR29). One deployment zone is wrong for a recipient in another zone (Q6).
5. [Pasti] Every notification has type `GENERAL` (`apps/api/migrations/00001_hris_init.sql:14`). No type can bypass quiet hours today (Q9).
6. [Kemungkinan Besar] Deferred pushes arrive together when the window ends. An account with many pending rows gets a burst on its device.

## Codebase findings

- Exists: send worker `PushSendWorker.Work` reads the TTL setting and cancels past the deadline (`apps/api/internal/modules/me/jobs.go:116-177`). It already defers a job with `river.JobSnooze` on a 429 (`jobs.go:191-199`).
- Exists: fan-out inserts one send job per subscription (`jobs.go:46-80`). Unique by args (`apps/api/internal/platform/notify/push.go:76-81`).
- Exists: catalog entries `notification.push_types`, `notification.push_content_mode` (sensitive), `notification.push_ttl_seconds`, scope `global`, optional `FirstValue` for non-sensitive keys (`apps/api/internal/modules/me/catalog.go:24-55`).
- Exists: location time zone (IANA) in master data; `BUSINESS_TIME_ZONE` is the fallback zone for jobs (`docs/modules/settings/flow.md:5-14`).
- Not found: a clock-time (HH:MM) Settings parameter precedent. Design must check the value schema options.
- Practice (legacy): the legacy HRIS had no device push (legacy decision ID-12; PRD §15.2; `docs/prd/legacy-alignment.md:32-33`). It gives no quiet-hour rule.
- Practice (external): not researched in this session. Mobile platforms offer a user-level Do Not Disturb. A server rule is a separate layer. [Menebak]

## Open questions (sent to the user through the orchestrator, no answer yet)

Each option 1 is a recommendation, not a decision.

- Q6 Time zone source. 1 = Settings parameter inside one quiet-hours object (global), environment zone stays the bootstrap. 2 = reuse `BUSINESS_TIME_ZONE`. 3 = zone of the recipient location.
- Q7 Delivery rule. 1 = defer to the end of the window, suppress when the end passes the TTL deadline. 2 = suppress. 3 = defer and restart the TTL at the window end.
- Q8 Parameter shape. 1 = one object key `notification.quiet_hours` (`enabled`, `start`, `end`, `time_zone`), non-sensitive, first value `enabled=false`. 2 = same, sensitive. 3 = separate keys.
- Q9 Exceptions. 1 = none, every day. 2 = a Settings list of types that bypass. 3 = a window per weekday.

## Business rules and acceptance criteria

Not written. They depend on Q6 to Q9. Writing them now would record a user choice that nobody made.

## Coverage

| # | Category | Status |
|---|---|---|
| C1 | Problem and outcome | Partial (success signal) |
| C2 | Actors, permissions, scope | Partial (Q6, Q8) |
| C3 | Scope and non-goals | Partial (Q9) |
| C4 | Rules and examples | Missing (Q6 to Q9) |
| C5 | Data, lifecycle | Partial (Q8) |
| C6 | States and transitions | Missing (Q7) |
| C7 | UX flow | Partial (the Settings editor for a time-of-day value) |
| C8 | Edge, failure, abuse | Missing (window across midnight, DST-free zones, window longer than TTL) |
| C9 | Integrations and background work | Partial (Q7) |
| C10 | Non-functional, privacy | Partial |
| C11 | Impact on modules and contract | Partial |
| C12 | Terminology | Missing ("quiet hours" is not in `docs/product-context.md`) |
| C13 | Completion signal | Missing |

## Ready

Not Ready. No user confirmation. The PRD row stays `idea`.

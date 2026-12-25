# Plan: attendance zone result

Date: 2026-12-25 · Branch: `bugfix/attendance-zone-result` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: [attendance](../modules/attendance/README.md)

## Brief

- Goal: the employee never sees IN_ZONE or OUT_OF_ZONE for a punch (GitHub issue #134, QA finding Q4 of PR #129).
- Expected result: the `NOTE_REQUIRED` error names the zone result for OUT_OF_ZONE only. `GET /api/app/attendance/me/today` answers the zone result of the last punch of the day in `zone_state`. The employee sees no other flag (AC70).
- Non-goals: contract change, migration, new endpoint, new permission key. The anomaly and record screens stay as they are.

## Design

Symptom: Clock In from a point outside the zone shows a note step with no zone line. The Absensi screen then shows "Titik absen siap".
Expected result source: `docs/modules/attendance/ui.md` rows "Status header" and "Suspicious punch note"; `README.md` AC68 and AC70; `api.md` step 8.

Root cause 1 — `apps/api/internal/modules/attendance/punch.go:238`: `domainError(CodeNoteRequired, ...)` passes no details. The judgement `j.zoneResult` is known at that line but is dropped. The web hook `apps/web/src/features/attendance/use.attendance-punch-flow.ts:35` reads `body.zone_result`. The API error body has no top-level `zone_result`. `httpx.errorBody` (`apps/api/internal/platform/httpx/errors.go:88`) carries extra data only in `details`.

Root cause 2 — `apps/api/internal/modules/attendance/today.go:189`: `finishToday` sets `zone_state` to READY or NOT_CONFIGURED for every WFO day. It never reads a punch. The spec already allows IN_ZONE and OUT_OF_ZONE (`packages/contract/openapi/components/attendance.yaml:75`), so no contract change is needed.

Fix:
1. `punch.go`: when the zone result is OUT_OF_ZONE, send `details: {"zone_result": "OUT_OF_ZONE"}` with `NOTE_REQUIRED`. For every other case send no details (AC70).
2. `queries.sql`: new query `LastZoneResultOfEmployeeOnDate` (zone result of the last Clock In or Clock Out of the local date). `today.go`: for WFO, when that result is IN_ZONE or OUT_OF_ZONE, `zone_state` takes it. NOT_CHECKED keeps READY.
3. Web: the hook reads `body.details.zone_result` (one function, `outOfZone`) and its tests change from the top-level field to `details`.

Tier check: no migration, no contract change, no new endpoint, no auth or permission change, one module on the API side. The fix stays on the Bug tier. The web change touches one function in a file of the attendance feature that PR #129 may also edit.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | be | BE | route test + service | `apps/api/internal/modules/attendance/punch.go`, `punch_test.go` | `backend-endpoint`, `backend-testing` | `TestOutOfZoneNeedsANoteAC68` style test: body `details.zone_result` is OUT_OF_ZONE; a STALE_LOCATION-only refusal has no details. CI only; RED is a failing assertion | – |
| T2 | be | BE | query + service | `apps/api/internal/modules/attendance/queries.sql`, `store/` (sqlc output), `today.go`, `self_test.go` | `backend-database`, `backend-testing` | Test: after an OUT_OF_ZONE punch and after an IN_ZONE punch, `/me/today` `zone_state` is that result; before a punch it is READY. CI only | – |
| T3 | fe | FE | hook | `apps/web/src/features/attendance/use.attendance-punch-flow.ts`, `apps/web/src/test/attendance/use.attendance-punch-flow.test.tsx`, `apps/web/src/test/attendance/attendance-today-page.test.tsx` | `frontend-dev-flow`, `frontend-testing` | `bun run --cwd apps/web test:logic` on the hook test (fails first), `typecheck:heap` | T1 |

## Execution Context

- Plan approved: user, 2026-12-25 (Plan stop), T1+T2+T3
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:claude-sonnet-5-5 (user answer 2026-12-24)
- Code reviewer: cli codex gpt-6.2-astra, effort high (run by the orchestrator)
- Review cap: 5
- Finish: stop before push (the orchestrator pushes and opens the draft PR)
- Team mode: solo
- Positions: SA=all; ARC=all; BE=all; FE=all; QA=all (solo)

## Ledger

Format: `docs/ai-development-flow.md` §7.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|

## Record

Verification: CI only (user decision 2026-12-23, temporary deviation)

QA report: n/a — Bug tier; the finding comes from the QA report of PR #129.

Lessons: none yet

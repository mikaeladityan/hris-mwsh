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
| build | T1 | claude:claude-sonnet-5-5 | 6c0943cb → 0390faca | `go -C apps/api vet ./internal/modules/attendance/`; `gofmt -l` | 0 | RED: CI only (`TestOutOfZoneNeedsANoteAC11AC68` asserts `details.zone_result`; the old code sent no details) |
| build | T2 | claude:claude-sonnet-5-5 | 0390faca → 5ecc4e0d | `go tool sqlc generate`, `sqlc diff`, `golangci-lint run ./internal/modules/attendance/...`, `go vet` | 0 | RED: CI only (`TestTodayZoneStateFollowsTheLastPunch`) |
| build | T3 | claude:claude-sonnet-5-5 | 5ecc4e0d → bb3caa49 | `bun run --cwd apps/web test:logic src/test/attendance/use.attendance-punch-flow.test.tsx` | 1 → 0 | RED: `expected undefined to be 'OUT_OF_ZONE'`; GREEN 23 passed. `test:ui` today page 37 passed, `typecheck:heap` 0, `check:conventions` 0 error |

## Record

Bug: the employee never sees IN_ZONE or OUT_OF_ZONE for a punch (issue #134).
Root cause: `punch.go:238` sent `NOTE_REQUIRED` with no details, and the web hook read a top-level `zone_result` that the API never sends; `today.go:189` set `zone_state` to READY or NOT_CONFIGURED and never read a punch.
Fix: `details.zone_result` for OUT_OF_ZONE only (0390faca); query `LastZoneResultOfEmployeeOnDate` and `zone_state` from it (5ecc4e0d); the hook reads `details.zone_result` (bb3caa49).
Test: `TestOutOfZoneNeedsANoteAC11AC68`, `TestTodayZoneStateFollowsTheLastPunch`, `TestStaleLocationFlagAC48` (no details), the punch flow hook test. Go tests: RED and GREEN are CI only. The hook test failed before and passes after.
Verification: CI only (user decision 2026-12-23, temporary deviation). Cheap checks run: `go vet`, `gofmt`, `sqlc diff`, `golangci-lint` on the attendance module, web logic and UI tests, `typecheck:heap`, `check:conventions`.
Security: none — checked: no auth, permission, or route change; `/me/today` still reads the token employee; the new query is parameterized and scoped by `employee_id`; the error details hold the zone result for OUT_OF_ZONE only and name no flag (AC70). Fast security check only; `check:security` is CI only.
Review: r1 REVISE (below); r2 pending (the orchestrator runs it).
Review r1 (cli codex gpt-6.2-astra high, `/tmp/codecr/bug134-r1/s00.out`): REVISE, 1 medium, accepted.
- bug134-r1-r1-s0-F1: the query filtered `r.work_date`, so a night shift Clock Out after midnight (AC20: 5 January 06:10, work date 4 January) was missed on the card of 5 January. Decision: "the last punch of the day" is the last Clock In or Clock Out whose `server_at` lies inside the local date (business time zone `s.zone`), as `civil` already defines the card date. The query takes `from_at` and `until_at`; `today.go` builds them. Test: `TestTodayZoneStateOfANightShiftAC20` (CI only). Fix commit: see `git log` (`fix(attendance): ... s0-F1`).
- Cheap checks after r1: `go vet`, `gofmt -l`, `sqlc diff`, `golangci-lint run ./internal/modules/attendance/...`, all exit 0.
Related risks: a WFO day with no geofence shows the last zone result if a punch exists on that date.

QA report: n/a — Bug tier; the finding comes from the QA report of PR #129.

Lessons: none — one-step slips only (the wrong body field was a design gap, fixed in the same task)

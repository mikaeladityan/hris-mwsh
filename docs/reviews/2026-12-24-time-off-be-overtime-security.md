# Security review: time off, track be-overtime (T62)

Branch: `feature/time-off-be-overtime`. Plan: `docs/plans/2026-12-24-time-off.md` (T62). Reviewed diff: `git diff 7c20a275..HEAD` without the merge commits and without the commits that came in from `staging` (frontend and docs of other jobs). Track commits: T54 `da2b9f99`, T55 `767a797f`, T56 `8350a23d`, T57 `9f367fff`, T58 `5337b4af`, T59 `33a25943`, lock namespace fix `5c30dd19`, T88 `3eac7c34`, T60 `afbc59b1`, amendment A7 `69fc4ea6`, `2cb15770`, T61 `ae3f554b`, T60 follow-up `b776eea6`. Check base: `7c20a275` (the platform SHA).
Reviewer: claude:claude-sonnet-5-5 (the worker that built the T61 and A7 part; self-review of the track). The CODE gate is a separate review by another model family.

Scope: apps/api (internal/modules/overtime, internal/platform/attendanceports, internal/parity, the generated store/ files)
Skill: backend-security-review
Findings: no high and no medium finding. 2 low findings: L1 (the optional `note` of `POST /me/orders/{id}/decline` was accepted and not stored) is fixed by amendment A8; L2 (the order detail checks access through the list query with a fixed page of 100 rows; the rows are bounded by one employee and one date, so no cap is missing) is accepted. Details are below.
Remediation: L1 is fixed. Migration 00051 adds `overtime_orders.decline_note`, and the decline service writes it in the transaction that sets `DECLINED` (T56, T61). L2 needs no change.
Re-review: T61 and A7 were reviewed against the code at head `b776eea6`. T54 to T59 and T88 were read again at their authorization, idempotency, transaction, and activity points (not a full line read). The A8 change (the `DeclineOrder` query, `DeclineInput`, the handler) was read again at the same points: the write stays in the transaction of `runTransition`, the own-order check runs before it, and the note reaches SQL only as a bound parameter. `bun run check:security -- --base 7c20a275 --head HEAD` was not run in this session (CI only, user decision 2026-12-23, temporary deviation): CI runs it on the final commit. Go tests and the full gates run in CI probe C6. Code review tobo-r1 fixes batch 2 (slices s19 to s37; commits `c173b5d2`, `f4e63141`, `9141fecd`, `d529681f`, `6a81b475`) touched these security points, read again at their authorization, scope, idempotency, lock, and SQL points: the holiday work decision now reads the company of the employee after the record lock under a share lock on the employee row, so a move between companies during the wait gives 404 (`s21-F1`, S05, D03); the decline request hash now binds the note, so a changed note under one key gives 409 `IDEMPOTENCY_CONFLICT` (`s25-F1`, S11); the notice of an Atasan step goes only to an active account with company access, through the new query `AccountsWithCompanyAccess` (`s26-F2`, S05); the order detail asks the list predicate for the requested id, so it never shows an order that the list hides (`s31-F1`, BR15); the list offset is `bigint` and a page past the end keeps the total (`s32-F1`, `s31-F2`, `s32-F2`); the new batch queries (`InsertHolidayWorkBatch`, `InsertHolidayWorkLinks`, `RosterWorkAmong`, `EmployeeCompanies`) take only bound parameters. The escalation query selects only unstarted orders (`s19-F1`). Open and not changed: the notice templates of Settings (`s26-F3`, BR16: no renderer exists in `platform/`) and the UTC default window of the store fixture (`s37-F2`). No new route, permission key, or contract change. Verification: CI only (user decision 2026-12-23, temporary deviation); the DB tests of this batch run in CI probe C6.
Status: PASS

## Entry points reviewed: 15 routes

Every route chains `Authenticate`, `RequireActive`, the permission slot, the route guards, and `Validate` (`routes.go`). The exact `x-permission: "-"` pairs of N12 for this module are the four `/me/orders` routes:

| Route | Permission slot | Guards |
|---|---|---|
| `GET /me/orders` | none (own rows, N12) | none |
| `GET /me/orders/{id}` | none (own rows, N12) | none |
| `POST /me/orders/{id}/accept` | none (own rows, N12) | `ForbidActAs`, rate, body limit |
| `POST /me/orders/{id}/decline` | none (own rows, N12) | `ForbidActAs`, rate, body limit |
| `GET /orders`, `GET /orders/{id}` | any of `overtime:order:create`, `overtime:order:approve`, `overtime:read` | none |
| `POST /orders/preview`, `POST /orders`, `POST /orders/{id}/cancel` | `overtime:order:create` | `ForbidActAs`, rate, body limit |
| `GET /lookups/employees` | `overtime:order:create` | none |
| `GET /realizations`, `GET /realizations/{id}` | any of `overtime:verify`, `overtime:read` | none |
| `POST /realizations/{id}/verifications` | `overtime:verify` | `ForbidActAs`, rate, body limit |
| `GET /holiday-work` | any of `overtime:holiday-work:validate`, `overtime:read` | none |
| `POST /holiday-work/{id}/decisions` | `overtime:holiday-work:validate` | `ForbidActAs`, rate, body limit |

## Point checks (backend-security-review)

1. **No route without a gate (S01, BSEC001).** `route()` always puts `Authenticate` and `RequireActive` first. Only the four `/me/orders` routes use the empty permission slot, and they are the four pairs of N12. Tests: `TestOvertimeMeRoutes401` and `TestOvertimeBackofficeRoutes401` (one case per pair, no row changes on a mutation). Result: pass.
2. **Own-row scope (S05, AB6).** `ListOwnOrders` filters by `actor.EmployeeID` in SQL. `ReadOwnOrder`, accept, and decline use `ownOrder`, so a foreign order and a missing order give one 404. An account with no employee gets an empty list and 404. The employee comes from the token (`EmployeeOfAccount`), never from the path or body (S10). Tests: `TestOvertimeMeListOwnRows`, `TestOvertimeMeForeignOrder404`. Result: pass.
3. **Company access list (BR15, AB7, ADR 0035).** `ListVisibleOrders`, `ReadOrder`, `ReadRealization`, and `ReadHolidayWork` cut rows by `actor.Scope` and answer 404 out of scope. `ReadOrder` reuses the list rule, so the detail never shows an order the list hides. `CancelOrder` checks `Scope.Allows` before the creator check. Tests: `TestOvertimeCrossScope404_AB7`, `TestOvertimeTreeRead_AC19`, `TestOvertimeSplitAccess_AC28`. Result: pass.
4. **Maker rules and separation of duties (S14, AB8).** Cancel needs the creator account, the effective `overtime:order:create` key (read by the handler from the token), and a session that is not act-as. `can_cancel` uses the same predicate (A2). Holiday work decisions refuse the own record for HR and allow it for Admin (`TestHolidayValidateOwnHR403_AC17`). Result: pass.
5. **SQL (BSEC003, D04, D09).** All SQL sits in `queries.sql` with `sqlc.arg` binds. Search uses `strpos(lower(...), lower(...))`, so `%` and `_` carry no wildcard meaning. The sort column comes from a spec enum. Names and zones come by join or one array read (`WorkZones`, `ListStepViews`, `EmployeeNames`): no query in a loop. Result: pass.
6. **Bounds (D10, S22).** The own list takes `limit + 1` rows and a cursor that the server wrote: a bad cursor gives 422 (`decodeOwnCursor` checks id, start, and rank). The paged lists use `pageWindow` with the spec bounds 1 to 100. The lookup takes `take`. Request bodies are limited to 64 KiB. Result: pass.
7. **Idempotency and races (S11, D12, D14, T07, T08).** `runTransition` locks the order row, reads the command by (account, operation, key), compares the request hash (another body gives 409), checks the version, the status, and the window start, then does a conditional `UPDATE` with a row-count check. The command row and the activity line are written in the same transaction. Tests: `TestOrderRaceAcceptCancel_AB9`, `TestOrderTwoApproversRace_AB9`, `TestOrderCancelStaleVersion409`. Result: pass.
8. **Fraud and integrity (S10, S12, S13).** The server computes the reference, the status, the day type, the minutes, the zone, and the actor. Verification can only lower the minutes, takes a reason, and appends a revision (no update or delete path). The holiday credit and the status change commit together (`TestHolidayCreditFailureKeepsProposed_AC16`, `TestHolidayDoubleCredit_AB5`). Result: pass.
9. **Activity log (S02, L139).** Every mutating service writes the activity line in its transaction. The text holds the order reference only, no user text, so no control character reaches a log. Result: pass.
10. **Window reader port (AB10, A03, A08).** `windowReader` reads `ACTIVE` orders only, filters by employee and date, and exposes `OrderID`, start, and end. No route serves it. A cancel changes the status in its own transaction, so the window is gone after the commit (`TestActiveOrderWindowsRevokedAfterCancel_AC18`). The id it returns now (A7) is an internal key for attendance and adds no new exposure. Result: pass.
11. **Errors and data exposure (E04, H04, S03).** Handlers return mapped contract types and `*httpx.AppError`. The messages carry no database text. Result: pass.
12. **Jobs (J04, J06).** The expiry, realization, and holiday jobs take no secret in the args, run with a unique key, and own their advisory-lock namespace (`5c30dd19` moved the holiday lock to 7_312_006, registry entry written). Result: pass.
13. **Generated files and parity.** The A7 field comes from `sqlc generate` (the `models.go` files). T61 removes exactly its operations from `timeOffPendingOperations` in the same commit (user decision 2026-12-25). Result: pass (CI proves it).

## Findings

### L1 (low): the decline note is accepted and dropped. Status: fixed (amendment A8)

`RequestOvertimeDecline.note` (1 to 500 characters) is part of the frozen contract. Before A8, `overtime_commands` had no note column and the handler validated the note and did not pass it on. The reason of the employee was lost.

- **Risk:** an employee writes a reason, the API answers 200, and the reason is lost. No data leaks, no authorization gap. The severity is low.
- **Fix:** ARC decided to store the note (amendment A8). Migration `00051_overtime_order_decline_note.sql` adds the nullable `overtime_orders.decline_note` with a CHECK (NULL, or `DECLINED` with 1 to 500 characters). The `DeclineOrder` query writes it with the status in one UPDATE, inside the transaction of `runTransition`. The handler passes `note` through `DeclineInput`. A replay of the command key writes nothing and keeps the first note. The note is not in the activity text (L139) and not in the response (the contract is unchanged).
- **Tests (CI):** `TestOrderDeclineStoresNote_A8` (a note is stored, no note stores NULL, a replay keeps the first note) and `TestOvertimeMeDeclineStoresNote_A8` (the same through the route, and an empty note gives 422 with no change).
- **Owner and disposition:** ARC. Closed.

### L2 (low): the detail check reads the list with `PageLimit = 100`

`ReadOrder` runs `ListOrders` for one employee and one work date to prove visibility. The exclusion constraint allows no two live orders of one employee that overlap, so the row count is small. A date with more than 100 non-live orders is not realistic. No change needed.

# Security review: schedule (be)

Branch: `feature/schedule-be`. Plan: `docs/plans/2026-12-22-schedule.md` (tasks T23 and T63). Reviewed range: `e3ad584..HEAD` of the `be` track, without the CSV import rows (T43 to T55 move to `feature/schedule-import`).
Reviewer: claude:sonnet (the worker that built the change; self-review). The CODE gate is a separate review by another model family.

Scope: apps/api/internal/modules/schedule, apps/api/internal/modules/me, apps/api/internal/platform/plannedwork
Skill: backend-security-review

Routes reviewed: 13 roster routes, 5 Siklus routes, the bulk fill, the board read, 3 lookups (employees, pattern-defaults, start-date), 5 pattern routes, 3 version routes, 4 assignment routes, and `GET /me/schedule`. Workers reviewed: 0 (no River job in this track).

## Findings

No must-fix finding. One should-fix finding was fixed during the track. Two nits are accepted.

1. **should-fix, fixed in `401dc31a` (H06)**: the spec did not list 422 for `GET /patterns/{id}`, `GET /cycles/{id}`, and `POST /rosters/{id}/approve`. The request validator answers 422 for a path id that is not a GUID. The parity test `TestEveryPermissionKeyIsEnforced` found it. The spec now lists the status.
2. **nit, `bulkfill.go` (H04)**: a bulk fill answer held `null` for `skipped_cells` and `scope_versions` when the list was empty, which broke the wire type. Fixed in `401dc31a`.
3. **nit, `GET /lookups/start-date` (S01)**: the route has no `RequirePerm`. It answers the own data only (the primary placement of the token account) and a company inside the access list. No parameter selects another employee. A route test (AC156) checks it. Disposition: accepted, the S01 exception of an own-data lookup.

## Checklist coverage

### 1. Authorization (S01, S05)
- Every route chains Authenticate, RequireActive, RequirePerm, Validate in `routes.go`. `TestRosterRoutesChain` checks 401 without a token, 403 with no key, 403 with every other key of the module, and a pass with the own key, for all 19 roster and Siklus routes. The parity test `TestEveryPermissionKeyIsEnforced` checks each `x-permission` of the spec.
- A transition needs its own key: submit `schedule:roster:manage`, return and approve `schedule:roster:approve`, lock, revisions, and corrections `schedule:roster:lock`. No route chains submit, approve, and lock, and no route edits or deletes an entry (AB6, AB22; `TestRosterHasNoEditDeletePublishRoute`).

### 2. SQL (D04, D05, D09)
- All SQL lives in `queries.sql`; sqlc output is committed and `sqlc diff` is clean. No string-built SQL. The new queries (`ListRosters`, `RosterRevisionOfChain`, `OwnPrimaryLocation`) take typed arguments.
- No query in a loop: the board reads the pattern info of every employee in one batch.

### 3. Input (H02, H03, S06)
- The request validator checks every body and query against the spec. The entries save holds at most 4000 entries, a Siklus at most 12000 cells, and the default body limit is 1 MiB.
- A date query that does not parse answers 400; a `revision` that is not an integer answers 400; an unknown revision answers 404.

### 4. Data exposure (H04, E04, S03)
- Employee fields on the board are id, number, name, Divisi, pattern type, and arrangement rule. The candidates route needs `schedule:roster:manage`. A raw database error never reaches the client (E04).
- The start-date lookup answers the own location only.

### 5. Configuration (S04, S07, S08)
- No new environment variable, no secret, no new dependency. `bun install --frozen-lockfile` only installed the locked tools that run the generators.

### 6. Jobs and integrations (J04, J06, C04)
- No job and no outbound call in this track.

### 7. Organization scope (S09)
- Company access list: a roster, a board, a candidates list, a Siklus, and a lookup of a company outside the list answer 404 and are absent from lists (AC30, AB4; `TestRosterCompanyScope`).
- Own location (BR24): a holder of only `schedule:roster:manage` reads and writes the location of the own placement. Another location answers 404 for read, board, save, submit (AC43, AB5; `TestStoreHeadOwnLocationOnly`). An account with no employee gets an empty list and 404 (AC44).
- The revision read (`?revision=`) first authorizes the chain through `GetRoster`, then reads another revision of the same location and period only.

### 8. Fraud and integrity (S10 to S19, D12 to D14)
- Idempotency: roster create, entries save, bulk fill (not a dry run), revision, correction, and Siklus create take `idempotency_key`; a replay writes nothing (AC64). A transition needs no key: a repeat answers 409 `INVALID_STATE` through one atomic `UPDATE ... WHERE status = old` (AC23, AB3).
- Races: lock order is idempotency, company, chains ascending, employees ascending, then the port and the writes. Held-lock tests cover the company, chain, and employee locks. The scoped save compares a SHA-256 version per employee row (BR60, `STALE_SCOPE`).
- Activity log: every mutating service writes a row in its transaction (`activity.LogTx`). `TestRosterTransitionsOverHTTP` checks one row for each transition.
- Tampered input: the client sends no finding, no shift id, no status; a tampered `work_mode` or a code with a mode answers 422 (AB1, AB18).

### 9. Identity, outbound calls, cost, surface (S20 to S26)
- No credential, no outbound request, no served file. The largest request is bounded by the limits above; the bulk fill is bounded by the Settings limit of periods (`RANGE_TOO_LONG`).

## Coverage (owasp.md)

- Idempotency: checked, see 8.
- Race conditions: checked, see 8.
- N+1: not found.
- OWASP Top 10:2025: A01 (access control) checked by the route tests above; A03 (supply chain) n/a, no dependency added; the rest not found.
- OWASP API Top 10:2023: API1 (object level) and API5 (function level) checked by the scope and key tests; API4 (resource use) checked by the limits above; the rest not found.

## Checked, no issue
- Authorization, scope, and IDOR: every roster, Siklus, and lookup route.
- SQL and N+1: new queries, board batch.
- Integrity: idempotency, locks, atomic transitions, activity rows.

## Not run
- `bun run check:security`, `vulncheck`, `check:audit`, and the web gates: CI is the evidence (user decision 2026-12-23, temporary deviation). The Go test suites and `check-parity --strict` ran locally and are green.
- CSV import rows (T44 to T49): not built here; they move to `feature/schedule-import` (ARC decision). They need their own review.

Findings: none must-fix, 1 should-fix fixed, 2 nits.

Remediation: done for the should-fix finding.

Re-review: the O7 integration (2026-12-23) ran the full `go test -race -count=1` suite, `apps/api gate`, `check-parity --strict`, and `check:security` (0 findings) on the merged branch; all green.

Status: PASS

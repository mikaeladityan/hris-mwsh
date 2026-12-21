# Plan: division name unique

Date: 2026-12-21 · Branch: `bugfix/division-name-unique` (flow §2.0; escalated from Bug: a goose migration) · Tier: Standard
Modules: [rbac](../modules/rbac/README.md)

## Change brief

The 2026-12-21 backend audit found that BR8 (a Division name is unique among its siblings, case-insensitive,
hidden Divisions count) has only a service check. Rule D13 requires a database constraint as well. This change
adds goose migration `00002` with the unique expression index `divisions_sibling_name_key` on
`(COALESCE(parent_id, ''), lower(name))`. The migration first refuses a database that already holds duplicates
and names them (Q1). Create and update then map a unique violation by constraint name: the new index gives the
BR8 409, the slug index keeps the slug 409. Today update answers 500 for any unique violation.

Module docs delta: `docs/modules/rbac/README.md` → Problem and impact, Codebase findings (2026-12-21 rows), BR8,
AC8–AC11, AB2, SOP decisions D11, D13, D14, Coverage, Clarifications, Ready. Codebase findings: the README rows
dated 2026-12-21. Non-goals: no change to the rule, the slug rule, the OpenAPI spec (`POST /divisions` and
`PATCH /divisions/{id}` already list 409), or the screens.

## Per position

Hand-off order: SA → ARC → BE → ARC (records) → QA (`docs/team.md` → Hand-offs). FE is `n/a`.

| Position | Holder | Tasks | Done when | Hand-off to |
|---|---|---|---|---|
| SA | Mikael Aditya N | T1–T3 | Ready stop passed (2026-12-21); SA self-review copied as `self-review SA` | ARC (Mikael Aditya N) |
| ARC | Mikael Aditya N | T4–T6, T10–T11 | Start bundle approved, `self-review ARC` row, migration commit; records: README `implemented`, PRD row | BE (Mikael Aditya N); after T10: QA (Mikael Aditya N) |
| BE | Mikael Aditya N | T7–T9 | `be` tasks in the ledger, affected tests and API type check green, security evidence file | ARC (Mikael Aditya N) for records |
| QA | Mikael Aditya N | T12–T13 | CODE branch review `APPROVED`; `QA report: n/a` reason checked | User (end stop) |

The full gate (`backend-verify`) runs once on the final commit in `branch-finish` §2. It is not a task.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | docs | SA | discovery | `docs/modules/rbac/README.md` (BR8, AC8–AC11, AB2, Coverage, Clarifications, Ready) | `feature-discovery`, `module-documentation` | – | Ready stop recorded (commit 172877d) | – |
| T2 | docs | SA | self-review | – | `feature-discovery` | – | Ledger row `self-review SA`: BR8 has AC8–AC11; AC8 and AC9 are negative cases; AC11 is the boundary case | T1 |
| T3 | docs | SA | hand-off | – | none (hand-off) | – | Hand-off: commit 172877d, next ARC (Mikael Aditya N) | T2 |
| T4 | contract | ARC | migration | `apps/api/migrations/00002_divisions_sibling_name_unique.sql` | `backend-database` | D01, D11, D13 | See N1. Two phases (`orchestrator` O4): the worker writes the goose file by hand (Up: duplicate check that raises an error naming the duplicates, then the index; Down: drop the index) and stops; the orchestrator reviews the SQL and runs probes P1–P3 of N1; then the worker runs `env DATABASE_URL=<hris_divname url> bun run --cwd apps/api migrate`, the same with `migrate status`, `bun run --cwd apps/api test:setup`, `bun run --cwd apps/api typecheck`, and commits | T5 |
| T5 | contract | ARC | self-review | – | `feature-plan` | – | Ledger row `self-review ARC` before the start bundle: plan checklist; every AC maps to a test in N2 | T3 |
| T6 | contract | ARC | hand-off | – | none (hand-off) | – | Hand-off: migration commit SHA, next BE (Mikael Aditya N) | T4, T5 |
| T7 | be | BE | service | `apps/api/internal/modules/rbac/service_division.go`, `apps/api/internal/modules/rbac/service.go`, `apps/api/internal/modules/rbac/division_name_test.go` | `backend-endpoint`, `backend-database`, `backend-testing` | D03, D13, D14, T07 | The new tests of N2 fail first, then pass: `go test -race -count=1 -run 'SiblingName' ./internal/modules/rbac/` from `apps/api`; then `go test -race -count=1 ./internal/modules/rbac/...` and `bun run --cwd apps/api typecheck` | T6 |
| T8 | be | BE | self-review | – | `backend-security-review` | – | Affected tests and `bun run --cwd apps/api typecheck` green; security evidence file `docs/reviews/2026-12-21-division-name-unique-security.md`; ledger row `self-review BE` | T7 |
| T9 | be | BE | hand-off | – | none (hand-off) | – | Commits on `bugfix/division-name-unique` (one track, no track PR); next ARC (Mikael Aditya N) for records | T8 |
| T10 | docs | ARC | docs | `docs/modules/rbac/README.md`, `docs/prd/README.md` | `module-documentation` | – | BR8, AB2, and the D11, D13, D14 rows say `implemented`; PRD row `implemented`, `Next: -`; committed before the CODE branch review | T9 |
| T11 | docs | ARC | hand-off | – | none (hand-off) | – | Hand-off: records commit, next QA (Mikael Aditya N) | T10 |
| T12 | qa | QA | self-review | – | none (QA checklist: docs/qa/README.md) | – | Ledger row `self-review QA`: the `QA report: n/a` reason holds (no new endpoint, screen, or form; AC8–AC11 are automated tests) | T11 |
| T13 | qa | QA | hand-off | – | none (hand-off) | – | CODE branch review `APPROVED`; `branch-finish`; end stop to the user, no QA sign-off | T12 |

Notes:
- N1 — migration probes, run by the orchestrator after phase A (`psql` is not on the worker allow list):
  - P1: `createdb hris_divname_dup`; from `apps/api`, run `go tool goose -dir migrations postgres "<hris_divname_dup url>" up-to 1`
    (the goose CLI is a module tool, `apps/api/go.mod:8`; `cmd/migrate` has no `up-to`). Insert two root Divisions
    "Keuangan" and "keuangan". Run `env DATABASE_URL=<hris_divname_dup url> go run ./cmd/migrate`: it exits non-zero and the
    error names both rows. Then check that `divisions_sibling_name_key` does not exist and that `goose_db_version` has no
    version 2 (goose runs each file in one transaction). Then `dropdb hris_divname_dup`.
  - P2: on `hris_divname`: `migrate`, `migrate down` (index gone), `migrate` (index back); `migrate status` shows `00002` applied.
  - P3: `psql -d hris_divname -c '\d divisions'` shows the index with `COALESCE(parent_id, ''::text)` and `lower(name)`.
- N2 — tests of T7 in `division_name_test.go`, on the `dbtest` clone (the index comes from the template after `test:setup`):
  - AC9: a raw `INSERT` of a second root Division with the name in other letter case fails with SQLSTATE 23505 and
    constraint `divisions_sibling_name_key`; a hidden sibling (`deleted_at` set) also blocks.
  - AC10 (create): a test transaction inserts sibling "X" without the advisory lock and does not commit. Under READ
    COMMITTED the uncommitted row is invisible to `DivisionSiblingNameTaken`, so the service check passes and the
    API `INSERT` waits on the unique index for the test transaction. The test waits until `pg_stat_activity` shows a
    backend with `wait_event_type = 'Lock'` whose query starts `INSERT INTO divisions`, then commits. The API answers
    409 "Nama divisi sudah digunakan di induk yang sama". The same mechanism reproduced `bugfix/address-default-race`
    deterministically (`apps/api/internal/modules/me/address_race_test.go` on that branch).
  - AC10 (update): the same with `PATCH /divisions/{id}` renaming a sibling to "x"; the test waits on a query that starts
    `UPDATE divisions`: 409 with the BR8 message, not 500.
  - Slug kept: a create whose slug collides keeps "Slug divisi sudah digunakan" (existing tests stay green).
  - AC8 and AC11 stay covered by `TestDivisionCreateHiddenParentAndSiblingClash`, `TestDivisionUpdateSiblingNameClash`,
    and `TestDivisionSameNameUnderAnotherParentGetsSuffix` (`apps/api/internal/modules/rbac/division_test.go:100`, `:294`, `:114`).
- N3 — the constraint names come from `*pgconn.PgError.ConstraintName`. Current code: `service_division.go:203` maps every
  23505 to the slug message; `:286-288` wraps a 23505 as 500. T7 changes both.

## Ownership

| Track | Owner | Worktree / branch | May write | Must not write |
|---|---|---|---|---|
| contract | claude:sonnet (Orca worker) | `fix-divname` / `bugfix/division-name-unique` | `apps/api/migrations/00002_divisions_sibling_name_unique.sql` | `apps/web/`, `apps/api/internal/`, `packages/` |
| be | claude:sonnet (Orca worker) | `fix-divname` / `bugfix/division-name-unique` | `apps/api/internal/modules/rbac/` (no `store/`, no `queries.sql`), `docs/reviews/2026-12-21-division-name-unique-security.md` | `apps/web/`, `packages/`, `apps/api/migrations/` after T4 |
| docs | orchestrator (this session) | `bugfix/division-name-unique`, after T9 | `docs/modules/rbac/`, `docs/prd/README.md`, the plan's ledger | `apps/`, `packages/` |
| qa | orchestrator (this session) | `bugfix/division-name-unique`, after T10 | the plan's ledger, its review records in `docs/reviews/` | `apps/`, `packages/`, `docs/modules/` |

## Execution Context

- Execution mode: 1 (user, 2026-12-21, start bundle: design delta and plan approved)
- Transport: orca
- Orchestrator: claude:opus (this session)
- Doc author: claude:opus (this session)
- Doc reviewer: codex:gpt-6-luna medium
- Main executor (contract, or the only track; solo: may also run `be`): claude:sonnet (Orca worker), chosen by the user 2026-12-21
- Parallel executors (one per other track; team mode: `be` apart from the `ARC` contract executor): `be = main executor; fe = none`
- Per-position fields (team mode only): n/a (solo)
- Code reviewer: codex:gpt-6-luna medium
- Review cap: 2 (user, 2026-12-21)
- Finish: push + draft PR + CI check (user, 2026-12-21)
- GitHub tracking: no (user, 2026-12-21)
- Team mode: solo
- Positions: SA=Mikael Aditya N; ARC=Mikael Aditya N; BE=Mikael Aditya N; FE=n/a; QA=Mikael Aditya N
- QA report: n/a — no new endpoint, screen, or form; the change adds a constraint and maps its 409; AC8–AC11 are automated tests
- Contract SHA: n/a (no OpenAPI change; the migration commit is the T4 hand-off SHA)
- Fork SHA (track worktrees start here): the approval commit (one worktree, `fix-divname`)
- Base commit: 6845a55 (origin/staging)
- Environment per track: development database `hris_divname`; test template `hris_divname_test`; Redis port 6382 with base `REDIS_DB` 1 (test), development `REDIS_DB` 14 on port 6379; no BFF session index; no API or Vite port

## Ledger

Format and writer: `docs/ai-development-flow.md` §7.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| self-review SA | – | claude:opus | 172877d | BR/AC check of T2 | 0 | BR8 → AC8–AC11; AC8 and AC9 negative; AC11 boundary; AB2 → AC9, AC10 |
| probe | – | claude:opus | 6845a55 | unique index on `hris_divname_test` by hand, `bun run --cwd apps/api test`, index dropped after | 0 | 27 packages ok; no fixture holds duplicate sibling names (`/tmp/hris-audit/divname-probe.out`) |
| data | – | claude:opus | 6845a55 | duplicate sibling query on `hris_dev`, `hris_divname` | 0 | 0 duplicate groups each |
| self-review ARC | – | claude:opus | 172877d | plan checklist and `references/plan-checks.md` greps | 0 | every task has Owner, REQUIRED SKILL, Rules, Verification; AC8–AC11 map to N2 tests; no constraint-name list assertion (`rg divisions_slug_key` in apps/api tests, scripts, packages: no hit, L148); one track, no shared file; QA n/a reason recorded |
| review DESIGN+PLAN r1 | – | codex:gpt-6-luna medium | 7abfeaa | `codex exec -s read-only` (`/tmp/hris-audit/divname-dp-r1.txt`) | 0 | REVISE: F1 medium accepted (P1 uses `go tool goose up-to 1`; no lesson, a one-step slip), F2 medium rejected (READ COMMITTED evidence), F3 low no change; record `docs/reviews/2026-12-21-division-name-unique-design-plan-r1.md` |
| review DESIGN+PLAN r2 | – | codex:gpt-6-luna medium | 66c1843 | delta review (`/tmp/hris-audit/divname-dp-r2.txt`) | 0 | APPROVED; record `docs/reviews/2026-12-21-division-name-unique-design-plan-r2.md` |
| launch phase A | T4 | claude:sonnet (Orca `ctx_33afdce1a3b1`, run `run_1418f4797da8`) | 6df5f24 | `orca orchestration worker-start --spec-file /tmp/hris-audit/spec-divname-a.md` | 0 | goose file written, stop before migrate; the worker ended without `worker_done`; output checked by hand |
| probe P1 | T4 | claude:opus | 6df5f24 | `go tool goose -dir migrations postgres "$DATABASE_URL" up-to 1` | 1 | `FATAL: unrecognized configuration parameter "schema"`; L580 |
| probe P1 retry | T4 | claude:opus | 6df5f24 | the same with `"${DATABASE_URL%%\?*}"`; two root Divisions "Keuangan", "keuangan"; `go run ./cmd/migrate` | 1 (expected) | error names both rows; no `divisions_sibling_name_key`; no version 2 in `goose_db_version`; `hris_divname_dup` dropped |
| probe P2 | T4 | claude:opus | 6df5f24 | on `hris_divname`: `migrate`, `migrate down`, `migrate`, `migrate status` | 0 | index 1 → 0 → 1; `00001` and `00002` applied |
| probe P3 | T4 | claude:opus | 6df5f24 | `psql -d hris_divname -c '\d divisions'` | 0 | indexdef `(COALESCE(parent_id, ''::text), lower((name)::text))` |
| T4 phase B | T4 | claude:sonnet (send `/tmp/hris-audit/divname-b.txt`) | 6df5f24 → ff94687 | `migrate`, `migrate status`, `test:setup`, `typecheck` | 0 | migration commit; T6 hand-off SHA ff94687 |
| T7 | T7 | claude:sonnet | ff94687 → 7bb273d | `go test -race -count=1 -run 'SiblingName' ./internal/modules/rbac/` RED then GREEN; rbac package; `typecheck` | 0 | RED: update clash 500, slug message on create; GREEN: 5 new tests pass; orchestrator rerun at 3f0b664: SiblingName tests, rbac package, `go build ./...` exit 0 |
| self-review BE | T8 | claude:sonnet | 7bb273d → 3f0b664 | `backend-security-review` | 0 | `docs/reviews/2026-12-21-division-name-unique-security.md`: 0 findings, Status PASS |
| hand-off BE | T9 | claude:sonnet | 3f0b664 | – | 0 | next ARC (Mikael Aditya N) for records |
| T10 records | T10 | claude:opus | da86b41 | edit `docs/modules/rbac/README.md`, `docs/prd/README.md` | 0 | BR8, AB2, D13 say `implemented` (D11 and D14 have no status cell); PRD row `rbac` `implemented`, `Next: -` |
| hand-off ARC | T11 | claude:opus | records commit | – | 0 | next QA (Mikael Aditya N) |
| security scan | – | claude:opus | e782812 | `bun run check:security -- --base 6845a55 --head HEAD` | 0 | `security-quality: PASS (12 changed files, 1 security scope(s))`; the evidence file `Re-review:` line (0 findings) still holds |
| review CODE r1 | – | codex:gpt-6-luna medium | e782812 | `codex exec -s read-only` (`/tmp/hris-audit/divname-code-r1.txt`) | 0 | APPROVED, no finding; `docs/reviews/2026-12-22-division-name-unique-code-branch-r1.md` |
| self-review QA | T12 | claude:opus | e782812 | `docs/qa/README.md` checklist | 0 | `QA report: n/a` holds: no endpoint, screen, or form change; AC8–AC11 are automated tests (`division_name_test.go`, `division_test.go`) |
| close-out | T13 | claude:opus | e782812 | `lessons.ts check` | 0 | Lessons: L580. Fold due: 19 active lessons |
| merge staging | – | claude:sonnet (Orca `ctx_89d1b7a21884`, spec `/tmp/hris-audit/spec-divname-merge.md`) | 2fb91ac → c305cfd | `git merge --no-ff origin/staging`; resolve `rbac/service.go`, `rbac/service_division.go`; `gofmt -l .`, `go vet ./...`, `go test -race -count=1 ./internal/modules/rbac/...`, `bun run typecheck` | 0 | PR #6 (9daa15c) removed `pgCode`; the resolution uses `db.ErrorCode` and keeps `pgConstraint` local (one use); `grep -rn pgCode apps/api/internal/` prints nothing; no lesson: an expected conflict, reported before the merge of PR #6 |
| verify (orchestrator) | – | claude:opus | c305cfd | `check-commit-msg`, `check:plan-gate`, `check:golden`, `check:positions`, `check:bun`, `apps/api gate`, `apps/api test`, `vulncheck`, `check-parity --strict`, `check:security`, `lessons.ts check` | 0 | every command exit 0; `security-quality: PASS (13 changed files, 1 security scope(s))` on base 9daa15c |
| review CODE r2 | – | codex:gpt-6-luna medium | c305cfd | delta review (`/tmp/hris-audit/divname-code-r2.txt`) | 0 | APPROVED, no finding; `docs/reviews/2026-12-22-division-name-unique-code-branch-r2.md` |

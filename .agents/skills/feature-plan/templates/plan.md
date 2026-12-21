# Plan: <topic>

Date: YYYY-MM-DD · Branch: `<prefix>/<name>` (flow §2.0) · Tier: Standard | Full
Modules: [<module>](../modules/<module>/README.md)

## Change brief

<5–10 lines: what changes, why, links to module doc sections, non-goals.
Standard tier: link the module docs delta (`feature-design`) and add the codebase findings.>

## Per position

Hand-off order: SA → ARC → BE / FE → ARC (records) → QA (`docs/team.md` → Hand-offs). A position
this change does not need is `n/a`, and its task group is left out.

| Position | Holder | Tasks | Done when | Hand-off to |
|---|---|---|---|---|
| SA | <holder> | T1–T3 | Ready stop passed; SA hand-off note with the self-review (ARC copies it as the `self-review SA` row) | ARC (<holder>) |
| ARC | <holder> | T4–T6, T14–T15 | Start bundle approved, `self-review ARC` row, hand-off SHA (contract commit with `packages/contract gate` green, or the approved plan commit). Records: module docs `implemented`, PRD row, OpenAPI check | BE (<holder>), FE (<holder>); after T14: QA (<holder>) |
| BE | <holder> | T7–T10 | `be` tasks in the ledger, affected tests and API type check green, security checklist self-review, track PR merged into `<branch>` | ARC (<holder>) for records |
| FE | <holder> | T11–T13 | `fe` tasks in the ledger, affected tests and web type check green, security checklist self-review, track PR merged into `<branch>` | ARC (<holder>) for records |
| QA | <holder> | T16–T19 | CODE branch review `APPROVED`, QA report PASS, no open high or medium finding, sign-off | User (end stop) |

The full gate (`backend-verify`, `frontend-verify`) runs once on the final commit in
`branch-finish` §2, in the QA holder's session (flow §1 principle 8). It is not a task.

## Tasks

One table. Rows are grouped by position in hand-off order. Each group ends with its
`self-review` row (ARC: once, T5) and its `hand-off` row. A hand-off row names the commit or PR,
the next position and its holder, and the stop (`docs/team.md` → Position boundary).
`self-review` and `hand-off` rows are administrative: the holder's session runs them, never a
worker. A `hand-off` row writes `none (hand-off)` as its REQUIRED SKILL (`feature-plan` → Task rules).

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | docs | SA | discovery | `docs/modules/<module>/README.md` (BR, AC, abuse cases), `docs/modules/<module>/ui.md` (Screen flow, Elements; with screens) | `feature-discovery`, `module-documentation` | – | Ready stop recorded (done before this plan) | – |
| T2 | docs | SA | self-review | – | `feature-discovery` | – | Ledger row `self-review SA`, copied by ARC from the SA hand-off note: every BR has an AC, every AC has a negative or boundary case, every screen element names its source | T1 |
| T3 | docs | SA | hand-off | – | none (hand-off) | – | Hand-off note: commit `<sha>`, self-review, next ARC (<holder>). SA stops | T2 |
| T4 | contract | ARC | migration, contract | `apps/api/migrations/<NNNNN>_<name>.sql`, `packages/contract/openapi/paths/<module>.yaml`, `packages/contract/openapi/components/<module>.yaml`, `packages/contract/permissions.yaml`, the regenerated files (ADR 0032), `packages/shared/src/<module>/<scope>/<scope>.schema.ts`, `<scope>.schema.test.ts` | `backend-database`, `backend-module`, `backend-auth` | D01, D11, H01, S01, H07 | One contract-lock commit (L111). Two phases (`orchestrator` O4): goose file written by hand → SQL reviewed by the main session (no unintended `DROP`). Then from the repo root: `env DATABASE_URL=<track dev db> bun run --cwd apps/api migrate`; same with `migrate status`; `bun run --cwd apps/api test:setup`; `bun run --cwd packages/contract gate`; `bun test packages/shared/src/<module>` (fails first); `bun run --cwd packages/shared gate`; `bun run check:parity`; `bun run --cwd apps/api typecheck`; `bun run --cwd apps/web typecheck` (flow §6.2 step 4, L247) | T5 |
| T5 | contract | ARC | self-review | – | `feature-plan` | – | Ledger row `self-review ARC` before the start bundle: plan checklist, every endpoint has a consumer. Runs before T4; T4's own Verification checks the contract | T3 |
| T6 | contract | ARC | hand-off | – | none (hand-off) | – | Hand-off message: contract SHA, next BE (<holder>) and FE (<holder>). ARC stops until the T10 and T13 hand-offs | T4, T5 |
| T7 | be | BE | service | `apps/api/internal/modules/<module>/queries.sql`, `apps/api/internal/modules/<module>/store/`, `apps/api/internal/modules/<module>/service*.go`, `apps/api/internal/modules/<module>/service*_test.go`, `apps/api/sqlc.yaml` | `backend-module`, `backend-database`, `backend-testing` | A04, A05, D03 | `go test -race -count=1 ./internal/modules/<module>/...` from `apps/api` (fails first); `bun run --cwd apps/api sqlc:diff` | T6 |
| T8 | be | BE | endpoint | `apps/api/internal/modules/<module>/{routes,handler}*.go`, `apps/api/internal/modules/<module>/handler*_test.go`, `apps/api/internal/app/app.go` | `backend-endpoint`, `backend-auth`, `backend-testing` | A01, S01, S02 | `go test -race -count=1 ./internal/modules/<module>/...` from `apps/api` (401/403 fail first); `bun run --cwd apps/web typecheck` | T7 |
| T9 | be | BE | self-review | – | `backend-security-review` | – | Affected tests and `bun run --cwd apps/api typecheck` green; security evidence file; ledger row `self-review BE` with the security checklist. No full gate here | T8 |
| T10 | be | BE | hand-off | – | none (hand-off) | – | Track PR `<branch>-be` → `<branch>`, peer CODE review by FE with the agent reviewer; merged; next ARC (<holder>) for records. BE stops | T9 |
| T11 | fe | FE | api-client | `apps/web/src/features/<module>/<module>.{service,queries,functions}.ts`, `use.<scope>.ts`, `apps/web/src/test/<module>/` | `frontend-api-client`, `frontend-testing` | FA02, FT02 | `bun run --cwd apps/web test:logic src/test/<module>` (fails first) | T6 |
| T12 | fe | FE | self-review | – | `frontend-security-review` | – | Affected tests and `bun run --cwd apps/web typecheck` green; security evidence file; ledger row `self-review FE` with the security checklist. No full gate here | T11 |
| T13 | fe | FE | hand-off | – | none (hand-off) | – | Track PR `<branch>-fe` → `<branch>`, peer CODE review by BE with the agent reviewer; merged; next ARC (<holder>) for records. FE stops | T12 |
| T14 | docs | ARC | docs | `docs/modules/<module>/`, `docs/prd/README.md` (`module-documentation` → Project records) | `module-documentation` | – | links resolve; status `implemented`; `bun run --cwd packages/contract gate`; committed before the CODE branch review | T10, T13 |
| T15 | docs | ARC | hand-off | – | none (hand-off) | – | Hand-off message: records commit, next QA (<holder>). ARC stops | T14 |
| T16 | qa | QA | black box | `docs/qa/<YYYY-MM-DD>-<topic>.md` → Black box | `frontend-testing`, `backend-testing` | – | Per `docs/qa/README.md` → Black box testing: one BB case per AC, with negative, boundary, and permission cases; every row PASS | T15 |
| T17 | qa | QA | white box | `docs/qa/<YYYY-MM-DD>-<topic>.md` → White box, Security review | `backend-security-review`, `frontend-security-review`, `backend-code-review`, `frontend-code-review` | – | Per `docs/qa/README.md` → White box testing: one WB row per BR with `path:line` and its test; security evidence files PASS; CODE branch review `APPROVED` | T15 |
| T18 | qa | QA | self-review | – | none (QA checklist: docs/qa/README.md) | – | Ledger row `self-review QA` (`docs/qa/README.md` → Findings and result): every AC has a BB case, every BR has a WB row, every finding has a status; QA final review round `APPROVED` (`.agents/prompt-review.md` → Team mode) | T16, T17 |
| T19 | qa | QA | hand-off | `docs/qa/<YYYY-MM-DD>-<topic>.md` → Sign-off | none (hand-off) | – | QA sign-off, then `branch-finish` (its gate now sees every self-review row and the sign-off), end stop to the user. QA stops | T18 |

T4 is the contract lock: one task and one commit for the goose migration, the OpenAPI files, the
permission catalog, the regenerated files, and the form schemas (L111, ADR 0032). When the change needs no
table change, drop the migration file and commands from T4 and record the inspected tables in the change brief (flow §6.2 step 1).

Notes (only decisions a skill template cannot show):
- N1: <decision>

## Ownership

| Track | Owner | Worktree / branch | May write | Must not write |
|---|---|---|---|---|
| contract | <agent:model; team mode: the `ARC` holder> | `<branch>` | `apps/api/migrations/`, `packages/contract/openapi/`, `packages/contract/permissions.yaml`, the regenerated files (ADR 0032), `packages/shared/src/<module>/` (no route, flow §6.2). Team mode: `ARC` keeps these after the lock | `apps/web/`, `apps/api/internal/modules/` |
| be | <owner; team mode: the `BE` holder> | `<branch>-be` | `apps/api/internal/modules/<module>/`, `apps/api/sqlc.yaml`; backend wiring (§6.3): `apps/api/internal/app/app.go` | `apps/web/`, `packages/` |
| fe | <owner; team mode: the `FE` holder> | `<branch>-fe` | `apps/web/src/features/<module>/`, `apps/web/src/app/(application)/<module>/`, `apps/web/src/test/<module>/`; frontend wiring (§6.3): `apps/web/src/routeTree.gen.ts`, `apps/web/src/features/rbac/permission/permission-scopes.ts` (only when the plan adds a permission key; `frontend-auth` Checklist A) | `apps/api/`, `packages/` |
| docs | plan owner (`ARC`; inline session or orchestrator) | `<branch>`, after the tracks merge | `docs/modules/<module>/`, `docs/prd/README.md`, the plan's ledger | `apps/api/internal/`, `apps/web/src/`, `packages/` |
| qa | <`QA` holder> | `<branch>`, after the records commit | `docs/qa/<YYYY-MM-DD>-<topic>.md`, its review records in `docs/reviews/`, the plan's ledger | `apps/`, `packages/`, `docs/modules/` |

## Execution Context

- Execution mode: `PENDING`
- Transport: `PENDING` (`inline` | `cli` | `orca`)
- Orchestrator: `PENDING`
- Doc author: `PENDING`
- Doc reviewer: `PENDING`
- Main executor (contract, or the only track; solo: may also run `be`): `PENDING`
- Parallel executors (one per other track; team mode: `be` apart from the `ARC` contract executor): `be = PENDING; fe = PENDING` (`none` only for a track the plan does not have)
- Per-position fields (team mode only; each holder fills its own at its phase start, `docs/team.md` → Position boundary → Roster per position): `SA executor = PENDING; Contract executor = PENDING; be run shape = PENDING; fe run shape = PENDING; Code reviewer (branch) = PENDING; QA final reviewer = PENDING`
- Code reviewer: `PENDING`
- Review cap: `PENDING`
- Finish: `PENDING`
- GitHub tracking: `PENDING` (`yes` | `no`; `github-tracking`)
- Team mode: `PENDING` (`solo` | `team`, from `docs/team.md`)
- Positions: `SA=PENDING; ARC=PENDING; BE=PENDING; FE=PENDING; QA=PENDING` (holder or `n/a`; solo: the one developer in every position)
- QA report: `PENDING` (`docs/qa/<YYYY-MM-DD>-<topic>.md` | `n/a — <reason>`)
- Contract SHA: `PENDING` (or `n/a` without a contract lock)
- Fork SHA (track worktrees start here): `PENDING`
- Base commit: `PENDING`
- Environment per track (development database, test template database, base `REDIS_DB` index, BFF session Redis index, API port, Vite port): `PENDING`

## GitHub

Only when `GitHub tracking: yes`. Filled by `github-tracking` after the approval.

- Milestone: `PENDING`
- Issues: `PENDING`
- Branch cleanup: `PENDING` (repo setting in `POLICY.md`; `github-tracking` → Branch cleanup). A `keep` choice is a ledger `cleanup` row, never an edit here

## Ledger

Format and writer: `docs/ai-development-flow.md` §7. Each position adds its own self-review row
before its hand-off: Stage `self-review <code>` (for example `self-review ARC`), Task `–`, and
the checklist it ran as Evidence (`docs/team.md` → Review rules). The first row is
`self-review SA`, copied by `ARC` from the SA hand-off note when it writes the plan. When two track branches carry ledger rows, give each track its own ledger table (L479).

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|

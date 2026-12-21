# Backend in Go and a BFF web app — plan

Date: 2026-12-21 · Branch: `refactor/be-golang-bff` (flow §2.0) · Tier: Full · Job: refactor (platform change)
Modules: platform (no module folder); design in ADR [0031](../architecture/0031-go-api.md),
[0032](../architecture/0032-openapi-contract.md), [0033](../architecture/0033-bff-session.md),
[0034](../architecture/0034-river-jobs.md)

## Change brief

- **What.** `apps/api` becomes a Go API on the `net/http` router with `pgx`, `sqlc`, `goose`, and River
  (ADR 0031, ADR 0034). `apps/web` becomes a BFF: server functions call the API, and the browser holds
  only a `__Host-` session cookie with a Redis session (ADR 0033). A new `packages/contract` holds the
  spec-first `openapi.yaml` and the permission catalog (ADR 0032).
- **Why.** The user wants Go (performance, one binary, team skill, type safety) and a BFF (Discovery →
  Problem and impact). HRIS has no production data, so the cut-over is full on this branch (Q7).
- **Requirements.** BR1–BR16, AC1–AC19, X1–X6 in `## Discovery` below.
- **Schema.** No change in tables. The inspected models are the 12 models of
  `apps/api/prisma/schema.prisma` and the migration `20261221000000_hris_init`; the Go initial
  migration recreates them (ASSUMPTION A3, flow §6.2 step 1).
- **Non-goals.** No new HRIS feature, no visible UI change, no benchmark gate, no organization boundary.

## Per position

Hand-off order: SA → ARC → BE / FE → ARC (records) → QA (`docs/team.md` → Hand-offs). Solo mode: one
holder, Mikael, holds every position.

| Position | Holder | Tasks | Done when | Hand-off to |
|---|---|---|---|---|
| SA | Mikael | T1–T3 | Ready stop passed (2026-12-21); SA hand-off note in `## Discovery` → Ready | ARC (Mikael) |
| ARC | Mikael | T4–T6, T24–T27 | Start bundle approved, `self-review ARC` row, contract SHA with `packages/contract` gate green. Records: skills, agent docs, ADR statuses, PRD row | BE, FE (Mikael); after T27: QA (Mikael) |
| BE | Mikael | T7–T16, T32, T23 | `be` tasks in the ledger, Go tests and gates green, security self-review, track merged into the branch | ARC (Mikael) for records |
| FE | Mikael | T17–T22 | `fe` tasks in the ledger, web tests and type check green, security self-review, track merged into the branch | ARC (Mikael) for records |
| QA | Mikael | T28–T31 | CODE branch review `APPROVED`, QA report PASS, no open high or medium finding, sign-off | User (end stop) |

The full gate (`backend-verify`, `frontend-verify`) runs once on the final commit in `branch-finish` §2.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | docs | SA | discovery | `docs/plans/2026-12-21-be-golang-bff.md` → `## Discovery` | `feature-discovery` | – | Ready stop recorded (`ffc6e17`) | – |
| T2 | docs | SA | self-review | – | `feature-discovery` | – | Ledger row `self-review SA`, copied from the SA hand-off note: every BR has an AC, every rejecting BR has a negative AC | T1 |
| T3 | docs | SA | hand-off | – | none (hand-off) | – | Hand-off note in `## Discovery` → Ready; next ARC (Mikael). SA stops | T2 |
| T4 | contract | ARC | shared contract | `packages/contract/` (`package.json`, `openapi/openapi.yaml`, `openapi/paths/*.yaml`, `openapi/components/*.yaml`, `openapi.bundled.yaml`, `permissions.yaml`, `scripts/generate.ts`, `scripts/check-route-coverage.ts`, `src/api.gen.ts`, `src/permissions.gen.ts`, `src/*.test.ts`), root `package.json` workspaces, `bun.lock` | `backend-endpoint`, `backend-auth`, `frontend-api-client` | ADR 0032 §1–§7; H06; S01 | One contract-lock commit (see N2). `bun test packages/contract` (fails first); `bun run --cwd packages/contract gate` (redocly lint, bundle, generate, `git diff --exit-code`, typecheck); `bun packages/contract/scripts/check-route-coverage.ts` lists 61 of 61 operations (the plan first said 44; the live Hono routes are 61, see the T4 ledger row); `bunx turbo run typecheck --filter=@hris/api --filter=@hris/web` | T5 |
| T5 | contract | ARC | self-review | – | `feature-plan` | – | Ledger row `self-review ARC` before the start bundle: plan checklist, every BR maps to a Verification, every endpoint has a consumer | T3 |
| T6 | contract | ARC | hand-off | – | none (hand-off) | – | Contract SHA recorded in `Execution Context`; next BE and FE (Mikael). ARC stops until T16 and T22 | T4, T5 |
| T7 | be | BE | module scaffold | `apps/api/go.mod`, `apps/api/go.sum`, `apps/api/cmd/`, `apps/api/internal/platform/{config,db,httpx,logging,redis,jobs}/`, `apps/api/internal/contract/`, `apps/api/migrations/`, `apps/api/sqlc.yaml`, `apps/api/.golangci.yml`, `apps/api/internal/archtest/` | `backend-dev-flow`, `backend-database`, `backend-testing` | ADR 0031 §1–§6, §9–§10; ADR 0034 §1–§2 | `cd apps/api && go test -race ./internal/platform/... ./internal/archtest/...` (envelope, error body, DB clone per package, depguard fixture fail first); `go tool goose -dir migrations up` on the track test DB; `go tool sqlc diff`; `go tool golangci-lint run`; `go vet ./...`; `bun run --cwd packages/contract gate` covers `internal/contract/` | T6 |
| T8 | be | BE | auth | `apps/api/internal/platform/{auth,rbac,httpx/middleware}/` and their `_test.go` | `backend-auth`, `backend-security-review`, `backend-testing` | ADR 0031 §7–§8; BR3, BR7, BR9; S01, S05 | `cd apps/api && go test -race ./internal/platform/auth/... ./internal/platform/rbac/... ./internal/platform/httpx/...` (fail first): v3.local token from the current API decrypts; `Bun.password` hash verifies, wrong password fails (AC10); missing BFF secret → 401 (AC4); spoofed `X-Forwarded-For` ignored (AC8); revoked family → 401 | T7 |
| T9 | be | BE | endpoint | `apps/api/internal/modules/auth/` (routes, handler, service, `queries.sql`, `store/`, refresh-token cleanup periodic job, tests) | `backend-endpoint`, `backend-auth`, `backend-jobs`, `backend-testing` | BR1, BR8, BR14; ADR 0010; S01, S02 | `cd apps/api && go test -race ./internal/modules/auth/...` (ported from `apps/api/src/test/auth/`, fail first): login, refresh rotation, reuse detection, logout family revoke, act-as tokens, cleanup job keeps rows inside retention (AC16) | T8 |
| T10 | be | BE | endpoint | `apps/api/internal/modules/me/` (profile, address, signature with object storage, notification, act-as; tests), `apps/api/internal/platform/storage/` | `backend-endpoint`, `file-upload`, `backend-testing` | BR1; ADR 0007; S01, S05 | `cd apps/api && go test -race ./internal/modules/me/... ./internal/platform/storage/...` (ported from `apps/api/src/test/me/`, fail first): own-row scope, upload size and type limits | T9 |
| T11 | be | BE | endpoint | `apps/api/internal/modules/rbac/` (division, position, role, account assignment; tests) | `backend-endpoint`, `backend-auth`, `backend-testing` | BR1; S01, S02; D12–D14 | `cd apps/api && go test -race ./internal/modules/rbac/...` (ported from `apps/api/src/test/rbac/`, fail first): 401, 403 per route, role assignment rules, races under the advisory locks | T8 |
| T12 | be | BE | endpoint | `apps/api/internal/modules/user/`, `apps/api/internal/modules/master/` (tests included) | `backend-endpoint`, `backend-testing` | BR1; S01, S02; ADR 0013 list window | `cd apps/api && go test -race ./internal/modules/user/... ./internal/modules/master/...` (ported from `apps/api/src/test/user/`, `apps/api/src/test/master/`, fail first): AC1 403 code, AC2 envelope shape | T8 |
| T13 | be | BE | endpoint, jobs | `apps/api/internal/modules/activitylog/` (list, clean, 365-day periodic cleanup; tests) | `backend-endpoint`, `backend-jobs`, `backend-testing` | BR1, BR14; ADR 0012; S02 | `cd apps/api && go test -race ./internal/modules/activitylog/...` (ported from `apps/api/src/test/activity-log/`, fail first) | T8 |
| T14 | be | BE | tests | `apps/api/internal/parity/` (route table test, `ported-tests.txt` inventory and its test) | `backend-testing` | BR1, BR11 | `cd apps/api && go test ./internal/parity/...`: every operation of `openapi.bundled.yaml` is registered with its permission key and has a 401 test; `go list -m all` shows no HTTP framework (AC12); the inventory test reads every `apps/api/src/**/*.test.ts` file and fails when one has no line in `ported-tests.txt` naming its Go test or its new home with a reason (N3), and passes only with every named Go test present and green | T9, T10, T11, T12, T13 |
| T15 | be | BE | module scaffold | delete `apps/api/src/`, `apps/api/prisma/`, `apps/api/scripts/`, `apps/api/tsconfig*.json`, Bun deps in `apps/api/package.json`; `apps/api/package.json` scripts call `go`; `.github/workflows/sop-gate.yml` backend jobs; `scripts/check-parity.ts`, `scripts/check-security-quality.ts`, `scripts/parity/`, `scripts/__tests__/` affected cases; `turbo.json` | `backend-dev-flow`, `backend-verify` | BR13; ADR 0031 §10, §11 | Before the deletion, the T14 inventory test is green on this commit's parent (blocking). After it: `bun run --cwd apps/api gate` (Go gates); `bun run --cwd apps/api test`; `bun test scripts/__tests__`; `bun scripts/check-parity.ts --strict` (its module check reads the spec tags and the Go module folders, its enum check compares the spec enums with the database enums, ADR 0032 Consequences); `rg -l -e "from 'hono'" -e "@prisma/client" apps/api` finds nothing, and the same command finds `packages/` hits for `zod` as a positive control (AC15) | T14 |
| T16 | be | BE | self-review | – | `backend-security-review` | – | Affected Go tests and gates green; `docs/reviews/2026-12-21-be-golang-bff-be-security.md` with `Status: PASS`; ledger row `self-review BE` | T15 |
| T32 | be | BE | hand-off | – | none (hand-off) | – | Track merged into the branch with `git merge --no-ff` by the orchestrator (O7); next ARC (Mikael). BE stops | T16 |
| T17 | fe | FE | api-client | `apps/web/src/start.ts`, `apps/web/src/lib/api.server.ts`, `apps/web/src/lib/session.server.ts`, `apps/web/src/lib/csrf.ts`, `apps/web/src/lib/app-env.ts`, `apps/web/package.json` (`ioredis`, `@hris/contract`), `apps/web/src/test/lib/` | `frontend-api-client`, `frontend-auth`, `frontend-security-review`, `frontend-testing` | ADR 0033 §2–§8; BR4–BR7, BR12; FS rules | `bun run --cwd apps/web test:logic src/test/lib` (fail first): cross-site POST → 403 (AC6); no cookie → 401 without an API call (AC5); ID is 256-bit and rotates (AC14); one refresh for two parallel calls (A1); wrapper sends Bearer, secret, client IP; wrapper refuses an absolute URL, another host, and a path that is not a key of `paths` in `@hris/contract` (X3, AC7); `bun run --cwd apps/web typecheck` | T6 |
| T18 | fe | FE | auth, route | `apps/web/src/features/auth/`, `apps/web/src/app/(auth)/`, `apps/web/src/app/(application)/route.tsx`, `apps/web/src/lib/store.ts`, `apps/web/src/test/auth/` | `frontend-auth`, `frontend-route`, `frontend-testing` | ADR 0033 §7, §9, §11; BR2, BR8, BR16 | `bun run --cwd apps/web test:logic src/test/auth` (fail first): sign-in sets only the cookie, logout order of ADR 0033 §7 (AC9), SSR guard redirect (AC18), `Cache-Control` on user data (AC19), no token in jotai (AC3); `bun run --cwd apps/web typecheck` | T17 |
| T19 | fe | FE | api-client | `apps/web/src/features/{rbac,user,master,dashboard}/` services, queries, hooks; `apps/web/src/test/{rbac,user,master,dashboard}/` | `frontend-api-client`, `frontend-testing` | FA rules; BR4 | `bun run --cwd apps/web test:logic src/test/rbac src/test/user src/test/master src/test/dashboard` (fail first: each service calls its server function with the exact arguments); `bun run --cwd apps/web test:ui`; `bun run --cwd apps/web typecheck` | T18 |
| T20 | fe | FE | api-client, route | `apps/web/src/features/{me,activity-log}/`, `apps/web/src/app/api/files/` (server routes for avatar and signature), `apps/web/src/lib/api.ts` and `apps/web/src/lib/api-client.ts` removed, `apps/web/src/test/{me,activity-log}/` | `frontend-api-client`, `file-upload`, `frontend-testing` | ADR 0033 §10, §11; BR2, BR5 | `bun run --cwd apps/web test:logic src/test/me src/test/activity-log` (fail first: file route refuses no session, cross-site, and oversize); `rg -l -e apiFetch -e accessTokenAtom apps/web/src` finds nothing, and `rg -l -e createServerFn apps/web/src` finds files as a positive control; `bun run --cwd apps/web build` | T19 |
| T21 | fe | FE | self-review | – | `frontend-security-review` | – | `bun run --cwd apps/web gate` and `test:ui` green; visual check of sign-in, dashboard, user list, profile against a running Go API; `docs/reviews/2026-12-21-be-golang-bff-fe-security.md` with `Status: PASS`; ledger row `self-review FE` | T20 |
| T22 | fe | FE | hand-off | – | none (hand-off) | – | Track merged into the branch with `git merge --no-ff`; next ARC (Mikael). FE stops | T21 |
| T23 | be | BE | shared contract | `packages/shared/src/` wire schemas removed, form schemas use `satisfies` with `@hris/contract` types (ADR 0032 §5); `packages/shared/scripts/` | `backend-dev-flow`, `frontend-forms` | ADR 0032 §5; L246 | `bun run --cwd packages/shared gate`; `bunx turbo run typecheck --filter=@hris/web`; `bun scripts/check-parity.ts --strict` | T32, T22 |
| T24 | docs | ARC | docs | `.agents/skills/backend-*/`, `.agents/skills/backend-dev-flow/references/rules.md`, `.agents/skills/orchestrator/references/worktree-env.md`, `.agents/skills/import-pipeline/`, `.agents/skills/export-csv/`, `.agents/skills/file-upload/` backend parts | `lessons-learned` | ADR 0031–0034 | `bun scripts/check-workflow.ts`; `bun run check:skills` when Job 1 merged; `rg -l -e Prisma -e Hono -e BullMQ .agents/skills` lists only history notes, and the same command finds `docs/architecture/0001-stack.md` as a positive control | T23 |
| T25 | docs | ARC | docs | `.agents/skills/frontend-{api-client,auth,security-review,testing,dev-flow}/`, `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `docs/ai-development-flow.md` §6.2, `docs/testing/`, `docs/conventions/discovery.md` §1 | `lessons-learned` | ADR 0032, ADR 0033 | `bun scripts/check-workflow.ts`; `bun test scripts/__tests__` | T24 |
| T26 | docs | ARC | docs | `docs/architecture/README.md` and ADR 0001, 0003, 0005, 0011, 0022 status lines; ADR 0031–0034 `Accepted`; `docs/product-context.md` (BFF, server function, session cookie); `docs/prd/README.md` row `implemented`, `Next: -`; this plan's ledger | `module-documentation` | – | links resolve; statuses agree in the README table and each ADR; committed before the CODE branch review | T25 |
| T27 | docs | ARC | hand-off | – | none (hand-off) | – | Records commit; next QA (Mikael). ARC stops | T26 |
| T28 | qa | QA | black box | `docs/qa/2026-12-21-be-golang-bff.md` → Black box | `frontend-testing`, `backend-testing` | – | One BB case per AC1–AC19 against the running BFF and Go API, with negative and permission cases; every row PASS | T27 |
| T29 | qa | QA | white box | `docs/qa/2026-12-21-be-golang-bff.md` → White box, Security review | `backend-security-review`, `frontend-security-review`, `backend-code-review`, `frontend-code-review` | – | One WB row per BR1–BR16 with `path:line` and its test; one row per X1–X6 naming its test (X3: the T17 wrapper refusal test; X6: CSP header check); security evidence files PASS; CODE branch review `APPROVED` | T27 |
| T30 | qa | QA | self-review | – | none (QA checklist: docs/qa/README.md) | – | Ledger row `self-review QA`: every AC has a BB case, every BR a WB row, every finding a status | T28, T29 |
| T31 | qa | QA | hand-off | `docs/qa/2026-12-21-be-golang-bff.md` → Sign-off | none (hand-off) | – | Solo: `PENDING (user black box sign-off)`, then `branch-finish` and the end stop to the user | T30 |

T4 is the contract lock: one task and one commit. It has no Prisma change and no path under
`apps/api/src/` (flow §6.2).

Notes:
- N1: The `backend-*` skills describe the TypeScript stack until T24. On the `be` track they still
  decide the behavior rules (401 and 403 tests, one permission per route, activity log per mutation,
  transactions, no N+1, no check-then-act). ADR 0031 decides the Go form. A conflict goes to the
  orchestrator.
- N2: The spec copies today's behavior, not new behavior. For each route in
  `apps/api/src/modules/**/*.route.ts`, the operation takes the method, path, request schema, status
  codes, and error codes of the route and its tests. `check-route-coverage.ts` compares the operations
  with the Hono routes while the TypeScript API exists (T4 to T14).
- N3: T9 to T13 port tests first. A TypeScript test that proves an internal detail of Prisma or Hono
  (for example `apps/api/src/test/conventions/`, `apps/api/src/test/arch/`) has no Go port; its rule
  moves to `golangci-lint`, the Go arch test, or T14. T15 lists each dropped test file with its new home.
- N4: T11, T12, and T13 depend only on T8, so a second `be` executor can run one of them in its own
  worktree when the start bundle names one. The default is one `be` executor in order.
- N5: Parallel `be` sub-tracks (user choice, 2026-12-21). After T8 the orchestrator creates worktrees
  `refactor/be-golang-bff-be-rbac`, `-be-user`, `-be-activitylog` from the `be` head. Each sub-track writes
  only `apps/api/internal/modules/<module>/` and its own `migrations/` file only when the module needs one
  (none expected). It adds no dependency to `go.mod` and does not touch `cmd/`: its tests mount the module
  routes on a test mux. The `be` track wires every module in `cmd/api` in T14. The orchestrator merges each
  sub-track into `refactor/be-golang-bff-be` with `git merge --no-ff` before T14.
- N6: Platform consolidation in T14 (from the T12 and T13 reports). The sub-tracks could not write
  `internal/platform/`, so each module holds local copies. T14 moves them to platform and replaces the copies:
  the activity writer (`platform/activity`, built in T9), the list window check of ADR 0013 (`platform/httpx`),
  the password character rules (one helper for auth, me, user, rbac), and one JSON time format with three
  fraction digits (the TypeScript API wrote `.000Z`; Go `time.Time` trims zeros). T14 also runs `go mod tidy`
  (River `rivertype` becomes direct).
- N7: Execution changes recorded by the orchestrator (2026-12-21). (1) AC12 in T14 checks the compiled
  graph (`go list -deps -test ./...`), not `go list -m all`: the module graph lists `gorilla/mux` and
  `httprouter` only as test or pruned dependencies of kin-openapi and prometheus. (2) T15 runs in two
  launches: unit A ports the seed program to `cmd/seed` (the T14 unit 2 report found that T15 would delete
  `apps/api/prisma/` and leave no Super Admin seed, which AC10 needs); unit B is the T15 row as written, and
  `apps/api/package.json` `seed` calls `go run ./cmd/seed`. (3) The me module stores the photo as JPEG and
  the signature as PNG, not WebP: the Go standard library and `golang.org/x/image` have no WebP encoder. The
  contract answers a URL, so BR1 (method, path, status, envelope, error code) holds; the stored key and the
  content type change.

## Ownership

| Track | Owner | Worktree / branch | May write | Must not write |
|---|---|---|---|---|
| contract | Main executor | `refactor/be-golang-bff` | `packages/contract/`, root `package.json` workspaces, `bun.lock` | `apps/`, `packages/shared/` |
| be | `be` executor | `refactor/be-golang-bff-be` | `apps/api/`, `scripts/check-parity.ts`, `scripts/check-security-quality.ts`, `scripts/parity/`, `scripts/__tests__/` (cases of those scripts), `.github/workflows/sop-gate.yml`, `turbo.json`, `docs/reviews/2026-12-21-be-golang-bff-be-security.md`; after T32 and T22: `packages/shared/` (T23) | `apps/web/`, `packages/contract/` (after the lock: a change goes through `be` and pauses `fe`) |
| fe | `fe` executor | `refactor/be-golang-bff-fe` | `apps/web/` (`routeTree.gen.ts` included), `docs/reviews/2026-12-21-be-golang-bff-fe-security.md` | `apps/api/`, `packages/`, `scripts/` |
| docs | orchestrator (ARC) | `refactor/be-golang-bff`, after T23 | `.agents/skills/`, `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `docs/` except `docs/qa/`, this plan's ledger | `apps/`, `packages/` |
| qa | QA (orchestrator session, read-only on code) | `refactor/be-golang-bff`, after T27 | `docs/qa/2026-12-21-be-golang-bff.md`, its review records, this plan's ledger | `apps/`, `packages/`, `.agents/` |

## Execution Context

- Plan approved: user, 2026-12-21 (start bundle, flow §5)
- Execution mode: 1 (Full execution)
- Transport: `orca`
- Orchestrator: this session (`claude:opus-5-5`)
- Doc author: this session (`claude:opus-5-5`); T24–T25: `claude:sonnet` Orca workers, five worktrees split by skill group (user, 2026-12-21; see ledger `T24-T25 roster`)
- Doc reviewer: `codex:gpt-6-luna` effort medium (`cli` reviewer row)
- Main executor (contract): `claude:sonnet` (Orca worker; smoke test in O3)
- Parallel executors: `be = claude:sonnet; fe = claude:sonnet` (Orca workers); after T8: `be-rbac = claude:sonnet` (T11), `be-user = claude:sonnet` (T12), `be-activitylog = claude:sonnet` (T13), each in its own worktree from the `be` head after T8 (user, 2026-12-21; N5)
- Code reviewer: `codex:gpt-6-luna` effort medium (user choice; L557 proposes high)
- Review cap: 5
- Finish: push + draft PR + CI check
- GitHub tracking: no
- Team mode: solo
- Positions: `SA=Mikael; ARC=Mikael; BE=Mikael; FE=Mikael; QA=Mikael`
- QA report: `docs/qa/2026-12-21-be-golang-bff.md` (AC1–AC19 from `## Discovery`; every endpoint is rebuilt)
- Contract SHA: `3ffdc71`
- Fork SHA (track worktrees start here): `f85de40`
- Base commit: `PENDING`
- Environment per track (O3, 2026-12-21; Redis 6379 has no free index, so every slot uses the test Redis on 6380):

  | Owner | Development database | Test database | Redis | Command scope |
  |---|---|---|---|---|
  | contract | – | – | – | `packages/contract` gate, turbo typecheck |
  | be | `hris_gobff_be` | `hris_gobff_be_test` (template; per-package clones `hris_gobff_be_test_<pkg>`) | 6380, index 8 (dev), 1–7 (Go test packages) | `go test`, `goose`, `sqlc`, `golangci-lint` in `apps/api` |
  | fe | – | – | 6380, index 10 (BFF dev session) | `apps/web` Vitest, build, visual check against the `be` API on port 3100 |
  | be-rbac (T11) | – | `hris_gobff_rbac_test` (template) | 6380, index 11 | `go test ./internal/modules/rbac/...` |
  | be-user (T12) | – | `hris_gobff_user_test` (template) | 6380, index 12 | `go test ./internal/modules/user/... ./internal/modules/master/...` |
  | be-activitylog (T13) | – | `hris_gobff_actlog_test` (template) | 6380, index 13 | `go test ./internal/modules/activitylog/...` |
  | orchestrator (O7) | reuses the `be` slot after the `be` track settles | | | baseline verify |
- Toolchain: Go 1.27.x needed on the host before T7; the host has go1.26.0 (ASSUMPTION A4)


## Discovery

### Problem and impact

- **Problem.** The user wants the backend (`apps/api`, Bun + Hono 4 + Prisma 7 + BullMQ) rewritten
  in Go. The user also wants the web app (`apps/web`) to become a Backend-for-Frontend (BFF): only
  its server code calls the API, and the browser holds only an httpOnly session cookie.
- **Who has it.** The developers and the agents that build HRIS. No end user sees a change in
  behavior.
- **Outcome.** The same HRIS behavior (auth, RBAC, user management, profile, notifications, activity
  log) runs on a Go API behind a TanStack Start BFF. The contract and the gates work for the new stack.
- **Why Go (user, 2026-12-21).** Performance and resources, one binary for deploy, team skill and one
  standard, and type safety with its tooling.
- **Success signal.** (1) The API deploys as one binary without the Bun runtime. (2) Every current
  endpoint keeps its behavior (BR1). (3) The Go gates (lint, vet, `govulncheck`, tests) pass and the
  contract has no drift (BR10). No benchmark gate: the user wants Go for its own sake (Q6).
- **Non-goals (proposed).** No benchmark threshold (Q6). No new HRIS business feature. No change to the visible UI. No
  organization or tenant boundary (S09, `AGENTS.md` → Open decisions).
- **Affected parts.** All of `apps/api`; `packages/shared` (wire contract and permission registry);
  `apps/web` auth, `apiFetch`, and every `*.service.ts`; the CI workflow; the backend skills, gates,
  and conventions scripts; `AGENTS.md`; ADR 0001 and ADR 0003.

### Codebase findings

- `apps/api/src`: 6,857 lines of production TypeScript and 14,757 lines of tests (`wc -l`, 2026-12-21).
  61 route handlers (57 under `/api/app`, 4 under `/api/auth`; counted from Hono `app.routes` at T4; an earlier grep said 44) in 17 `*.route.ts` files under `modules/auth` and `modules/application/`
  (`activity-log`, `master`, `me`, `rbac`, `user`).
- Prisma: 12 models, one squashed migration `apps/api/prisma/migrations/20261221000000_hris_init/`
  with the `pg_trgm` extension and the trigger `accounts_sessions_revoked_at_monotonic`.
- Jobs: two BullMQ queues, `activity-log-cleanup` and `refresh-token-cleanup`
  (`apps/api/src/config/queue.ts:13-16`).
- Auth: PASETO v3.local access and refresh tokens (`apps/api/src/lib/paseto.ts`); act-as access tokens
  (`paseto.ts:36`, ADR 0007); durable session revocation (ADR 0010); the refresh cookie is set in
  `apps/api/src/modules/auth/auth.controller.ts:45,53`. Passwords: `apps/api/src/lib/password.ts` (argon2id).
- Storage: S3 through `Bun.S3Client` (`apps/api/src/lib/s3.ts`), used by `me.service.ts` and
  `me/signature/signature.service.ts`.
- Web: 41 files use `apiFetch` (`apps/web/src/lib/api.ts`, 367 lines). The Hono RPC client
  `apps/web/src/lib/api-client.ts` (`hc<AppType>`) has no importer: removing Hono RPC loses nothing in use.
- Web auth: the `(application)` shell and the login route run `ssr: false`
  (`apps/web/src/app/(application)/route.tsx:16`, `apps/web/src/app/(auth)/login.tsx:20`) because the
  token check runs in the browser.
- Contract: `AGENTS.md:452` records the decision "the wire contract is `@hris/shared` Zod schemas
  imported by both apps" (ADR 0001). A Go API cannot import Zod. This change reverses a decided item and
  needs an ADR that supersedes ADR 0001. `AGENTS.md:455` (BullMQ, ADR 0003) is in the same state.
- Gates bound to TypeScript: `apps/api/scripts/check-conventions.ts` (ts-morph, R-rules), 10 archunit
  tests in `apps/api/src/test/arch/`, `packages/shared/scripts/check-conventions.ts`,
  `scripts/check-parity.ts`, and 10 `backend-*` skills. Each needs a Go equivalent or removal.
- Development data (`psql hris_dev`, read only, 2026-12-21): 1 account, 2 roles, 0 activity logs.
  `main` holds only the first commit. HRIS has no production deployment and no production data.
- Reference project (evidence, not a spec): a sibling Rust project uses TanStack Start apps as BFFs. Its
  session cookie `__Host-session` holds the access and refresh tokens as httpOnly JSON; the BFF adds
  the Bearer token, a shared secret header, and the client IP. Its contract runs
  Rust DTO → committed `openapi.json` → `openapi-typescript` → `openapi-fetch`; Zod stays for forms.

Research (checked 2026-12-21):

- Practice: the BFF is a confidential client. It keeps the tokens in a cookie session, refreshes them,
  and forwards calls with the access token. The browser never holds a token. Cookies MUST be `Secure`
  and `HttpOnly`, SHOULD be `SameSite=Strict`, `Path=/`, no `Domain`, prefix `__Host-`. A token kept in a
  client-side session cookie is encrypted. CSRF defense is a MUST, also with SameSite. The BFF uses a
  host and path allowlist so that it is not an open proxy. XSS can still send calls through the BFF.
  Source: RFC 10017 / BCP 212 "OAuth 2.0 for Browser-Based Applications" §5.1.4, §6.1
  (<https://www.rfc-editor.org/rfc/rfc10017.html>).
- Practice: session IDs have at least 64 bits of CSPRNG entropy, rotate on a privilege change, and have
  idle and absolute timeouts. Logout invalidates the session on the server. Source: OWASP Session
  Management Cheat Sheet (<https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html>).
- Practice: CSRF checks `Sec-Fetch-Site` first, then an exact `Origin` or `Referer` match. A missing header
  or `Origin: null` is not same-origin. Source: OWASP CSRF Prevention Cheat Sheet
  (<https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html>).
- Practice: server functions and server routes are public endpoints, reachable without the route that
  calls them; `beforeLoad` is UX only. `createCsrfMiddleware()` is automatic only when `src/start.ts` does
  not exist; with that file it must be added to `requestMiddleware`. Cookies use `getCookie` and
  `setCookie` from `@tanstack/react-start/server`. Source: TanStack Start 1.170.1 docs, "Server
  Functions" and "Authentication server primitives"
  (<https://tanstack.com/start/latest/docs/framework/react/guide/server-functions>).
- Practice: `openapi-typescript` 7.13 generates types from OpenAPI 3.0/3.1; `--check` fails when the
  generated types are stale. Source: <https://openapi-ts.dev/cli>. `openapi-fetch` went into maintenance
  mode on 2025-12-29; the maintainers suggest a local wrapper. Source:
  <https://github.com/openapi-ts/openapi-typescript/discussions/2559>.
- Practice: a rate limit uses only an IP that a trusted proxy added. The API accepts a client IP header
  only from an authenticated BFF. Source: MDN "X-Forwarded-For"
  (<https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/X-Forwarded-For>). The internal
  API binds to a private address, and each operation still checks authorization. Source: OWASP
  Microservices Security Cheat Sheet (<https://cheatsheetseries.owasp.org/cheatsheets/Microservices_Security_Cheat_Sheet.html>).
- Practice (Go stack, checked 2026-12-21 against GitHub releases and go.dev):
  - Go 1.27.5 (2026-12-08) is the current release; each major release is supported until two newer
    majors exist (<https://go.dev/doc/devel/release>). The local machine has go1.26.0.
  - `net/http` `ServeMux` has method and path patterns but generates no OpenAPI. `oapi-codegen` v2.9.0
    generates `std-http` server interfaces from a spec; its strict server fails to compile when a handler
    does not match the spec (<https://github.com/oapi-codegen/oapi-codegen>). Huma v2 is code-first but is a
    framework, so the user's answer rules it out.
  - `sqlc` v1.31.1 checks SQL against the schema at generate time; `pgx` v5.11.0 `pgxpool` is one
    concurrency-safe pool per process (<https://github.com/sqlc-dev/sqlc>,
    <https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool>).
  - `goose` v3.30.2 supports down migrations (<https://github.com/pressly/goose>). No Go migration tool reads
    `_prisma_migrations`; an existing schema needs a manual baseline.
  - River v0.51.3 runs jobs on Postgres with enqueue in the same transaction and free periodic jobs
    (<https://riverqueue.com/docs/transactional-enqueueing>). asynq v0.26.0 is pre-1.0 and has an open
    "Need maintainers?" issue (<https://github.com/hibiken/asynq>).
  - `aidanwoods.dev/go-paseto` v1.6.0 supports v3 and v4 (<https://github.com/aidantwoods/go-paseto>).
    `alexedwards/argon2id` v1.0.0 reads m, t, p, and the salt from a PHC string
    (<https://github.com/alexedwards/argon2id>).
  - Probe (`/tmp/hris-gobff/research/`, 2026-12-21): Go `ParseV3Local` decrypted a `v3.local` token from npm
    `paseto` 3.1.4, and `argon2id.ComparePasswordAndHash` verified a `Bun.password` hash and refused a wrong
    password. The current password hashes stay valid after the rewrite.
- Practice: a rewrite of a system in use mostly fails; replace it step by step behind a seam (strangler
  fig). Source: Martin Fowler, "Strangler Fig Application", 2024-08-22
  (<https://martinfowler.com/bliki/StranglerFigApplication.html>). HRIS has no production use (see the
  development data finding), so the main risk of a rewrite (lost behavior in use) is smaller here.

### Weak points

1. **No reason for Go yet (C1 `Missing`).** The rewrite covers 6,857 + 14,757 lines, the ts-morph
   conventions script, 10 archunit tests, 10 `backend-*` skills, `check-parity.ts`, and the CI jobs. The BFF
   goal does not need Go: the Hono API can sit behind a BFF too. The two goals are independent.
2. **No framework means no generated OpenAPI.** Without a spec-first generator, the spec drifts from the
   handlers (Practice: `oapi-codegen`). Round 1 asks the contract source.
3. **Two decided items change.** ADR 0001 (Zod wire contract, `AGENTS.md:452`) and, with River, ADR 0003
   (BullMQ, `AGENTS.md:455`). Each needs a superseding ADR in `feature-design`.
4. **`openapi-fetch` is in maintenance mode.** The web keeps a local fetch wrapper; `apiFetch` already exists.
5. **Favorable fact:** no production data and no production use. A full cut-over (no strangler phase) has a
   low data risk.

### Business rules

| ID | Rule | Source |
|---|---|---|
| BR1 | Each current endpoint keeps its method, path, status codes, response envelope, error codes, and permission check on the Go API; each TypeScript route test is ported to a Go test first | Request (no behavior change); user Q10; route tests in `apps/api/src/**/*.test.ts` |
| BR2 | The browser holds no access or refresh token; it holds only an `HttpOnly`, `Secure`, `__Host-` session cookie | RFC 10017 §6.1.3.2 |
| BR3 | The Go API serves only the BFF: it binds to a private address and refuses a call without the BFF credential | RFC 10017 §6.1; OWASP Microservices |
| BR4 | Every server function and server route checks the session itself; route guards are UX only | TanStack Start docs, server functions |
| BR5 | Every state-changing BFF call passes a CSRF check (`Sec-Fetch-Site`, then exact `Origin`) | RFC 10017 §6.1.3.3; OWASP CSRF |
| BR6 | The BFF forwards only allowlisted API paths; it is not an open proxy | RFC 10017 §6.1.3.6 |
| BR7 | The API uses a client IP header only from an authenticated BFF; a browser `X-Forwarded-For` is ignored | MDN X-Forwarded-For |
| BR8 | Logout and session revocation end the session on the server; a copied cookie stops working | OWASP Session Management; ADR 0010 |
| BR9 | Existing argon2id password hashes verify on the Go API without a reset | Probe 2026-12-21 |
| BR10 | `openapi.yaml` is the one contract source: `oapi-codegen` generates the Go server interfaces and `openapi-typescript` the web types; CI fails on drift | User Q3, 2026-12-21; `openapi-typescript --check` |
| BR11 | The Go API uses the `net/http` router (no web framework) and stays a modular monolith by feature | User, 2026-12-21 |
| BR12 | The session cookie holds only a random session ID (at least 64 bits from a CSPRNG); the tokens stay in Redis on the BFF side; the ID rotates at sign-in and at act-as start and end | User Q4; OWASP Session Management |
| BR14 | Background jobs run on River in Postgres; the two cleanup jobs become River periodic jobs with the same schedule and retention | User Q8; `apps/api/src/config/queue.ts:13-16` |
| BR15 | One language-neutral catalog file is the source of the permission keys; generated Go and TypeScript constants match it, and CI fails on drift | User Q9 |
| BR16 | The app shell and the sign-in page render on the server; a page with user data is never stored by a shared cache | User Q11; TanStack Start docs, server functions |
| BR13 | The Go API replaces the TypeScript API in `apps/api`; the TypeScript API is deleted only after every endpoint passes BR1 | User Q7 |

### Acceptance criteria

| ID | BR | Given / When / Then |
|---|---|---|
| AC1 | BR1 | Given an account without `user.read`, when it lists users through the BFF, then the response is 403 with the same error code as today |
| AC2 | BR1 | Given the superadmin, when it lists users through the BFF, then the response is 200 with the `sendSuccess` envelope shape of today |
| AC3 | BR2 | Given a signed-in user, when the browser storage and `document.cookie` are read, then no token appears |
| AC4 | BR3 | Given a call to the Go API without the BFF credential, when it reaches the API, then the API returns 401 |
| AC5 | BR4 | Given no session cookie, when a client calls a server function directly by its URL, then it gets 401 and no API call happens |
| AC6 | BR5 | Given a valid session cookie, when a cross-site page posts to a server function, then the BFF returns 403 |
| AC7 | BR6 | Given a signed-in user, when it asks the BFF to forward a path outside the allowlist, then the BFF refuses it |
| AC8 | BR7 | Given a browser sign-in with `X-Forwarded-For: 1.2.3.4`, when the API stores the session (`refresh_tokens.ip`), then the stored IP is the IP that the BFF saw, and the browser header is ignored (reworded 2026-12-21, QA BB14) |
| AC9 | BR8 | Given a cookie value copied before logout, when it is sent after logout, then the BFF returns 401 |
| AC10 | BR9 | Given the seeded superadmin hash from the current API, when it signs in on the Go API, then the sign-in succeeds; with a wrong password it fails |
| AC11 | BR10 | Given a field changed in `openapi.yaml` without regeneration, when CI runs, then the contract job fails |
| AC14 | BR12 | Given a signed-in user, when the cookie is read, then it holds an opaque ID and no token; after act-as starts, the ID differs from the one before |
| AC15 | BR13 | Given the branch head, when `apps/api` is listed, then no TypeScript API source remains and every BR1 test passes on Go |
| AC16 | BR14 | Given a refresh token row expired longer than the retention, when the periodic cleanup job runs, then the row is deleted; a row inside the retention stays |
| AC17 | BR15 | Given a key added to the catalog without regeneration, when CI runs, then the permission drift check fails |
| AC18 | BR16 | Given no session cookie, when the browser loads `/`, then the server answers with the redirect to the sign-in page before any HTML of the shell |
| AC19 | BR16 | Given a signed-in user, when a page with user data renders, then its response has `Cache-Control: private` or `no-store` |
| AC13 | BR10 | Given a handler whose response does not match `openapi.yaml`, when its route test runs, then the response validator fails the test (reworded 2026-12-21, QA BB20) |
| AC12 | BR11 | Given the Go module, when its dependencies are listed, then no HTTP framework appears |

### Abuse cases

| ID | Misuse | Guard |
|---|---|---|
| X1 | A cross-site page triggers a mutation with the victim's cookie | BR5 |
| X2 | A caller skips the BFF and calls the Go API on its port | BR3 |
| X3 | A user uses the BFF as an open proxy to other paths or hosts | BR6 |
| X4 | A client spoofs its IP to escape the rate limit or the audit | BR7 |
| X5 | A stolen cookie is replayed after logout | BR8 |
| X6 | XSS sends calls through the BFF in the victim's name | Not stopped by a BFF (RFC 10017 §5.1.4); CSP and output escaping stay required |

### Coverage

| # | Category | Status | Source or gap |
|---|---|---|---|
| C1 | Problem and outcome | Clear | User Q1, Q6 |
| C2 | Actors, permissions, scope | Clear | No change: current RBAC keys; registry source user Q9 |
| C3 | Scope and non-goals | Clear | User Q6, Q7 |
| C4 | Rules and examples | Clear | BR1–BR16 with AC1–AC19 |
| C5 | Data, lifecycle, delete strategy | Clear | Schema unchanged; `goose` (Q2); fresh start A3 |
| C6 | States and transitions | Clear | No new state; current flows hold (BR1) |
| C7 | UX flow and list mode | Clear | No visual change; SSR on (Q11) |
| C8 | Edge, failure, abuse | Clear | X1–X6; session in Redis (Q4); refresh race A1 |
| C9 | Integrations and background work | Clear | River (Q8); S3 unchanged in behavior |
| C10 | Non-functional, privacy, compliance | Clear | RFC 10017 and OWASP cookie and CSRF practice; topology A2; Go pin A4 |
| C11 | Impact on modules and contract | Clear | `openapi.yaml` (Q3); permission catalog (Q9) |
| C12 | Terminology | Clear | BFF, server function, session cookie: `feature-design` adds them to `docs/product-context.md` |
| C13 | Completion signal | Clear | AC1–AC19; Go tests per endpoint (Q10) |

### Clarifications

### Session 2026-12-21

- Q: Which HTTP stack does the Go API use? → A: Go native, no web framework (the user, 2026-12-21).
  The router is the standard library `net/http` (`ServeMux` with method and path patterns).
- Q1: Why Go? → A: performance and resources, one binary, team skill and standard, type safety and
  tooling (all four). Applied to `Problem and impact` → Success signal.
- Q2: How far does "no framework" go? → A: only the router is stdlib; supporting libraries are allowed:
  `pgx` v5 + `sqlc`, `goose`, `go-paseto`, `argon2id`, and River or a ticker for jobs.
- Q3: What is the one contract source? → A: spec-first `openapi.yaml` in the repo → `oapi-codegen`
  `std-http` for Go → `openapi-typescript` for the web. Zod stays only for forms. Applied to BR10.
- Q4: Where does the BFF keep the session? → A: in Redis. The `__Host-` cookie holds only a random
  session ID; the tokens stay in Redis. Applied to BR8 and BR12.
- Q5: Which job runner does Go use? → A: the user asked which Go queue fits. The agent proposed River on
  Postgres (Practice: River); round 3 confirmed it (Q8).
- Q6: Which benchmark threshold proves success? → A: none; no benchmark is needed, because the user
  wants to migrate to Go. Applied to `Success signal`.
- Q7: Which cut-over? → A: full replacement on this branch. Go replaces `apps/api`; the TypeScript API is
  deleted after every endpoint passes parity; one merge into `staging`. Applied to C3.
- Q8: River as the Go job runner, replacing BullMQ? → A: yes. ADR 0003 gets a superseding ADR. Redis
  stays for the rate limit and the BFF session. Applied to BR14.
- Q9: Where is the permission key registry? → A: one language-neutral catalog file (JSON or YAML); a
  script generates the Go and the TypeScript constants; CI checks drift. Applied to BR15.
- Q10: How is endpoint parity proven? → A: port each TypeScript route test to a Go test (`httptest` and
  the real test Postgres), test-first per endpoint, with the status, envelope, and error code assertions
  copied from the TypeScript test. Applied to BR1 and C13.
- Q11: Does the app shell stay `ssr: false`? → A: no; enable SSR. The BFF reads the session cookie on the
  server; responses with user data send `Cache-Control: private` or `no-store`. Applied to BR16.
- Design Q1: Which Go module layout? → A: "the better, production-standard modules". Applied as
  `cmd/` + `internal/platform/` + `internal/modules/<module>/` (routes, handler, service, sqlc store), per
  the Go module layout guide, without a repository layer (ADR 0031).
- Design Q2: Where do the spec, the catalog, and the generated web types live? → A: a new
  `packages/contract`; the contract lock is `ARC` work and `ARC` stops there (ADR 0032;
  `docs/team.md:88`).
- Design Q3: How does the web call the Go API? → A: one server function per feature with the typed
  client; one server route per file action (ADR 0033).
- Design Q4: In which order? → A: contract lock first, then the Go and BFF tracks in parallel worktrees,
  then integration on this branch (flow §6.2).
- ASSUMPTION A1: two parallel refreshes of one session take a Redis lock per session; one refresh runs,
  the other reads its result (RFC 10017 §6.1: refresh happens in the BFF).
- ASSUMPTION A2: the Go API binds to `127.0.0.1` on the BFF host; the BFF sends a shared secret header
  and the client IP (BR3, BR7). Another topology needs a new decision.
- ASSUMPTION A3: no production database exists, so the Go migrations start from a fresh initial
  migration of the current schema; development and test databases are recreated, not baselined.
- ASSUMPTION A4: Go is pinned to the current release line (1.27.x); the design records the exact pin.
- Q: Which architecture does the Go API use? → A: modules, as now (the user, 2026-12-21). The API
  stays a modular monolith organized by feature, like `apps/api/src/modules/` today.
- QA-1 (2026-12-21, QA BB14): AC8 named the activity log, which has no IP column (as in the TypeScript API). → A: reword AC8 to the sign-in IP in `refresh_tokens.ip` (the user). No code change.
- QA-2 (2026-12-21, QA BB20): the production handlers do not implement the generated strict server interface, so a wrong response type still builds. → A: validate every response against the spec in the route tests; AC13 and ADR 0032 §2 now say "the route test fails" (the user). Fix task QA-F2.
- QA-3 (2026-12-21, QA end stop) → the user signed the black box; QA data in the dev database is deleted.
- QA-4 (2026-12-21) → Q4 (no client IP under `vite dev`): first "fix on this branch"; after the live check proved a Nitro dev hop, "accept as a dev limit" (ADR 0033 §8).
- QA-5 (2026-12-21) → list each global error status explicitly on every operation; no `default` response (it would pass any status with an ErrorBody).

### Ready

Ready: 2026-12-21, user (Mikael). Summary: Go API on `net/http` + TanStack Start BFF with a Redis session,
16 rules, 19 examples, 4 ASSUMPTION rows.

SA hand-off (solo): self-review done against `feature-discovery/references/coverage.md` §2 and §4. No
visible screen change, so no `ui.md` requirement. Open items for `ARC`: the ADRs that supersede ADR 0001
(contract) and ADR 0003 (jobs), the Go module layout per feature, the permission catalog format, the
BFF session and CSRF design, and the track split of the build. Next: ARC.

## Ledger

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| O3 smoke | – | codex:gpt-6-luna medium (cli); claude:opus (orca) | ebbeb2d | reviewer and worker probes | 0, 0 | `docs/testing/agent-transport-probes.md` |
| self-review SA | – | claude:opus-5-5 | ffc6e17 | coverage.md §2 and §4 | – | SA hand-off note in `## Discovery` → Ready |
| DESIGN r1 | – | codex:gpt-6-luna medium | a9f7eec | `codex exec -s read-only` | 0 | REVISE, F1 high and F2 medium accepted and fixed in cd06a60 (`docs/reviews/2026-12-21-be-golang-bff-design-r1.md`) |
| DESIGN r2 | – | codex:gpt-6-luna medium | cd06a60 | `codex exec -s read-only` | 0 | APPROVED (`docs/reviews/2026-12-21-be-golang-bff-design-r2.md`) |
| self-review ARC | – | claude:opus-5-5 | – | feature-plan checklist, plan-checks.md | – | every BR1–BR16 maps to a Verification (T4, T8–T15, T17–T20, T28, T29); one owner per path; contract lock has no `apps/api/src/` path; `fe` tasks depend on T6 |
| PLAN r1 | – | codex:gpt-6-luna medium | 7f04d1e | `codex exec -s read-only` | 0 | REVISE, F1 high and F2 medium accepted and fixed in 7cc35db (`docs/reviews/2026-12-21-be-golang-bff-plan-r1.md`) |
| PLAN r2 | – | codex:gpt-6-luna medium | 7cc35db | `codex exec -s read-only` | 0 | APPROVED (`docs/reviews/2026-12-21-be-golang-bff-plan-r2.md`) |
| O3 smoke | – | claude:sonnet (orca) | 978c419 | worker probe in throwaway worktree `probe-sonnet` | 0 | pass: 02f1ecb, 5ad37e3, bun 1.4.5, pg_isready, redis PONG, worker_done, clean tree; runtime effort medium |
| approval | – | user | – | ask-list commands for this session: `git worktree add` and `remove`, `git merge --no-ff`, `git push`, `gh.ts pr create` | – | user, 2026-12-21: "Setujui semua prompt untuk sesi ini" |
| toolchain | – | orchestrator | – | `brew install go` | 0 | go1.27.5 at `/opt/homebrew/bin/go` (user asked for the upgrade) |
| launch T4 | T4 | claude:sonnet (orca, effort medium) | cb43bf2 → 3ffdc71 | worker spec `/tmp/hris-gobff/t4-spec.md` | 0 | succeeded; orchestrator rerun: `bun run --cwd packages/contract gate` exit 0 (11 pass), route coverage `61 of 61`; worker piped one RED run through `tail` (noted); choices: QueryEcho loose object, Guid pattern ids, `x-permission` list for requireAnyPerm, `x-guards`, stale `packages/shared/src/http.ts` ignored (T23 removes it) |
| self-review ARC hand-off | T6 | orchestrator | 3ffdc71 | contract SHA recorded | – | next BE and FE (Mikael) |
| launch be | T7 | claude:sonnet (orca) | f85de40 | spec `/tmp/hris-gobff/specs/t7.md`, worktree `gobff-be` | – | running (dispatch ctx_21790ff1a492) |
| launch fe | T17, T18 | claude:sonnet (orca) | f85de40 | spec `/tmp/hris-gobff/specs/t17-18.md`, worktree `gobff-fe` | – | running (dispatch ctx_7eb19c8184dc) |
| T7 | T7 | claude:sonnet (orca) | f85de40 → e5c9b1c | `go test -race ./internal/platform/... ./internal/archtest/... ./internal/contract/...`; goose up; sqlc diff; golangci-lint; govulncheck | 0 | succeeded; orchestrator rerun of the go test set and golangci-lint: exit 0, 0 issues. Choices: module path from the git remote, River migrations run by `cmd/migrate` after goose (goose CLI cannot run a Go migration), `LISTEN_HOST` bind, request ID pattern, 405 left plain (T8 decides). Worker used `sed -i` once (noted) |
| launch be | T8 | claude:sonnet (orca) | e5c9b1c | spec `/tmp/hris-gobff/specs/t8.md` (adds validator, 405 parity, sqlc entries per module, Deps struct for N5) | – | running |
| Job 1 DESIGN r1, r2 | – | codex:gpt-6-luna medium | 8edea9e, 54731a3 | `codex exec -s read-only`, r2 in 5 slices | 0 | r1 F1 fixed (54731a3); r2: 6 accepted, 1 rejected with evidence; fix dispatched (Job 1 records in its own branch) |
| T17, T18 | T17, T18 | claude:sonnet (orca) | f85de40 → 7cefc99 | `test:logic src/test/lib`, `test:logic src/test/auth`, full `test:logic` 870, `test:ui` 335, build | 0 | succeeded; orchestrator rerun: `test:logic src/test/auth` 128 pass, web typecheck exit 0 after `prisma generate` in the worktree. Decisions: client IP header renamed to `X-Client-IP` (sent to T8 and T19), CSRF on unsafe methods only accepted (ADR 0033 item 4 wording in T26), act-as BFF wiring and legacy bridge removal moved into T20. Known interim break: features on `apiFetch` get 401 at runtime until T19 and T20 |
| launch fe | T19, T20 | claude:sonnet (orca) | 7cefc99 | spec `/tmp/hris-gobff/specs/t19-20.md` | – | running |
| Job 1 finish | – | orchestrator | fdd3da6 | `git push`, `gh pr create --draft` | 0 | draft PR #2 to staging; CI skips draft PRs by design (`sop-gate.yml:45`) |
| Job 1 CI | – | GitHub Actions | fdd3da6 | `gh pr ready 2`, `gh pr checks 2 --watch` | 0 | PR #2: 9 of 9 checks pass, `ci-ok` pass; waits for the user merge |
| T8 | T8 | claude:sonnet (orca) | e5c9b1c → 6e0bb90 | `go test -race ./internal/...`; sqlc diff; vet; golangci-lint | 0 | succeeded; orchestrator rerun `go test -race -count=1 ./internal/...` exit 0 (12 packages ok). Decisions: 404 body for a wrong method equals Hono `notFound`; validator after requirePerm; `x-guards: origin` not ported (BFF runs CSRF); `/health` exemption decided in T14; permissions_gen.go hand-written → generator in T9; `go mod tidy` and govulncheck in T9 |
| O5 sub-tracks | T11, T12, T13 | orchestrator | 6e0bb90 | `git worktree add` ×3; `.env.test` per slot; `go run ./cmd/migrate` on each template | 0 | worktrees `gobff-be-rbac`, `-user`, `-activitylog`; templates migrated (goose + River) |
| launch be | T9 | claude:sonnet (orca) | 6e0bb90 | spec `/tmp/hris-gobff/specs/t9.md` | – | running |
| launch be-rbac | T11 | claude:sonnet (orca) | 6e0bb90 | spec `/tmp/hris-gobff/specs/t11.md` | – | running |
| launch be-user | T12 | claude:sonnet (orca) | 6e0bb90 | spec `/tmp/hris-gobff/specs/t12.md` | – | running |
| launch be-activitylog | T13 | claude:sonnet (orca) | 6e0bb90 | spec `/tmp/hris-gobff/specs/t13.md` | – | running |
| T19, T20 | T19, T20 | claude:sonnet (orca) | 7cefc99 → 4077066 | `test:logic` (855), `test:ui` (335), build, `rg -e apiFetch -e accessTokenAtom` no hit | 0 | succeeded; orchestrator rerun: full `test:logic` 116 files 855 pass, `rg` no hit. Removed tests mapped to new tests in the report. Worker used `sed -i` once (noted) |
| T13 | T13 | claude:sonnet (orca) | 6e0bb90 → 4dcf152 | `go test -race ./internal/modules/activitylog/...`; vet; sqlc diff | 0 | succeeded; orchestrator rerun: tests ok, `go tool golangci-lint run` 0 issues. Decisions: River unique job replaces the Redis lock; audit row and job insert in one transaction; local activity writer until T14 moves all modules to `platform/activity` (built in T9); rivertype import needs `go mod tidy` at T14; follow-up: generic plan risk of `$n IS NULL OR` filters on a large table |
| launch fe | T21 (security row) | claude:sonnet (orca) | 4077066 | spec `/tmp/hris-gobff/specs/t21-sec.md` | – | running; T21 visual check moves to O7 (needs the integrated Go API) |
| T12 | T12 | claude:sonnet (orca) | 6e0bb90 → 2ab27da | `go test -race ./internal/modules/user/... ./internal/modules/master/...`; lint; sqlc diff; archtest | 0 | succeeded; orchestrator rerun: both ok, `go tool golangci-lint run ./internal/modules/...` 0 issues. Local copies (activity writer, list window, password rules) and the time format go to T14 (N6). Worker used `sed -i` once and piped one RED run to `tee` (noted) |
| T21 (security row) | T21 | claude:sonnet (orca) | 4077066 → aca60f0 | `apps/web` gate (855), `test:ui` (335) | 0 | checkpoint; evidence `docs/reviews/2026-12-21-be-golang-bff-fe-security.md` Status OPEN, 11 findings. Dispositions: 1–9 accepted (2: CSP in the fe track, because no later task owns it and T29 checks it; 7: grace key of 15 s with the old data); 10 accepted risk (ADR 0033 item 3), Redis deploy note goes to T26; 11 deferred to the O7 whole-branch review |
| launch fe | T21 fixes | claude:sonnet (orca) | aca60f0 | spec `/tmp/hris-gobff/specs/t21-fix.md` | – | running |
| T9 | T9 | claude:sonnet (orca) | 6e0bb90 → 56fe340 | `go test -race ./...`; vet; `go tool golangci-lint run` 0 issues; sqlc diff; govulncheck clean; contract gate | 0 | succeeded; orchestrator rerun: platform/activity and platform/rbac ok. Decisions: generator writes `permissions_gen.go`; `auth.RegisterJobs`; River unique job; lock namespace 7302001 (T11, T12 use it); auth Redis slot 5, T10 takes 6. Worker used `sed -i` once and heredoc stubs (noted). For T14: email format in the validator, `CORS_ORIGINS` and `COOKIE_DOMAIN` into platform/config, the dbtest slot list |
| fix be | T9 | claude:sonnet (orca) | 56fe340 | follow-up `/tmp/hris-gobff/be-msg4.md` | – | running; refresh answers the contract AuthSession (no `accountId`); origin guard refuses only a present foreign Origin, because the BFF sends none and BR3 authenticates it (else every production refresh and logout is 403) |
| T11 | T11 | claude:sonnet (orca) | 6e0bb90 → 1769cef | `go test -race ./internal/modules/rbac/...`; vet; gofmt; lint; sqlc diff; archtest | 0 | succeeded; orchestrator rerun: rbac ok, lint 0 issues; 81 Go tests, 401 and 403 cases in 5 files. For T14 (N6): local activity writer and role assignment rules move to platform or the user module; ISO-millis time DTOs; list window check; the rbac sqlc entry (the worker generated with a temp config). Follow-up: tree sort uses `strings.Compare`, not `localeCompare` (order differs only for non-ASCII names). Worker used `sed -i` twice and stopped its own hung test process (noted) |
| fix be | T9 | claude:sonnet (orca) | 56fe340 → 93c80ab | `go test -race ./internal/modules/auth/...`; lint 0 issues; contract gate | 0 | succeeded; orchestrator rerun: origin and AuthSession tests ok. Contract text change after the lock: the `x-guards: origin` description and the auth path descriptions; `api.gen.ts` changes only in comments, so the fe track needs no pause |
| launch be | T10 | claude:sonnet (orca) | 93c80ab | spec `/tmp/hris-gobff/specs/t10.md` | – | running; S3 client `minio-go/v7`; uploads also check the real image type (fe security finding 11) |
| T21 fixes | T21 | claude:sonnet (orca) | aca60f0 → d0b52fa | gate (886), `test:ui` (335), build, production and dev smoke of the headers; `check:audit` exit 1 | 0 (audit 1) | succeeded with a gap; orchestrator rerun: gate exit 0 (119 files, 886 tests); `check:security` exit 1: the evidence file lacks the `Findings:` and `Remediation:` lines (`scripts/check-security-quality.ts:261`), fix sent (follow-up `/tmp/hris-gobff/fe-msg1.md`). CSP: per-request nonce in production, relaxed script-src in development only, `style-src 'unsafe-inline'`, `img-src https:`. Grace key only at act-as rotation, not at sign-in. `check:audit`: 11 advisories (vite 8.3.5 critical, dev server) exist on the staging base too (orchestrator run in this worktree), not added by this branch |
| T21 evidence fix | T21 | claude:sonnet (orca) | d0b52fa → 2627b61 | `check:security` | 0 | succeeded; orchestrator rerun: `security-quality: PASS (211 changed files, 1 security scope)`. fe track settled at its security gate |
| CODE fe r1 | fe track | codex:gpt-6-luna medium (cli, read-only, review worktree at 2627b61) | 2627b61 | diff `f85de40..2627b61 -- apps/web` in 18 slices of at most 10 files (`/tmp/hris-gobff/code-fe-r1/`) | – | running |
| CODE fe r1 | fe track | codex:gpt-6-luna medium (cli, read-only) | 2627b61 | 18 slices, 4 attempts (13 BLOCKED at attempt 1, L557); record `docs/reviews/2026-12-21-be-golang-bff-code-fe-r1.md` | 0 | REVISE: A1 accepted (16 `as unknown as` and 13 `as never` casts, FT01; the runtime-parse part rejected, Zod only for forms); A2 accepted (stale 401 clears a newer session); 5 rejected with evidence; s01/F2 accepted risk (low) |
| fix fe | CODE fe r1 | claude:sonnet (orca) | 2627b61 | spec `/tmp/hris-gobff/specs/code-fe-r1-fix.md` | – | running |
| T10 | T10 | claude:sonnet (orca) | 93c80ab → 32ef612 | `go test -race ./internal/modules/me/... ./internal/platform/storage/... ./internal/platform/config/... ./internal/archtest/...`; lint 0 issues; sqlc diff; govulncheck clean | 0 | succeeded with a regression; orchestrator rerun: me and storage ok. Choice 1 (store the raw upload, no re-encode) keeps EXIF and GPS that sharp dropped (`origin/staging apps/api/src/lib/image.ts`): fix sent (`/tmp/hris-gobff/be-msg5.md`: decode, EXIF orientation, resize 512/800, photo JPEG 80, signature PNG). For T14: me Redis slot 6, validator rejects unknown query keys, `time.Time` format, not-ported cross-module act-as calls and the notification helper tests. Worker used `sed -i` once (noted) |
| fix be | T10 | claude:sonnet (orca) | 32ef612 → 987db95 | `go test -race ./internal/modules/me/...`; lint 0 issues; govulncheck; sqlc diff | 0 | succeeded; orchestrator rerun: me ok. Decode, EXIF orientation, resize 512/800, photo JPEG 80, signature PNG; no source metadata stored; `golang.org/x/image` v0.49.0; 40 MP decode guard (500 IMAGE_PROCESS_ERROR) |
| fix fe | CODE fe r1 | claude:sonnet (orca) | 2627b61 → 24026a1 | gate (890), `test:ui` (335), `check:security` PASS | 0 | partly done; orchestrator rerun: shell.guard and bff-contract-types 17 pass; `bffCall` typed from the contract, one cast with a reason comment stays. Seven single casts after `unwrapBff` remain (s09/F1-F3, s08a/F5-F6): follow-up `/tmp/hris-gobff/fe-msg2.md` |
| merge | T14 prep | orchestrator | 987db95 → d0e64f2 | `git merge --no-ff` of `-be-rbac`, `-be-user`, `-be-activitylog`; `go build ./...`; `go vet ./...` | 0 | no conflict |
| launch be | T14 unit 1 | claude:sonnet (orca) | d0e64f2 | spec `/tmp/hris-gobff/specs/t14a.md` | – | running; wiring, N6, role rules, config, validator email format, dbtest slots, `/health` (kept as the TS API had it, outside the contract, exempt from the BFF credential), `go mod tidy`. Unit 2 (parity tests) follows |
| fix fe | CODE fe r1 | claude:sonnet (orca) | 24026a1 → 1867c23 | `rg -n "unwrapBff\(.*\) as "` no hit; gate (890); `test:ui` (335) | 0 | succeeded; orchestrator rerun: `rg` no hit, `bunx tsc --noEmit` exit 0. Worker used `sed -i` once (noted). Orchestrator slip: one `npx -y tsc --version` (npx is not allowed; no file changed) |
| CODE fe r2 | fe track | codex:gpt-6-luna medium (cli, read-only) | 1867c23 | delta in 4 slices; record `docs/reviews/2026-12-21-be-golang-bff-code-fe-r2.md` | 0 | REVISE: A1 and A2 confirmed; r2b/F1 accepted (postFile cast), r2c/F1 low accepted; 4 rejected with evidence; follow-up for T23: older rbac response parsing |
| fix fe | CODE fe r2 | claude:sonnet (orca) | 1867c23 → bfe3df2 | `rg -n "postFile\(.*\) as "` no hit; gate (891); `test:ui` (335); `check:security` PASS | 0 | succeeded; orchestrator rerun: address and contract-type tests 4 pass. One cast stays at the fetch boundary of `postFile` with a reason comment |
| CODE fe r3 | fe track | codex:gpt-6-luna medium (cli, read-only) | bfe3df2 | delta, 1 slice; record `docs/reviews/2026-12-21-be-golang-bff-code-fe-r3.md` | 0 | APPROVED; fe track settled (security PASS, CODE APPROVED). T21 visual check stays for O7 |
| T14 unit 1 | T14 | claude:sonnet (orca) | d0e64f2 → ece3e98 | `go test ./...` (24 packages); vet; gofmt; lint 0 issues; sqlc diff; oapi-codegen no diff; `go mod tidy`; govulncheck clean | 0 | checkpoint; orchestrator rerun: `go test -race -count=1 ./...` exit 0 (24 ok), `packages/contract gate` exit 0. Decisions: password rules stay user-only (TS parity), role assignment rules differ by design (only two helpers shared), strict query stays in me, `jsontime` type mapping in apps/api oapi-codegen.yaml fixed a `...05Z` time bug, clone name `rbacmodule`. Accepted difference: the validator email message is the Zod default text (status and code equal; the web form checks first). AC12 decision: check the compiled graph (`go list -deps -test`), not `go list -m all` (gorilla/mux and httprouter appear only as test or pruned module deps). Worker used `sed` once and a heredoc append (noted) |
| launch be | T14 unit 2 | claude:sonnet (orca) | ece3e98 | spec `/tmp/hris-gobff/specs/t14b.md` | – | running; route table test against the contract, AC12 on the compiled graph, ported-tests inventory |
| T14 unit 2 | T14 | claude:sonnet (orca) | ece3e98 → 08dfe5e | `go test -count=1 ./...`; `-race` on parity and app; lint 0 issues; vet; gofmt | 0 | succeeded; orchestrator rerun: parity and app ok with `-race`. Route table 238 subtests (BFF credential 401, no token 401, permission 403 with the TS message, guards), reverse check (runtime 404 per unlisted method plus a go/ast scan of route patterns), AC12 on the compiled graph, `ported-tests.txt` 107 lines. Handler wiring moved to `internal/app`. No module gap found. Finding: no Go seed program after T15 → N7 (2). Worker used `cp` and a probe `sed` (noted) |
| launch be | T15 unit A | claude:sonnet (orca) | 08dfe5e | spec `/tmp/hris-gobff/specs/t15a.md` | – | running; `cmd/seed` port with the SEED_TARGET_DB guard, idempotent RBAC base, Super Admin, AC10 sign-in test (N7) |
| T15 unit A | T15 | claude:sonnet (orca) | 08dfe5e → 6d8743e | `go test -count=1 ./...` (26 packages ok); vet; gofmt; lint 0 issues; sqlc diff | 0 | succeeded; orchestrator rerun: `go test -count=1 ./internal/seed/ ./internal/app/` exit 0. AC10 tests: the seeded Super Admin signs in, and a hash written by the current API signs in. Choices: RBAC base is create-only (TS parity), Super Admin is an upsert by email, the whole seed runs in one transaction, the production password refusal comes before any write, no `.env` load, flag `--rbac-only` |
| launch be | T15 unit B | claude:sonnet (orca) | 6d8743e | spec `/tmp/hris-gobff/specs/t15b.md` | – | running; inventory test on the parent first, then delete the TS backend, Go scripts in `apps/api/package.json`, CI backend jobs, check-parity and check-security-quality on Go and the spec, `turbo.json` |
| T15 unit B | T15 | claude:sonnet (orca) | 6d8743e → ad44aa2 | parent inventory test `go test ./internal/parity/...` exit 0; `apps/api gate` exit 0; `apps/api test` (`go test -race`) exit 0; `bun test scripts/__tests__` 225 pass; `check-parity --strict` 0 error; AC15 rg no hit, `zod` positive control hits `packages/shared`; govulncheck clean | 0 | succeeded; orchestrator rerun: `apps/api gate` exit 0, `check-parity --strict` exit 0, `bun test scripts/__tests__` 225 pass, AC15 rg exit 1 with the positive control. CI job names kept. `actions/setup-go` pin `4469467` is a real tag but v6.0.0, not the v6 head (v6.5.0 `924ae3a`): T16 fixes it. Choices: BSEC001 is a file-level text rule (route tests prove each handler), BSEC005 dropped (River typed args), the old inline-enum check removed, govulncheck is a separate CI step, backend-migration runs `up` and `status` only. Expected: `apps/web typecheck` fails on the one `@hris/api/client` import until O7 merges fe. For T25: legacy `apps/api/docs`, `.env.example`, `README.md`, `docs/testing/ci.md`. `check-golden-fixtures` `GOLDEN_DIR` never existed in HRIS (pre-existing, not T15). Transcript: one gate run piped with `pipestatus` exit capture, one no-op heredoc; no write slip |
| launch be | T16 security S1 | claude:sonnet (orca) | ad44aa2 | spec `/tmp/hris-gobff/specs/t16-s1.md` | – | running, read-only; platform, auth, app, cmd, seed, migration, CI pins, check-security-quality BSEC rules on Go |
| launch be | T16 security S2 | claude:sonnet (orca) | ad44aa2 | spec `/tmp/hris-gobff/specs/t16-s2.md` | – | running, read-only; modules me, rbac, user, activitylog, master. A continuation writes the evidence file and the accepted fixes after the dispositions |
| T16 security S1 | T16 | claude:sonnet (orca) | ad44aa2 | read-only; `go build`, `go vet`, golangci-lint 0 issues, govulncheck clean | 0 | checkpoint: 0 high, 5 medium, 8 low (`/tmp/hris-gobff/be/sec-s1.md`) |
| T16 security S2 | T16 | claude:sonnet (orca) | ad44aa2 | read-only; `go vet`, golangci-lint 0 issues, govulncheck clean; 55 routes | 0 | checkpoint: 0 high, 3 medium, 4 low (`/tmp/hris-gobff/be/sec-s2.md`) |
| dispositions T16 | T16 | orchestrator | ad44aa2 | claims checked against Go and `6d8743e` TS | – | New O-F1 (medium): the TS `sanitizer` middleware (NUL byte and 2000-character query values → 400, unknown mutation Content-Type → 415) has no Go port. Unit A fixes: O-F1, S1-F1 global limiter (TS parity), S1-F2 River ByState without `completed` (AC16), S1-F3 default 1 MiB body limit, S1-F11 60 s request deadline (TS parity), S1-F8 IPv6 zone, S1-F4 seed dev password only on explicit development or test, S1-F5 lowered to low (the T14 route-table test is the gate; BSEC001 regex fix), S1-F13 setup-go → v6.5.0 `924ae3a`. Unit B fixes: S2-F1 self checks against the real actor too, S2-F3 decode budget and semaphore, S2-F4 list window, S2-F5 Go guard (contract maxItems and maxLength → T23), S2-F6 control characters in descriptions. Accepted low: S1-F6, S1-F7, S1-F9, S1-F10, S1-F12, S2-F7 (deploy notes → T25). Open for the user: S2-F2 (pre-existing, `user:update` resets a stronger account's password) |
| launch be | T16 fix unit A | claude:sonnet (orca) | ad44aa2 | spec `/tmp/hris-gobff/specs/t16-fa.md`; dispositions `/tmp/hris-gobff/be/t16-dispositions.md` | – | running |
| decision S2-F2 | T16 | user | ca5166f | AskUserQuestion | – | Fix in T16 unit B: a non-system actor manages only an account whose keys are all held by the actor (the role-assignment subset rule), 403 otherwise. A deliberate BR1 difference; T25 updates `docs/modules/rbac` |
| T16 fix unit A | T16 | claude:sonnet (orca) | ad44aa2 → 0baddf8 | `apps/api gate` exit 0; `apps/api test` exit 0 (26 ok); `bun test scripts/__tests__` 231 pass; `check-parity --strict` 0 error; `check:workflow` 0 error; RED run per item | 0 | checkpoint (unit A complete); orchestrator rerun: `go test -race` on app, httpx, middleware, auth, seed exit 0. Commits 5d23a75, 115dfe4, f3cfd63, 94620e6, bdbac0f, 0baddf8. Choices: chain BFFCredential → ClientIP → Timeout 60 s → Sanitize → global RateLimit → DefaultBodyLimit 1 MiB (TS order; /health outside); the two upload paths are exempt from the 1 MiB default and keep their own limits (a new upload route must join `uploadPaths` in app.go); seed refuses the public password unless NODE_ENV is development or test and checks a configured password with the password rules; BSEC001 still needs a literal pattern. Gap: a passed deadline answers 500, TS answered 504 → unit B. Two no-op shell slips (`sed` on /dev/null, an empty heredoc append) |
| launch be | T16 fix unit B | claude:sonnet (orca) | 0baddf8 | spec `/tmp/hris-gobff/specs/t16-fb.md` | – | running; S2-F1, S2-F2 (user decision), S2-F3, S2-F4, S2-F5 Go guard, S2-F6, 504 mapping, then the evidence file and check:security |
| T16 fix unit B | T16 | claude:sonnet (orca) | 0baddf8 → d648fa5 | `apps/api gate` exit 0; `apps/api test` exit 0 (26 ok); `bun test scripts/__tests__` 231 pass; `check-parity --strict` 0 error; `check:security` PASS (273 files); RED run per item | 0 | succeeded; orchestrator rerun: `check:security` exit 0 (PASS, 273 files), `go test -race` on user, rbac, me, platform/activity, platform/httpx exit 0. Evidence `docs/reviews/2026-12-21-be-golang-bff-be-security.md` `Status: PASS` (c87c4b6, d648fa5). Fixes 8 commits a8bdd9d … 14872ab: 504 on a passed deadline, control characters stripped, page window on two lists, list size guards, decode budget 160 MiB and 2 decode slots (over the cap now 422, was 500), S2-F1 pre-check on the real actor, S2-F2 subset rule on profile, role, status, reset-password and rbac account role (sqlc queries return the target keys; updateProfile now rechecks under the lock). Hard delete has no key rule: it needs a SUSPENDED account, and suspension has the rule (low residual: a weaker actor can delete an account that a system actor suspended). Worker used `sed -i` for a few one-line edits (noted). Track `be` security checkpoint settled |
| CODE be r1 | be track | codex:gpt-6-luna medium (cli, read-only) | d648fa5 (review worktree `review-gobff` detached) | 47 slices of at most 5 files and about 1100 lines, `f85de40..d648fa5`, generated files out; old TS API snapshot at `/tmp/hris-gobff/ts-api` for BR1 checks; specs `/tmp/hris-gobff/code-be-r1/` | – | running, 4 in parallel |
| CODE be r1 | be track | codex:gpt-6-luna medium (cli, read-only) | d648fa5 | 47 slices, all exit 0; s40 BLOCKED and s46 partial read rerun as attempt 2, both APPROVED; review worktree clean after the run | 0 | APPROVED (only low open). 34 APPROVED, 12 REVISE, 1 BLOCKED. 4 high and 9 medium claims rejected with evidence (record `docs/reviews/2026-12-21-be-golang-bff-code-be-r1.md`): activitylog retry, multipart nil form, empty position order (contract `minItems: 1`), developer role (`assertRoleAssignable`), limiter order (fixed in 115dfe4), BSEC001 (S1-F5), seed Role by slug (TS parity), inventory targets. Accepted low: act-as resume race, unchecked optional access claims, S3_ENDPOINT path (T25 deploy note), test SQL helper, duplicate Go test names. Slip: the attempt-2 prompts came from `sed` (L282). Track `be` settled |
| self-review BE | T16 | orchestrator | d648fa5 | `backend-security-review` checklist in S1 and S2; evidence `Status: PASS`; CODE be r1 APPROVED | – | done; BE hand-off (T32) is the O7 merge below |
| self-review FE | T21 | orchestrator | bfe3df2 | `frontend-security-review` checklist; evidence `Status: PASS`; CODE fe r3 APPROVED | – | done except the T21 visual check (O7); FE hand-off (T22) is the O7 merge below |
| O7 merge | T32, T22 | orchestrator | eb04e3c → 9786d44 | `git merge --no-ff --no-edit` of `refactor/be-golang-bff-be` (0138899) then `refactor/be-golang-bff-fe` (9786d44); no conflict | 0 | The textual merge left `bun.lock` invalid (`--frozen-lockfile` failed). A plain `bun install` re-resolved hundreds of packages, so it was discarded. a2d7964 starts from the fe lockfile and lets bun drop the 23 packages of the deleted TS API; `--frozen-lockfile` then exit 0 |
| O7 baseline | – | orchestrator | a2d7964 | `check:bun`; `apps/api gate`; `packages/contract gate`; `packages/shared gate`; `apps/api test` (be slot: `.env` and `.env.test` copied from `gobff-be`, the brill files saved in `/tmp/hris-gobff/brill-env-backup/`); `check-parity --strict`; `bun test scripts/__tests__`; `apps/web gate`; `test:ui`; `apps/web build`; `check:security`; `check:audit` | 1 | All exit 0 except `check:audit`: api gate ok; contract 11 tests; shared 311 tests; api test 26 packages ok; parity 0 error; scripts 231 pass; web gate 891 tests; test:ui 335; build ok; `check:security` PASS (448 changed files, 2 scopes). `check:audit` exit 1: vite GHSA-p4f5 (critical), ws GHSA-37g9 (high), semver 6.3.1 GHSA-rfgr, minimatch GHSA-c859 and GHSA-3924 (low, 11.0.9 via `openapi-typescript` in `@hris/contract`). The PR #3 lockfile (`chore/deps-audit`) already holds vite 8.3.7, ws 8.23.0, semver 6.3.2, minimatch 11.0.10, and the GHSA-c859 ignore: merge `staging` after PR #3 merges, then rerun. fe finding 11 (verify after the merge) is covered by the be security review: BFF credential first and client IP only after it (S1 checklist), magic bytes and size before decode (S2), `ACT_AS_BLOCKED` on the me writes (S2) |
| T21 visual check | T21 | orchestrator | c08faf3 | Go API (`go run ./cmd/api`, dev DB `hris_gobff_be` seeded with `cmd/seed`, Redis 6380/8) and `vite dev` (BFF session Redis 6380/13, shared BFF secret in `/tmp`); Orca browser | 0 | done. `/` → `/login?next=%2F` (AC18); Super Admin sign-in; dashboard, user list (empty: the actor and the developer Role are left out, as in TS `user.service.ts:93`), profile; "Simpan Profil" wrote `users` and the activity log `UPDATE Updated profile` (CSRF → BFF → API); browser cookies: the only HRIS cookie is `__Host-hris_session` (HttpOnly, Secure, SameSite=Lax, 64 characters), no token in `document.cookie` or Web Storage (AC3). Screenshots in `/tmp/hris-gobff/visual/shots/` |
| CODE branch r1 | branch | codex:gpt-6-luna medium (cli, read-only) | c08faf3 | 4 seam slices (request and errors, auth flow, uploads, CI and turbo); record `docs/reviews/2026-12-21-be-golang-bff-code-branch-r1.md` | 0 | REVISE. Accepted b4 F1 (stale `@hris/api` dependency in `apps/web/package.json` made web turbo tasks build Go). Rejected b2 F1 (no API response header leaves `createApiClient`; no refresh cookie in the browser), b3 F1, b3 F2 (same three image types both sides, bytes checked in the API) |
| fix b4-F1 | branch | claude:sonnet (orca) | c08faf3 → 69e7bd6 | `bun install --frozen-lockfile`; `rg "@hris/api" apps/web` none with a positive control; turbo dry run has no @hris/api task; web gate 891; web build | 0 | succeeded; orchestrator rerun: frozen install exit 0, rg exit 1, dry run `@hris/contract#build @hris/shared#build @hris/web#gate` |
| CODE branch r2 | branch | codex:gpt-6-luna medium (cli, read-only) | 69e7bd6 | delta plus the r1 record; record `docs/reviews/2026-12-21-be-golang-bff-code-branch-r2.md` | 0 | APPROVED; the reviewer accepted the three rejections. O7 done except `check:audit` (waits for PR #3) |
| T23 unit B | T23 | claude:sonnet (orca) | 4fe560d → d23e4c2, 4210bc5 | `packages/contract gate`; `apps/api gate`; `apps/api test`; `turbo typecheck @hris/web`; `check-parity --strict`; RED per bound | 0 | succeeded; orchestrator rerun: `go test ./internal/contract/` ok. S2-F5 contract bounds: `maxLength: 100` on the search of `GET /api/app/master/users` and `GET /api/app/users` (a deliberate BR1 difference, was 2000 through the sanitizer), `maxItems` on `RequestRolePermission.permissions` and `RequestPositionOrder.ids` (500). Follow-up 4210bc5: the contract test compares the permission cap with `len(rbac.Keys)`, so a catalog key added without a raise fails CI (the literal 12 came from the orchestrator spec) |
| T23 unit A | T23 | claude:sonnet (orca) | 4210bc5 → 09d5851, then 2e56a9b, 265fe53, 410804b | `packages/shared gate`; `turbo typecheck @hris/web`; `apps/web gate` (870); `test:ui` (335); `apps/web build`; `check-parity --strict`; `rg "z\.object"` lists 8 form files, each with `satisfies` | 0 | succeeded; orchestrator rerun: `bun install --frozen-lockfile`, `packages/contract gate`, `packages/shared gate`, `turbo typecheck @hris/web`, `test:ui` 335, `check-parity --strict`, all exit 0. `packages/shared` keeps 8 form or URL-filter schemas bound to the generated request types with `satisfies`; wire schemas, the ERP helper leftovers without importer, and the permission registry copy are deleted; the web reads `@hris/contract` (alias file `apps/web/src/lib/contract-types.ts`); Zod response parsing removed from every service (`rbac-response.ts` gone, the CODE fe r2 r2d follow-up). Orchestrator decision: the contract test that compared the catalog with the old registry was a migration proof and is removed; `@hris/shared` now depends on `@hris/contract`, not the reverse. Risk (low): the BFF no longer strips unknown fields from API answers; the Go DTOs carry no password or hash (T16 S2). For T24-T25: stale mentions of `packages/shared/src/rbac/permissions.ts` in `packages/contract/permissions.yaml` line 2, `apps/api/docs/**`, and `backend-auth` |
| merge PR #2 | Job 1 | orchestrator (user go-ahead "Saya yang merge sekarang") | fdd3da6 | POLICY.md manual merge rule: not draft, base `staging`, `check-protected-branch` exit 0, `ci-ok` pass; head adds only the r3 record and ledger rows after 4dd1a54; the r3 finding was rejected with evidence (`notification.routes.test.ts` exists at 4dd1a54) | 0 | `gh pr merge 2 --merge` → `f930de7` on `staging` |
| deps-audit r3 | Job 3 chore | codex:gpt-6-luna medium (cli, read-only) | 67d98ef | delta `42c3ff9..67d98ef` (evidence file, Record text) | 0 | APPROVED; needed because 67d98ef changed plan text outside the ledger rows (POLICY.md item 3) |
| deps-audit merge staging | Job 3 chore | orchestrator | 67d98ef → 93d4c4b | conflict in `backend-dev-flow/references/dependencies.md` (PR #2 dropped the `googleapis` row, deps-audit changed the `exceljs, csv-parse` row): staging layout plus the `csv-parse` row; `bun install --frozen-lockfile`, `check:audit` (0 found, 2 ignored), `check:skills`, `bun test scripts/__tests__` 269 pass | 0 | pushed |
| deps-audit r4 | Job 3 chore | codex:gpt-6-luna medium (cli, read-only) | 93d4c4b | merge diff against the staging parent (890 lines) | 0 | attempt 1 REVISE (F1: `base64-js` left `bun.lock`), read 300 of 890 lines; F1 rejected: only `buffer@5.7.1` under the exceljs tree needed it, absent at 42c3ff9 too. Attempt 2 read all ranges: APPROVED |
| merge PR #3 | Job 3 chore | orchestrator (same go-ahead) | 93d4c4b | `ci-ok` pass with all 8 jobs on 93d4c4b; head is the approved commit | 0 | `gh pr merge 3 --merge` → `a1cea4b` on `staging` |
| merge staging | – | orchestrator | 4fe560d.. → ef22748 | conflicts: `apps/api/package.json` (Go version kept), `apps/api/src/lib/csv.ts` (stays deleted), `scripts/check-security-quality.ts` and its test (Go version kept; PR #2 emptied `GLOBAL_LOOKUP_READ_ROUTES` for TS routes, HRIS has no global lookup route), `bun.lock` (branch lockfile, vite pinned to 8.3.7 as on staging, then `bun audit fix`: minimatch 11.0.10, semver 6.3.2, ws 8.23.0) | 1 | `check:audit` exit 0 (2 ignored); `--frozen-lockfile` 0; scripts 249 pass; `check-workflow` 0; parity 0; web gate 870; `test:ui`; build; shared and contract gates. `check:skills` exit 1: 395 dead paths in 27 skills that cite the deleted TS API (T24, T25 scope; CI runs `check:skills` in the `workflow` job). For T24: the skills that name `GLOBAL_LOOKUP_READ_ROUTES` (`backend-security-review`, `rules/security.md`) |
| T24-T25 roster | T24, T25 | user decision | 44bf975 | doc author for T24–T25 changes from this session to `claude:sonnet` Orca workers; the doc review stays `codex:gpt-6-luna` medium with a closer read of skill text. Split into five groups, not three: `backend-dev-flow` alone has 147 dead paths in 14 files (L215) | 0 | groups: docs-be1 (`backend-dev-flow`), docs-be2 (other `backend-*`), docs-xt (cross-track and flow skills), docs-fe (`frontend-*`), docs-root (`AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `docs/ai-development-flow.md`, `docs/testing/`, `docs/conventions/`) |
| T24-T25 launch | T24, T25 | claude:sonnet (orca) ×6 | 4ad2b17 | six groups, not five: the cross-track group split into xt1 (import-pipeline, export-csv, file-upload, print-report, sheet-sync) and xt2 (flow skills), about 150 dead paths each side. Dispatches: be1 `ctx_16421653f740`, be2 `ctx_4194bcc6d494`, xt1 `ctx_33d27817410a`, xt2 `ctx_5de20c01f117`, fe `ctx_06f2f6495ed1`, root `ctx_b438e749bf39`; worktrees `gobff-docs-<group>`; specs `/tmp/hris-gobff/docs/spec-<group>.md` | – | running |
| T24-T25 docs-xt2 | T24, T25 | claude:sonnet (orca) | 4ad2b17 → 46d0de3 | 8 commits: orchestrator, feature-*, bug-fix, branch-finish, module-documentation, github-tracking, lessons-learned, start-feature; goose migration phases in O4, Go worktree env | 0 | succeeded; orchestrator check: worktree clean, only its paths, no stale-stack hit, `migrate down` exists in `apps/api/cmd/migrate` |
| T24-T25 docs-root | T24, T25 | claude:sonnet (orca) | 4ad2b17 → e6a069f | 9 commits: AGENTS.md (31,993 bytes), CLAUDE.md, GEMINI.md, prompt templates, flow §6.2/§6.3/§6.4, docs/testing, docs/conventions, docs/team.md; alignment note sent mid-run with the xt2 choices | 0 | succeeded; orchestrator check: worktree clean, 20 files all in its paths, `*-fe-uit.md` untouched, check-workflow 0 |
| T24-T25 docs-be2 | T24 | claude:sonnet (orca) | 4ad2b17 → 8a4c228 | 10 commits: nine `backend-*` skills and `backend-verify/scripts/backend-verify.ts` steps for Go | 0 | succeeded; its claim that `sop-gate.yml` runs `vulncheck` at the root is wrong (`working-directory: apps/api`, lines 208-209); backend-verify script tests 5 pass |
| T24-T25 docs-be1 | T24 | claude:sonnet (orca) | 4ad2b17 → 2a2ab5b | 1 commit, 17 files: `backend-dev-flow` and the rule catalog for Go; G10 retired; global-lookup exception removed from S01 | 0 | succeeded; kept running for unit 2 (rule ID reconciliation) |
| T24-T25 docs-xt1 | T24 | claude:sonnet (orca) | 4ad2b17 → 9af884e | 6 commits: file-upload (real reference: `apps/api/internal/modules/me/`, `apps/web/src/app/api/files/`), import-pipeline, export-csv, print-report, sheet-sync as `Pattern (no HRIS implementation yet)` | 0 | succeeded; disclosed one failed `sed -i.bak` call that changed no file (no `.bak` left) |
| T24-T25 docs-fe | T25 | claude:sonnet (orca) | 4ad2b17 → 6c2ec8b | 11 commits: all `frontend-*` skills, frontend rule catalog, `frontend-verify/scripts/verify-greps.ts` | 0 | succeeded; worktree clean, only its paths |
| T24-T25 merge | T24, T25 | orchestrator | 7aebbee | `git merge --no-ff` of docs-be1, be2, xt1, xt2, root, fe; no conflict; `check:skills` exit 0 (10652/11000 characters, 0 error, was 395 dead paths); `check-workflow` 0; `bun test scripts/__tests__` 249 pass; no Prisma/Hono/BullMQ/`apps/api/src` hit in `.agents/skills` outside `History:` sentences, positive control 4 hits | 0 | merged; unit 2 sent to docs-be1: rule ID citations and checker mappings disagree across groups (archtest → A01 vs A04, J08 retired vs kept) |
| T26 | T26 | orchestrator (ARC) | 34564f5 → this commit | ADR 0031–0034 `Accepted`; status lines added or changed on 0001, 0003, 0005 (superseded), 0011, 0022 (superseded), 0002, 0012 (BullMQ part superseded); README table rows agree; `docs/product-context.md`: permission catalog path, BFF, server function, session cookie terms, contract boundary; PRD platform row `implemented`, `Next: -` | 0 | every link this commit adds resolves; pre-existing: `docs/prd/README.md` keeps about 200 ERP rows whose plan and module links do not exist in HRIS, and `docs/architecture/README.md` lists 7 ERP ADRs whose files are gone (present on `origin/staging`; not in T26 scope) |
| T24-T25 docs-be1 unit 2 | T24, T25 | claude:sonnet (orca) | 7aebbee → 69e7730 → merge b253606 | rule ID reconciliation: 1074 citations checked; `rules/typescript-code.md` renamed `rules/go-code.md`; archtest/depguard → rule mapping aligned in `backend-code-review`, `gate-protocol.md`, `docs/conventions/architecture-tests.md` (`nothing-imports-cmd` → A04, `no-http-framework` → A06); J08 kept live in `backend-jobs`; D07, C03 citations; no catalog row changed | 0 | succeeded; after merge `check:skills` 0 error (10652/11000), `check-workflow` 0, scripts tests 249 pass, skill script tests 56 pass |
| DESIGN docs r1 | T24–T26 | codex:gpt-6-luna medium (cli, read-only, review worktree at b253606) | b253606 | 160 changed docs files (21,440 lines; ADR bodies with only a status line and the PRD row excluded), 33 slices of at most 5 files and 1,000 lines; old text copies in `/tmp/hris-gobff/docs-review/old/` | – | running |
| DESIGN docs r1 result | T24–T26 | codex:gpt-6-luna medium | b253606 | 33 slices; s21, s29, s31 BLOCKED (partial read), re-run as halves: APPROVED; 36 findings (9 high, 24 medium, 3 low) | 1 | REVISE; record `docs/reviews/2026-12-21-be-golang-bff-design-docs-r1.md` |
| docs fix r1 | T24–T26 | claude:sonnet (orca) `ctx_88564fcadbb3` | 983cafc → merge 411ec00 | 6 accepted and fixed (b57183c, 87f828b, 63d0673, 33cdb1e, cff7d9b, 846f24c); 27 rejected with code evidence; 3 process notes | 1 | succeeded; orchestrator rechecked the high rejections (storage methods `deps.go:29-33`, `deleteObject`, `queryClient.query`) |
| lessons restore | T24–T25 | claude:sonnet (orca) `ctx_09967bf0978d` | 983cafc → merge f361590 | orchestrator found `lessons.ts check` at 53 errors: the rewrite deleted 51 folded lesson lines (2 errors, L192 and L384, predate the branch: `docs/qa/template.md` never existed in HRIS). 29 restored in Go/BFF form, 22 retired with new entry files (user-approved option via orchestrator) | 1 | succeeded; `lessons.ts check` leaves only L192, L384 |
| QA T29 white box | T29 | claude:sonnet (orca) `ctx_c7f309e32d47` | b253606 | 22 rows (BR1–BR16, X1–X6) all PASS; 3 low notes (WB3 bind default only, WB10 drift is a gate command, WB16 source-level SSR proof); security evidence both PASS; CODE reviews be r1, fe r3, branch r2 APPROVED | 0 | succeeded; orchestrator rechecked 7 test names with rg |
| QA-F1 fix | T28/T29 | claude:sonnet (orca) `ctx_5cd80cf8bafd` | f361590 → 973c96e → merge 84da160 | found by the lessons worker (L395): a RESTRICT foreign key fails with SQLSTATE 23001 (proved on Postgres 18.4), rbac mapped only 23503, so a delete racing a new reference answered 500 (TS: 409 via P2003/P2039). `isReferencedViolation` maps both in DeleteRole, DeletePosition, HardDeleteDivision (division: 500 → 409 also differs from TS, a race path only); RED 4 subtests 500, GREEN 409; rbac and user tests pass; apps/api gate 0 | 1 | succeeded; orchestrator reran the test: ok |
| round 2 reviews | T24–T26, QA-F1 | codex:gpt-6-luna medium (cli, read-only, review worktree at 84da160) | 84da160 | CODE on the QA-F1 diff (131 lines); DESIGN r2 on the docs delta (509 lines); DESIGN r2 on the 22 retired lesson entries (704 lines) | – | running |
| round 2 result | T24–T26, QA-F1 | codex:gpt-6-luna medium | 84da160 | code APPROVED; docs-F1 rejected (report routes are POST with up to 50,000 ids, S06); docs-F2 accepted low, wording fixed in 4a0d618; lessons-F1 rejected (`dbtest.go:102-103` refuses only a template without `_test`) | 0 | APPROVED; record `docs/reviews/2026-12-21-be-golang-bff-design-docs-r2.md` |
| QA T28 black box | T28 | claude:sonnet (orca) `ctx_926bff4b3afe` + orchestrator browser cases (AC3, AC18) | 983cafc | 26 rows: 24 PASS; BB14 (AC8) FAIL: the activity log has no IP column; BB20 (AC13) FAIL: a handler with a wrong response type builds (`httpx.WriteSuccess` takes `any`, production handlers do not implement the strict interface) | 2 | done; evidence `.design-board/qa/be-golang-bff/bb/` and `.../browser/` |
| AC8, AC13 user decisions | T28 | user | – | AC8 reworded: the sign-in IP in `refresh_tokens.ip` is the IP the BFF saw, browser `X-Forwarded-For` ignored (no code change). AC13 reworded: a response validator in the route test env fails the test; ADR 0032 §2 amended. Clarifications QA-1, QA-2 | – | recorded |
| QA-F2 launch | T28 (AC13) | claude:sonnet (orca) `ctx_ea6b89e7b26c`, worktree `gobff-fix-respval`, private Redis 6381 | 4a0d618 | kin-openapi response validator wired into every route test package | – | running |
| incident: Redis flush | T28 | orchestrator | – | the black box worker ran the full `go test` with `.env.test` `REDIS_DB=1`; the suite flushed indexes 1–13, the dev API (8) and the BFF sessions (13) included. Fix: dev API index 14, BFF index 15 (gitignored env files). Rule exists: L555 | – | lesson guard pending |
| incident: unquoted heredoc | T28 | orchestrator | – | an unquoted heredoc in a QA spec ran its backticked commands in `brill` (`git diff`, `git apply -R` on an empty patch, `go list`, `go test`); nothing changed. Specs rewritten with quoted heredocs. Rule exists: L119, L282 | – | lesson guard pending |
| lessons | T28, T24–T25 | orchestrator | – | L577 new (a skill rewrite deleted folded lesson lines; docs track checks now run `check:skills` and `lessons.ts check`); owner lines improved: L119 (Write tool, QA specs), L555 (BFF index counts, use 14 and 15), L101 (re-run a BLOCKED slice as two halves) | – | done; fold due: 16 active lessons (not on this branch) |
| QA-F2 result | T28 (AC13) | claude:sonnet (orca) `ctx_ea6b89e7b26c` | 4a0d618 → 2508b14, 7a676cd, f8a4bdc, 9187f66 → merge 679e873 | `httpx/respcheck` (kin-openapi `ValidateResponse`, `IncludeResponseStatus`), `dbtest.ValidateResponses` in every route test env; first full run found 48 response mismatches: parity fixtures with non-UUID ids (fixture fix), `data: null` refused by the kin-openapi 3.0 fallback (`const: success`), statuses the API answers but the spec did not list (added with `ErrorBody`). RED: 2 positive-control tests failed with the validator off. Process note: one `cat >>` append against L532 | 0 | succeeded; orchestrator reran respcheck and `me` tests and the contract gate |
| CODE QA-F2 r1 | T28 (AC13) | codex:gpt-6-luna medium (cli, read-only, review worktree at 679e873) | 679e873 | go-F1 medium rejected (a flush carries no bytes; no `Flush` or `Hijack` in production code); spec-F1 medium accepted (`INVALID_INPUT`), plus `UNSUPPORTED_MEDIA_TYPE` found by the orchestrator | 1 | REVISE; record `docs/reviews/2026-12-21-be-golang-bff-code-qaf2-r1.md` |
| QA-F2 fix r1 | T28 (AC13) | claude:sonnet (orca) `ctx_e92f4269871e` | 9187f66 → 499c806 → merge a234519 | two descriptions fixed, regenerated; contract gate, api gate, respcheck and contract tests, parity strict all exit 0 | 0 | succeeded |
| CODE QA-F2 r2 | T28 (AC13) | codex:gpt-6-luna medium | a234519 | delta `679e873..a234519`, 22 lines | 0 | APPROVED; loop closed |
| QA re-runs | T28 | orchestrator | 3edf802, 679e873 | BB14 (AC8 reworded): PASS on the production build (stored `::1` = BFF view, spoofed XFF ignored); `vite dev` stores `127.0.0.1` because `getRequestIP()` is undefined there (Q4, low, dev only). BB30 (AC13 reworded): the wrong response type builds, and the route test fails with the validator report | 0 | PASS; evidence `bb/ac8-recheck.txt`, `bb/ac13-recheck.txt` |
| QA report | T28, T29 | orchestrator | a234519 | `docs/qa/2026-12-21-be-golang-bff.md`: 29 BB rows (AC1–AC19 all covered; BB20 superseded by BB30), 22 WB rows PASS, security evidence PASS, findings Q1–Q9 (Q1–Q3 medium closed; Q4–Q9 low: 2 closed or accepted, 4 open for the user). Full `go test -race` at a234519: 26 packages ok, `platform/config TestLoadAppliesDefaults` fails only from the sourced env (Q8; ok with `env -i`). `backend-testing` now requires `dbtest.ValidateResponses` in every route test env | 0 | PENDING (user black box sign-off) |
| self-review QA | T30 | orchestrator | a234519 | `docs/qa/README.md` checks: every AC has a BB row; every BR and X has a WB row with an exact test name; cell counts per row checked (L517); tested code commit `a234519` precedes the report commit (L384); no secret in the report or the evidence | 0 | done |
| QA final review r1 | T30 | codex:gpt-6-luna medium (cli, read-only, review worktree at 92e5356) | 92e5356 | QA report: qa-F1 medium rejected (`docs/qa/README.md:64-65`, Q4 and Q7 are low), qa-F2 low noted (evidence folder is gitignored scratch); skills delta: skills-F1 medium rejected (header is the `lessons.ts new` shape), L577 title shortened | 0 | APPROVED; record `docs/reviews/2026-12-21-be-golang-bff-qa-final-r1.md` |
| user decisions (QA end stop) | T30 | user | 92e5356 | black box signed; Q4 fix on this branch; global statuses on every operation, then explicit statuses instead of `default` (the orchestrator showed that `default` weakens the status check); QA data deleted (Clarifications QA-3 to QA-5) | – | recorded |
| Q4 fix attempt | T28 | claude:sonnet (orca) `ctx_2a23d4779e7f` | a23baae → 7fe8179 (not merged, branch deleted) | socket fallback when `getRequestIP()` is undefined. Live check on `vite dev`: no effect. Proven cause: the Nitro vite plugin reaches the server entry through an internal hop on `127.0.0.1` with no forwarding header; the orchestrator's earlier [Likely] cause was wrong | 1 | dropped; user accepted Q4 as a dev limit; ADR 0033 §8 records it |
| QA data cleanup | T30 | orchestrator | – | `qa.noperm` suspended and hard deleted, role deleted, `QA Division` hard deleted (each 200); 0 rows remain | 0 | done |
| global statuses | T28 (AC13) | claude:sonnet (orca) `ctx_e3e2d4e00735` | a23baae → 7e311fc (RED), e00e60f → merge d5182c9 | 61 operations; RED `POST /api/auth/login Expected to contain: 400`; contract tests 14 pass, contract and api gates 0, parity strict 0, web typecheck 0, full go test ok except the env-only config test (Q8). Process note: the insertion used a bun script, not Edit (L532), insert-only | 0 | succeeded; orchestrator checked no removed type, build, spec test |
| CODE specstatus r1 | T28 (AC13) | codex:gpt-6-luna medium | d5182c9 | 1493 lines of spec sources and the guard test | 0 | APPROVED; record `docs/reviews/2026-12-21-be-golang-bff-code-specstatus-r1.md`; BB30 re-run at d5182c9 PASS |
| plan gate deviation | branch-finish §1 | orchestrator | 3332f6c | `check:plan-gate` exit 1: `778482e` changed `docs/testing/agent-transport-probes.md` (2 probe rows) before the plan approval. CI does not run the check. User decision: record the deviation, keep the history (217 commits, 19 merges, not pushed) | 0 | lesson L578; the PR lists it under deviations |
| DESIGN tail r1 | branch-finish | codex:gpt-6-luna medium | 5b5a42b | skill, lesson, and ADR delta `92e5356..5b5a42b`, 75 lines | 0 | APPROVED; record `docs/reviews/2026-12-21-be-golang-bff-design-tail-r1.md` |
| final verify | branch-finish §2 | orchestrator | 5b5a42b | check:bun 0; apps/api gate 0; contract gate 0 (14 tests); vulncheck 0 (no vulnerabilities); parity strict 0 (0 error, 0 warn); check:audit 0; check:security PASS (718 files, 2 scopes); web gate 0 (870 + 16 tests); web test:ui 0; web build 0; verify-greps no hit; go test -race at 5b5a42b in worktree gobff-qa with private Redis 6381: 26 packages ok, `platform/config TestLoadAppliesDefaults` fails only from the sourced env (Q8) and passes with `env -i`. Plan gate: deviation (row above) | 0 | Ready for PR |
| lessons close-out | branch-finish §3 | orchestrator | 5b5a42b | `lessons.ts check` ok (578 lessons: 17 active). Branch incidents with lessons: L577 (folded lines), L578 (probe rows), L119, L555, L101 sharpened; earlier rows name their lessons. Pending from earlier sessions without evidence in this session: textual `bun.lock` merge, literal catalog count, the wrong no-conflict claim for PR #2 and #3 | 0 | Lessons: L577, L578; Fold due: 17 active lessons |
| CI run 1 | branch-finish §5 | GitHub Actions (PR #4) | 59e0853 | `backend-integration` failed: `TestLoadAppliesDefaults` read `NODE_ENV=test` and `REDIS_DB=1` of the CI job; `ci-ok` failed; every other job passed. The QA report had called Q8 CI-safe without reading the workflow | 1 | lesson L579 |
| Q8 fix | branch-finish §5 | claude:sonnet (orca) `ctx_df4fcc528118` | 59e0853 → 6d0c72c → merge 532f4eb | RED `listen = 127.0.0.1:3100, want 127.0.0.1:3000`; GREEN with the CI env and with `env -i`; api gate 0 | 0 | succeeded; orchestrator reran with the CI env |
| CODE configtest r1 | branch-finish §5 | codex:gpt-6-luna medium | 532f4eb | 33-line test delta | 0 | APPROVED; record `docs/reviews/2026-12-21-be-golang-bff-code-configtest-r1.md`; QA report Q8 updated |
| DESIGN L579 r1 | branch-finish §5 | codex:gpt-6-luna medium | 5c0cea2 | l579-F1 medium rejected: every `envDefault` variable is cleared; `S3_ENDPOINT` has no default | 0 | APPROVED; record appended to `docs/reviews/2026-12-21-be-golang-bff-code-configtest-r1.md` |

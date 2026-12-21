# Backend in Go and a BFF web app — plan

Branch: `refactor/be-golang-bff` · Tier: Full · Job: refactor (platform change)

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
  44 route handlers in 17 `*.route.ts` files under `modules/auth` and `modules/application/`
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
| AC8 | BR7 | Given a browser request with `X-Forwarded-For: 1.2.3.4`, when the API writes the activity log, then the logged IP is the IP that the BFF saw |
| AC9 | BR8 | Given a cookie value copied before logout, when it is sent after logout, then the BFF returns 401 |
| AC10 | BR9 | Given the seeded superadmin hash from the current API, when it signs in on the Go API, then the sign-in succeeds; with a wrong password it fails |
| AC11 | BR10 | Given a field changed in `openapi.yaml` without regeneration, when CI runs, then the contract job fails |
| AC14 | BR12 | Given a signed-in user, when the cookie is read, then it holds an opaque ID and no token; after act-as starts, the ID differs from the one before |
| AC15 | BR13 | Given the branch head, when `apps/api` is listed, then no TypeScript API source remains and every BR1 test passes on Go |
| AC16 | BR14 | Given a refresh token row expired longer than the retention, when the periodic cleanup job runs, then the row is deleted; a row inside the retention stays |
| AC17 | BR15 | Given a key added to the catalog without regeneration, when CI runs, then the permission drift check fails |
| AC18 | BR16 | Given no session cookie, when the browser loads `/`, then the server answers with the redirect to the sign-in page before any HTML of the shell |
| AC19 | BR16 | Given a signed-in user, when a page with user data renders, then its response has `Cache-Control: private` or `no-store` |
| AC13 | BR10 | Given a handler whose response type does not match `openapi.yaml`, when the Go API builds, then the build fails |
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

### Ready

Ready: 2026-12-21, user (Mikael). Summary: Go API on `net/http` + TanStack Start BFF with a Redis session,
16 rules, 19 examples, 4 ASSUMPTION rows.

SA hand-off (solo): self-review done against `feature-discovery/references/coverage.md` §2 and §4. No
visible screen change, so no `ui.md` requirement. Open items for `ARC`: the ADRs that supersede ADR 0001
(contract) and ADR 0003 (jobs), the Go module layout per feature, the permission catalog format, the
BFF session and CSRF design, and the track split of the build. Next: ARC.

## Ledger

| Date | Phase | Agent | Result |
|---|---|---|---|
| 2026-12-21 | O3 smoke tests | Codex 0.179.0 cli reviewer; Claude 2.1.345 Orca worker | pass, pass (`docs/testing/agent-transport-probes.md`) |

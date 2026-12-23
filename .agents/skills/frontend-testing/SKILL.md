---
name: frontend-testing
description: 'Vitest tests for apps/web: logic tests for services, queries, hooks, and schemas; UI tests for components; arch tests; browser checks after a yes. Use for a frontend logic change or bug fix, a failing test, or "tambah test", "vitest error", "cek di browser".'
---

# Frontend Testing

Policy first: `docs/conventions/testing-policy.md` decides whether a change needs a test and how
much to rerun. This skill says how to write and run the test.

## What needs a test

| Scope | Approach |
|---|---|
| Services (`<feature>.service.ts`) | Test-first: exact server function call (`{ data: { params, query, body } }`) per operation, and the thrown `ApiClientError` for a failure result (FQ01, FQ07) |
| BFF server code (`session*.server.ts`, `api.server.ts`, `csrf.ts`, `csp.ts`, file routes) | Test-first: one test per decision, with a fake Redis and a fake API client (`frontend-auth/references/tests.md`, `frontend-security-review`) |
| Query factories (`<feature>.queries.ts`) | Test-first: keys nest under the feature root key; filters split keys; infinite `getNextPageParam` (FD05) |
| Feature hooks (`use.<feature>.ts`) | Test-first: READ calls the service with the params; `skipToken` blocks the inactive query; WRITE / ACTION invalidate `[FEATURE_KEY]` with `type: "all"` and set the toast atom (sign-in and logout remove `AUTH_ME_KEY` instead, FD05, FD10) |
| Mutations with `idempotency_key` | Test-first: valid UUID, one key per dialog open, new key on a changed payload, reset after success; the key stays while an outcome is uncertain (FS10, FS12, FQ07) |
| Write hooks on the outcome layer (FS12) | Test-first: server rejection, commit with a lost answer then a resend with the same key and payload, a rejected resend that stays uncertain, an identity change with zero requests, a refresh failure after the commit (FQ08, `references/patterns.md` → Mutation outcome) |
| FE schemas and converters (`*-form.schema.ts`, `toXRequest`) | Test-first: valid input, limits, Indonesian messages, converted wire body (FF02, FF04) |
| Permission gating | Test-first: `requirePermission` throws without the key, passes with it, skips before the user loads; sidebar filter hides the entry (FQ04, `frontend-auth/references/tests.md`) |
| Pure helpers (`@/lib/utils`, report selection, print builders) | Test-first: edge cases, empty input, escaping (FD08, FS03) |
| Labels (`<feature>.labels.ts`) | No runtime test. The `Record<EnumDTO, ...>` type is the test (FU07) |
| Components | Risk-based only: permission gating, submit and error states, field error mapping, keyboard flows, critical conditional rendering (FQ02) |
| Styling, layout, labels in markup | No component test. Visual evidence instead (`frontend-ui` → Verification) |
| Critical end-to-end flows | Browser verification, only after the user says yes (FQ06) |

Bug fix: write the failing test first, at the lowest layer that shows the bug. For a
presentation-only bug, write the repro steps and record visual evidence after the fix. Record
the reason when you add no component test on purpose.

## Projects and files

| Suite | Config | Files | Script |
|---|---|---|---|
| Logic | `vitest.logic.config.ts` | `**/*.test.ts` and `**/use.*.test.tsx` (JSX hook tests), arch excluded | `bun run test:logic` (in `gate`) |
| UI | `vitest.ui.config.ts` | `**/*.test.tsx` except `use.*.test.tsx`, arch excluded | `bun run test:ui` (CI job `frontend-ui`) |
| Arch | `vitest.config.ts` | `src/test/arch/*.arch.test.ts` | `bun run check:arch` (in `check`) |
| All | `vitest.config.ts` | everything | `bun run test` |

The base config sets `globals: true`, `setupFiles: ./src/test/setup.ts` (in-memory
`localStorage`, RTL `cleanup`, flush of Radix timers), `testTimeout: 30_000`, and
`maxWorkers: 2` on CI. Logic and UI suites are disjoint and together cover every test;
`scripts/__tests__/frontend-test-partition.test.ts` (`bun run test:scripts`) checks it.

- Tests live in `src/test/<module>/...`; the path mirrors `src/features/`
  (`features/master/user/user.service.ts` → `src/test/master/user/user.service.test.ts`;
  follow the folder that already exists for the module).
- Do not add colocated `__tests__/` folders under `src/features/`.
- Never put a test file in `src/app/`. The router plugin reads that folder as routes.
- A `.tsx` test and a hook test start with `/** @vitest-environment jsdom */`.
- `@testing-library/user-event` is not installed. Use `fireEvent` and `waitFor`.

## Boundaries: what to fake (FQ03)

Mock only the layer below the code under test. Use the real Query, Router, Zod, and shadcn code.

| Code under test | Mock | How |
|---|---|---|
| Service | The server functions of its feature | `vi.mock("@/features/<m>/<m>.functions", () => ({ <m>ListFn: vi.fn(), ... }))`; resolve with `{ ok: true, data }` or `{ ok: false, status, message }` |
| Server function wrapper (`api.server.ts`) | The `fetch` dependency | Pass `deps.fetch` to `createApiClient`; never start the Go API |
| Session code (`session.server.ts`) | Redis | `createFakeRedis` from `apps/web/src/test/lib/session.fixtures.ts` |
| Feature hook | The feature service | `vi.mock("@/features/<m>/<m>.service", () => ({ list: vi.fn(), ... }))` |
| Component | The feature hook module | `vi.hoisted` mocks + `vi.mock("@/features/<m>/use.<m>", () => ({ ... }))` |
| Router hooks only | `@tanstack/react-router` | `importOriginal` + override `useNavigate` / `useSearch` / `useParams` |

- The `vi.mock` factory lists every export that the import graph reads. A missing export fails
  the import.
- After you change the hooks a component calls, grep `apps/web/src/test` for the component and
  run every hit. A test in another folder can still mock the old hook (L074).
- Never mock shadcn primitives, `bffCall`, or `fetch` below a service.
- Build a fake response from a value the API really sends, typed by the contract DTO of `@/lib/contract-types`; never invent an id or key format (L275).
- Before you advance a fake timer that limits an async step, await a real promise that proves the step finished (L589).
- When a component test mocks a mutation hook, test the hook's own `onError` and `onSuccess` paths too (L294).
- No casts in fakes outside mock plumbing. If one is needed, write `// reason: ...` (FT01).

## Query and Router in tests

- Create a fresh `QueryClient` in every test with `retry: false` for queries and mutations.
  Never share one at module level; cached data leaks between tests.
- Exception: use `MakeQueryClient` from `@/lib/query` to test the removal of a server-hydrated query.
  `retry: false` hides the refetch bug (L600).
- Wrap hooks and components in `QueryClientProvider` and a jotai `Provider` with a fresh
  `createStore()`, so toast atoms and the auth store do not leak.
- Assert invalidation with `vi.spyOn(qc, "invalidateQueries")` and
  `toHaveBeenCalledWith({ queryKey: [FEATURE_KEY], type: "all" })`.
- Seed the auth store with `store.set(currentUserAtom, user)` for permission tests.
- Prefer mocking router hooks for one component. Use a memory router
  (`createMemoryHistory` + `createRouter`) only when the test must check navigation results or
  URL parsing.

## Rules

- Assert what the user or the API sees: returned data, thrown error, rendered text, calls sent.
- Assert the full call list for services: `expect(vi.mocked(fns.<m>ListFn).mock.calls).toEqual([...])`.
  Never "called at least once" (FQ07).
- Assert API failures with `toBeInstanceOf(ApiClientError)` and `status`. Assert route guards
  with `toThrow()` / `not.toThrow()`.
- Wait with `waitFor` or `findBy*`. Never sleep with a fixed timeout.
- Reset mocks in `afterEach(() => vi.clearAllMocks())` or `beforeEach`. Call `mockReset` on shared mocks in each group's `beforeEach`; `clearAllMocks` keeps the Once queues (L538).
- Name tests by behavior ("create invalidates query with type all"). Use AAA structure.
- Write one test file at a time and run it before the next one: utilities → hooks → components.
- Never `.skip`, `.only`, `.todo`, or weaken an assertion to get green (FQ05).
- Pin the clock with vi.setSystemTime in every test whose code reads the current time (L183).

### Environment variables in tests

`vitest run` runs in mode `test`, so Vite loads `apps/web/.env.test` when it exists. Only
`VITE_*` values reach `import.meta.env`; `.env.testing` is never read. The file is gitignored and
does not exist in CI. Never depend on a real env value: stub it with
`vi.stubEnv("VITE_APP_ENV", "...")` and call `vi.unstubAllEnvs()` in `afterEach`. Server values
(`BFF_SECRET`, `API_URL`, `REDIS_URL`, `APP_ORIGIN`, `TRUSTED_PROXY`) go to `readServerEnv(env)` as a plain object
(`apps/web/src/test/lib/server-env.test.ts`); never read `process.env` in a test. Never put a
secret in any `VITE_*` value.

## Commands (from the repo root)

```bash
bun run --cwd apps/web test:logic                           # logic suite (also in gate)
bun run --cwd apps/web test:ui                              # component suite
bun run --cwd apps/web check:arch                           # architecture and palette tests
bun run --cwd apps/web test src/test/rbac                   # one folder, all suites
bun run --cwd apps/web test src/test/rbac/division.service.test.ts
bun run --cwd apps/web gate                                 # conventions + arch + typecheck + test:logic
```

## Concurrency and idempotency

A frontend test proves that one action sends one request. It does not prove that the Go API
deduplicates. That proof is a Go test (`backend-testing`).

## Browser and E2E gate (FQ06)

Vitest cannot produce visual evidence and cannot exercise the real auth guard. Browser runs hit
the **dev** database. Never start dev servers, open a browser, or run Playwright without an
explicit yes. Ask exactly:

`Perlu menjalankan verifikasi browser untuk scope ini? (yes/no)`

A user request that already asks for browser or E2E verification counts as yes. If the answer
is no, missing, or ambiguous, record `Browser verification: skipped — not requested`. The
Vitest suites still run.

After a yes:
1. Plan first. Read the spec, the plan, and the UI docs. Write the full case matrix and the
   script before you start servers: ID, account and permission, fixture, read or write scope,
   actions, expected UI and API result, viewport and a11y checks, error capture, cleanup.
2. Separate read-only cases from writes. Writes on the dev database are destructive: confirm
   the scope first. If a fixture or permission is missing, mark the case blocked and ask.
3. Setup: Postgres and Redis up; `apps/api/.env` on the dev database with `BFF_SECRET`; seeded once
   (`SEED_TARGET_DB=<dev database name> bun run --cwd apps/api seed`); the Go API and the worker
   running (`bun run --cwd apps/api dev`); `apps/web/.env` with the same `BFF_SECRET`, `API_URL`, `REDIS_URL`,
   and `APP_ORIGIN`; `python3 -m playwright install chromium` once; credentials
   in `E2E_EMAIL` / `E2E_PASSWORD` (never commit or print them). On a restored production dump,
   start the API with dummy S3 values; `/me` presigns avatars (L058).
   Before a live QA with uploads, probe the S3 keys; on a refusal, run a local MinIO through `S3_*`
   overrides (L562).
   A QA dev env that needs a signing key gets a throwaway key; never copy a real key (L376).
   Without Python Playwright, load a Node Playwright matched to the cached Chromium build from a folder outside the repo (L377).
4. Give this worktree its own API port, Vite port, databases, and Redis indexes; never queue browser QA behind another worktree (L205).
   Start the web with `bunx vite dev --port <port> --strictPort` in this worktree.
   Set `API_URL` of the web process to this worktree's API origin in every QA spec (L453), and `APP_ORIGIN` to the exact origin
   that the browser opens (scheme, host, and port). The CSRF check refuses every write when they differ.
   The browser calls only the web app: the dev server forwards nothing to the API, so a browser
   call to the API port is a bug.
   Give the web process its own `REDIS_URL` index, so sessions of two worktrees never mix.
   Before the check, read the cwd of each dev port process (`lsof -p <pid> | grep cwd`); use this worktree's own port when it differs (L252).
5. After a scripted API QA run, clear the `login_attempts:*` keys in this worktree's dev API Redis index before browser login (L269).
   Log in with the helper script (`references/patterns.md` → Browser script). In a manual login,
   click only the submit button by role and name, never a show-password toggle (L429).
6. Run the matrix in one server and browser lifecycle. Stop each dev server by its listening socket, `lsof -t -sTCP:LISTEN -i :<port>`; check each PID's command before kill (L550). On failure, capture URL, screenshot,
   console and page errors, and the request status. Fix the cause and rerun only the affected
   cases. Report a partial run as partial.
   A table layout finding (clipped or hidden column) records `scrollLeft`, `scrollWidth`,
   `clientWidth`, and the pinned column ids before it names a cause (L152).
   Measure page widths in one same-origin iframe and resize it; parallel iframes race the session refresh (L221).
   A live QA spec judges every Expected sentence for PASS. The orchestrator rechecks each FAIL and one screenshot per batch (L325). Run the browser part first in the watched tab, then the API scripts (L428).
   When an Orca browser click changes nothing, focus the button and press Enter; an overlay may cover it (L342).
7. Landing on `/` instead of the module means the account lacks the permission
   (`requirePermission` redirects). Use a lower-privileged seeded account to check a denial.
   A limited-permission case stays browser-not-run when only a super-admin session ran (L054).
8. Record evidence with the matrix and format in `docs/testing/browser-ui.md`. Store screenshots, the
   harness and its state under `.design-board/qa/<topic>/`, never `/tmp`: a restart deletes `/tmp` (L208).
   `.design-board/` is gitignored; never commit the evidence. Never delete under `apps/` (flow §8.1).

Optional TestSprite: never a replacement for Vitest or browser evidence. Ask exactly
`Perlu menjalankan TestSprite untuk scope ini? (yes/no)`. Run it only after a yes plus a
confirmed environment, account, scope, and data boundary. Otherwise record
`TestSprite: skipped — not requested`.

## Flaky or failing tests

| Symptom | Likely cause | Fix |
|---|---|---|
| Data from another test appears | Shared `QueryClient` or jotai store | Create both per test |
| Query error after a long wait | Retries on | `retry: false` in the test client |
| `No "x" export is defined on the mock` | `vi.mock` factory misses an export | Add the export to the factory |
| `document is not defined` | jsdom pragma missing | Add `/** @vitest-environment jsdom */` |
| Test runs in the wrong suite | File name does not match the config globs | `.test.ts` / `use.*.test.tsx` = logic; other `.test.tsx` = UI |
| Element not found right after a click | Assertion did not wait | `await waitFor(...)` or `findBy*` |
| Radix act warning or unmount timer error | Pending Radix timers | Keep `src/test/setup.ts`; with fake timers, run pending timers before the test ends |
| Value differs per machine | Real env or host time zone | `vi.stubEnv`; format with `@/lib/utils` (FD08) |

## References

| File | Read when |
|---|---|
| `references/patterns.md` | Writing any test: service, query factory, hook, idempotency key, schema, permission guard, component, arch and convention tests, browser script |
| `scripts/browser_session.py` (in this skill folder) | Browser verification after the gate |
| `docs/conventions/testing-policy.md` | Deciding whether a change needs a test, and how much to rerun |
| `docs/testing/browser-ui.md` | Visual or browser verification: matrix and evidence format |

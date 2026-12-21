# check-conventions (semantic linter)

> Design-time counterpart: the rule catalog in `.agents/skills/backend-dev-flow/references/rules.md` (checker codes map to rule IDs there).

ts-morph linter for SOP rules that inspect function bodies. Run:

    bun run check:conventions            # all rules
    bun run check:conventions --rule R002

Exit code 1 if any `error`-severity violation; `warn` never fails.

| ID | Severity | Rule |
|----|----------|------|
| R001 | error | No explicit `any` in `src/modules/**/*.ts` and `src/lib/**/*.ts` |
| R002 | error | mutation handlers (POST/PUT/PATCH/DELETE) must call logActivity |
| R003 | error | >=2 prisma/tx mutations in one service fn require $transaction |
| R004 | error | controllers use named `sendSuccess`, not raw c.json |
| R005 | error | each XSchema has XDTO; a BE schema file declares no wire-named schema and no mechanical derivative, and re-exports wire-named symbols only from `@hris/shared`. The `packages/shared` R005 also fails a mechanical derivative (`.partial()`/`.pick()`/`.omit()`/`.required()` chain, `Partial<…>` type); `r005-baseline.ts` is empty since #550. Review checks the shape difference (H01) |
| R006 | error | *.route.ts has a default export |
| R007 | warn  | single update/delete/upsert needs try/catch (P2025/P2002) |
| R008 | warn  | Exported function return type in `src/modules/**` uses `unknown` — use specific DTO instead |
| R009 | error | No Zod-import `z.coerce.*` in any production `src/**/*.{ts,tsx}` file — strict contract; tests and generated files are excluded |
| R014 | error | `packages/shared` only: a paged list response is `zPaginated(...)` or a derivation; a hand-written `z.object` with `items` and `total`, or a local paging helper, fails. `r014-baseline.ts` holds the integration page envelopes (ADR 0022) |
| R010 | error | Raw SQL writes `NOW() AT TIME ZONE 'UTC'`; no bare `now()`, `CURRENT_TIMESTAMP`, or `LOCALTIMESTAMP` in production string or template literals |
| R011 | error | Inside a `$transaction` callback, a call passes the callback client to every `TransactionClient` parameter, and never uses the global `prisma` |
| R012 | error | A `void <call>` in production `src/**` ends in a safe `.catch(h)` chain, or its callee catches its own errors (G06) |
| R013 | error | In `src/modules/application/` except `R013_EXCLUDED_SCOPES` (`forecast/`, `prodev/`), no global `Math.round`, `Math.floor`, `Math.ceil`, `Math.trunc`, or `Number#toFixed`; round with `Prisma.Decimal`. Exemptions: `R013_EXEMPT` `{ file, member, reason }` (D07, ADR 0016, ADR 0017) |

Each rule lives in `scripts/conventions/<id>-*.ts` and is registered in
`scripts/conventions/index.ts`. Add a rule: create the file, register it, add
a unit test under `src/test/conventions/`.
A rule that identifies a type, symbol, import, or handler resolves it through the type checker,
never by source text. It reports each shape it cannot resolve. Its test covers an alias and each
missed shape (L075, L520).

## Implementation notes

- Rules receive a ts-morph `Project` and return `Violation[]`. Unit tests build
  in-memory projects (`new Project({ useInMemoryFileSystem: true })`) — no
  fixtures on disk.
- `exportedFns` in `_shared.ts` returns BOTH `export const x = async () => {}`
  (arrow const, SOP template) and `export async function x() {}` (function
  declaration, e.g. auth). R002/R003/R007 use it so neither style is missed.
- R003/R007 are heuristics: they match call receivers starting with `prisma`
  or `tx`. Acceptable for a lint; tighten only if false positives appear.
- R011 resolves each callee, each `TransactionClient` type alias or renamed import (declared by
  the Prisma client or `src/config/prisma*.ts`), and each local alias of `prisma` through the type checker, also across imports. It checks only the
  calls inside a `$transaction` callback; a helper that forgets to forward `db` stays a review
  item (`docs/architecture/0005-dependency-direction.md`).
- R012 resolves each callee through the type checker, also across imports and renamed imports. A callee is
  safe when each `await` and each returned promise sits in a `try` with `catch`, or is itself safe. A returned
  value that is not thenable is safe. A returned promise variable is not safe.
- A cycle, an unresolvable callee, and an `await` inside the `catch` clause are not safe. In an async callee,
  a `throw` outside a `try` with `catch` is not safe, a rethrow in `catch` included.
- A chain is safe only as `.catch(h)` or `.catch(h).finally(f)`, and only when each callback cannot throw or
  return a rejection. `.catch()` with no callback is not safe. `.then(ok, fail)` is not recognized; use `.catch`.
- In an async callee, a call that is not awaited or returned is checked for a synchronous throw. A local
  sync callee must not throw outside a `try` with `catch`, also through its own calls. A library callee
  without a body and a property access are not checked.
- A `throw` in a non-async callee of the `void` call itself runs at the caller and is not checked. Fix a
  violation with `runBestEffort` (`src/lib/best-effort.ts`).
- R013 counts `Math` only when its symbol is the global lib declaration, also as `globalThis.Math`, behind
  parentheses or `!`, through `Math["round"]`, an alias, or destructuring. It counts `toFixed` when the
  receiver type is `number` or `any`, and `Number.prototype.toFixed` (`.call`, `.apply`). `Decimal#toFixed`
  never counts. A computed key (`Math[key]`) and float arithmetic without a rounding call stay review items.
- An `R013_EXEMPT` entry with an empty reason, or one that matches no reference, is an error. An entry
  covers every reference of its member in its file. An `R013_EXCLUDED_SCOPES` folder with an empty reason,
  or one that matches no file, is an error. Change the scope or the excluded folders only with an ADR.
- When `Prisma.Decimal` does not resolve (no `bunx prisma generate`), R013 reports one setup error at the
  rule file and skips the `toFixed` references with an `any` receiver.
- A rule that bans a member tests element access, parentheses, non-null, `globalThis`, and prototype forms (L312).

## Frontend mirror

`apps/web` runs the same linter shape with frontend rule **F007** (Zod-import
`z.coerce.*` forbidden in every production `src/**/*.{ts,tsx}` file, including
inline schemas in routes/components/helpers and FE-only `.extend()` schemas) — registered in
`apps/web/scripts/conventions/`. `@hris/shared` (the contract source) is gated by
**R005**, **R009**, and **R014** in `packages/shared/scripts/conventions/`. All three are `error`
severity and run inside their package `gate`.

R009/F007 recognize named/aliased and namespace imports from `zod`, plus both
`z.coerce` and `z["coerce"]`. They ignore unrelated `object.coerce`. Scope excludes
`src/test/**`, `*.test.*`, `*.spec.*`, `*.gen.*`, `generated/`, and declaration files.

## Exceptions

R002 keeps an allowlist (`R002_EXEMPT`) for mutation-verb handlers that
legitimately do not audit-log. Current entries:

- `refreshHandler` — token rotation; no `LogActivities` enum value fits
  (CREATE/UPDATE/DELETE/CLEAN/LOGIN/LOGOUT). Session events are audited at
  login/logout instead.

Each exemption must carry a one-line reason in the code.

## R007 warnings

R007 is advisory (`warn`, exit 0). It flags single-record `update`/`delete`/
`upsert` calls outside a try/catch. Review each: add try/catch mapping
P2025/P2002 via `src/lib/prisma-errors.ts` where a missing row or unique clash
should surface as a clean `ApiError`, or leave it if the bubbling default is
acceptable.

## Gates (wired)

The repo installs no Git hooks (`docs/ai-development-flow.md` §8.2): hooks caused endless loops
and were removed on 2026-10-19. The checks run in two places:

| Stage | Where | Runs |
|-------|-------|------|
| **Before push** | `branch-finish` §1–§2 (explicit steps) | `bun scripts/check-protected-branch.ts --branch <name> --base <pr-base>`, `bun scripts/check-commit-msg.ts --range "$(bun scripts/base-branch.ts)"..HEAD`, `bun run check:plan-gate`, `bun run check:golden`, `backend-verify` / `frontend-verify` (security scan uses merge-base form, L158), `bun scripts/check-parity.ts --strict` |
| **CI** | GitHub Actions `.github/workflows/sop-gate.yml` on push and PR to `main` or `staging` | `check:workflow`, `test:scripts`, `typecheck:scripts`, `bunx turbo run gate`, `check-parity.ts --strict`, `check:security`, and the backend, frontend UI, and migration test jobs (`docs/testing/ci.md`) |

`turbo run gate` runs `apps/api`'s `check:conventions`, `check:arch`, and `typecheck`, not its
`test` script; the `backend-integration` CI job runs the API test suite. `packages/shared`'s
`gate` script is `tsc --noEmit && bun test`. Do not add a hook manager (lefthook, Husky).

Run the same gate locally in one shot (all packages — BE + FE + shared):
```bash
bunx turbo run gate
```

`warn`-severity (R007) never blocks; only `error` rules (R002-R006) fail the gate.

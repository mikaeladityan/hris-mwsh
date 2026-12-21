---
name: backend-code-review
description: Review backend TypeScript (apps/api, and the wire contract in packages/shared) against the project rule catalog (A/E/D/H/S/J/T/G/C rule IDs, with the R/L/D1/B1/C1/N/S1/Q/BSEC checker codes) and report findings by severity with file:line and concrete fixes. Use when the user asks to review, analyze, audit, or improve backend code — pending changes, a branch, a pasted snippet, or specific files — and as the final review gate of a backend feature. Do not use for frontend (apps/web) code.
---

# Backend Code Review (Gate)

Gate position, reviewer, modes, severity, and report rules:
`references/gate-protocol.md`. Use this skill for backend (`apps/api`, `packages/shared`) code only.

## Procedure

1. Read `../backend-dev-flow/references/rules.md` (the index and the checker-code map). Open a
   detail file in `../backend-dev-flow/references/rules/` only for rules you need to confirm.
2. Confirm the earlier gates actually ran. Flag as 🔴 if visibly skipped:
   - `backend-security-review` for route, SQL, upload, import, or job changes (and its evidence file);
   - `backend-auth` checklist B: every route gated explicitly, no inherited auth (S01 exceptions);
   - tests for each changed service function and endpoint (T01, T02);
   - race, idempotency, and abuse-case tests where they apply (T07, T08, T11).
3. Check the diff against the high-miss table below, then against the rest of the catalog.
   Also check reuse and readability (`AGENTS.md` → Coding guidelines, "Reuse before you write"
   and "Readable code"): new code that duplicates a primitive in `apps/api/src/lib/`,
   `apps/api/src/middleware/`, or `packages/shared/src/lib/`, or another module; feature code
   moved into `src/lib/` (A08); names that do not match the domain terms in
   `docs/product-context.md`. Search for an existing version with CodeGraph or Grep
   (`docs/conventions/discovery.md` §1, §4).
4. Run the tool checks that are cheap and decisive. A read-only reviewer reads the author's output
   instead (`references/gate-protocol.md`).
   ```bash
   bun run --cwd apps/api check:conventions        # R001–R013 (G01, S02, D03, H05, H01, A01, E03, G02, H02, D04, D03/A05, G06, D07)
   bun run --cwd apps/api check:arch               # L1–L3, D1, B1, C1, C2, N1, N2, N2b, S1, Q1–Q4 (A01–A08, J07)
   bun run --cwd apps/api typecheck                # G13
   # Scans the whole package: skip in Snippet mode; in Pending-change mode keep only hits in changed files.
   ```
   Read the security evidence in the review spec (L158).
5. Write the report in the format below. Cite the rule ID in every finding, plus the checker
   code when one fired (`D03 (conv:R003)`).

## High-miss checks

| Rule | Check | 🔴 when |
|---|---|---|
| H01 | Wire schemas only in `@hris/shared`; BE `<feature>.schema.ts` re-exports; base pairs only. Export a base schema/DTO pair for different update bounds; derive the update body inline in the route (L155). A `Request<F><Action>Schema` needs a real shape difference (`rules/api.md` → H01). The gates see a mechanical derivative, a hand-written list envelope (R014), and an inline Prisma enum copy in `@hris/shared` and a wire re-export from a BE path, so a green gate does not prove the shape difference: read the shared file for that | A local wire `z.object`; an exported schema that is only `.partial()`/`.pick()`/`.omit()`/`.required()` of another schema; an exported `Partial<…>` DTO; a per-operation schema with no shape difference; an update schema built with `.partial()` that drops a required `version`; an inline enum array that copies a Prisma enum; a paged list schema not built with `zPaginated` (R014), or a `ResponseList<F>` name |
| H02 | `validate("json", Schema)` + `getValidated`; no `z.coerce.*` | `c.req.json()` in a controller, a mutating route without `validate`, or any `z.coerce` |
| H03 | `validate("param"\|"query", …)` with `zQueryNumber`/`zQueryBool` | Raw `c.req.param()`/`c.req.query()`, or a hand-written `transform(Number)` |
| S01 | Every route registration starts with `requirePerm`/`requireAnyPerm`; S01 exceptions per `../backend-dev-flow/references/rules/security.md` → S01 | A route without it (BSEC001), a sub-route relying on the parent, or a new global lookup entry without an owner decision |
| S02 | Every POST/PUT/PATCH/DELETE handler calls `logActivity` after success | Mutating handler without it (R002), or a new R002 exemption without a reason |
| H05 | Controllers return `sendSuccess(c, data, status)` / `csvResponse` | Raw `c.json` (R004), or a wrong status (201 create, 202 job) |
| A01 | Approved suffixes; route `export default` | Missing default export (R006), a rogue file type (N1) |
| A04 | Controller thin; only the service touches Prisma; service has no `hono` | Business `if`s or Prisma in a controller (D1), `Context` in a service |
| A02 | No cross-feature service import | A service imports another top-level feature (S1) |
| G01 | No `any`, `as any`, `Record<string, any>`, bare `Function` | Any of them (R001) |
| G02/G04 | No lazy `unknown`; no `as unknown as` in modules | `Promise<unknown>` exports (R008), forced casts without a lib helper |
| D03 | Two or more writes in one `$transaction` | Sequential writes on `prisma` (R003) |
| E03 | P2002/P2025/P2003 mapped through `prisma-errors.ts`; no pre-check read | A constraint error reaches the client as 500, or a TOCTOU `findFirst` + `create` |
| E02 | Only expected Prisma codes mapped | A catch-all that turns every error into one business error |
| D04 | Tagged-template raw SQL only | `$queryRawUnsafe`, string concat, `Prisma.raw` with input (BSEC003) |
| D05 | Sort columns from an enum | `orderBy` from a free string |
| D09 | No `await` inside a loop over rows; bulk upsert per chunk | Present |
| D08 | Atomic counters | Read-modify-write of stock or counters |
| D10 | `GetPagination`, `take` max, stable tie-break | Manual `skip`, no max, or no unique last `orderBy` |
| D11 | Delete strategy per model; soft-delete reads filter `deleted_at`; a new soft-delete table meets D11 (partial index, archive, retention job) | Missing filter, missing restore or clean-trash gate; a new soft-delete table without the partial index, archive, or retention job; a retention `NOT EXISTS` list that misses an inbound FK |
| D01 | Every `migration.sql` drops only what the change intends | An unintended `DROP INDEX`/`DROP CONSTRAINT`, for example `supplier_materials_one_preferred_per_rm` or `units_name_trgm_idx` (raw-SQL indexes that `schema.prisma` does not declare) |
| D02 | Index for every new `where`/`orderBy`/FK column | Missing `@@index` |
| D06 | Prisma enums equal `@hris/shared/enums` | Parity error |
| H04 | Mapped DTOs; no credential fields | Raw Prisma row returned, or a token field in a schema (BSEC004) |
| J06 | Worker parses `job.data` | Unparsed payload (BSEC005) |
| J02/J03 | Enqueue after commit; deterministic `jobId`; idempotent processor | `queue.add` inside `$transaction`, random job ids on retries, non-idempotent writes |
| J07 | Queues in `QUEUES` with `bullConnection`; worker registered | ioredis import in a queue file (Q1–Q4), worker missing from `src/worker.ts` |
| C03/G06 | No floating promises; `void` only for best-effort mirrors | Required work fired and forgotten |
| C04 | Timeouts on outbound calls | `fetch` without a signal |
| S10 | Server computes status, prices, actor, numbers | A Request schema carries `status`, a price, `created_by`, or a document number |
| S11 | `idempotency_key` + scope + hash + unique, in the effect's transaction | Missing on a stock, money, or document POST, or stored outside the transaction |
| S12 | Positive quantities, `CHECK` constraints, `Decimal` math | Float money, no range, no constraint |
| S13 | Posted records immutable | An update or delete path on a posted record |
| S14 | Dedicated key, reason, change row; no self-decision | Generic key, no reason, or self-approval possible |
| S17 | No update/delete on history tables | Present |
| S18 | Export permission, cap before render, formula escaping, report log | Any part missing |
| S19 | Upload size, magic bytes, random key, presigned download | Any part missing |
| D12 | Conditional write with `count` check, or locked check-then-act; `expected_version` | Read status without a lock then a plain update; `count` ignored |
| D13 | Each invariant has `@unique`, partial unique, or `CHECK` | Service-only check |
| D14 | Check-then-act in one transaction with `FOR UPDATE` or an advisory lock; fixed lock order | Read and write in separate transactions, or a new lock outside the documented order |
| T01/T02 | Tests per function, and per endpoint as `../backend-dev-flow/references/rules/testing.md` → T02 lists (S01 exception cases included) | Missing |
| T04 | Real test database; `spyOn` only for external IO | Prisma mocked, or `mock.module` on a shared module |
| T07 | Race test for stock, money, status | Missing |
| T08 | Idempotency tests: replay, conflict, parallel, per actor | Missing for an S11 endpoint |
| T09 | N+1 reviewed by hand (no helper) | A list or detail change with no N+1 review noted |
| T11 | One test per Abuse cases row | A row without a test |

## General review (fallback)

When no rule matches, still check: security (injection, SSRF, command injection, hard-coded
secrets, auth gaps, IDOR), performance (N+1, missing indexes, unbounded `Promise.all`, blocking
work), quality (duplication, deep nesting, magic numbers, poor names, missing error handling,
incomplete types), and tests (behavior not covered, flaky timing, missing edge cases).

## Report format

````markdown
# Code Review — <scope> (<mode>, self-review: yes/no)

## 🔴 Critical (must fix)
### 1. <short title> (<rule ID> (<checker code>))
`path/to/file.ts:42`
Problem: <what is wrong and the concrete consequence>.
Fix:
```ts
<corrected code>
```

## 🟡 Should fix
### 1. ...

## 🟢 Nits
### 1. ...

## ✅ Good
- <specific things done well, max 3>

Gates: security review <ran / not applicable / MISSING>, tests <present / MISSING>,
conventions <clean / N errors>, arch <clean / N errors>, typecheck <clean / N errors>.
Coverage: the full report block of `../backend-dev-flow/references/rules/owasp.md`, every line
found, not found, or n/a, with what you checked or why.
````

Follow the report rules of `references/gate-protocol.md`.

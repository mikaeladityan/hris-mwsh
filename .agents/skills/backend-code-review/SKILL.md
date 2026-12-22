---
name: backend-code-review
description: 'Review apps/api (Go) and packages/contract code against the backend rule catalog (rule IDs and checker codes). Report findings by severity with file:line and a fix. Use to review a diff, branch, or snippet, and as the backend code review gate. Not for apps/web.'
---

# Backend Code Review (Gate)

Gate position, reviewer, modes, severity, and report rules:
`references/gate-protocol.md`. Use this skill for backend code only: `apps/api` (Go) and the
contract in `packages/contract` and `packages/shared`.

## Procedure

1. Read `../backend-dev-flow/references/rules.md` (the index and the checker-code map). Open a
   detail file in `../backend-dev-flow/references/rules/` only for rules you need to confirm.
2. Confirm the earlier gates actually ran. Flag as 🔴 if visibly skipped:
   - `backend-security-review` for route, SQL, upload, or job changes (and its evidence file);
   - `backend-auth` checklist B: every route gated explicitly, no inherited auth (S01 exception);
   - tests for each changed service function and endpoint (T01, T02);
   - race and abuse-case tests where they apply (T07, T11).
3. Check the diff against the high-miss table below, then against the rest of the catalog.
   Also check reuse and readability (`AGENTS.md` → Coding guidelines): new code that duplicates a
   primitive in `apps/api/internal/platform/` or another module; module code moved into
   `apps/api/internal/platform/` (A08); names that do not match `docs/product-context.md`.
   Search for an existing version with CodeGraph or Grep (`docs/conventions/discovery.md` §1, §4).
4. Run the tool checks that are cheap and decisive. A read-only reviewer reads the author's output
   instead (`references/gate-protocol.md`).
   ```bash
   bun run --cwd apps/api gate                 # go vet, gofmt, golangci-lint (depguard), sqlc diff, archtest
   bun run --cwd packages/contract gate        # when the contract changed
   # The gate scans the whole module: skip in Snippet mode; in Pending-change mode keep only hits in changed files.
   ```
   Read the security evidence in the review spec (L158).
5. Write the report in the format below. Cite the rule ID in every finding, plus the checker
   when one fired (`A02 (archtest: module-never-imports-module)`).

## Checkers

| Checker | Rule |
|---|---|
| archtest `platform-never-imports-modules`, depguard of the same name | A08 |
| archtest `module-never-imports-module` | A02 |
| archtest `store-is-lowest-layer` | A04 |
| archtest `nothing-imports-cmd`, depguard of the same name | A04 |
| archtest `no-http-framework`, depguard `no-http-framework` | A06 |
| depguard `no-database-sql` | D04, A05 |
| depguard `no-std-log` | G03 |
| `go vet` | G13 |
| `gofmt` (`fmt:check`) | G08 |
| `golangci-lint` `errcheck`, `staticcheck` | G06 |
| `golangci-lint` `gosec` | G04 |
| `golangci-lint` `noctx` | C04 |
| `sqlc diff` | D06 |
| `bun run --cwd packages/contract gate` | H01, H07 |
| `bun scripts/check-security-quality.ts` BSEC001–BSEC004 | S01, H02, D04, H04 |

## High-miss checks

| Rule | Check | 🔴 when |
|---|---|---|
| H01 | The wire shape lives only in `packages/contract/openapi/`; Go types come from `apps/api/internal/contract/api.gen.go` | A hand-written wire struct in a module; an edited generated file; a spec change with no regenerated files |
| H02 | The request validator (`d.Validate`) runs before the handler; the handler decodes the body once | A route without `d.Validate`, or a body read with no size limit |
| H03 | Path and query values come through the validated request | Raw `r.URL.Query()` or `r.PathValue()` with no parse and no bound |
| S01 | Every route chain has `RequirePerm` or `RequireAnyPerm`; the `me/` and Settings lookup exceptions per `../backend-dev-flow/references/rules/security.md` → S01 | A route without it (BSEC001), or a sub-route relying on a parent |
| S02 | Every POST, PUT, PATCH, and DELETE handler writes the activity log after success (`activity.Writer`) | A mutating handler without it |
| H05 | Handlers return `httpx.WriteSuccess` with the right status | A hand-written JSON response, or a wrong status (201 create, 202 job) |
| A01 | The module layout and file names of `backend-module` (rule A01) | A rogue folder or layer, a `shared/` folder, a missing `sqlc.yaml` entry |
| A06 | Singletons only in `cmd/*` and `internal/platform/*`; no HTTP framework | A framework import, a second pool, a client built in a module |
| A04 | Layers `routes` → `handler` → `service` → `store`; only services use the pool | SQL or `pgx` in a handler; `net/http` types in a service |
| A02 | No module imports another module | An import of another `internal/modules/<module>` package |
| G01 | No `any` and no untyped `map[string]any` in a typed path | Present with no reason comment |
| G02 | No lazy `any` return in an exported function | An exported function returns `any` |
| D03 | Two or more writes in one `db.InTx` | Sequential writes on the pool |
| E03 | A unique violation (SQLSTATE `23505`) and `pgx.ErrNoRows` map to business errors; no pre-check read | A constraint error reaches the client as 500, or a TOCTOU read then insert |
| E02 | Only expected errors are mapped | A catch-all that turns every error into one business error |
| D04 | SQL lives only in `queries.sql`; sqlc parameters, no string-built SQL | `fmt.Sprintf` into SQL, `database/sql`, a driver other than pgx (BSEC003) |
| D05 | Sort columns come from a spec enum and map in code | A sort column built from a free string |
| D09 | No query inside a loop over rows | Present |
| D08 | Atomic counters | Read-modify-write of balances or counters |
| D10 | A hard page-size maximum, the list window, and a stable tie-break order | A manual offset, no maximum, or no unique last `ORDER BY` |
| D11 | Delete strategy per table; soft-delete reads filter `deleted_at`; a new soft-delete table meets D11 | A missing filter; a new soft-delete table without the partial index, archive, or retention job |
| D01 | A goose migration drops only what the change intends; an applied migration stays unchanged | An unintended `DROP INDEX` or `DROP CONSTRAINT`; an edited merged migration |
| D02 | An index for every new `WHERE`, `ORDER BY`, and FK column | A missing index |
| D06 | Database enums equal the spec enums | A parity error |
| H04 | Mapped response structs; no credential fields | A raw store row returned, or a token field in a schema (BSEC004) |
| J06 | A River worker parses its job args | An unparsed payload |
| J02/J03 | A job that must commit with its data uses `InsertTx`; the worker is idempotent | An insert after commit that can be lost, or a non-idempotent worker |
| J07 | Job kinds are constants in `apps/api/internal/platform/jobs/`; the worker registers them | A kind string typed inline; a worker missing from `apps/api/cmd/worker` |
| C03/G06 | No ignored error, no unmanaged goroutine | A required write fired in a goroutine with no wait; a dropped `error` |
| C04 | A context and timeout on outbound calls | `http.Get` or a call without `context` (noctx) |
| S10 | The server computes status, prices, actor, numbers | A request carries `status`, a price, `created_by`, or a document number |
| S11 | `idempotency_key` + scope + hash + unique, in the effect's transaction | Missing on a balance, money, or document POST |
| S12 | Positive quantities, `CHECK` constraints, exact decimal math | Float money, no range, no constraint |
| S13 | Posted records immutable | An update or delete path on a posted record |
| S14 | Dedicated key, reason, change row; no self-decision | Generic key, no reason, or self-approval possible |
| S17 | No update or delete on history tables | Present |
| S18 | Export permission, cap before render, formula escaping, report log | Any part missing |
| S19 | Upload size, magic bytes, random key, presigned download | Any part missing |
| D12 | A conditional write with a row-count check, or a locked check-then-act; `expected_version` | A status read without a lock then a plain update; a row count ignored |
| D13 | Each invariant has a unique index, a partial unique index, or a `CHECK` | A service-only check |
| D14 | Check-then-act in one transaction with `FOR UPDATE` or an advisory lock; fixed lock order | Read and write in separate transactions, or a lock outside the documented order |
| T01/T02 | Tests per function, and per endpoint as `../backend-dev-flow/references/rules/testing.md` → T02 lists | Missing |
| T04 | Real test Postgres and Redis through `dbtest`; fakes only for external IO | A mocked database |
| T07 | Race test for balance, money, status | Missing |
| T09 | N+1 reviewed by hand | A list or detail change with no N+1 review noted |
| T11 | One test per abuse-case row | A row without a test |
| Q15 | A business value (a limit, a rate, a day count, a time zone, a company or location value) comes from a Settings parameter (`apps/api/internal/platform/settings`) or, for infrastructure, from `internal/platform/config` | A literal business value in Go code or SQL; a parameter key that the catalog does not declare (BR35 archtest) |

## General review (fallback)

When no rule matches, still check: security (injection, SSRF, command injection, hard-coded
secrets, auth gaps, IDOR), performance (N+1, missing indexes, unbounded goroutines, blocking
work), quality (duplication, deep nesting, magic numbers, poor names, missing error handling),
and tests (behavior not covered, flaky timing, missing edge cases).

## Report format

````markdown
# Code Review — <scope> (<mode>, self-review: yes/no)

## 🔴 Critical (must fix)
### 1. <short title> (<rule ID> (<checker>))
`apps/api/internal/modules/<module>/service.go:42`
Problem: <what is wrong and the concrete consequence>.
Fix:
```go
<corrected code>
```

## 🟡 Should fix
### 1. ...

## 🟢 Nits
### 1. ...

## ✅ Good
- <specific things done well, max 3>

Gates: security review <ran / not applicable / MISSING>, tests <present / MISSING>,
`apps/api gate` <clean / N errors>.
Coverage: the full report block of `../backend-dev-flow/references/rules/owasp.md`, every line
found, not found, or n/a, with what you checked or why.
````

Follow the report rules of `references/gate-protocol.md`.

---
name: backend-dev-flow
description: 'Entry point for all backend work in the Go API (apps/api) and @hris/contract: the path choice, the preflight, the layer-to-skill map, and the rule catalog that other skills cite. Use before any backend change; "tambah endpoint", "bikin modul", "fix bug backend".'
---

# Backend — Entry Point

**Team mode position:** `BE` (contract files: `ARC`). A contract change that breaks a caller in
`apps/api` reaches `BE` as the first `be` task. Run `bun run team:whoami` first. Another position's work gets
the refusal of `docs/team.md` → Position guard, even when the user insists.

`apps/api` is a **Go modular monolith organized by feature** (ADR 0031): `net/http`, pgx + sqlc, goose,
River. Each business feature lives in `apps/api/internal/modules/<module>/` (`routes.go`, `handler*.go`,
`service*.go`, `queries.sql`, `store/`). Code that two modules need lives in `apps/api/internal/platform/<pkg>`.
The wire contract is the OpenAPI spec in `packages/contract/openapi/` (ADR 0032); both apps use types generated
from it. Only the web BFF calls the API (ADR 0033). A change to one feature stays inside one module folder plus the spec.

## 1. Choose the path

**Fast path** — a small, reversible change inside one module (fix a message, adjust a query
filter inside the service, fix a service bug with a known cause) with none of these triggers:
a migration or schema change, a spec, schema, or enum change (an optional field included), new endpoint,
new permission key, auth change, transaction or data-integrity change, cross-module call, destructive operation,
unclear business rule, or a bug with an unknown root cause.
→ Write the plan mini (`feature-plan`). Wait for the Plan stop (L316). Read only the affected files. Make the change. Add or adjust its test. Run `backend-verify`.
A Fast change to production Go code under `apps/api/cmd/` or `apps/api/internal/` still needs the Fast security check (`docs/ai-development-flow.md` §2.1): the
checklist on the diff and the evidence file; it stops only for a high or medium finding.
Fast path too: run `bun .agents/skills/lessons-learned/scripts/lessons.ts find <tool> <layer>` before the edit.

**Standard/Full path** — any tier above Fast (`docs/ai-development-flow.md` §2). Continue with steps 2–4.

## 2. Preflight (Standard/Full path)

Load context before you write code, so the change matches what already exists:

1. Read `service*.go` and `routes.go` of the module you change (or of the closest existing module, for a new one).
   Copy its patterns, not patterns from memory. `apps/api/internal/modules/user/` is a complete mid-size reference.
2. Read the tables involved: `apps/api/migrations/` (the goose files are the schema) and the module's `queries.sql`.
3. Read the contract of the feature in `packages/contract/openapi/paths/<module>.yaml` and `openapi/components/<module>.yaml`.
4. Read `references/rules.md` once per session. Other skills cite its rule IDs.
5. Run `feature-context-load`, or read `docs/modules/<feature>/` and the plan in `docs/plans/`.
6. State the plan in a few lines, each with a verify step:
   `1. Add the migration → verify: bun run --cwd apps/api migrate, then go tool sqlc generate and sqlc diff`.

## 3. Layer → skill map

Work in this order. The compiler and the generators check each layer against the one before it.

| Step | Layer | Skill |
|---|---|---|
| A | Goose migration, `queries.sql`, sqlc `store/`, transaction | `backend-database` |
| A' | Contract: spec in `packages/contract/openapi/`, `permissions.yaml`, generated files | `backend-endpoint` (the spec edit) and `references/rules/api.md` |
| B | New module scaffold (`Register`, handler, service, queries, sqlc entry, mount in `internal/app/app.go`, tests) | `backend-module` |
| B' | New or changed endpoint in an existing module | `backend-endpoint` |
| C | Permission key, route authorization, actor in service | `backend-auth` |
| C' | Work outside the request: River job, worker, periodic job | `backend-jobs` |
| D | Tests (written with or before each layer) | `backend-testing` |
| gate | Security review — stop and report findings before you continue | `backend-security-review` |
| gate | Code review against `references/rules.md` | `backend-code-review` |
| done | Quality gate — required before you say "done" | `backend-verify` |

Cross-track feature skills (one skill for the backend and the frontend side, with the shared
contract): load the one that fits together with the layer skills above. A cross-track skill whose
feature has no HRIS implementation is a pattern, not code to copy.

| Feature | Skill |
|---|---|
| File import: upload → preview → execute in a worker → status | `import-pipeline` |
| CSV export of a list or a report dataset | `export-csv` |
| Print output: table reports and document prints | `print-report` |
| Google Sheets link and mirror sync | `sheet-sync` |
| File and document upload, storage, download | `file-upload` |

Contract lock (`docs/ai-development-flow.md` §6.2): the migration (step A, only when the schema
changes; else record the inspected tables), the spec, `permissions.yaml`, and the generated TypeScript and Go files
come first, in one commit. Gate: `bun run --cwd packages/contract gate`. No placeholder route: a route is
registered only with its real handler. After that commit, `frontend-dev-flow` can start in
parallel, because it imports the same generated types through `@hris/contract`.

Typical sequences:
- New feature: A → A' → B → C → D → security gate → review gate → verify.
- New endpoint: (A) → A' → B' → C → D → security gate → review gate → verify.
- Bug fix: run `bug-fix` (root cause, failing test first, smallest fix, review, verify). Job type comes first: `start-feature` step 0.

## Execution mode and gates

On the Standard/Full path, ask once after plan approval: `Execution mode? 1 = Full execution, 2 = Step-by-step.`
Before each task, write `Invoking <skill> for <layer>.` Mode 2 then stops before each task; one task is one layer.
Both gates (`backend-security-review`, `backend-code-review`) stop in both modes. Exception: under the `orchestrator`, a passing review loop closes the gate (`docs/ai-development-flow.md` §5). The Fast path needs no mode question.
Details: `docs/ai-development-flow.md` §5.

## 4. Core rules (summary)

Layer direction: `cmd` → `modules` → `platform`; inside a module `routes` → `handler` → `service` → `store`.
The checks that run in `bun run --cwd apps/api gate`: `go vet`, `gofmt`, `golangci-lint` (with `depguard`), `sqlc diff`,
and the archtest. Run `bun run check:security` for BSEC001–BSEC004.

Integrity rules that the summary does not repeat but every money, balance, status, or
document path must meet: S10–S14 (server-computed fields, idempotency key, posted records,
separation of duties), D12–D14 (conditional update or version check, invariant constraints,
row locks), T07–T08 and T11 (race, idempotency, and abuse-case tests).

The full catalog with IDs and reasons is `references/rules.md`; `AGENTS.md` → Backend rules
holds the short form. Preflight step 4 says when to read it.

## References

Read a reference only when the task needs it:

| File | Read when |
|---|---|
| `references/rules.md` | Once per session; before a review. Index of all MUST / MUST NOT rules and the map of old checks to Go checks |
| `references/rules/typescript-code.md` | Details and examples for G (Go code) and C (concurrency) rules. The file keeps its old name |
| `references/rules/architecture.md` | Details for A (architecture) and E (errors) rules |
| `references/rules/data.md` | Details for D (data, SQL, migrations, delete strategy) rules |
| `references/rules/api.md` | Details for H (spec, generated types, status codes, URLs) rules |
| `references/rules/security.md` | Details for S (authorization, audit, secrets, fraud) rules and BSEC001–BSEC004 |
| `references/rules/testing.md` | Details for T (tests) rules |
| `references/rules/jobs.md` | Details for J (River jobs, schedules) rules |
| `references/rules/owasp.md` | The OWASP coverage block for a security or code review |
| `references/bootstrap.md` | Touching `apps/api/cmd/`, `internal/platform/config/`, `apps/api/package.json` scripts, environment files |
| `references/app-and-state.md` | Touching `internal/app/app.go` (global middleware, mounts) or the route chain |
| `references/errors.md` | Touching `internal/platform/httpx/` errors, the request validator, or database error mapping |
| `references/cross-module.md` | One module needs another module's data, shares a transaction, or triggers a side effect |
| `references/audit-log.md` | Writing a mutating handler or a document with change history |
| `references/anti-patterns.md` | Tempted to add an abstraction; reviewing code |
| `references/dependencies.md` | Adding a Go module or a JS package; editing `go.mod`, `turbo.json`, `.golangci.yml`, `sqlc.yaml`; reading the CI jobs |

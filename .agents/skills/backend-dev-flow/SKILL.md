---
name: backend-dev-flow
description: Entry point and architecture rules for ALL backend work in apps/api (Bun + Hono + Prisma 7 + zod + BullMQ + PASETO/RBAC) and its contract in packages/shared — a modular monolith organized by feature. Use this skill whenever you touch apps/api or a @hris/shared schema, write or review backend TypeScript, or add a feature, module, endpoint, Prisma model, migration, query, permission key, error, job, or backend test — even if the user only says "add X to the API", "make a CRUD", "fix the backend bug", "tambah endpoint", "bikin modul", or "refactor this service". It runs the preflight, maps each layer to the right sub-skill (backend-module, backend-endpoint, backend-database, backend-auth, backend-jobs, backend-testing, backend-security-review, backend-code-review, backend-verify), and holds the rule catalog the other skills cite.
---

# Backend — Entry Point

**Team mode position:** `BE` (contract files: `ARC`). A contract change that breaks a caller in
`apps/api` reaches `BE` as the first `be` task. Run `bun run team:whoami` first. Another position's work gets
the refusal of `docs/team.md` → Position guard, even when the user insists.

`apps/api` is a **modular monolith organized by feature**. Each business feature lives in
`src/modules/application/<feature>/` (auth and infra in `src/modules/auth/` and
`src/modules/integration/`). A feature has its own schema re-export, service, controller, and
route files. The wire contract lives in `packages/shared` (`@hris/shared`), and the frontend
imports the same schemas. A change to one feature stays inside one folder plus its shared schema.

## 1. Choose the path

**Fast path** — a small, reversible change inside one module (fix a message, adjust a query
filter inside the service, fix a service bug with a known cause) with none of these triggers:
Prisma model or migration, an `@hris/shared` schema, DTO, or enum change (an optional field
included), new endpoint, new permission key, auth change, transaction or data-integrity change,
cross-feature call, destructive operation, unclear business rule, or a bug with an unknown root
cause.
→ Write the plan mini (`feature-plan`). Wait for the Plan stop (L316). Read only the affected files. Make the change. Add or adjust its test. Run `backend-verify`.
A Fast change to `apps/api/src/` still needs the Fast security check (`docs/ai-development-flow.md` §2.1): the
checklist on the diff and the evidence file; it stops only for a high or medium finding.
Fast path too: run `bun .agents/skills/lessons-learned/scripts/lessons.ts find <tool> <layer>` before the edit.

**Standard/Full path** — any tier above Fast (`docs/ai-development-flow.md` §2). Continue with steps 2–4.

## 2. Preflight (Standard/Full path)

Load context before you write code, so the change matches what already exists:

1. Read `<feature>.service.ts` and `<feature>.route.ts` of the module you change (or of the
   closest existing module, for a new one). Copy its patterns, not patterns from memory.
   `src/modules/application/suppliers/` is a complete mid-size reference.
2. Read the Prisma models involved in `apps/api/prisma/schema.prisma` and the migrations that
   created or changed them (`apps/api/prisma/migrations/`).
3. Read the shared contract of the feature in `packages/shared/src/<path>/<feature>.schema.ts`.
4. Read `references/rules.md` once per session. Other skills cite its rule IDs.
5. Run `feature-context-load`, or read `docs/modules/<feature>/` and the plan in `docs/plans/`.
6. State the plan in a few lines, each with a verify step:
   `1. Add model + migration → verify: bunx prisma migrate dev, then bunx prisma migrate status`.

## 3. Layer → skill map

Work in this order. The type checker checks each layer against the one before it.

| Step | Layer | Skill |
|---|---|---|
| A | Prisma model, migration, query, transaction | `backend-database` |
| B | New module scaffold (shared schema, service, controller, route, mount, tests) | `backend-module` |
| B' | New or changed endpoint in an existing module | `backend-endpoint` |
| C | Permission key, route authorization, actor in service | `backend-auth` |
| C' | Work outside the request: queue, worker, cron, long-running job | `backend-jobs` |
| D | Tests (written with or before each layer) | `backend-testing` |
| gate | Security review — stop and report findings before you continue | `backend-security-review` |
| gate | Code review against `references/rules.md` | `backend-code-review` |
| done | Quality gate — required before you say "done" | `backend-verify` |

Cross-track feature skills (one skill for the backend and the frontend side, with the shared
contract): load the one that fits together with the layer skills above.

| Feature | Skill |
|---|---|
| File import: upload → preview → execute in a worker → status | `import-pipeline` |
| CSV export of a list or a report dataset | `export-csv` |
| Print output: table reports and document prints | `print-report` |
| Google Sheets link and mirror sync | `sheet-sync` |
| File and document upload, storage, download | `file-upload` |

Contract lock (`docs/ai-development-flow.md` §6.2): the migration (step A, only when the schema
changes; else record the inspected model), the `@hris/shared` schemas, enums, and permission keys
come first, in one commit. No placeholder route: a route is
registered only with its real handler. After that commit, `frontend-dev-flow` can start in
parallel, because it imports the same `@hris/shared` schema.

Typical sequences:
- New feature: A → B → C → D → security gate → review gate → verify.
- New endpoint: (A) → B' → C → D → security gate → review gate → verify.
- Bug fix: run `bug-fix` (root cause, failing test first, smallest fix, review, verify). Job type comes first: `start-feature` step 0.

## Execution mode and gates

On the Standard/Full path, ask once after plan approval: `Execution mode? 1 = Full execution, 2 = Step-by-step.`
Before each task, write `Invoking <skill> for <layer>.` Mode 2 then stops before each task; one task is one layer.
Both gates (`backend-security-review`, `backend-code-review`) stop in both modes. Exception: under the `orchestrator`, a passing review loop closes the gate (`docs/ai-development-flow.md` §5). The Fast path needs no mode question.
Details: `docs/ai-development-flow.md` §5.

## 4. Core rules (summary)

Integrity rules that the summary below does not repeat but every money, stock, status, or
document path must meet: S10–S14 (server-computed fields, idempotency key, posted records,
separation of duties), D12–D14 (conditional update or version check, invariant constraints,
row locks), T07–T08 and T11 (race, idempotency, and abuse-case tests).

The full catalog with IDs and reasons is `references/rules.md`; `AGENTS.md` → Backend rules
holds the short form. Preflight step 4 says when to read it.

## References

Read a reference only when the task needs it:

| File | Read when |
|---|---|
| `references/rules.md` | Once per session; before a review. Index of all MUST / MUST NOT rules |
| `references/rules/typescript-code.md` | Details and examples for G (TypeScript code) and C (async) rules |
| `references/rules/architecture.md` | Details for A (architecture) and E (errors) rules |
| `references/rules/data.md` | Details for D (data, Prisma, SQL, delete strategy) rules |
| `references/rules/api.md` | Details for H (HTTP contract, shared schemas, status codes, URLs) rules |
| `references/rules/security.md` | Details for S (authorization, audit, secrets, fraud) rules |
| `references/rules/testing.md` | Details for T (tests) rules |
| `references/rules/jobs.md` | Details for J (BullMQ jobs, Redis, schedules) rules |
| `references/bootstrap.md` | Touching `src/server.ts`, `src/worker.ts`, `src/config/`, `package.json` scripts |
| `references/app-and-state.md` | Touching `src/app.ts` (global middleware, mounts), `app.routes.ts`, `src/rpc.ts` |
| `references/errors.md` | Touching `src/lib/errors.ts`, `errorHandler`, `validate`, `src/lib/prisma-errors.ts` |
| `references/cross-module.md` | One feature needs another feature's data, shares a transaction, or triggers a side effect |
| `references/audit-log.md` | Writing a mutating handler or a document with change history |
| `references/anti-patterns.md` | Tempted to add an abstraction; reviewing code |
| `references/dependencies.md` | Adding a package; editing `package.json`, `turbo.json`, `tsconfig.json` |

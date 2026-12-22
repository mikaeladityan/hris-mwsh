---
name: frontend-dev-flow
description: 'Entry point for all frontend work in apps/web: the path choice, the preflight, the layer-to-skill map, the architecture, and the rule catalog that other skills cite. Use before any change to a page, route, form, table, or hook; "bikin halaman", "tambah menu".'
---

# TanStack Start Frontend — Entry Point

**Team mode position:** `FE`. A contract change that breaks a narrowing in `apps/web` reaches
`FE` as the first `fe` task, not as an `ARC` edit (`feature-plan` → L115). Run `bun run team:whoami` first. Another position's work gets
the refusal of `docs/team.md` → Position guard, even when the user insists.

`apps/web` is a TanStack Start app (React 19) on Vite 8, and it is a BFF
(`docs/architecture/0033-bff-session.md`). The browser never calls the Go API. It calls server
functions of this app. A server function reads the session from Redis (cookie `__Host-hris_session`)
and calls the API through `apps/web/src/lib/api.server.ts`. The browser holds no token. Feature code lives in
`src/features/<module>/`, named like the module in `apps/api/internal/modules/<module>/`.
Route files in `src/app/` stay thin.

```
Browser (React, TanStack Router + Query)
  route beforeLoad → requirePermission (UX)      @hris/contract types (the contract) · @hris/shared form schemas
  loader → context.queryClient → <feature>.queries.ts → <feature>.service.ts → <feature>.functions.ts
  component → use.<feature>.ts hooks (useQuery / useMutation) → same query factory and service
        │  POST /_serverFn/<id> (cookie, CSRF check)
        ▼
BFF server function → requireSessionMiddleware → bffCall → api.server.ts
        │  Bearer + BFF secret + client IP
        ▼
Go API (apps/api, 127.0.0.1) → PostgreSQL
```

Read `references/architecture.md` once per session for the reasons behind each decision.

## 1. Choose the path

**Fast path** — a small, reversible change inside one feature (label, column, style, an
optional field already in the contract) with none of these triggers: contract change, new
route, new service or mutation, new form or action, new permission or auth change,
cross-feature behavior, destructive action, unclear business rule, or a bug with an unknown
root cause.
→ Write the plan mini (`feature-plan`). Wait for the Plan stop (L316). Read only the affected files. Make the change. Adjust its test. Run `frontend-verify`.
Always load `frontend-design` before `frontend-ui` when the change adds or changes a route, page, component, dialog, form, table, or UI text. Only a pure logic task (service, query, hook, schema, server function with no UI) may skip it.
A Fast change to `apps/web/src/` still needs the Fast security check (`docs/ai-development-flow.md` §2.1): the
checklist on the diff and the evidence file; it stops only for a high or medium finding.
Fast path too: run `bun .agents/skills/lessons-learned/scripts/lessons.ts find <tool> <layer>` before the edit.

**Standard/Full path** — any tier above Fast (`docs/ai-development-flow.md` §2). Continue
with steps 2–4.

## 2. Preflight (Standard/Full path)

1. Read `docs/product-context.md` for domain work and `docs/DESIGN.md` for UI work. Read the
   closest existing feature in `src/features/` and its routes. Copy its patterns. A recent,
   clean reference: `src/features/user/` and `src/app/(application)/user/index.tsx`.
2. Read the contract you consume in `packages/contract/openapi/` (operations, request and response
   schemas, enums) and the Go route in `apps/api/internal/modules/<module>/routes.go`
   (path, method, `RequirePerm` key). Before the `be` track merges, the route may not exist yet:
   take path, method, and key from the contract, `docs/modules/<module>/api.md`, or the plan. If the
   operation is missing, stop: the contract comes first (flow §6.2, `backend-dev-flow`). The
   frontend does not wait for the Go service, the routes, or a running API.
3. Read `references/rules.md` once per session. Other skills cite its rule IDs.
4. Run `feature-context-load`, or read `docs/modules/<module>/` and the plan in `docs/plans/`.
   Legacy module docs in `apps/api/docs/` are input only.
5. A new list screen needs a loading mode. If `docs/modules/<module>/ui.md` does not record it,
   ask the user exactly: "Mode daftar untuk <screen>? 1 = paginasi (default), 2 = infinite
   scroll, 3 = infinite scroll + virtualisasi". Never pick one silently. Record the answer in
   `ui.md`.
6. State the plan in a few lines, each with a verify step:
   `1. Add leave-type.service.ts → verify: bun run --cwd apps/web test:logic src/test/master/leave-type`.

## 3. Layer → skill map

Work in this order. Each layer type-checks against the one before it.

| Step | Layer | Skill |
|---|---|---|
| 0 | Screen design for every task that renders UI (route, page, component, dialog, form, table, UI text): SAP Fiori floorplan, dialog or page, action placement, message channel, states, Indonesian wording. Skip only for a pure logic task | `frontend-design` |
| A | Contract use (`@/lib/contract-types`), `<feature>.functions.ts` and `<feature>.service.ts` (server functions, `unwrapBff`), `<feature>.queries.ts`, `use.<feature>.ts` hooks, `ApiClientError` handling | `frontend-api-client` |
| B | Route file: `beforeLoad` guard, `validateSearch`, `loaderDeps`, loader prefetch, TableState hook, invalidation | `frontend-route` |
| C | Form schema (`satisfies` the contract type, `.extend()` + converter), react-hook-form, `handleApiFormError`, form dialogs, destructive confirms | `frontend-forms` |
| D | Components, `DataTable` columns, dialogs, layout, design tokens, component splitting | `frontend-ui` |
| E | `requirePermission` guard, `<Can>`, sidebar `perm:`, session cookie and BFF session plumbing | `frontend-auth` |
| F | Tests (written with or before each logic layer) | `frontend-testing` |
| gate | Security review — stop and report findings before you continue | `frontend-security-review` |
| gate | Code review against `references/rules.md` | `frontend-code-review` |
| done | Quality gate — required before you say "done" | `frontend-verify` |

Cross-track feature skills (one skill for the backend and the frontend side, with the shared
contract): load the one that fits together with the layer skills above.

| Feature | Skill |
|---|---|
| File import: upload → preview → execute in a worker → status | `import-pipeline` |
| CSV export of a list or a report dataset | `export-csv` |
| Print output: table reports and document prints | `print-report` |
| Google Sheets link and mirror sync | `sheet-sync` |
| File and document upload, storage, download | `file-upload` |

Typical sequences:
- New CRUD screen: 0 → A → B → C → D → E → F → security gate → review gate → verify.
- New filter or column: B (and A if the query changed) → D → F → verify.
- Bug fix: F (failing test first, or written repro steps for presentation bugs) → fix → verify.

## Execution mode and gates

On the Standard/Full path, ask and apply the execution mode as `docs/ai-development-flow.md` §5
defines it. Before each task, write `Invoking <skill> for <T#> <layer>.` Mode 2 stops before
each task; one task is one layer. The gates (`frontend-security-review`, `frontend-code-review`)
stop in both modes. Exception: under the `orchestrator`, a passing review loop closes the gate
(`docs/ai-development-flow.md` §5). The Fast path needs no mode question.
Backend and frontend layers of one feature can share a plan; the contract lock always comes
first (flow §6.2).

Every task records the loaded skill, its input, its output or evidence, and the verification
result in the plan ledger. A skill name without evidence is not proof that the skill ran.

## 4. Core rules

The binding catalog with IDs is `references/rules.md`. Read it once per session and before a
review. `AGENTS.md` → Frontend rules holds the short form.

## References

| File | Read when |
|---|---|
| `references/rules.md` | Once per session; before a review. Index of all MUST / MUST NOT rules and their machine gates |
| `references/architecture.md` | First frontend task of a session; when someone proposes another data layer, state library, form library, or hosting |
| `references/setup.md` | Editing `vite.config.ts`, `package.json`, `tsconfig.json`, the Vitest configs, `.env.example`, `src/router.tsx`, `src/app/__root.tsx`, `src/lib/*`, or the convention scripts |
| `references/react.md` | Writing components, hooks, context, Suspense or loading states, error boundaries |
| `references/anti-patterns.md` | Tempted to port a Next.js, SPA, or older TanStack habit; reviewing code |

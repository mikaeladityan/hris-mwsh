---
name: frontend-dev-flow
description: 'Entry point and architecture rules for ALL frontend work in apps/web (TanStack Start + React 19, TanStack Router and Query, react-hook-form, shadcn/ui, TanStack Table, apiFetch to the Hono API). Use this skill whenever you touch apps/web, write or review React/TypeScript there, or add a page, route, list, form, table, dialog, service, query hook, permission gate, or frontend test, even if the user only says "bikin halaman X", "tambah menu", "add a CRUD screen", "fix the UI bug", "tambah filter di tabel", or "refactor komponen ini". It picks the Fast or Standard/Full path, runs the preflight, maps each layer to the right sub-skill, and holds the rule catalog the other skills cite.'
---

# TanStack Start Frontend — Entry Point

**Team mode position:** `FE`. A contract change that breaks a narrowing in `apps/web` reaches
`FE` as the first `fe` task, not as an `ARC` edit (`feature-plan` → L115). Run `bun run team:whoami` first. Another position's work gets
the refusal of `docs/team.md` → Position guard, even when the user insists.

`apps/web` is a TanStack Start app (React 19) on Vite 8. The browser calls the Hono API
directly through `apiFetch` (`@/lib/api`) with a PASETO Bearer token. In dev, the Vite proxy
forwards `/api` to `:3000`, so the refresh cookie stays same-origin. Feature code lives in
`src/features/<module>/`, with the same path as the backend module in
`apps/api/src/modules/application/<module>/`. Route files in `src/app/` stay thin.

```
Browser (React, TanStack Router + Query)
  route beforeLoad → requirePermission (UX)      @hris/shared schemas + DTOs (the contract)
  loader → context.queryClient → <feature>.queries.ts → <feature>.service.ts
                                                     → apiFetch ──(Bearer, /api/app/...)──► Hono API
  component → use.<feature>.ts hooks (useQuery / useMutation) → same query factory and service
```

Read `references/architecture.md` once per session for the reasons behind each decision.

## 1. Choose the path

**Fast path** — a small, reversible change inside one feature (label, column, style, an
optional field already in `@hris/shared`) with none of these triggers: contract change, new
route, new service or mutation, new form or action, new permission or auth change,
cross-feature behavior, destructive action, unclear business rule, or a bug with an unknown
root cause.
→ Write the plan mini (`feature-plan`). Wait for the Plan stop (L316). Read only the affected files. Make the change. Adjust its test. Run `frontend-verify`.
For changes to a list filter, table toolbar, row action, or layout, load `frontend-design` before `frontend-ui`.
A Fast change to `apps/web/src/` still needs the Fast security check (`docs/ai-development-flow.md` §2.1): the
checklist on the diff and the evidence file; it stops only for a high or medium finding.
Fast path too: run `bun .agents/skills/lessons-learned/scripts/lessons.ts find <tool> <layer>` before the edit.

**Standard/Full path** — any tier above Fast (`docs/ai-development-flow.md` §2). Continue
with steps 2–4.

## 2. Preflight (Standard/Full path)

1. Read `docs/product-context.md` for domain work and `docs/DESIGN.md` for UI work. Read the
   closest existing feature in `src/features/` and its routes. Copy its patterns. A recent,
   clean reference: `features/master/charge-category/` and
   `app/(application)/master/charge-category/index.tsx`.
2. Read the contract you consume in `packages/shared/src/<module>/` (request, response, query
   schemas, enums) and the backend route in `apps/api/src/modules/application/<module>/`
   (path, method, `requirePerm` key). Before the `be` track merges, the route may not exist yet:
   take path, method, and key from `docs/modules/<module>/api.md` or the plan. If the shared
   schema is missing, stop: the contract comes first (flow §6.2, `backend-dev-flow`). The
   frontend does not wait for the backend service, the routes, or a running API.
3. Read `references/rules.md` once per session. Other skills cite its rule IDs.
4. Run `feature-context-load`, or read `docs/modules/<module>/` and the plan in `docs/plans/`.
   Legacy module docs in `docs/App/<module>/` are input only.
5. A new list screen needs a loading mode. If `docs/modules/<module>/ui.md` does not record it,
   ask the user exactly: "Mode daftar untuk <screen>? 1 = paginasi (default), 2 = infinite
   scroll, 3 = infinite scroll + virtualisasi". Never pick one silently. Record the answer in
   `ui.md`.
6. State the plan in a few lines, each with a verify step:
   `1. Add unit.service.ts → verify: bun run --cwd apps/web test:logic src/test/master-unit`.

## 3. Layer → skill map

Work in this order. Each layer type-checks against the one before it.

| Step | Layer | Skill |
|---|---|---|
| 0 | Screen design for a new or changed screen: floorplan, dialog or page, action placement, message channel, states, Indonesian wording | `frontend-design` |
| A | Contract use (`@hris/shared` DTOs), `<feature>.service.ts` (`apiFetch`), `<feature>.queries.ts`, `use.<feature>.ts` hooks, `ApiClientError` handling | `frontend-api-client` |
| B | Route file: `beforeLoad` guard, `validateSearch`, `loaderDeps`, loader prefetch, TableState hook, invalidation | `frontend-route` |
| C | Form schema (`.extend()` + converter), react-hook-form, `handleApiFormError`, form dialogs, destructive confirms | `frontend-forms` |
| D | Components, `DataTable` columns, dialogs, layout, design tokens, component splitting | `frontend-ui` |
| E | `requirePermission` guard, `<Can>`, sidebar `perm:`, session and refresh plumbing | `frontend-auth` |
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

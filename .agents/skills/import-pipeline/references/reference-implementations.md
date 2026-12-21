# Import Pipeline — Reference Implementations and Drift

Nine CSV imports exist (checked 2026-10-19). They share the pipeline but differ in detail.
Copy the standard below, not the nearest neighbor.

## Canonical

| Part | Copy from | Why |
|---|---|---|
| Shared contract | `packages/shared/src/forecast/recipe/import/import.schema.ts` | Zod schemas for every response (preview, enqueue, status, result), `z.uuid()` ids, state enum with 4 values, required-header list, `row_number` on issues |
| Execute, status, worker | `apps/api/src/modules/application/forecast/recipe/import/` | Token-fenced lock released in `finally`, request marker (same request → same job; other mode → 409), payload hash, state mapping, fixed `failed_reason`, resumable chunks, cache cleanup only on final failure |
| Row preview + bulk upsert | `apps/api/src/modules/application/suppliers/import/` | One row → one entity, header map, `errors` + `warnings` per row, batched DB checks, `ON CONFLICT` bulk upsert, code generation per prefix, sheet resync-all |
| FE service, queries, wizard | `apps/web/src/features/forecast/recipe/import/` | Shared schema parse in the service, `skipToken`, polling stop on terminal state and 401/403/429, generation guard, section components, full logic tests |
| FE permission + invalidation | `apps/web/src/features/inventory/issuance/fg/import/` and its route | Dedicated `inventory:fg-issuance:import` key on all four routes and the route guard; invalidation once per `import_id` |

## Drift that affects new work

Nine imports exist under `apps/api/src/modules/application/` (supplier, fragrance supplier, FG and
RM master, FG and RM stock, FG and RM issuance, FG recipe). They differ in detail. A new import
follows the canonical files above. Where the older imports differ, the standard is:

1. **Responses.** Zod schemas for preview, status, and result, parsed in the FE service (FD02).
   Older imports use TypeScript types and no runtime parse.
2. **Lock.** The recipe form: a 60 s lock fenced by a token and a request marker
   (`backend.md`). The older 1800 s simple lock releases early on a retry: the supplier worker
   deletes it on every failed attempt.
3. **State values.** Map BullMQ states to the 4 shared values. Never pass raw states through.
4. **`failed_reason`.** A fixed message. Never return `job.failedReason` raw (E04).
5. **Size status.** `GetUploadedFile(c, 413)` → 413. The playbook expects 413.
6. **Row cap.** Every import has `IMPORT_MAX_ROWS`. FG master has only the 10 MB file limit.
7. **Result retention (J10).** No import writes its result to Postgres yet.
8. **FE queries.** `skipToken`, not `enabled` (FD10). Stop polling on a terminal state and on
   401/403/429 (only recipe does). No local schema mirror (FD01).
9. **FE controls.** Recipe still uses a native `<progress>`, raw `<button>` option cards, and a
   `useEffect` for the step. The standard is in `references/frontend.md` → Hooks (step state
   derived during render) and → Components (file input, buttons, progress).
10. **Permission keys.** Older imports mix `read` and `create` keys per route. The rule is
    `references/backend.md` → Endpoints: one key on all four routes. The route guard uses the
    same key: `references/frontend.md` → Route and entry.

Common drift rule: `cross-track-common.md` → Drift.

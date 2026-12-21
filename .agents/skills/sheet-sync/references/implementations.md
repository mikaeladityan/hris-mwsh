# Google Sheets Mirror — Implementations and Drift

Checked against the code on 2026-10-19. Four mirrors exist:

| Module | BE folder | FE folder | Queue | Kill switch |
|---|---|---|---|---|
| FG | `inventory/fg/sheet/` | `features/inventory/fg/sheet/` + `fg-sheet-{link-button,sync-drawer}.tsx` | `QUEUES.FG_SHEET_SYNC` | `FG_SHEET_SYNC_ENABLED` |
| RM | `inventory/rm/sheet/` | `features/inventory/rm/sheet/` + `rm-sheet-sync-drawer.tsx` | `QUEUES.RM_SHEET_SYNC` | `RM_SHEET_SYNC_ENABLED` |
| Suppliers | `suppliers/sheet/` | `features/suppliers/sheet/` + `supplier-sheet-sync-drawer.tsx` | `QUEUES.SUPPLIER_SHEET_SYNC` | `SUPPLIER_SHEET_SYNC_ENABLED` |
| Fragrance suppliers | `suppliers/fragrance/sheet/` | `features/suppliers/fragrance/sheet/` + `fragrance-sheet-sync-drawer.tsx` | `QUEUES.SUPPLIER_FRAGRANCE_SHEET_SYNC` | `SUPPLIER_FRAGRANCE_SHEET_SYNC_ENABLED` |

## Canonical

| Part | Path | Why |
|---|---|---|
| Structure, service, worker, tests | `apps/api/src/modules/application/inventory/fg/sheet/` and `apps/api/src/test/inventory/fg/sheet/` | Complete set; header check before every action; shared response schemas with a state `z.enum` |
| Enqueue error handling, failure writes | `apps/api/src/modules/application/suppliers/sheet/{sheet.queue.ts,sheet.service.ts}` | Enqueue catches and logs; the worker calls `recordFailure` / `resolveFailures` in the service |
| Frontend | `apps/web/src/features/inventory/fg/` (sheet hooks, link button, drawer) | Only mirror with a link button and component tests |

## Drift that affects new work

| Where | Drift | Standard |
|---|---|---|
| FG, RM vs suppliers `enqueue…ResyncAll` | FG/RM remove only `completed`/`failed` jobs; suppliers treat `waiting`, `active`, `delayed` as running | Supplier logic: running = `waiting`, `active`, or `delayed` |
| FG, RM vs suppliers per-record `jobId` | FG/RM: `${action}-${id}`; suppliers: `${action}-${slug}` | Both are deterministic (J03). New code uses the id; add the slug to the payload only when the id is an `Int` |
| FG, RM `sheet.worker.ts` | Worker imports `config/prisma` to write failures | Put failure writes in the service (A04); the worker calls the service |
| Supplier `sheet.worker.ts` | `failed` handler with `void` and no catch | Catch and log in the handler, as FG does |
| Supplier `sheet.utils.ts` `findSupplierRow` | Row lookup falls back SLUG → CODE → PHONE | Slug only for new mirrors |
| Routes: suppliers, fragrance | Status GET uses the update key | Read key for the status GET (FG, RM) |
| Shared supplier sheet schema | Plain TS types and `state: z.string()` | Zod schemas + DTOs and a state `z.enum` (H01, G12), as FG |
| `<X>SheetSyncFailure.action` | `VarChar(16)` free text | Review only. A new model uses a Prisma enum (G12) |
| `src/lib/google-sheets.ts` | No request timeout | Add a timeout when you touch it (C04). The class stays: tests `spyOn` its prototype |
| FE `features/*/sheet/sheet.schema.ts` | Files that only re-export shared schemas | Import from `@hris/shared` directly (FD01) |
| FE `use.sheet.ts` | `queryKey` in the hook, `enabled` flag, `useEffect` to reset polling, `use<X>SheetSync` names with `useMutation` | Query factory in `sheet.queries.ts` (FA06), `skipToken` (FD10), `useAction*` names (FD10) |
| FE services | No response parse | Parse with the shared schema (FD02) |
| FE drawers | `STATE_LABEL: Record<string, string>` | Type the labels with the shared enum (FU07) |

One worker process runs today (`src/worker.ts`). `concurrency: 1` serializes only inside one
process: ask before you run a second worker process. Common drift rule:
`../../import-pipeline/references/cross-track-common.md` → Drift.

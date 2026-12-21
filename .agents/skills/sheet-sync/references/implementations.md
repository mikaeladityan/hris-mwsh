# Google Sheets Mirror — Implementations and Drift

Checked against the code on 2026-12-21. HRIS has no mirror yet, and no `GoogleSheetsClient`.
The first mirror becomes the canonical example; add its BE folder, FE folder, queue, and kill
switch to this file.

## Shared parts that exist

| Part | Path | Why |
|---|---|---|
| Formula escape | `packages/shared/src/lib/spreadsheet-formula.ts` (`escapeSpreadsheetFormula`) | One escape for CSV export and sheet writes (S18) |
| Queue names | `apps/api/src/config/queue.ts` (`QUEUES`) | Add `QUEUES.<X>_SHEET_SYNC` (J07) |
| Worker registration | `apps/api/src/worker.ts` | Register the sheet worker with `attachWorkerLogging` (J01) |

## Rules for new work

These rules come from drift in earlier mirrors. Apply them to the first HRIS mirror.

| Topic | Standard |
|---|---|
| `enqueue<X>SheetResyncAll` running check | Running = `waiting`, `active`, or `delayed`. Remove only `completed` or `failed` jobs before a new start |
| Per-record `jobId` | `${action}-${id}`, deterministic (J03). Add the slug to the payload only when the id is an `Int` |
| Failure writes | Put them in the service (A04); the worker calls the service. The worker never imports `config/prisma` |
| Worker `failed` handler | Catch and log in the handler; never `void` without a catch |
| Row lookup | Slug only. No fallback to an editable code or a phone number |
| Status GET permission | The read key. The three POST routes use the write key |
| Shared sheet schema | Zod schemas, DTOs, and a state `z.enum` (H01, G12). No plain TS types, no `state: z.string()` |
| `<X>SheetSyncFailure.action` | A Prisma enum (G12), not free text |
| `GoogleSheetsClient` | A class in `src/lib/` with a request timeout (C04). Tests `spyOn` its prototype |
| FE schema files | Import from `@hris/shared` directly. No file that only re-exports shared schemas (FD01) |
| FE hooks | Query factory in `sheet.queries.ts` (FA06), `skipToken` (FD10), `useAction*` names (FD10). No `queryKey` in the hook, no `enabled` flag, no `useEffect` to reset polling |
| FE services | Parse every response with the shared schema (FD02) |
| FE drawer labels | Type the labels with the shared enum (FU07), not `Record<string, string>` |

One worker process runs today (`src/worker.ts`). `concurrency: 1` serializes only inside one
process: ask before you run a second worker process. Common drift rule:
`../../import-pipeline/references/cross-track-common.md` → Drift.

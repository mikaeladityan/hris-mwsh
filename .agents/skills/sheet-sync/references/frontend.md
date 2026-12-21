# Google Sheets Mirror — Frontend

Canonical: the FG mirror.
- `apps/web/src/features/inventory/fg/sheet/{sheet.service.ts,use.sheet.ts}`
- `apps/web/src/features/inventory/fg/components/{fg-sheet-link-button.tsx,fg-sheet-sync-drawer.tsx,fg-toolbar.tsx}`
- Tests: `apps/web/src/test/inventory/fg/sheet/` (service, hooks, link button, drawer).

The FG files predate the current rule catalog. Copy the behavior, and apply the rules below
where the FG code drifts (`implementations.md`).

## Service

```ts
const BASE = "/inventory/fg/sheet";

export const resyncOne = async (slug: string): Promise<ResponseResyncOneFGSheetDTO> =>
    ResponseResyncOneFGSheetSchema.parse(await apiFetch<unknown>(`${BASE}/resync/${encodeURIComponent(slug)}`, { method: "POST" }));
export const resyncFailed = async (): Promise<ResponseResyncFailedFGSheetDTO> => /* POST /resync-failed */;
export const resyncAll = async (): Promise<ResponseResyncAllFGSheetDTO> => /* POST /resync-all */;
export const getResyncAllStatus = async (): Promise<ResponseResyncAllStatusFGSheetDTO> => /* GET /resync-all/status */;
```

- Import DTOs from `@hris/shared/<module>/sheet/sheet.schema`. No FE file that only re-exports
  them (FD01).
- Encode the slug in the path.

## Query factory and hooks

```ts
// sheet.queries.ts
export const FG_SHEET_KEY = "inventory.fg.sheet";
const POLL_INTERVAL_MS = 2000;
type FGSheetResyncState = (typeof FG_SHEET_RESYNC_STATES)[number];   // shared enum array
const TERMINAL: ReadonlySet<FGSheetResyncState> = new Set(["completed", "failed"]);

export const fgSheetQueries = {
    resyncAllStatus: () => queryOptions({
        queryKey: [FG_SHEET_KEY, "resyncAllStatus"],
        queryFn: sheetService.getResyncAllStatus,
        retry: false, staleTime: 0, gcTime: 0,
        refetchInterval: (query) =>
            query.state.status === "error" || (query.state.data && TERMINAL.has(query.state.data.state)) ? false : POLL_INTERVAL_MS,
    }),
};
```

`use.sheet.ts`:
- `useActionFGSheetSync()` → `resyncOne`, `resyncFailed` mutations with
  `useMutation<ResponseDTO, ApiClientError, Variables>` (FT09, FD10).
- `useActionFGResyncAll(open)` → `start` mutation plus the status query. Gate the query with
  `skipToken` in `queryFn` when the drawer is closed and no start happened (FD10).
- The polling loop is data-driven: it stops at `completed`, `failed`, or any query error. No
  `setInterval`.
- `isRunning` comes from the latest status, not from a local flag.

Error handling (FD03):

| Status | Where | UI |
|---|---|---|
| 503 | any mutation | Set the disabled atom; toast "Sheet sync nonaktif di server" |
| 409 | `resyncAll` start | Not an error: a job already runs. Start polling |
| 404 | status query | No job or expired (> 1 h). Hide the bar; no toast |
| other | any | `errorAtom` toast with the message |

The disabled flag is a jotai atom (`sheetSyncDisabledAtom`) so the drawer and the toolbar agree.
FT07 allows it as import-sheet state. Use one atom per module.

## Components

**Link button** (`<x>-sheet-link-button.tsx`):
- Read `import.meta.env.VITE_GOOGLE_<X>_SHEET_URL`; accept it only when it starts with
  `https://` (FS03).
- No URL → a disabled `Button` inside a `Tooltip` "URL Google Sheet belum dikonfigurasi".
- URL → `Button asChild` with `<a target="_blank" rel="noopener noreferrer">`.

**Sync drawer** (`<x>-sheet-sync-drawer.tsx`):
- `Sheet` → `SheetContent side="right"` with `SheetTitle` and `SheetDescription` (FU05).
- Block 1: "Sync ulang seluruh sheet" button + `Progress` + state label + `synced/total (percent)`.
  Button text by state: "Memulai..." → "Sinkronisasi berjalan..." → "Coba lagi" after failed.
- Block 2: "Resync semua kegagalan" + the last result "`enqueued` dari `total` job dienqueue ulang".
- Disabled → `Alert variant="destructive"`; both buttons disabled.
- State labels: `Record<(typeof FG_SHEET_RESYNC_STATES)[number], string>` in a `.labels.ts`
  file (FU07), not `Record<string, string>`.

**Toolbar wiring:** `<Can perm={write key}>` around "Sync Sheet"; the link button sits beside it.
The drawer `open` state lives in the list page component.

## Tests

| File | Checks |
|---|---|
| `sheet.service.test.ts` | Exact `apiFetchMock.mock.calls` for the four endpoints |
| `use.sheet.test.tsx` | 503 → disabled + toast; 409 → polling, no toast; 404 → no toast; polling stops at `completed` and `failed` |
| `<x>-sheet-link-button.test.tsx` | No URL → disabled; `http://` URL rejected; valid URL → link with `noopener` |
| `<x>-sheet-sync-drawer.test.tsx` | Button states for idle, running, failed, disabled (behavior risk, FQ02) |

Mock the service in hook tests and the hooks in component tests (FQ03).

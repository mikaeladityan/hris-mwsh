# Google Sheets Mirror — Frontend (BFF)

**Pattern (no HRIS implementation yet).** HRIS has no mirror. The first mirror becomes the
canonical example (`implementations.md`). Files go in `apps/web/src/features/<module>/sheet/` and
`apps/web/src/features/<module>/components/`; tests go in `apps/web/src/test/<module>/sheet/`
(service, hooks, link button, drawer). The examples use the target module `employee`.

The browser never calls the Go API (ADR 0033). Each call is a server function that uses `bffCall`.

## Server functions and service

```ts
// sheet.functions.ts — pattern of apps/web/src/features/me/signature/signature.functions.ts
export const sheetResyncAllFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/sheet/resync-all", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/sheet/resync-all", "post", data));
```

```ts
// sheet.service.ts
export const resyncAll = async (): Promise<ResponseResyncAllEmployeeSheetDTO> =>
    unwrapBff(await sheetResyncAllFn({ data: {} }));
export const getResyncAllStatus = async (): Promise<ResponseResyncAllStatusEmployeeSheetDTO> =>
    unwrapBff(await sheetResyncAllStatusFn({ data: {} }));
// resyncOne(slug) and resyncFailed() follow the same shape
```

- A POST server function uses `method: "POST"`. The status read uses `GET`.
- Add each path and method to `API_PATH_METHODS` in `apps/web/src/lib/api-paths.ts`. The type forces
  one entry per path of the generated contract. The BFF has no generic proxy.
- Import DTOs from `apps/web/src/lib/contract-types.ts`. No local copy (FD01).
- The slug is a path parameter. `bffCall` encodes it and refuses `.` and `..`.

## Query factory and hooks

```ts
// sheet.queries.ts
export const EMPLOYEE_SHEET_KEY = "employee.sheet";
const POLL_INTERVAL_MS = 2000;
type EmployeeSheetResyncState = ResponseResyncAllStatusEmployeeSheetDTO["state"];   // generated enum
const TERMINAL: ReadonlySet<EmployeeSheetResyncState> = new Set(["completed", "failed"]);

export const employeeSheetQueries = {
    resyncAllStatus: () => queryOptions({
        queryKey: [EMPLOYEE_SHEET_KEY, "resyncAllStatus"],
        queryFn: sheetService.getResyncAllStatus,
        retry: false, staleTime: 0, gcTime: 0,
        refetchInterval: (query) =>
            query.state.status === "error" || (query.state.data && TERMINAL.has(query.state.data.state)) ? false : POLL_INTERVAL_MS,
    }),
};
```

`use.sheet.ts`:
- `useActionEmployeeSheetSync()` → `resyncOne`, `resyncFailed` mutations with
  `useMutation<ResponseDTO, ApiClientError, Variables>` (FT09, FD10).
- `useActionEmployeeResyncAll(open)` → `start` mutation plus the status query. Gate the query with
  `skipToken` in `queryFn` when the drawer is closed and no start happened (FD10).
- The polling loop is data-driven: it stops at `completed`, `failed`, or any query error. No
  `setInterval`.
- `isRunning` comes from the latest status, not from a local flag.

Error handling (FD03). A server function returns a `BffResult`; a failure keeps its status:

| Status | Where | UI |
|---|---|---|
| 503 | any mutation | Set the disabled atom; toast "Sheet sync nonaktif di server" |
| 409 | `resyncAll` start | Not an error: a job already runs. Start polling |
| 404 | status query | No job or expired. Hide the bar; no toast |
| other | any | `errorAtom` toast with the message |

The disabled flag is a jotai atom (`sheetSyncDisabledAtom`) so the drawer and the toolbar agree.
FT07 allows it as import-sheet state. Use one atom per module.

## Components

**Link button** (`<x>-sheet-link-button.tsx`):
- Read `import.meta.env.VITE_GOOGLE_<X>_SHEET_URL`; accept it only when it starts with
  `https://` (FS03). The URL is public by design. A secret never uses a `VITE_` name (FS05).
- No URL → a disabled `Button` inside a `Tooltip` "URL Google Sheet belum dikonfigurasi".
- URL → `Button asChild` with `<a target="_blank" rel="noopener noreferrer">`.

**Sync drawer** (`<x>-sheet-sync-drawer.tsx`):
- `Sheet` → `SheetContent side="right"` with `SheetTitle` and `SheetDescription` (FU05).
- Block 1: "Sync ulang seluruh sheet" button + `Progress` + state label + `synced/total (percent)`.
  Button text by state: "Memulai..." → "Sinkronisasi berjalan..." → "Coba lagi" after failed.
- Block 2: "Resync semua kegagalan" + the last result "`enqueued` dari `total` job dienqueue ulang".
- Disabled → `Alert variant="destructive"`; both buttons disabled.
- State labels: `Record<EmployeeSheetResyncState, string>` in a `.labels.ts` file (FU07), not
  `Record<string, string>`.

**Toolbar wiring:** `<Can perm="<module>:update">` around "Sync Sheet"; the link button sits beside it.
The drawer `open` state lives in the list page component.

## Tests

| File | Checks |
|---|---|
| `sheet.service.test.ts` | The four server function calls with the exact arguments (FQ07) |
| `use.sheet.test.tsx` | 503 → disabled + toast; 409 → polling, no toast; 404 → no toast; polling stops at `completed` and `failed` |
| `<x>-sheet-link-button.test.tsx` | No URL → disabled; `http://` URL rejected; valid URL → link with `noopener` |
| `<x>-sheet-sync-drawer.test.tsx` | Button states for idle, running, failed, disabled (behavior risk, FQ02) |

Mock the service in hook tests and the hooks in component tests (FQ03).

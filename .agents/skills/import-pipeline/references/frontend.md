# Import Pipeline — Frontend

Rules: FA02, FA04, FA09, FT02, FT03, FT05, FT09, FD01–FD03, FD05, FD10, FF07, FU01, FU04,
FU05, FU08, FS01, FS08, FQ01, FQ03, FQ04, FQ07.
Reference implementation: `apps/web/src/features/forecast/recipe/import/` and its route
`apps/web/src/app/(application)/forecast/recipe/import.tsx`. Tests:
`apps/web/src/test/forecast/recipe/import/`.

## Folder

```
src/features/<module>/<scope>/import/
├─ import.service.ts      # apiFetch only; shared schema parse on every response
├─ import.queries.ts      # queryOptions: preview(id), status(id)
├─ use.import.ts          # useAction<X>Import, use<X>ImportStatus, use<X>ImportWizard
└─ components/
   ├─ index.tsx           # <X>ImportWizard: header, step list, one Card, error line
   └─ sections/{upload,preview,execute,result}-section.tsx
```

No `import.schema.ts` in the feature folder. Header constants, DTOs, and enums come from
`@hris/shared/<module>/<scope>/import/import.schema` (FD01, FT02).

## Service

```ts
const BASE = "/<module>/<scope>/import";

export const preview = async (file: File): Promise<Response<X>ImportPreviewDTO> => {
    const formData = new FormData();
    formData.append("file", file);                       // field name "file" = GetUploadedFile
    const response: unknown = await apiFetch<unknown>(`${BASE}/preview`, { method: "POST", formData });
    return Response<X>ImportPreviewSchema.parse(response);   // FT03
};
export const getPreview = async (id: string) => Response<X>ImportPreviewSchema.parse(await apiFetch<unknown>(`${BASE}/preview/${id}`));
export const execute = async (body: Request<X>ImportDTO) => ResponseEnqueue<X>ImportSchema.parse(await apiFetch<unknown>(`${BASE}/execute`, { method: "POST", json: body }));
export const getStatus = async (id: string) => Response<X>ImportStatusSchema.parse(await apiFetch<unknown>(`${BASE}/status/${id}`));
```

Explicit return types, no try/catch (FD02, FD03).

## Query factory and polling

```ts
const ROOT = "<module>.<scope>.import";
export const <x>ImportQueries = {
    preview: (id: string) => queryOptions({
        queryKey: [ROOT, "preview", id],
        queryFn: id ? () => service.getPreview(id) : skipToken,          // FD10: no `enabled`
        retry: false,
    }),
    status: (id: string) => queryOptions({
        queryKey: [ROOT, "status", id],
        queryFn: id ? () => service.getStatus(id) : skipToken,
        retry: false,
        refetchInterval: (query) => {
            const state = query.state.data?.state;
            if (!id || state === "completed" || state === "failed") return false;
            const error = query.state.error;
            if (error instanceof ApiClientError && [401, 403, 429].includes(error.status)) return false;  // FS08
            return 1000;
        },
    }),
};
```

Polling interval: 1000 ms. Put `refetchInterval` in the query factory, not in the hook, so the
factory test covers it.

## Hooks

- `useAction<X>Import()` → `{ preview, execute }`, each
  `useMutation<ResponseDTO, ApiClientError, RequestDTO>` with a `mutationKey` (FT09, FD10).
- `use<X>ImportStatus(id)` → `useQuery(<x>ImportQueries.status(id))` plus `done`, `failed`,
  `progress`, `result`.
- Invalidation: when the status first reaches `completed` or `failed`, invalidate the module
  root keys once per `import_id` (`useRef(new Set<string>())` guard). Use
  `invalidateQueries({ queryKey: [ROOT_KEY], type: "all" })` (FD05). Invalidate on `failed`
  too, because earlier chunks are already written. Add `invalidateRecipeBom(client)` when the
  import changes stock or recipes (`@/lib/recipe-bom-cache`).
- `use<X>ImportWizard()` owns the wizard state:

| State | Condition | UI |
|---|---|---|
| `idle` | no file or file chosen, no preview | Upload section; button disabled without a file |
| `uploading` | preview mutation pending | Button text `Memproses…`, disabled |
| `previewing` | preview loaded | Counts, row table with errors, mode choice; execute disabled when `valid` is 0 |
| `executing` | `submittedId` set, status not terminal | Progress bar, `aria-live="polite"` |
| `done` | status `completed` or `failed` | Result section: counters, skipped rows, `failed_reason` |
| `error` | any mutation or status error | `role="alert"` message; keep the current step |

Derive `done` from the status query during render. Do not copy it into state with `useEffect`
(FT05). The recipe wizard does that today; do not copy it.

Guard double submit with a `busy` ref and a `generation` ref. `restart()` bumps the generation,
so a late response from an old file never shows (recipe `useRecipeImportWizard`).

Client checks before upload (UX only, FF05): `.csv` extension, size > 0, size ≤ 10 MiB.

## Error mapping

| Status | Message (Indonesian) | Next step |
|---|---|---|
| 400 | Server message (header, format, expired preview) | Stay; offer "Unggah ulang" |
| 403 | Global handler | Route guard should have caught it |
| 404 | "Sesi import tidak ditemukan atau sudah kedaluwarsa" | `restart()` |
| 409 | Server message (lock held, different request) | Stay; poll the status |
| 413 | "File melebihi batas maksimum" + the limit | Stay |

Show messages in the wizard (`role="alert"`) or through `errorAtom` / `FetchError`; pick one per
wizard, never both.

## Route and entry

```tsx
export const Route = createFileRoute("/(application)/<module>/<scope>/import/")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.<group>.<importKey>),
    component: <X>ImportWizard,
});
```

- The guard key equals the backend execute key. A guard on `read` while execute needs `create`
  shows a wizard that fails at step 3 (supplier drift).
- List page entry: `<Can perm={PERMISSIONS.<group>.<importKey>}>` around a `Button asChild` +
  `Link to="/<module>/<scope>/import"`. Sidebar entry only when the import is a main task
  (stock imports): `perm:` on the item (FS01).

## Components

- Root: `flex w-full flex-col gap-5` (FU03), title, "Kembali" button, a four-step `<ol>`, one
  `Card` with the active section.
- Upload: a hidden `<input type="file" accept=".csv,text/csv">` opened by a shadcn `Button`, and a drop
  zone (DS-N03; pattern: `file-upload` → `references/frontend.md` → Dropzone). Show the required
  headers from `<X>_IMPORT_REQUIRED_HEADERS` and the limits text.
- Preview: show counts with `StatusPill` or `Badge`. Show the rows with errors in a `DataTable` or a
  bounded scroll list.
- Mode choice: option cards built on `Button` with `aria-pressed`, `@/components/ui/select`, or
  `RadioGroup` (`components/ui/radio-group.tsx`) (FU01). The recipe wizard
  uses raw `<button>` option cards; do not copy that.
- Execute: `@/components/ui/progress` (not native `<progress>`), state text, "Periksa Status"
  button when the status query errors.
- Result: counters in a `dl`, skipped rows with `row_number` and message, "Import File Baru"
  and "Kembali" buttons.
- All text in Indonesian (FU08). Icons `aria-hidden` (FU05).

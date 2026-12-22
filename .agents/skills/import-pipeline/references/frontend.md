# Import Pipeline — Frontend (BFF)

**Pattern (no HRIS implementation yet).** Rules: FA02, FA04, FA09, FT02, FT03, FT05, FT09,
FD01–FD03, FD05, FD10, FF07, FU01, FU04, FU05, FU08, FS01, FS08, FQ01, FQ03, FQ04, FQ07.

The browser never calls the Go API (ADR 0033). The file goes to a BFF file route. Every other call
is a server function that calls the Go API through `apps/web/src/lib/api.server.ts`.

Planned shared parts (`docs/modules/import-platform/ui.md`): `CsvUploadPanel`,
`TemplateDownloadButton`, `ImportProgress`, `ImportRowErrors`, and the pure `deriveImportStep`.
Use them in the upload, preview, execute, and result sections. Do not write a second upload
component.

Shared parts that exist: `apps/web/src/components/import/` (`import-steps.tsx`,
`import-run-alerts.tsx`, `csv-rules-alert.tsx`, `import-messages.ts`) and
`apps/web/src/lib/import-status-poll.ts` (`importStatusPollInterval`). Tests go to
`apps/web/src/test/<module>/import/`.

## Folder

```
apps/web/src/features/<module>/import/
├─ import.functions.ts    # createServerFn: getPreview, execute, getStatus (bffCall)
├─ import.service.ts      # preview(file) through the file route; the rest unwrap the server functions
├─ import.queries.ts      # queryOptions: preview(id), status(id)
├─ use.import.ts          # useAction<X>Import, use<X>ImportStatus, use<X>ImportWizard
└─ components/
   ├─ index.tsx           # <X>ImportWizard: header, step list, one Card, error line
   └─ sections/{upload,preview,execute,result}-section.tsx
apps/web/src/app/api/files/<import>.ts   # the file route (pattern of file-upload)
```

No schema file for wire types. DTOs and enums come from `apps/web/src/lib/contract-types.ts`
(FD01, FT02).

## Server functions and service

Server function (pattern of `apps/web/src/features/me/signature/signature.functions.ts`):

```ts
export const importStatusFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/<module>/import/status/{import_id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/<module>/import/status/{import_id}", "get", data));
```

- A state-changing function (`execute`) uses `method: "POST"`. A read uses `GET`.
- Every path is a key of the generated contract. Add it to `API_PATH_METHODS` in
  `apps/web/src/lib/api-paths.ts`. The BFF has no generic proxy.
- The service unwraps each result: `unwrapBff(await importStatusFn({ data: { params: { import_id } } }))`.
  Explicit return types, no try/catch (FD02, FD03).

File upload for the preview uses the file route and `postFile`-style helper of `file-upload` →
`references/frontend.md`. Differences for a CSV:
- `FILE_RULES` entry: body limit 10 MiB plus the multipart envelope, file limit 10 MiB, type `text/csv`.
- The route forwards the file to `POST /api/app/<module>/import/preview`.
- The Go route name must be in `uploadPaths` (`apps/api/internal/app/app.go`).
- Open question: whether a server function can take a `FormData` body is not decided. Use the file
  route until a decision says otherwise.

## Query factory and polling

```ts
const ROOT = "<module>.import";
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
        refetchInterval: (query) => importStatusPollInterval(query.state),   // FS08
    }),
};
```

`importStatusPollInterval` polls every 1000 ms. It stops at `completed` and `failed`, and on 401,
403, and 429. A 5xx keeps polling. Put `refetchInterval` in the query factory so its test covers it.

## Hooks

- `useAction<X>Import()` → `{ preview, execute }`, each
  `useMutation<ResponseDTO, ApiClientError, RequestDTO>` with a `mutationKey` (FT09, FD10).
- `use<X>ImportStatus(id)` → `useQuery(<x>ImportQueries.status(id))` plus `done`, `failed`,
  `progress`, `result`.
- Invalidation: when the status first reaches `completed` or `failed`, invalidate the module
  root keys once per `import_id` (`useRef(new Set<string>())` guard). Use
  `invalidateQueries({ queryKey: [ROOT_KEY], type: "all" })` (FD05). Invalidate on `failed`
  too, because earlier chunks are already written.
- `use<X>ImportWizard()` owns the wizard state:

| State | Condition | UI |
|---|---|---|
| `idle` | no file or file chosen, no preview | Upload section; button disabled without a file |
| `uploading` | preview mutation pending | Button text `Memproses…`, disabled |
| `previewing` | preview loaded | Counts, row table with errors, mode choice; execute disabled when `valid` is 0 |
| `executing` | `submittedId` set, status not terminal | Progress bar, `aria-live="polite"` |
| `done` | status `completed` or `failed` | Result section: counters, skipped rows, `failed_reason` |
| `error` | any mutation or status error | `role="alert"` message; keep the current step |

Derive `done` from the status query during render. Do not copy it into state with `useEffect` (FT05).

Guard double submit with a `busy` ref and a `generation` ref. `restart()` bumps the generation,
so a late response from an old file never shows.

Client checks before upload (UX only, FF05): `.csv` extension, size > 0, size ≤ 10 MiB.

## Error mapping

| Status | Message (Indonesian) | Next step |
|---|---|---|
| 400 | Server message (header, format, expired preview) | Stay; offer "Unggah ulang" |
| 403 | Global handler | Route guard should have caught it |
| 404 | "Sesi import tidak ditemukan atau sudah kedaluwarsa" | `restart()` |
| 409 | Server message (an import already runs, another mode) | Stay; poll the status |
| 413 | "File melebihi batas maksimum" + the limit | Stay |

A server function returns a `BffResult`. A failure keeps its status and body (`apps/web/src/lib/bff-result.ts`).
Show messages in the wizard (`role="alert"`) or through `errorAtom`; pick one per wizard, never both.

## Route and entry

```tsx
export const Route = createFileRoute("/(application)/<module>/import/")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.<group>.<importKey>),
    component: <X>ImportWizard,
});
```

The guard is `requirePermission(store, keys)` in `apps/web/src/features/auth/require-permission.ts`.
It is UX only; the Go `RequirePerm` is the authority (BR4).

- The guard key equals the backend execute key. A guard on `read` while execute needs `create`
  shows a wizard that fails at step 3.
- List page entry: `<Can perm="<module>:import">` around a `Button asChild` + `Link`. A sidebar entry only
  when the import is a main task: `perm:` on the item in `apps/web/src/components/layout/sidebar.config.ts` (FS01).

## Components

- Root: `flex w-full flex-col gap-5` (FU03), title, "Kembali" button, a four-step `<ol>`, one
  `Card` with the active section. Reuse `components/import/import-steps.tsx`.
- Upload: a hidden `<input type="file" accept=".csv,text/csv">` opened by a shadcn `Button`, and a drop
  zone (DS-N03). Show the required headers and the limits text (`csv-rules-alert.tsx`).
- Preview: counts with `StatusPill` or `Badge`. Rows with errors in a `DataTable` or a bounded scroll list.
- Mode choice: option cards built on `Button` with `aria-pressed`, `@/components/ui/select`, or
  `@/components/ui/radio-group` (FU01). Never raw `<button>` option cards.
- Execute: `@/components/ui/progress` (not native `<progress>`), state text, "Periksa Status"
  button when the status query errors.
- Result: counters in a `dl`, skipped rows with `row_number` and message, "Import File Baru"
  and "Kembali" buttons.
- All text in Indonesian (FU08). Icons `aria-hidden` (FU05).

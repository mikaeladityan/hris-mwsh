# Template — List Route (three loading modes)

Example feature: `master/charge-category` (real code). The backend list endpoint is
`GET /api/app/master/charge-category` with `search`, `is_active`, `sortBy`, `sortOrder`,
`page`, and `take` (shared `QueryChargeCategorySchema`). It returns
`PaginatedResponse<ResponseChargeCategoryDTO, QueryChargeCategoryDTO>`. Drop the params your
endpoint does not have.

Before you copy: read the screen's mode in `docs/modules/<module>/ui.md` → "List loading mode".
If it is missing, ask the user exactly:

"Mode daftar untuk <screen>? 1 = paginasi (default), 2 = infinite scroll,
3 = infinite scroll + virtualisasi"

Record the answer in `ui.md` before you write code. Then copy the shared parts and one mode.

| Part | Mode 1 `paged` | Mode 2 `infinite` | Mode 3 `infinite-virtual` |
|---|---|---|---|
| URL search | shared query schema | same schema; `stripSearchParams(["page", "take"])` removes both keys | same as mode 2 |
| Loader | `query(...)` + `xQueries.list` | `infiniteQuery(...)` + `xQueries.feed` | same as mode 2 |
| Component | `DataTable` with pager | `DataTable` + `loadMore` | `DataTable virtualize` + `loadMore` |

Owned elsewhere, used here:
- Service, query factory (`list`, `feed`, root key), feature hooks: `frontend-api-client` →
  `references/client.md`.
- `DataTable`, `SortableHeader`, columns, `TableSkeleton`: `frontend-ui` → `references/data-table.md`.
- `requirePermission`, `<Can>`, `PERMISSIONS`: `frontend-auth`.
- Table state hook: `references/search-state.md`.

## Shared — the search schema

The search schema is the shared query schema. Do not write a local one (FT02, FD01).

```ts
// packages/shared/src/master/charge-category/charge-category.schema.ts (contract, backend owner)
export const QueryChargeCategorySchema = z.object({
    search: z.string().trim().max(100).optional(),
    is_active: zQueryBool.optional(),
    sortBy: z.enum(["name", "created_at"]).optional(),
    sortOrder: z.enum(["asc", "desc"]).optional(),
    page: zQueryNumber.pipe(z.number().int().min(1)).default(1).optional(),
    take: zQueryNumber.pipe(z.number().int().min(1).max(500)).default(20).optional(),
});
```

- A missing filter or sort field is a contract change: the backend owner adds it first
  (`backend-endpoint`, flow §6.2).
- Test the schema in `packages/shared` (backend owner) and the table state hook in
  `src/test/<module>/` (FQ01).

## Mode 1 `paged` — route file

```tsx
// src/app/(application)/master/charge-category/index.tsx
import { createFileRoute } from "@tanstack/react-router";
import { requirePermission } from "@/features/auth/require-permission";
import { PERMISSIONS } from "@/shared/permissions";
import { startQuery } from "@/lib/loader-prefetch";
import { chargeCategoryQueries } from "@/features/master/charge-category/charge-category.queries";
import { QueryChargeCategorySchema } from "@hris/shared/master/charge-category/charge-category.schema";
import { ChargeCategoryList } from "@/features/master/charge-category/components";

export const Route = createFileRoute("/(application)/master/charge-category/")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.master.chargeCategoryRead),
    validateSearch: (search) => QueryChargeCategorySchema.parse(search),
    loaderDeps: ({ search }) => ({ search }),
    // The list never waits: the table shows TableSkeleton and TableLoadError (FD05).
    loader: ({ context, deps }) => {
        startQuery(context.queryClient, chargeCategoryQueries.list(deps.search));
    },
    component: ChargeCategoryListPage,
});

function ChargeCategoryListPage() {
    return <ChargeCategoryList />;
}
```

The real file `master/charge-category/index.tsx` uses this form (FD05).

## Mode 1 `paged` — list component (excerpt)

```tsx
// src/features/master/charge-category/components/index.tsx
export function ChargeCategoryList() {
    usePageTitle("Jenis Biaya PO");
    const table = useChargeCategoryTableState();
    const [formOpen, setFormOpen] = useState(false);
    const [editId, setEditId] = useState<number | null>(null);
    const { data, meta, isLoading } = useChargeCategoryQuery(table.queryParams);
    const { remove } = useActionChargeCategory();

    const columns = useMemo(() => ChargeCategoryColumns({
        sortBy: table.sortBy, sortOrder: table.sortOrder, onSort: table.onSort,
        onEdit: (id) => { setEditId(id); setFormOpen(true); },
        onDelete: (id) => remove.mutateAsync(id),
    }), [table.sortBy, table.sortOrder, table.onSort, remove]);

    return (
        <div className="flex w-full flex-col gap-5">
            {/* header: h1 + description + <Can perm={PERMISSIONS.master.chargeCategoryCreate}> create Button */}
            <Card className="rounded-md border-border shadow-none">
                <CardHeader className="flex flex-col gap-3 p-4 md:flex-row md:items-center md:justify-between md:p-6">
                    <InputGroup className="w-full bg-card md:w-72">
                        <InputGroupAddon><Search className="size-4 text-muted-foreground" /></InputGroupAddon>
                        <InputGroupInput placeholder="Cari nama jenis biaya..." value={table.search}
                            onChange={(event) => table.setSearch(event.target.value)} aria-label="Cari jenis biaya" />
                    </InputGroup>
                    {/* filter buttons: table.setActiveOnly(...) */}
                </CardHeader>
                <CardContent className="border-t border-border p-6">
                    {isLoading ? <TableSkeleton /> : (   // initial load only; keep the table during a refetch (DS-M04)
                        <DataTable
                            tableId="charge-category-table"
                            columns={columns}
                            data={data}
                            page={table.queryParams.page || 1}
                            pageSize={table.queryParams.take || 25}
                            total={meta?.total ?? 0}
                            onPageChange={table.setPage}
                            onPageSizeChange={table.setPageSize}
                            getRowId={(row: ResponseChargeCategoryDTO) => String(row.id)}
                        />
                    )}
                </CardContent>
            </Card>
            <ChargeCategoryFormDialog id={editId} open={formOpen}
                onOpenChange={(open) => { setFormOpen(open); if (!open) setEditId(null); }} />
        </div>
    );
}
```

- The component reads the URL only through the table state hook. It never calls
  `Route.useSearch()` of a route file.
- `onDelete` returns the `mutateAsync` promise, so `ConfirmDialog` stays open on a failure
  (`templates/form-routes.md` → Destructive actions).
- Columns live in `components/table/columns.tsx` (`frontend-ui`).

## Mode 2 `infinite` — route file and component

```tsx
import { createFileRoute, stripSearchParams } from "@tanstack/react-router";
import { startInfiniteQuery } from "@/lib/loader-prefetch";
// route: strip stale page and take from the URL (FD04), as purchase/po/index.tsx does
search: { middlewares: [stripSearchParams(["page", "take"] as never)] },
// loader: first page only; page and take never come from the URL
loader: ({ context, deps }) => {
    const { page: _page, take: _take, ...filters } = deps.search;
    startInfiniteQuery(context.queryClient, chargeCategoryQueries.feed(filters));
},
```

```tsx
// feature component (excerpt)
const { page: _page, take: _take, ...filters } = table.queryParams;
const feed = useInfiniteQuery(chargeCategoryQueries.feed(filters));
const rows = useMemo(() => feed.data?.pages.flatMap((p) => p.items) ?? [], [feed.data]);   // derived, not state (FT05)
const total = feed.data?.pages[0]?.total ?? 0;

<DataTable tableId="charge-category-feed" columns={columns} data={rows}
    page={1} pageSize={rows.length || 1} total={rows.length} showPagination={false}
    onPageChange={() => {}} onPageSizeChange={() => {}} virtualize={false}
    loadMore={{ total, hasNextPage: feed.hasNextPage, isFetchingNextPage: feed.isFetchingNextPage,
                onLoadMore: () => void feed.fetchNextPage() }} />
```

- `chargeCategoryQueries.feed` is the `infiniteQueryOptions` of `frontend-api-client/references/client.md`
  → Infinite query; it does not exist in this feature yet. Real mode 3 screens: the purchase PO lists.
- `loadMore` renders the live count "Menampilkan N dari total" and a "Muat lagi" fallback button (FU04).
- A sentinel in the last row loads the next page (`frontend-ui` `data-table.md`).

## Mode 3 `infinite-virtual`

Same route and query as mode 2. Pass `virtualize` (the default) to `DataTable`, so only the
visible rows render. Keep the same `loadMore` prop.

## Checklist for a new list route

- [ ] Mode recorded in `ui.md`; the user chose it.
- [ ] `beforeLoad` guard, `<Can>` on the create button, sidebar `perm:` (FS01).
- [ ] `validateSearch` with the shared query schema; `loaderDeps` returns the search.
- [ ] The loader and the hook use the same factory call; new loader lines use `query` /
      `infiniteQuery` (FD05).
- [ ] Table state hook owns the URL; filter changes reset `page: 1`; search debounces (FD04).
- [ ] Mode 2/3: `stripSearchParams` removes `page` and `take`; the `DataTable` `loadMore` prop; a recorded `maxPages` choice.
- [ ] Pending, empty, and error states (FU04). Indonesian text (FU08).
- [ ] Tests: table state hook, query factory, service calls (FQ01, FQ07).

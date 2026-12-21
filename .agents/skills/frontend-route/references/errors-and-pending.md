# Frontend routes — errors, not found, pending

Rules: FD03, FU04, FS06.

## Errors, not found, and loading

`src/router.tsx` sets the router defaults:

```tsx
const router = createTanStackRouter({
    routeTree,
    context: { queryClient, store: jotaiStore },
    scrollRestoration: true,
    defaultPreload: "intent",
    defaultPreloadStaleTime: 0,
    defaultNotFoundComponent: NotFound,                       // inline in router.tsx: "Halaman tidak ditemukan"
    defaultErrorComponent: DefaultRouteError,                 // RouteError with retry = router.invalidate()
});
```

`RouteError` (`@/components/route-error`) is the default error UI:
- `ApiClientError` with status 403 → "Akses Ditolak" with a link to the dashboard.
- Any other error → "Gagal Memuat Halaman", the message with ANSI codes removed, a
  "Coba Lagi" button, and a link to the dashboard.
- A route error retry calls `router.invalidate()`; the errorComponent `reset` leaves the failed loader (L250).
- It never renders a stack trace (FS06).

### No `notFound()` from the API layer

`apiFetch` throws `ApiClientError` for every non-2xx, also 404 (FD03). No ERP code calls
`notFound()` today. A detail route that needs a "not found" text overrides `errorComponent`
and checks the status. Real example: `app/(application)/warehouse/$slug/index.tsx`.

```tsx
function WarehouseDetailError({ error }: { error: unknown }) {
    const notFound = error instanceof ApiClientError && error.status === 404;
    return (
        <div className="flex flex-col items-center justify-center gap-3 py-24">
            <AlertTriangle className="h-8 w-8 text-muted-foreground" />
            <p className="text-sm font-bold text-foreground">
                {notFound ? "Gudang tidak ditemukan" : "Gagal memuat data gudang"}
            </p>
            <Button asChild variant="outline" size="sm">
                <Link to="/warehouse">Kembali ke Daftar</Link>
            </Button>
        </div>
    );
}
```

### Retry from a feature error component

A feature with many query keys resets its queries before it invalidates the router. Real
example: `PurchaseOrderRouteError` in `features/purchase/po/components/po-route-boundary.tsx`.

```tsx
const retry = async () => {
    await queryClient.resetQueries({ queryKey: purchasePoKeys.all });
    await router.invalidate();
};
```

- Put a reusable route error component in the feature (`components/<feature>-route-boundary.tsx`),
  not in the route file, when two or more routes use it.
- Show the backend 403 message only when it is safe (it names a permission key, not a record).
  Show a generic Indonesian text for other errors.

### Placement

- An error in a child of `(application)` renders inside the shell (sidebar and topbar stay).
- An error in `(application)/route.tsx` itself (the session guard) renders without the shell.
  The guard redirects to `/login` for auth failures instead of throwing (`frontend-auth`).
- A widget that may fail on its own uses `CatchBoundary` from `@tanstack/react-router`, or
  shows the query `isError` state in place.

### Pending

- A list route starts its list with `startQuery` and does not wait (FD05), so it needs no
  `pendingComponent`. A route whose loader waits (a detail, or data that decides the key) sets
  `pendingComponent` to `TableSkeleton` (`@/components/ui/usage/table.skeleton`) or a feature skeleton.
- A detail route builds a small skeleton from `Card` and `bg-muted ... animate-pulse` blocks
  (`WarehouseDetailPending`), or `Skeleton` (`@/components/ui/skeleton`).
- Inside the list component, `isLoading` (no cached result yet) shows `TableSkeleton` in the card body.
- Inside the list component, `isError` shows `TableLoadError` (`@/components/table-load-error`) with the
  hook's `refetch` as the retry. The header, the search field, and the filters stay (DS-M04).
- During a background refetch, keep the table visible and its controls usable (DS-M04). On a failed reload, keep the cached detail only for a temporary error; hide it on 401, 403, or 404 (L478).
- Show the refresh indicator on a loaded list only during a user-requested refresh.
- Empty list: a message in the table area, with the create action when `<Can>` allows it, and
  a reset-filter action when filters are active.

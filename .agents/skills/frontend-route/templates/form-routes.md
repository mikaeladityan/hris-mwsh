# Template — Detail, Edit, Form Dialogs, and Destructive Actions

Owned elsewhere, used here:
- Query factory (`detail`), `useForm<X>`, `useAction<X>`: `frontend-api-client` →
  `references/client.md`. Each mutation hook invalidates the feature root key in `onSuccess`
  (FD05, FF07).
- Form dialog, form schema, converter, and error mapping: `frontend-forms`.
- `ConfirmDialog`, `DataTable` columns, page layout: `frontend-ui`.
- `requirePermission`, `<Can>`: `frontend-auth`.

## Which shape

| Screen | Shape | Real example |
|---|---|---|
| Master data create / edit (few fields) | Form dialog opened from the list | `features/master/charge-category/components/charge-category-form-dialog.tsx` |
| Detail view | Page route `$slug/index.tsx` | `app/(application)/warehouse/$slug/index.tsx` |
| Long document edit | Page route `$slug/edit.tsx` | `app/(application)/purchase/po/$slug/edit.tsx` |
| Create that depends on the user's permissions | Wizard route with a permission guard | `app/(application)/purchase/po/new/index.tsx`: `beforeLoad` → `requireManualDraftCategory` (see its doc comment for the redirect and 403 cases) |

## The form contract this template relies on

The form owns validation, field errors (`handleApiFormError`), and the pending state. The
caller owns what happens after success: close the dialog, or navigate. Full form code:
`frontend-forms` → `references/form-component.md`.

## Detail page — `src/app/(application)/warehouse/$slug/index.tsx`

```tsx
export const Route = createFileRoute("/(application)/warehouse/$slug/")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.warehouse.read),
    loader: ({ context, params }) =>
        context.queryClient.query({ ...warehouseQueries.detail(params.slug), staleTime: "static" }),
    pendingComponent: WarehouseDetailPending,
    errorComponent: WarehouseDetailError,          // 404 → "Gudang tidak ditemukan"
    component: WarehouseDetailPage,
});

function WarehouseDetailPage() {
    const { slug } = Route.useParams();
    return <WarehouseDetail slug={slug} />;
}
```

- The route passes the param to the feature component as a prop. A feature component deep in
  the tree may call `useParams({ from: "/(application)/warehouse/$slug/" })` instead
  (`po-detail-page.tsx`).
- A param with a shared param schema is parsed in the loader:
  `ParamPurchaseOrderSchema.parse(params).slug`. Services still take a raw `string` / `number`
  (FD01).
- The detail query and the loader use the same `xQueries.detail(slug)` call.
- 404 and 403 arrive as `ApiClientError`; the error component checks `error.status`
  (`references/errors-and-pending.md`).

## Edit page — `src/app/(application)/purchase/po/$slug/edit.tsx` (excerpt)

```tsx
export const Route = createFileRoute("/(application)/purchase/po/$slug/edit")({
    validateSearch: (search) => search,
    beforeLoad: ({ context }) => requireAnyPurchaseOrderCapability(context.store, "read"),
    loader: async ({ context, params }) => {
        if (!context.store.get(currentUserAtom)) return undefined;      // user not loaded yet
        const detail = await context.queryClient.query({
            ...poQueries.detail(ParamPurchaseOrderSchema.parse(params).slug), staleTime: "static",
        });
        // A permission that depends on the record (its category) is checked after the load.
        const access = resolvePurchaseOrderCapability(detail.category, "draft", { ... });
        if (access.status === "denied") throw new ApiClientError(403, `Permission required: ${access.missing.join(", ")}`);
        return detail;
    },
    errorComponent: PurchaseOrderRouteError,
    component: () => <PurchaseOrderAuthReadyGuard><PurchaseOrderEditPage /></PurchaseOrderAuthReadyGuard>,
});
```

- A record-dependent check in the loader is UX only. The backend `requirePerm` and its scope
  check decide (FS01, FS09).
- After a successful update, the page navigates to the detail route. The hook already
  invalidated the root key, so the detail loader fetches again.

## Form dialog on a list

```tsx
const [formOpen, setFormOpen] = useState(false);
const [editId, setEditId] = useState<number | null>(null);

<Can perm={PERMISSIONS.master.chargeCategoryCreate}>
    <Button size="sm" onClick={() => { setEditId(null); setFormOpen(true); }}>
        <Plus className="mr-2 size-4" /> Tambah Jenis Biaya
    </Button>
</Can>
<ChargeCategoryFormDialog id={editId} open={formOpen}
    onOpenChange={(open) => { setFormOpen(open); if (!open) setEditId(null); }} />
```

- `id === null` means create. The dialog loads the record with `use<X>(undefined, id)` for edit.
- The dialog closes only after `mutateAsync` resolves (`frontend-forms`).
- The list refetches because the hook invalidates the root key. Mode 1 keeps its page.

## Destructive actions (FF08)

```tsx
<Can perm={PERMISSIONS.master.chargeCategoryDelete}>
    <ConfirmDialog
        trigger={<Button variant="outline" size="sm" disabled={row.original.is_system}>
            <Trash2 className="mr-1 size-3.5" /> Hapus</Button>}
        title="Hapus Jenis Biaya"
        description={`Hapus jenis biaya "${row.original.name}"? Ditolak jika sudah dipakai PO.`}
        confirmLabel="Hapus"
        variant="destructive"
        onConfirm={() => onDelete(row.original.id)}
    />
</Can>
```

- Always `ConfirmDialog` (`@/components/ui/dialog/dialog.confirm`). Never `window.confirm`,
  never a plain button (FU01).
- `onConfirm` returns the `mutateAsync` promise. `ConfirmDialog` shows "Memproses..." and stays
  open until it settles; on a rejection it stays open for a retry. A `mutate(...)` call without
  a promise closes the dialog at once (the real charge-category column does this; prefer
  `mutateAsync`).
- The `useAction<X>` hook shows the error toast through `errorAtom` in `onError` and the
  success toast through `notificationAtom` (`frontend-api-client`).
- The action hook calls a DELETE (or POST verb) service. A link or a GET request never mutates.
- After a delete on a detail page, navigate to the list.
- Dialog text names only the record on screen.

## Checklist for detail, edit, and dialog routes

- [ ] `beforeLoad` guard with the read key; write and delete controls inside `<Can>` (FS01).
- [ ] The detail loader and the component use the same `xQueries.detail(...)` call.
- [ ] New loader lines use `context.queryClient.query` (FD05).
- [ ] Every mutation goes through a `useForm<X>` / `useAction<X>` hook that invalidates the
      root key (FF07, FD05).
- [ ] Success: toast, then close the dialog or navigate.
- [ ] Errors: the form maps field errors; other errors show a toast; the route shows 403 / 404
      through its error component.
- [ ] Destructive actions use `ConfirmDialog` with `variant="destructive"` (FF08).
- [ ] A user without the write key sees the read view, not a form that always fails.

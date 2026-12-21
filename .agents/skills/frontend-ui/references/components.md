# shadcn/ui Inventory, App Shell, and Shared Composites

Paths are under `apps/web/src/`. Import with `@/`.

## Native control map (DS-N02)

| Forbidden native | Use instead |
|---|---|
| `<select>`, `<option>`, `<datalist>` | `Select`; in a form `SelectForm`; filter `SelectFilter` (`components/ui/form/select.tsx`); searchable → `Command` + `Popover` or `EnhancedCreatableCombobox` (`form/createable.combobox.tsx`) |
| `<input type="date\|month\|week\|datetime-local\|time">` | `DatePickerForm`, `DateRangePickerFilter` (`form/date-picker.tsx`), `MonthPicker`, `MonthRangePicker`; time → DS-N04 |
| `<input type="checkbox">` | `Checkbox` / `CheckboxForm`; on/off → `Switch` |
| `<input type="radio">` | shadcn `RadioGroup` (`components/ui/radio-group.tsx`) |
| `<input type="range">` | `Slider`, `SliderForm`, `RangeSliderForm` |
| Raw `<button>` | `Button` with `variant` / `size`; clickable card → `Button variant="ghost"` or `asChild` |
| Raw `<input>`, `<textarea>` | `Input` / `InputForm`, `Textarea` / `TextareaForm` (`form/text.area.tsx`) |
| `window.alert/confirm/prompt`, `<dialog>` | `ConfirmDialog`, `DialogAlert`, `Dialog`, `Sheet`; short notice → toast atom |
| `<details>` / `<summary>` | `Collapsible` |
| `<progress>`, `<meter>` | `Progress` |
| `title="…"` as a tooltip | `Tooltip` plus `aria-label` on the trigger |
| Raw `<table>` | `DataTable`, or `Table*` parts for a small static table |
| Browser validation bubbles | Zod + react-hook-form messages in `text-destructive` |
| Hijacked browser context menu | `DropdownMenu` (or shadcn `ContextMenu` through DS-N04) |

File input (DS-N03): `<input type="file">` only with `className="hidden"` or `sr-only`, opened
by a `Button` or `Label`, or a dropzone built from shadcn parts. The browser's "Choose file"
button never shows.

## Add a shadcn component (DS-N04)

1. Check the inventory below and `docs/DESIGN.md` → Components. A wrapper may exist.
2. Check the shadcn registry (`radio-group`, `alert-dialog`, `toggle-group`, `accordion`,
   `context-menu`, `hover-card`, `breadcrumb`, `pagination`, `drawer`, `input-otp`).
3. The repo has no `components.json`. Copy the registry source into
   `components/ui/<name>.tsx`. Add its `@radix-ui/react-<primitive>` package to
   `apps/web/package.json` (one-writer file, flow §6.3).
4. Retune it: semantic tokens only, `rounded-md`, no hex, Poppins, `focus-visible:ring-*`,
   `className` through `cn()` (DS-N05).
5. If the registry has nothing, compose a primitive from existing ones in `components/ui/`.

`components/ui/` is a one-writer area (flow §6.3). Name the owner in the plan.

### Inventory (`components/ui/`)

| Need | Use |
|---|---|
| Action | `Button` (`variant`: default, destructive, outline, secondary, ghost, link, success, info, warning; `size`: xs, sm, default, lg, icon). `teal` / `rose` are legacy aliases; never in new code |
| Text input | `Input`, `InputGroup` (+ `InputGroupAddon`, `InputGroupInput`); form `InputForm` |
| Form wrapper | `Form` (`form/main.tsx`) with `methods={form}` |
| Select / multi / combobox | `SelectForm`, `SelectFilter`, `MultiSelectForm` (`form/multi.select.tsx`), `EnhancedCreatableCombobox`, `Command` + `Popover` |
| Date / month | `DatePickerForm`, `DateRangePickerFilter`, `MonthPicker` (`form/month-picker.tsx`), `MonthRangePicker` (`form/month-range-picker.tsx`), `Calendar` |
| Toggle | `Checkbox`, `CheckboxForm`, `Switch`, `Slider`, `SliderForm` |
| Overlay | `Dialog`, `Sheet`, `Popover`, `DropdownMenu`, `Tooltip` |
| Confirm / alert | `ConfirmDialog` (`dialog/dialog.confirm.tsx`), `DialogAlert` (`dialog/dialog.alert.tsx`) |
| Layout | `Card`, `Tabs`, `Collapsible`, `ScrollArea`, `Separator` |
| Status | `StatusPill` (`status-pill.tsx`), `Badge` |
| Info / KPI | `InfoCard`, `InfoTile`, `InfoField` |
| Loading | `Skeleton`, `TableSkeleton` (`usage/table.skeleton.tsx`) |
| Table | `DataTable` (`table/data.tsx`), `SortableHeader` (`table/sortable.tsx`), `Table*` (`table.tsx`) |
| Other | `Alert`, `Avatar`, `Kbd`, `Label`, `Progress`, `ComingSoon`, `PrintReport` (`print-report.tsx`) |
| Toaster | `Toaster` (`sonner.tsx`), mounted once in `RootProvider` |

## App shell

| File | Owns |
|---|---|
| `app/(application)/route.tsx` | `ssr: false` shell, auth `beforeLoad`, desktop `aside`, mobile `Sheet`, ⌘B collapse, `main` |
| `components/layout/sidebar.tsx` | Sidebar container (`bg-sidebar text-sidebar-foreground`), collapsed rail, settings link behind `<Can anyOf={SYSTEM_ADMIN_PERMS}>` |
| `components/layout/sidebar-nav.tsx` | Renders `filterSidebarGroups(SIDEBAR_GROUPS, ...)` with `usePermissions().hasAny` |
| `components/layout/sidebar.config.ts` | `SIDEBAR_GROUPS` with `perm:` / `allOf:` gates (`frontend-auth`) |
| `components/layout/topbar.tsx` | Menu trigger, collapse toggle, page title, user menu |
| `components/providers/index.tsx` | `RootProvider`: jotai provider, page title, toast providers, `<Toaster position="top-right" richColors closeButton />` |
| `components/providers/page-title.tsx` | `usePageTitle(title)` for the topbar title |

Sidebar classes: idle item `text-sidebar-foreground/65 hover:bg-sidebar-foreground/[0.04]`;
active item `bg-sidebar-accent/15 text-sidebar-accent shadow-[inset_2px_0_0_var(--sidebar-accent)]`.
Hide nonessential topbar elements on small screens (DS-L04).

## Toasts

Toasts go through jotai atoms in `@/shared/store`, not direct `toast()` calls in feature hooks:

```ts
const setNotif = useSetAtom(notificationAtom);
const setError = useSetAtom(errorAtom);
setNotif({ title: "Jenis Biaya PO", message: "Jenis biaya ditambahkan" });
setError({ message: err.message || "Gagal menghapus jenis biaya" });
```

`NotificationToastProvider` shows `toast.success`; `ErrorToastProvider` shows `toast.error` with
the `details` list.

## Page skeleton and filter row

The full list example is `frontend-route/templates/list-route.md` → Mode 1 `paged` — list component.
Page header: a wrapper `flex flex-col justify-between gap-4 md:flex-row md:items-center`. On the left,
an `h1` (`text-2xl font-bold tracking-tight text-foreground`) and a `text-sm text-muted-foreground`
description. On the right, the create `Button size="sm"` behind `<Can>`. Below it, the list
`Card` (`rounded-md border-border shadow-none`).

Filter row: `flex flex-col gap-4 rounded-md border border-border bg-muted/50 p-4
md:flex-row md:items-center md:justify-between`. Search and select surfaces use `bg-card`,
`h-9 text-xs`. Search and filters on the left. Actions for selected rows sit in the table toolbar next to the selection count (DS-B02). The create action sits
beside the page title, as in the header above (DS-F02). Show the
reset button only when a filter is active.

## Dialog header

```tsx
<DialogHeader className="flex flex-row items-center gap-3">
    <div className="rounded-md bg-primary/10 p-2.5">
        <Receipt className="size-5 text-primary" />
    </div>
    <div>
        <DialogTitle className="text-base font-bold text-foreground">Tambah Data</DialogTitle>
        <DialogDescription className="text-[11px] text-muted-foreground">Lengkapi informasi berikut</DialogDescription>
    </div>
</DialogHeader>
```

Action classes:

| Action | `Button` |
|---|---|
| Primary CTA | `variant="default"` |
| Save | `variant="success"` |
| Edit / info | `variant="outline"` + `border-info/25 text-info hover:bg-info/10` |
| Delete | `variant="destructive"`, always through `ConfirmDialog` (FF08) |

## `ConfirmDialog` (FF08)

The one example and its rules: `frontend-route/templates/form-routes.md` → Destructive actions.
Style a destructive row trigger as `variant="outline"` with
`border-destructive/30 text-destructive hover:bg-destructive/10`.

## Status pill

```tsx
const pill = "rounded-full border px-2 py-0.5 text-[9px] font-black uppercase tracking-widest";
<span className={cn(pill,
    status === "PAID" && "border-success/25 bg-success/10 text-success",
    status === "OVERDUE" && "border-destructive/25 bg-destructive/10 text-destructive",
    status === "PENDING" && "border-warning/25 bg-warning/10 text-warning",
    status === "DRAFT" && "border-border bg-muted text-muted-foreground",
)}>
    {STATUS_LABELS[status]}
</span>
```

`StatusPill` wraps the same base classes; pass the status classes in `className`.

## Card and KPI

`Card` with `rounded-md border border-border`, `p-4` to `p-6`. KPI icon surface
`bg-primary/10 text-primary ring-primary/20` (or a status equivalent). KPI value
`text-2xl font-bold tabular-nums text-foreground`. KPI hint `text-[10px] text-muted-foreground`.
Use `InfoCard` / `InfoTile` / `InfoField` before you write a new card.

## Permission gate in UI

`<Can perm={...}>`, `anyOf`, `allOf`, `fallback` (`@/components/auth/can`). Wrap write
controls. Details and the three gating layers: `frontend-auth`.

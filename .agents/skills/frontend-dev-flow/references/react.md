# React 19 — Project Patterns

Rules: FT04–FT08, FA07, FD08. `apps/web` has no ESLint, so no tool enforces the Rules of
Hooks. `tsc` and review do. Read the code twice for hook order.

## Component skeleton

```tsx
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Can } from "@/components/auth/can";
import { PERMISSIONS } from "@/shared/permissions";
import type { ResponseChargeCategoryDTO } from "@hris/shared/master/charge-category/charge-category.schema";
import { CHARGE_TREATMENT_LABELS } from "../charge-category.labels";

interface Props {
    category: ResponseChargeCategoryDTO;
    onEdit: (id: number) => void;
}

export function ChargeCategoryCard({ category, onEdit }: Props) {
    const [expanded, setExpanded] = useState(false);
    const treatment = CHARGE_TREATMENT_LABELS[category.treatment].label; // derived during render (FT05)

    return (
        <article className="rounded-md border border-border bg-card p-4">
            <h2 className="text-sm font-bold text-foreground">{category.name}</h2>
            <p className="text-sm text-muted-foreground">{treatment}</p>
            <Button type="button" variant="ghost" size="sm" onClick={() => setExpanded((v) => !v)}>
                Detail
            </Button>
            <Can perm={PERMISSIONS.master.chargeCategoryUpdate}>
                <Button type="button" variant="outline" size="sm" onClick={() => onEdit(category.id)}>
                    Ubah
                </Button>
            </Can>
            {expanded && <p className="text-[11px] text-muted-foreground">{category.slug}</p>}
        </article>
    );
}
```

- Named exports. One main component per file; the file name is kebab-case
  (`charge-category-card.tsx`). A feature list component is `components/index.tsx`.
- A named `Props` type or interface. No `React.FC`, no `defaultProps` (FT06).
- Callback props are `onX`. Render props or `children` replace slots.
- `ref` is a normal prop in React 19. Do not add `forwardRef` to new components (existing
  shadcn primitives may keep it).

## Choosing the tool

| Need | Use |
|---|---|
| Value computed from props or state | A `const` in the render body. `useMemo` only for a measured cost or a stable reference |
| Local UI state (open, selected tab, edit id) | `useState` |
| Server data | A feature hook (`use<X>`, `use<X>Query`) built on the query factory (`frontend-api-client`) |
| List filters, sort, page | URL search params through `use<X>TableState` (FD04) |
| Form state | react-hook-form (`frontend-forms`), never `useState` per field |
| Reset state when an id changes | `key={id}` on the component, not an effect |
| React to a user action | The event handler |
| App-wide toast | `useSetAtom(notificationAtom)` / `useSetAtom(errorAtom)` (`@/shared/store`) |
| Current user permissions | `usePermissions()` or `<Can>` (`frontend-auth`) |
| Page title in the topbar | `usePageTitle("...")` (`@/components/providers/page-title`) |
| Talk to the DOM or a third-party widget | `useEffect` with a cleanup return (FT05) |
| Debounce a search input | `useDebouncedUrlInput` (`@/shared/hooks`) when the text mirrors a URL param; `useDebounce` otherwise |
| Persist a non-sensitive UI preference | `useLocalStorage` (`@/hooks/use-local-storage`); never auth data (FS02) |

## Effects

`useEffect` is for synchronizing with an external system. These are wrong (FT05):

```tsx
// Wrong: derived state through an effect
useEffect(() => setLabel(`${code} · ${name}`), [code, name]);
// Right
const label = `${code} · ${name}`;

// Wrong: fetch in an effect
useEffect(() => { apiFetch("/x").then(setData); }, []);
// Right: service + query factory + feature hook
```

Accepted effects in this codebase:

- The debounce timer in `useDebounce` (`@/shared/hooks`).
- The URL commit of a debounced search in a TableState hook. New code prefers
  `useDebouncedUrlInput(urlValue, onCommit)`, which also handles back/forward navigation.
- `form.reset(...)` when a form dialog opens with loaded data
  (`charge-category-form-dialog.tsx`).
- A new idempotency key when a dialog opens (`useFormFGStockAdjust`, FS10), except while an outcome is uncertain
  (FS12): the pending key and payload stay.
- Window listeners with a cleanup (the `⌘B` sidebar toggle in `(application)/route.tsx`).

## Keys

- Key list items by the data id: `{items.map((row) => <Row key={row.id} row={row} />)}` (FT08). When a list allows repeated items, return each row id in the response; key rows by it (L507).
- Never key data rows by the array index. Index keys keep stale state after a sort or a delete. Never key by a display title alone; use a field unique among siblings (L545).
- `key` also resets a subtree on purpose: `<UnitForm key={unit.id} />`.
- `DataTable` takes `getRowId={(row) => String(row.id)}` for stable row selection.

## Loading states

- Feature hooks use `useQuery`, so components read `isLoading` / `isFetching` and render
  `TableSkeleton` or `Skeleton` (FU04). The route `pendingComponent` covers a slow loader.
- `useSuspenseQuery` is not used in features today. If you add it, the route
  `pendingComponent` or a local `<Suspense>` must show the skeleton.
- A heavy widget (chart, large editor) loads with `React.lazy` + `<Suspense>`.
- Use `useTransition` for a filter change that should keep the old UI visible.

## Error boundaries

- Routes own error boundaries: `defaultErrorComponent` is `RouteError`
  (`src/components/route-error.tsx`), which shows "Akses Ditolak" for an `ApiClientError` 403
  and a cleaned message otherwise. `defaultNotFoundComponent` is the 404 page in `router.tsx`.
  Do not write class error boundaries (FT04).
- For a widget that may fail on its own, wrap it in `CatchBoundary` from
  `@tanstack/react-router`.
- Mutation errors: forms map them with `handleApiFormError` (FF06); other actions set
  `errorAtom` in `onError`.

## Context

- Use context for small UI state shared by a subtree (selection in a table, an open sheet).
  Server data stays in Query; list state stays in the URL; app-wide state uses the existing
  atoms (FT07).
- Create context with a typed default and a hook that throws outside its provider:

```tsx
import { createContext, use } from "react";

type Selection = { ids: ReadonlySet<number>; toggle: (id: number) => void };

const SelectionContext = createContext<Selection | null>(null);

export function useSelection(): Selection {
    const value = use(SelectionContext);
    if (!value) throw new Error("useSelection must be used inside <SelectionProvider>");
    return value;
}
```

- React 19 renders `<SelectionContext value={...}>` directly. `use(Context)` replaces
  `useContext` in new code.

## Module state and SSR

- `jotaiStore` (`@/lib/store`) is one instance per process. On the server it is shared by all
  requests. Never `store.set` user data on the server (FA07); `resolveAuthToken` persists the
  token only in the browser.
- The protected shell and the login route are `ssr: false`, so their guards and pages render
  in the browser. Code under them still must not read `window` at module scope.

## Hydration safety

Routes that render on the server must render the same output in the browser:
- No `new Date()`, `Date.now()`, or `Math.random()` in render. Pass the time from the loader,
  or render it in `ClientOnly` from `@tanstack/react-router`.
- Format through `@/lib/utils` helpers (FD08).
- `useId()` for ids that link labels and inputs; never a random id.

## Memoization

The React Compiler is off. Write plain code first. Add `useMemo` or `useCallback` only for a
measured cost or a referential-equality need: a `DataTable` `columns` array built inside a
component (`useMemo(() => XColumns({...}), [...])`), or a callback passed to a memoized child.

# Frontend routes — search state in the URL

Rules: FD04, FU06, FT05.

### Table state hook

`use<X>TableState` in `use.<feature>.ts` is the only place that reads and writes list search
params. The list component calls it; the route file only declares `validateSearch`. HRIS code:
`useUserTableState` in `src/features/user/use.user.ts` and `src/features/activity-log/use.activity-log.ts`
(both use `useDebouncedUrlInput`). The example below uses the target module `master/leave-type`.

```ts
const ROUTE_ID = "/(application)/master/leave-type/";   // route id: keeps the group
const ROUTE_PATH = "/master/leave-type/";               // URL path: no group

export function useLeaveTypeTableState() {
    const navigate = useNavigate({ from: ROUTE_PATH });
    const search = QueryLeaveTypeSchema.parse(useSearch({ from: ROUTE_ID }));
    const patch = useCallback(
        (next: Partial<QueryLeaveTypeDTO>) =>
            navigate({ from: ROUTE_PATH, search: (prev: QueryLeaveTypeDTO) => ({ ...prev, ...next }) }),
        [navigate],
    );

    const commitSearch = useCallback((value: string) => {
        void patch({ search: value.trim() || undefined, page: 1 });
    }, [patch]);
    // Local text follows the URL on back/forward; no commit on mount (deep link keeps its page).
    const { value: searchInput, setValue: setSearchInput } = useDebouncedUrlInput(search.search ?? "", commitSearch);

    const sortBy = search.sortBy ?? "name";
    const sortOrder = search.sortOrder ?? "asc";
    const onSort = useCallback((key: string) => {
        if (key !== "name" && key !== "created_at") return;        // only the shared sortBy enum
        patch({ sortBy: key, sortOrder: sortBy === key && sortOrder === "asc" ? "desc" : "asc", page: 1 });
    }, [sortBy, sortOrder, patch]);

    const queryParams = useMemo<QueryLeaveTypeDTO>(() => ({
        take: search.take ?? 25, page: search.page ?? 1, search: search.search ?? undefined,
        is_active: search.is_active, sortBy, sortOrder,
    }), [search, sortBy, sortOrder]);

    return {
        search: searchInput, setSearch: setSearchInput, sortBy, sortOrder, onSort, queryParams,
        activeOnly: search.is_active === true,
        setActiveOnly: (activeOnly: boolean) => patch({ is_active: activeOnly ? true : undefined, page: 1 }),
        setPage: (p: number) => patch({ page: p }),
        setPageSize: (t: number) => patch({ take: t, page: 1 }),
    };
}
```

- Narrow `search` with the shared schema (`QueryXSchema.parse(useSearch(...))`), not with a cast
  (FT03). The route's `validateSearch` already parsed it, so this call does not throw.
- `queryParams` is the input of `xQueries.list(...)`, so the cache key holds every filter (FA06).
- Each filter setter resets `page: 1`. `setPageSize` resets `page: 1` too.
- A reset button clears the input text and patches every filter to `undefined`.
- Trash mode is a filter like any other. Use the field that the shared query schema defines
  (for example `trash: true`); `toggleTrashMode` patches it and resets `page`.

### Debounced search input

Two helpers live in `@/shared/hooks`:

| Helper | Use |
|---|---|
| `useDebouncedUrlInput(urlValue, onCommit)` | Keeps local text, commits after 500 ms, and follows URL changes from outside (back button, reset) without a second commit (`src/shared/hooks.ts`). Use it for every search input that mirrors a URL param |
| `useDebounce(value, delay = 500)` | Plain timer hook. Not for a URL-backed search input |

**Anti-pattern — search input initialised once from the URL.** Do not write this:

```ts
const [searchInput, setSearchInput] = useState(search.search ?? "");   // read once on mount
const debouncedSearch = useDebounce(searchInput, 500);
useEffect(() => { patch({ search: debouncedSearch || undefined, page: 1 }); }, [debouncedSearch, patch]);
```

- `useState` reads the URL value only on mount. After back or forward navigation the URL
  changes, but the input keeps the old text.
- The effect also runs on mount and patches `page: 1`, so a deep link to page 2 or later
  loses its page.
- A guarded manual debounce that follows the URL and patches only after user input still
  duplicates the helper. Move it to `useDebouncedUrlInput` when you touch it.
- A search that commits on a "Cari" button must still read the URL on every change. An input that
  reads the URL only on mount keeps stale text after back or forward navigation.
- `useQueryParams()` (`get`, `set`, `batchSet` with `replace: true`) is route-agnostic. Use it
  only in shared components that cannot name a route id; feature screens use the typed
  `useSearch({ from })`.
- Search text goes to the API. Never put a name, phone number, or other personal data in other
  search params (FS11).

# Test Patterns

Real examples live in `apps/web/src/test/`. Copy the closest one. Paths below are under
`apps/web/src/`.

## Contents

- Shared setup
- Service (logic suite, FQ07)
- Query factory (logic suite)
- Feature hook (logic suite)
- Idempotency key (logic suite, FS10)
- Mutation outcome (logic and UI suites, FQ08)
- FE schema and converter (logic suite)
- Permission guard and sidebar (logic suite, FQ04)
- Component (UI suite, risk-based)
- Router in tests
- Arch and convention tests
- Browser script (after the gate)

## Shared setup

`src/test/setup.ts` runs before every file: an in-memory `localStorage`, RTL `cleanup`, and a
flush of Radix `setTimeout(0)` work after each test. Do not duplicate it. There is no shared
render helper; each file builds its wrapper:

```tsx
/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";

function makeWrapper() {
    const store = createStore();
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    vi.spyOn(qc, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>{children}</JotaiProvider>
        </QueryClientProvider>
    );
    return { store, qc, wrapper };
}
```

Mock data uses the shared DTO types (`ResponseUnitDTO`). Use `Partial<T>` plus a factory with a
return type when you need only some fields.

- Write Vitest hook bodies in braces; a function that beforeEach returns runs as its teardown (L160).

## Service (logic suite, FQ07)

Source: `src/test/master-unit/unit.service.test.ts`.

```ts
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/api", () => ({ apiFetch: vi.fn() }));

import { apiFetch } from "@/lib/api";
import * as unitService from "@/features/master/unit/unit.service";

const apiFetchMock = vi.mocked(apiFetch);
afterEach(() => vi.clearAllMocks());

describe("master unit service transport", () => {
    it("uses the expected paths and payloads for CRUD", async () => {
        apiFetchMock
            .mockResolvedValueOnce({ items: [], total: 0, page: 1, take: 20, query: {} })
            .mockResolvedValueOnce({ id: 7, name: "Gram", slug: "gram" })
            .mockResolvedValueOnce({ deleted: 1 });

        await unitService.list({ page: 1, take: 20 });
        await unitService.create({ name: "Gram" });
        await unitService.deleteUnit(7);

        expect(apiFetchMock.mock.calls).toEqual([
            ["/master/unit", { searchParams: { page: 1, take: 20 } }],
            ["/master/unit", { method: "POST", json: { name: "Gram" } }],
            ["/master/unit/7", { method: "DELETE" }],
        ]);
    });
});
```

- The exact call list proves one call per operation and no call per row.
- A blob export mocks `apiFetchBlob` in the same factory.
- `ApiClientError` mapping inside `apiFetch` itself (401 refresh, 429, 403 inactive) is tested
  once in `src/test/lib/api.test.ts`. Feature tests do not repeat it.

## Query factory (logic suite)

```ts
import { chargeCategoryQueries, CHARGE_CATEGORY_KEY } from "@/features/master/charge-category/charge-category.queries";

it("nests every key under the feature root and splits by params", () => {
    expect(chargeCategoryQueries.list({ page: 1 }).queryKey).toEqual([CHARGE_CATEGORY_KEY, { page: 1 }]);
    expect(chargeCategoryQueries.list({ page: 2 }).queryKey).not.toEqual(chargeCategoryQueries.list({ page: 1 }).queryKey);
    expect(chargeCategoryQueries.detail(3).queryKey[0]).toBe(CHARGE_CATEGORY_KEY);
});
```

Infinite options: call `getNextPageParam` with `{ page: 1, take: 100, total: 150 }` → `2`, and
with `{ page: 2, take: 100, total: 150 }` → `undefined`. No infinite-query test exists yet;
`src/test/rbac/rbac.queries.test.ts` shows the plain query factory style.

## Feature hook (logic suite)

Source: `src/test/master-unit/use.unit.test.tsx`. The file name starts with `use.` so it runs in
the logic suite.

```tsx
vi.mock("@/features/master/unit/unit.service", () => ({
    list: vi.fn(), detail: vi.fn(), create: vi.fn(), update: vi.fn(), deleteUnit: vi.fn(), bulkDelete: vi.fn(),
}));

import * as unitService from "@/features/master/unit/unit.service";
import { useInventoryUnit, useFormInventoryUnit } from "@/features/master/unit/use.unit";

it("fetches list when params provided", async () => {
    const { wrapper } = makeWrapper();
    vi.mocked(unitService.list).mockResolvedValueOnce({ items: [{ id: 1, name: "Kilogram", slug: "kilogram" }], total: 1, page: 1, take: 25, query: { take: 25 } });
    const { result } = renderHook(() => useInventoryUnit({ take: 25 }), { wrapper });
    await waitFor(() => expect(result.current.units?.items).toHaveLength(1));
    expect(unitService.list).toHaveBeenCalledWith({ take: 25 });
    expect(unitService.detail).not.toHaveBeenCalled(); // skipToken blocks the detail query (FD10)
});

it("create invalidates query with type all", async () => {
    const { wrapper, qc } = makeWrapper();
    vi.mocked(unitService.create).mockResolvedValueOnce({ id: 1, name: "Kilogram", slug: "kilogram" });
    const { result } = renderHook(() => useFormInventoryUnit(), { wrapper });
    result.current.create.mutate({ name: "Kilogram" });
    await waitFor(() => expect(result.current.create.isSuccess).toBe(true));
    expect(qc.invalidateQueries).toHaveBeenCalledWith({ queryKey: ["inventory.unit"], type: "all" });
});
```

- Add a test that `refetch()` of the combined hook does not call the inactive detail service
  (the `skipToken` guard).
- Check the success toast with `store.get(notificationAtom)` and the error toast with
  `store.get(errorAtom)` when the hook sets them.
- TableState hooks need router hooks: mock `useSearch` / `useNavigate` (see "Router in tests").

## Idempotency key (logic suite, FS10)

Source: `src/test/inventory/stock-condition/use.stock-adjust.test.tsx`; also
`purchase/po/receipt/use.receipt.test.tsx` and `qc/*/use.*.test.tsx`.

```tsx
const UUID_REGEX = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

it("generates a new key each time open transitions to true", () => {
    let open = false;
    const { result, rerender } = renderHook(() => useFormRMStockAdjust(open), { wrapper: Wrapper });
    open = true; rerender();
    const keyOnOpen = result.current.idempotencyKey;
    open = false; rerender();
    open = true; rerender();
    expect(result.current.idempotencyKey).toMatch(UUID_REGEX);
    expect(result.current.idempotencyKey).not.toBe(keyOnOpen);
});
```

Cover four cases: a valid UUID; a new key per dialog open (not while an outcome is uncertain, FS12); the same key on a retry of an
identical payload after a failure; a new key when the payload changes and after success.
Service tests assert that `idempotency_key` is in the JSON body sent to `apiFetch`.

## Mutation outcome (logic and UI suites, FQ08)

Reference: the tests of `@/hooks/use-command-outcome` (`src/test/hooks/use.command-outcome.test.tsx`) and of the
tracking shipment sheet (`src/test/purchase/tracking/`). Simulate the transport with the shapes `apiFetch` really
throws: `new ApiOutcomeUnknownError(...)` for a lost answer with the opt-in flag, `new ApiClientError(500, msg, null)`
for a proxy or crash 5xx. Never `new ApiClientError(0, ...)`: `apiFetch` never produces it.

Cover, per write hook that uses the outcome layer:

| Case | Arrange | Assert |
|---|---|---|
| Server rejection | The service rejects with a 4xx with `details` | Confirmed failure; fields get the messages; no uncertain state |
| Commit with a lost answer | First call rejects with the lost-answer error; the second resolves with the replay body | Uncertain after the first call; "Kirim Ulang" sends the identical path, body, and `idempotency_key` (compare the path and body arguments of `mock.calls[1]` and `mock.calls[0]`; match the per-send `isCurrent` guard with `expect.any(Function)`); one success after it |
| Rejected resend | The resend rejects with 429 or a generic 422 | Still uncertain; a submit with another payload sends nothing |
| Identity change | Change the identity reader before the resend; for the offline case, set `onlineManager.setOnline(false)`, resend, change the identity, set it online | Zero further service calls |
| Refresh failure after the commit | The save resolves; the refetch rejects, or stays paused offline | The mutation is a success; the saved-but-stale notice shows; no error toast |

The UI suite renders the page that stays mounted together with the real dialog (mock the feature hook module, not the
dialog) to prove the hand-off: one success toast, the dialog closed, the notice on the page, and the restore of a
pending attempt after a terminal read.

## FE schema and converter (logic suite)

```ts
import { ChargeCategoryFormSchema, toChargeCategoryRequest } from "@/features/master/charge-category/charge-category-form.schema";

it("rejects a percent outside 0.01–100 with an Indonesian message", () => {
    const result = ChargeCategoryFormSchema.safeParse({ ...valid, default_charge_type: "PERCENT", default_percent_value: "120" });
    expect(result.success).toBe(false);
    expect(result.error?.issues[0]?.message).toBe("Persentase 0,01–100");
});

it("converts the percent string to a number for the wire body", () => {
    expect(toChargeCategoryRequest({ ...valid, default_charge_type: "PERCENT", default_percent_value: "12,5" }).default_percent_value).toBe(12.5);
});
```

Shared schemas (`@hris/shared`) have their own `bun test` suite in `packages/shared`
(`backend-testing`). Test only the FE extension and the converter here.

## Permission guard and sidebar (logic suite, FQ04)

Sources: `src/test/auth/require-permission.test.ts`, `src/test/master-unit/rbac.test.ts`.

```ts
// @vitest-environment jsdom
import { createStore } from "jotai";
import { requirePermission } from "@/features/auth/require-permission";
import { currentUserAtom } from "@/features/auth/auth.store";
import { filterSidebarGroups, SIDEBAR_GROUPS } from "@/components/layout/sidebar.config";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";

it("does nothing before the user loads (bootstrap race)", () => {
    expect(() => requirePermission(createStore(), PERMISSIONS.master.unitRead)).not.toThrow();
});

it("redirects a user without the key", () => {
    const store = createStore();
    store.set(currentUserAtom, makeUser({ permissions: [] }));
    expect(() => requirePermission(store, PERMISSIONS.master.unitRead)).toThrow();
});

it("hides the sidebar entry without the key", () => {
    const can = (perm: PermissionKey | PermissionKey[]) =>
        (Array.isArray(perm) ? perm : [perm]).some((p) => p !== PERMISSIONS.master.unitRead);
    const urls = filterSidebarGroups(SIDEBAR_GROUPS, can).flatMap((g) => g.items.flatMap((i) => [i.url, ...(i.items ?? []).map((s) => s.url)]));
    expect(urls).not.toContain("/master/unit");
});
```

A user fixture for a denial has `is_system` unset or `false` and a role outside
`SUPER_ADMIN_ROLES`; a super-admin passes every check and proves nothing. More cases:
`frontend-auth/references/tests.md`.

## Component (UI suite, risk-based)

With a long option list, wait on the option count before a role query by name (L027).

Source: `src/test/master-unit/components/unit-form-dialog.test.tsx`. Mock the feature hook
module, render the real dialog and shadcn parts.

```tsx
/** @vitest-environment jsdom */
const { createMock } = vi.hoisted(() => ({ createMock: vi.fn() }));

vi.mock("@/features/master/unit/use.unit", () => ({
    useInventoryUnit: () => ({ unit: null }),
    useFormInventoryUnit: () => ({
        create: { mutateAsync: createMock, isPending: false },
        update: { mutateAsync: vi.fn(), isPending: false },
    }),
}));

it("shows the API field error on the field", async () => {
    createMock.mockRejectedValueOnce(
        new ApiClientError(400, "Bad Request", { details: [{ path: "name", message: "Nama sudah digunakan" }] }),
    );
    render(<UnitFormDialog id={null} open onOpenChange={() => {}} />, { wrapper: Wrapper });
    fireEvent.change(screen.getByPlaceholderText("Kilogram"), { target: { value: "Gram" } });
    fireEvent.click(screen.getByRole("button", { name: "Tambah" }));
    await waitFor(() => expect(screen.getByText("Nama sudah digunakan")).toBeDefined());
});
```

Worth a component test:
- **Submit and error states**: the payload sent, a 400 / 422 detail on its field (FF06), the
  disabled button while pending.
- **Permission gating**: render with a store user without the key; the `<Can>`-wrapped button
  is absent (`queryByRole(...)` returns `null`).
- **Double submit**: a second click while pending sends nothing; a retry reuses the key (FS10).
- **Uncertain outcome**: the read-only form, "Kirim Ulang" in the footer, the close confirmation (FS12, FQ08).
- **Keyboard flow**: Tab order and Escape in a dialog when the change touches them.

Query by role, label, and placeholder first; by text with a regex
(`getByText(/memuat/i)`) next. Never assert classes or snapshots for styling.

- Mock a 422 with the backend `details` body; build a one-field dialog with `useForm` and `handleApiFormError` (L134).

## Router in tests

Mock only the hooks that the component calls:

```tsx
const navigate = vi.fn();
vi.mock("@tanstack/react-router", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@tanstack/react-router")>();
    return { ...actual, useNavigate: () => navigate, useSearch: () => ({ page: 1, take: 25 }), useParams: () => ({ slug: "fg-a" }) };
});
```

A component test without `RouterProvider` mocks every router hook the tree calls, `useNavigate` too.
Otherwise each render warns `useRouter must be used inside a <RouterProvider>`. The default reporter
hides the stderr of a passed test; run `--reporter=verbose --silent=false` to see it (L387).

When the test must check route matching or URL parsing, build a memory router with
`createRootRoute`, `createRoute`, `createRouter`, and `createMemoryHistory({ initialEntries: [path] })`,
render `RouterProvider` inside `QueryClientProvider`, and assert `router.state.location`.

## Arch and convention tests

- `src/test/arch/layers.arch.test.ts` (FL1–FL3), `naming.arch.test.ts` (FN1),
  `palette.arch.test.ts` (DS-C01, DS-C03, DS-C04, DS-T01), `f005-schema-contract.arch.test.ts`.
  Run with `bun run --cwd apps/web check:arch`.
- A new convention rule in `apps/web/scripts/conventions/` gets a fixture test with an
  in-memory ts-morph `Project` (`src/test/conventions/f007.test.ts`). Fixtures live in memory,
  never as files under `apps/` (flow §8.1).

## Browser script (after the gate)

`.agents/skills/frontend-testing/scripts/browser_session.py` logs in and yields a page. Keep your own script, its state, and
its screenshots under `.design-board/qa/<topic>/`, never `/tmp` (L208). Put the helper directory
on `PYTHONPATH`:

```bash
mkdir -p .design-board/qa/charge-category
E2E_SHOT_DIR=.design-board/qa/charge-category PYTHONPATH=.agents/skills/frontend-testing/scripts \
  python3 .design-board/qa/charge-category/check_charge_category.py
```

```python
from browser_session import login, shot

with login() as (browser, page):
    page.goto("http://localhost:3001/master/charge-category", wait_until="domcontentloaded")
    page.wait_for_selector("table")       # an element the page shows when it is ready
    print(page.url)                       # "/" means the account lacks the permission
    shot(page, "charge-category-list")    # $E2E_SHOT_DIR/charge-category-list.png (L208)
    page.set_viewport_size({"width": 390, "height": 844})
    shot(page, "charge-category-mobile")
```

- Set `E2E_SHOT_DIR` to the evidence folder. Its default is `.design-board/qa/browser-evidence/`.
- The helper fills `input[name="email"]` and `input[name="password"]` (react-hook-form registers
  by `name`), waits for the URL to leave `/login`, and prints `console` and `pageerror` events.
- Never wait for `networkidle` (L015). On the Vite dev server it did not settle (flow trial,
  2026-10-20). Wait for an element of the page. The first load compiles the app and is slow;
  the helper sets a 120 s default timeout (`E2E_TIMEOUT_MS`).
- `python3 -I` ignores `PYTHONPATH` and the script folder. Under `-I`, add the helper folder
  to `sys.path` in your script before the import.
- A blank module page is almost always a client-side throw: read the printed page errors first.
- Smoke check: `python3 .agents/skills/frontend-testing/scripts/browser_session.py` logs in and
  saves a dashboard screenshot.
- Do not turn these scripts into a test suite under `src/test/`. They are evidence tools.

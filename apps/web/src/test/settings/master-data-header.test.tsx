/** @vitest-environment jsdom */
// Data Master groups and tabs (BR38, BR39; AC54, AC55, AC56, AC60, AC61). The real route file runs in a memory router,
// so the tabs, the URL search, and the debounce are the real ones. Only the reads of the lists are fakes.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider, createMemoryHistory, createRootRoute, createRoute, createRouter } from "@tanstack/react-router";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, describe, expect, it, vi } from "vitest";

const hooks = vi.hoisted(() => ({ companies: vi.fn(), locations: vi.fn(), items: vi.fn(), usePageTitle: vi.fn() }));
const emptyFeed = () => ({
    data: { pages: [{ items: [], page: 1, take: 50, total: 0 }] },
    isLoading: false, isError: false, isFetching: false,
    hasNextPage: false, isFetchingNextPage: false, fetchNextPage: vi.fn(), refetch: vi.fn(),
});

vi.mock("@/components/providers/page-title", () => ({ usePageTitle: hooks.usePageTitle }));
vi.mock("@/features/settings/master-data/use.master-data", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/features/settings/master-data/use.master-data")>()),
    useCompanyList: (filters: unknown) => { hooks.companies(filters); return emptyFeed(); },
    useLocationList: (filters: unknown) => { hooks.locations(filters); return emptyFeed(); },
    useReferenceItemList: (kind: unknown, filters: unknown) => { hooks.items(kind, filters); return emptyFeed(); },
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupCompanies: () => emptyFeed(), useLookupReferenceItems: () => emptyFeed(), useLookupLocations: () => emptyFeed(),
}));

import { Route as MasterDataRoute } from "@/app/(application)/master-data/$list";
import { currentUserAtom } from "@/features/auth/auth.store";
import { MASTER_DATA_GROUPS } from "@/features/settings/master-data/master-data.groups";
import { MASTER_DATA_LISTS } from "@/features/settings/settings-access";
import { PERMISSIONS } from "@/shared/permissions";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const COMPANY_ID = "aaaaaaaa-0000-4000-8000-000000000002";

async function openAt(url: string) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF",
        permissions: [PERMISSIONS.masterData.manage, PERMISSIONS.company.accessAll],
        profile: { first_name: "Mika", last_name: null, photo: null },
    });
    const root = createRootRoute();
    const shell = createRoute({ getParentRoute: () => root, id: "/(application)" });
    // The same update as `routeTree.gen.ts`: the real route file keeps its id under the shell.
    const list = MasterDataRoute.update({ id: "/master-data/$list", path: "/master-data/$list", getParentRoute: () => shell } as never);
    const router = createRouter({
        routeTree: root.addChildren([shell.addChildren([list as never])]),
        context: { store } as never,
        history: createMemoryHistory({ initialEntries: [url] }),
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <RouterProvider router={router as never} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
    await screen.findAllByRole("tab");
    return router;
}

const tabs = () => screen.getAllByRole("tab").map((tab) => tab.textContent);
const selected = () => screen.getAllByRole("tab").filter((tab) => tab.getAttribute("aria-selected") === "true").map((tab) => tab.textContent);
const searchBox = () => screen.getByRole("textbox", { name: "Cari kode atau nama" }) as HTMLInputElement;

afterEach(() => {
    vi.useRealTimers();
    cleanup();
    vi.clearAllMocks();
});

describe("groups of Data Master (BR39)", () => {
    it.each([
        ["Perusahaan & Lokasi", [["Perusahaan", "/master-data/companies"], ["Tipe Lokasi", "/master-data/location-types"], ["Lokasi", "/master-data/locations"]]],
        ["Penempatan", [["Tipe Penempatan", "/master-data/assignment-types"], ["Tipe Karyawan", "/master-data/employee-types"], ["Mode Kerja", "/master-data/work-arrangements"], ["Area WFA", "/master-data/wfa-areas"]]],
        ["Kontrak & Status", [["Jenis Kontrak", "/master-data/contract-types"], ["Alasan Perubahan Status", "/master-data/status-change-reasons"]]],
        ["Kalender & Jadwal", [["Jenis Hari", "/master-data/day-types"]]],
        ["Privasi", [["Kategori Perubahan Privasi", "/master-data/privacy-change-categories"]]],
    ])("%s has its tabs in order", (title, expected) => {
        const group = MASTER_DATA_GROUPS.find((entry) => entry.title === title);
        expect(group?.tabs.map((tab) => [tab.label, tab.to])).toEqual(expected);
    });

    it("holds every list once, and Jenis Kontrak", () => {
        const keys = MASTER_DATA_GROUPS.flatMap((group) => group.tabs.map((tab) => tab.key));
        expect(MASTER_DATA_GROUPS).toHaveLength(5);
        expect([...keys].sort()).toEqual([...MASTER_DATA_LISTS, "contract-types"].sort());
    });
});

describe("header of a list: title, primary action, tabs (DS-F02)", () => {
    it.each([
        ["AC54", "/master-data/companies", "Perusahaan & Lokasi", ["Perusahaan", "Tipe Lokasi", "Lokasi"], "Perusahaan"],
        ["AC60", "/master-data/assignment-types", "Penempatan", ["Tipe Penempatan", "Tipe Karyawan", "Mode Kerja", "Area WFA"], "Tipe Penempatan"],
        ["AC55", "/master-data/status-change-reasons", "Kontrak & Status", ["Jenis Kontrak", "Alasan Perubahan Status"], "Alasan Perubahan Status"],
        ["AC56", "/master-data/locations", "Perusahaan & Lokasi", ["Perusahaan", "Tipe Lokasi", "Lokasi"], "Lokasi"],
        ["AC62", "/master-data/day-types", "Kalender & Jadwal", ["Jenis Hari"], "Jenis Hari"],
        ["AC63", "/master-data/privacy-change-categories", "Privasi", ["Kategori Perubahan Privasi"], "Kategori Perubahan Privasi"],
    ])("%s: %s shows the group and selects its tab", async (_ac, url, title, labels, current) => {
        await openAt(url);

        expect(screen.getAllByRole("heading", { level: 1 }).map((heading) => heading.textContent)).toEqual([title]);
        expect(hooks.usePageTitle).toHaveBeenLastCalledWith(title);
        expect(tabs()).toEqual(labels);
        expect(selected()).toEqual([current]);
        expect(screen.getByRole("button", { name: `+ Tambah ${current}` }).className).toContain("bg-primary");
    });
});

describe("a tab opens its list without the filters of the previous list (AC61)", () => {
    const tick = (ms: number) => act(async () => { await vi.advanceTimersByTimeAsync(ms); });
    const openCompanies = () => fireEvent.click(screen.getByRole("tab", { name: "Perusahaan" }));

    it.each([
        ["before the search text reaches the URL", 200, undefined],
        ["after the search text reached the URL", 600, "Jakarta"],
    ])("%s", async (_when, wait, committed) => {
        const router = await openAt(`/master-data/locations?active=false&company_id=${COMPANY_ID}`);
        vi.useFakeTimers();
        fireEvent.change(searchBox(), { target: { value: "Jakarta" } });
        await tick(wait);
        expect(router.state.location.search).toEqual({ active: false, company_id: COMPANY_ID, ...(committed ? { search: committed } : {}) });

        openCompanies();
        await tick(10);
        const expectClean = () => {
            expect(router.state.location.pathname).toBe("/master-data/companies");
            expect(router.state.location.search).toEqual({ active: true });
            expect(selected()).toEqual(["Perusahaan"]);
            expect(searchBox().value).toBe("");
            expect(screen.getByRole("combobox", { name: "Status" }).textContent).toBe("Aktif");
            expect(hooks.companies).toHaveBeenLastCalledWith({ active: true });
        };
        expectClean();
        await tick(1000);
        expectClean();
    });
});

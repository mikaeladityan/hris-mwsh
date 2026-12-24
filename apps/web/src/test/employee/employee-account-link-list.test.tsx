/** @vitest-environment jsdom */
// T25: selection, the confirm dialog, and the bulk run on `/employee` (AA-AC19..AC21, AA-AC38). The real list, bar, and
// dialog; fakes only for the data hooks, the router, and the page title.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { accountLinkRunAtom } from "@/features/employee/account-link-run";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseEmployeeListItemDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";

const mocks = vi.hoisted(() => ({
    table: {
        search: "",
        setSearch: vi.fn(),
        queryParams: { page: 1, take: 25 } as Record<string, unknown>,
        page: 1,
        take: 25,
        setPage: vi.fn(),
        setCompany: vi.fn(),
        setStatus: vi.fn(),
        setDivision: vi.fn(),
        setLocation: vi.fn(),
        setAccountState: vi.fn(),
        setSort: vi.fn(),
    },
    query: { items: [] as unknown[], total: 0, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() },
    navigate: vi.fn(),
    bulk: vi.fn(),
    previewMutate: vi.fn(),
    previewState: { data: undefined as { eligible: number } | undefined, isError: false },
    pickAll: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => mocks.navigate,
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/employee/use.employee", () => ({
    EMPLOYEE_LIST_TAKE: 25,
    useEmployeeTableState: () => mocks.table,
    useEmployeeQuery: () => mocks.query,
    useActionAccountLinkBulk: () => ({ mutateAsync: mocks.bulk, isPending: false }),
    useActionAccountLinkPreview: () => ({ mutate: mocks.previewMutate, reset: vi.fn(), ...mocks.previewState }),
    useActionAccountLinkSelection: () => ({ mutateAsync: mocks.pickAll, isPending: false }),
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupCompanies: () => ({ data: { pages: [{ items: [] }] }, isLoading: false }),
    useLookupLocations: () => ({ data: { pages: [{ items: [] }] }, isLoading: false }),
}));
vi.mock("@/features/organization/use.organization", () => ({
    useDivisionLookup: () => ({ data: { items: [] }, isLoading: false }),
}));

import { EmployeeList } from "@/features/employee/components/employee-list";

const row = (id: string, number: string, name: string): ResponseEmployeeListItemDTO =>
    ({
        id,
        employee_number: number,
        full_name: name,
        preferred_name: null,
        company: { id: "co-1", name: "PT Maju" },
        status: "ACTIVE",
        join_date: "2026-01-05",
        division: null,
        position: null,
        location: null,
        account_state: "NOT_ACTIVATED",
    }) as ResponseEmployeeListItemDTO;

const RESULT = {
    counts: { selected: 2, created: 2, skipped: 0, failed: 0 },
    items: [],
};

// Renders the list again after a test changed the mocked table state (a page change or a filter change).
let rerenderList: () => void = () => undefined;

function renderList(permissions: string[] = [PERMISSIONS.employee.read, PERMISSIONS.employee.manage]) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "hr",
        permissions,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const tree = () => (
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <EmployeeList />
            </JotaiProvider>
        </QueryClientProvider>
    );
    const view = render(tree());
    rerenderList = () => view.rerender(tree());
    return store;
}

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

beforeEach(() => {
    Object.assign(mocks.table, { search: "", page: 1, take: 25, queryParams: { page: 1, take: 25 } });
    Object.assign(mocks.query, {
        items: [row("e1", "MDL1", "Budi Santoso"), row("e2", "MDL2", "Siti Aminah")],
        total: 2,
        isLoading: false,
        isFetching: false,
        isError: false,
    });
    mocks.previewState.data = undefined;
    mocks.previewState.isError = false;
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

const tickFirstRow = () => fireEvent.click(screen.getAllByRole("checkbox", { name: "Select row" })[0]!);
const openConfirm = async () => {
    fireEvent.pointerDown(screen.getByRole("button", { name: /Aksi/ }), { button: 0, ctrlKey: false });
    fireEvent.click(await screen.findByRole("menuitem", { name: "Buat Tautan Akun" }));
};

describe("selection controls (AA-AC19)", () => {
    it("shows no selection controls without employee:manage", () => {
        renderList([PERMISSIONS.employee.read]);
        expect(screen.queryByRole("button", { name: /Aksi/ })).toBeNull();
        expect(screen.queryByRole("checkbox", { name: "Select row" })).toBeNull();
        expect(screen.queryByText("Pilih semua hasil filter")).toBeNull();
    });

    it("disables the action menu at 0 and enables it after a tick, with a count", () => {
        renderList();
        expect((screen.getByRole("button", { name: /Aksi/ }) as HTMLButtonElement).disabled).toBe(true);
        tickFirstRow();
        expect((screen.getByRole("button", { name: /Aksi/ }) as HTMLButtonElement).disabled).toBe(false);
        expect(screen.getByText("1 dipilih")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Hapus Pilihan" }));
        expect(screen.queryByText("1 dipilih")).toBeNull();
    });

    it("selects the matches of the active filters, sends those filters without the paging, and notes a capped total", async () => {
        mocks.table.queryParams = { page: 2, take: 25, status: "ACTIVE", account_state: "LINK_LIVE" };
        mocks.pickAll.mockResolvedValue({ ids: Array.from({ length: 200 }, (_, i) => `id-${i}`), total: 340, capped: true });
        renderList();
        fireEvent.click(screen.getByRole("button", { name: "Pilih semua hasil filter" }));
        expect(await screen.findByText("200 dipilih")).toBeTruthy();
        expect(mocks.pickAll).toHaveBeenCalledWith({ status: "ACTIVE", account_state: "LINK_LIVE" });
        expect(screen.getByText(/200 dari 340 karyawan dipilih\. Maksimal 200 karyawan per proses\./)).toBeTruthy();
    });

    it("drops the answer of 'Pilih semua hasil filter' when the filter changed while it ran (AA-AC19)", async () => {
        let resolvePick: (value: unknown) => void = () => undefined;
        mocks.pickAll.mockReturnValue(new Promise((resolve) => (resolvePick = resolve)));
        mocks.table.queryParams = { page: 1, take: 25, status: "ACTIVE" };
        renderList();
        fireEvent.click(screen.getByRole("button", { name: "Pilih semua hasil filter" }));
        // Filter A turns into filter B while the request runs.
        mocks.table.queryParams = { page: 1, take: 25, status: "SUSPENDED" };
        rerenderList();
        // The user picks a row of filter B before the answer of A arrives: the answer must not replace that pick.
        tickFirstRow();
        expect(screen.getByText("1 dipilih")).toBeTruthy();
        await act(async () => resolvePick({ ids: ["a1", "a2"], total: 2, capped: false }));
        expect(screen.queryByText("2 dipilih")).toBeNull();
        expect(screen.getByText("1 dipilih")).toBeTruthy();
    });

    it("drops the answer of filter A after A→B with no pick in B, and after A→B→A (AA-AC19)", async () => {
        let resolvePick: (value: unknown) => void = () => undefined;
        mocks.pickAll.mockReturnValue(new Promise((resolve) => (resolvePick = resolve)));
        mocks.table.queryParams = { page: 1, take: 25, status: "ACTIVE" };
        renderList();
        fireEvent.click(screen.getByRole("button", { name: "Pilih semua hasil filter" }));
        mocks.table.queryParams = { page: 1, take: 25, status: "SUSPENDED" };
        rerenderList();
        mocks.table.queryParams = { page: 1, take: 25, status: "ACTIVE" };
        rerenderList();
        await act(async () => resolvePick({ ids: ["a1", "a2"], total: 2, capped: false }));
        expect(screen.queryByText("2 dipilih")).toBeNull();
        expect((screen.getByRole("button", { name: /Aksi/ }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("keeps the ids of two pages for one preview call (AA-AC38)", async () => {
        mocks.previewState.data = { eligible: 5 };
        mocks.query.items = [row("e1", "MDL1", "Budi Santoso"), row("e2", "MDL2", "Siti Aminah")];
        renderList();
        const ticks = screen.getAllByRole("checkbox", { name: "Select row" });
        fireEvent.click(ticks[0]!);
        fireEvent.click(ticks[1]!);
        // Page 2 of the same list.
        mocks.table.page = 2;
        mocks.table.queryParams = { page: 2, take: 25 };
        mocks.query.items = [row("e3", "MDL3", "Dewi"), row("e4", "MDL4", "Eko"), row("e5", "MDL5", "Fajar")];
        rerenderList();
        const ticksTwo = screen.getAllByRole("checkbox", { name: "Select row" });
        expect(ticksTwo).toHaveLength(3);
        for (const tick of ticksTwo) fireEvent.click(tick);
        expect(screen.getByText("5 dipilih")).toBeTruthy();
        await openConfirm();
        expect(mocks.previewMutate).toHaveBeenCalledTimes(1);
        expect(mocks.previewMutate).toHaveBeenCalledWith(["e1", "e2", "e3", "e4", "e5"]);
    });
});

describe("confirm dialog (AA-AC20)", () => {
    it("asks the preview with the exact ids and shows the eligible count", async () => {
        mocks.previewState.data = { eligible: 1 };
        renderList();
        tickFirstRow();
        await openConfirm();
        expect(mocks.previewMutate).toHaveBeenCalledWith(["e1"]);
        expect(screen.getByText("1 dari 1 dapat dibuatkan tautan.")).toBeTruthy();
        expect(screen.getByText(/Hasilnya tampil sekali\./)).toBeTruthy();
    });

    it("disables the confirm button when no employee is eligible", async () => {
        mocks.previewState.data = { eligible: 0 };
        renderList();
        tickFirstRow();
        await openConfirm();
        expect(screen.getByText("Tidak ada karyawan yang dapat dibuatkan tautan.")).toBeTruthy();
        expect((screen.getByRole("button", { name: "Buat Tautan" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("keeps the confirm button off while the count is unknown, and starts no run (AA-AC38)", async () => {
        mocks.previewState.data = undefined;
        mocks.previewState.isError = true;
        renderList();
        tickFirstRow();
        await openConfirm();
        expect(screen.getByText(/belum bisa dihitung/)).toBeTruthy();
        const confirm = screen.getByRole("button", { name: "Buat Tautan" }) as HTMLButtonElement;
        expect(confirm.disabled).toBe(true);
        fireEvent.click(confirm);
        expect(mocks.bulk).not.toHaveBeenCalled();
    });

    it("'Hitung Ulang' asks the preview again for the same ids", async () => {
        mocks.previewState.isError = true;
        renderList();
        tickFirstRow();
        await openConfirm();
        expect(mocks.previewMutate).toHaveBeenCalledTimes(1);
        fireEvent.click(screen.getByRole("button", { name: "Hitung Ulang" }));
        expect(mocks.previewMutate).toHaveBeenCalledTimes(2);
        expect(mocks.previewMutate).toHaveBeenLastCalledWith(["e1"]);
    });
});

describe("the run (AA-AC20, AA-AC21)", () => {
    it("stores the result, clears the selection, and opens the result page", async () => {
        mocks.previewState.data = { eligible: 1 };
        mocks.bulk.mockResolvedValue(RESULT);
        const store = renderList();
        tickFirstRow();
        await openConfirm();
        fireEvent.click(screen.getByRole("button", { name: "Buat Tautan" }));
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ to: "/employee/account-links/result" }));
        expect(mocks.bulk).toHaveBeenCalledWith(["e1"]);
        expect(store.get(accountLinkRunAtom)).toEqual({ accountId: "me", result: RESULT });
        expect(screen.queryByText("1 dipilih")).toBeNull();
    });

    it("a failed navigation after a confirmed run is no unknown outcome: the result stays and a link opens its page (AA-AC21, AA-AC22)", async () => {
        mocks.previewState.data = { eligible: 1 };
        mocks.bulk.mockResolvedValue(RESULT);
        mocks.navigate.mockRejectedValue(new Error("navigation failed"));
        const store = renderList();
        tickFirstRow();
        await openConfirm();
        fireEvent.click(screen.getByRole("button", { name: "Buat Tautan" }));
        expect(await screen.findByText("Tautan sudah dibuat. Halaman hasil belum terbuka.")).toBeTruthy();
        expect(screen.queryByText(/Hasil belum diketahui/)).toBeNull();
        expect(store.get(accountLinkRunAtom)).toEqual({ accountId: "me", result: RESULT });
        expect(mocks.bulk).toHaveBeenCalledTimes(1);
        // The second navigation fails too (AA-AC22): the duty to clear stays with the bar.
        fireEvent.click(screen.getByRole("button", { name: "Buka Halaman Hasil" }));
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledTimes(2));
        expect(mocks.navigate).toHaveBeenLastCalledWith({ to: "/employee/account-links/result" });
        expect(store.get(accountLinkRunAtom)).toEqual({ accountId: "me", result: RESULT });
        cleanup();
        // The user left the flow without the page: the result goes.
        expect(store.get(accountLinkRunAtom)).toBeNull();
    });

    it("a second navigation that is still pending when the user leaves the list clears the result (AA-AC22)", async () => {
        mocks.previewState.data = { eligible: 1 };
        mocks.bulk.mockResolvedValue(RESULT);
        // The second navigation never ends: the page has not taken the result, and the user goes to another route.
        mocks.navigate.mockRejectedValueOnce(new Error("navigation failed")).mockReturnValue(new Promise(() => undefined));
        const store = renderList();
        tickFirstRow();
        await openConfirm();
        fireEvent.click(screen.getByRole("button", { name: "Buat Tautan" }));
        fireEvent.click(await screen.findByRole("button", { name: "Buka Halaman Hasil" }));
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledTimes(2));
        expect(store.get(accountLinkRunAtom)).toEqual({ accountId: "me", result: RESULT });
        cleanup();
        expect(store.get(accountLinkRunAtom)).toBeNull();
    });

    it("a first navigation that is still pending when the user leaves the list clears the result (AA-AC22)", async () => {
        mocks.previewState.data = { eligible: 1 };
        mocks.bulk.mockResolvedValue(RESULT);
        mocks.navigate.mockReturnValue(new Promise(() => undefined));
        const store = renderList();
        tickFirstRow();
        await openConfirm();
        fireEvent.click(screen.getByRole("button", { name: "Buat Tautan" }));
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledTimes(1));
        cleanup();
        expect(store.get(accountLinkRunAtom)).toBeNull();
    });

    it("keeps the selection after a confirmed refusal and allows a retry", async () => {
        mocks.previewState.data = { eligible: 1 };
        mocks.bulk.mockRejectedValue(new ApiClientError(422, "bad"));
        const store = renderList();
        tickFirstRow();
        await openConfirm();
        fireEvent.click(screen.getByRole("button", { name: "Buat Tautan" }));
        await waitFor(() => expect(store.get(errorAtom).message).toBe("Tautan tidak dapat dibuat. Coba lagi."));
        expect(mocks.navigate).not.toHaveBeenCalled();
        expect(screen.getByText("1 dipilih")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Buat Tautan" })).toBeTruthy();
    });

    it("shows the unknown-outcome alert with no retry, and jumps to the live links", async () => {
        mocks.previewState.data = { eligible: 1 };
        mocks.bulk.mockRejectedValue(new Error("network"));
        renderList();
        tickFirstRow();
        await openConfirm();
        fireEvent.click(screen.getByRole("button", { name: "Buat Tautan" }));
        expect(await screen.findByText(/Hasil belum diketahui\./)).toBeTruthy();
        expect(screen.queryByText(/coba lagi/i)).toBeNull();
        expect(screen.queryByRole("button", { name: "Buat Tautan" })).toBeNull();
        expect(screen.queryByText("1 dipilih")).toBeNull();
        fireEvent.click(screen.getByRole("button", { name: "Lihat Tautan Berlaku" }));
        expect(mocks.table.setAccountState).toHaveBeenCalledWith("LINK_LIVE");
    });
});

describe("account state column and filter (AA-AC28)", () => {
    it("shows the badge text with no date in the cell of the column Status Akun", () => {
        renderList();
        const badges = screen.getAllByText("Belum diaktivasi");
        expect(badges).toHaveLength(2);
        for (const badge of badges) expect(badge.closest("td")?.textContent).toBe("Belum diaktivasi");
    });

    it("shows the empty text when only the account state filter is active", () => {
        mocks.table.queryParams = { page: 1, take: 25, account_state: "LINK_LIVE" };
        Object.assign(mocks.query, { items: [], total: 0 });
        renderList();
        expect(screen.getByText("Tidak ada karyawan dengan status akun ini.")).toBeTruthy();
    });
});

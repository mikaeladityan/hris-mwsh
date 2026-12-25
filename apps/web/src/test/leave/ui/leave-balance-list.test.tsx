/** @vitest-environment jsdom */
// AC24: the HR list `/cuti/saldo` (leave ui.md → Balance list). The real component, columns, filters, and `DataTable`; fakes only
// for the data hooks, the lookups, the router link, the row menu, and the page title.
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { LeaveBalanceRowDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
    query: { data: undefined as unknown, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() },
    lookup: vi.fn(),
    lookupResult: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    listArgs: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, params, children }: { to: string; params?: { employeeId?: string }; children: ReactNode }) =>
        createElement("a", { href: params?.employeeId ? to.replace("$employeeId", params.employeeId) : to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/leave/use.leave", () => ({
    useLeaveBalanceList: (params: unknown) => {
        mocks.listArgs(params);
        return mocks.query;
    },
    useLeaveEmployeeLookup: (params: unknown) => {
        mocks.lookup(params);
        return mocks.lookupResult;
    },
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupCompanies: () => ({ data: { pages: [{ items: [{ id: "c1", name: "PT Maju" }] }] }, isLoading: false }),
}));
vi.mock("@/features/organization/use.organization", () => ({
    useDivisionLookup: () => ({ data: { items: [{ id: "d1", name: "Operasional" }] }, isLoading: false }),
}));
// The Radix menu needs a layout engine. The double renders every item at once.
vi.mock("@/components/ui/dropdown-menu", () => ({
    DropdownMenu: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuTrigger: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuContent: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuItem: ({ children }: { children: ReactNode }) => createElement("div", null, children),
}));

import { LeaveBalanceList } from "@/features/leave/components/leave-balance-list";

// The combobox (cmdk) needs a layout engine: jsdom has none.
globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const BUDI_ID = "11111111-1111-4111-8111-111111111111";

const row = (over: Partial<LeaveBalanceRowDTO> = {}): LeaveBalanceRowDTO => ({
    employee_id: BUDI_ID,
    employee_number: "EMP-0123",
    employee_name: "Budi Santoso",
    status: "ACTIVE",
    annual_units: 36,
    comp_units: 2,
    held_units: 6,
    next_expiry_on: "2027-09-10",
    ...over,
});

function renderList(search = { page: 1 } as Parameters<typeof LeaveBalanceList>[0]["search"], permissions: string[] = [PERMISSIONS.leave.balanceRead, PERMISSIONS.leave.balanceAdjust]) {
    const onSearch = vi.fn();
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "hr",
        permissions,
        is_system: false,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    render(
        <JotaiProvider store={store}>
            <LeaveBalanceList search={search} onSearch={onSearch} />
        </JotaiProvider>,
    );
    return { onSearch };
}

beforeEach(() => {
    Object.assign(mocks.query, { data: { items: [row()], total: 60, page: 1, take: 25 }, isLoading: false, isFetching: false, isError: false });
    mocks.query.refetch.mockReset();
    mocks.listArgs.mockReset();
    mocks.lookup.mockReset();
    mocks.lookupResult.refetch.mockReset();
    Object.assign(mocks.lookupResult, { data: { items: [{ id: "e1", employee_number: "EMP-0001", name: "Budi" }] }, isLoading: false, isError: false });
});
afterEach(() => {
    cleanup();
    vi.useRealTimers();
});

describe("LeaveBalanceList", () => {
    it("shows the employee number first, the balances as days, and the lapse date (BR2, BR4)", () => {
        renderList();
        const headers = screen.getAllByRole("columnheader").map((header) => header.textContent);
        expect(headers.slice(0, 7)).toEqual(["Nomor Karyawan", "Nama", "Cuti Tahunan", "Cuti Pengganti", "Ditahan", "Hangus Terdekat", "Aksi"]);
        const cells = within(screen.getAllByRole("row")[1] as HTMLElement).getAllByRole("cell");
        expect(cells.map((cell) => cell.textContent).slice(0, 6)).toEqual(["EMP-0123", "Budi Santoso", "18 hari", "1 hari", "3 hari", "10 Sep 2027"]);
    });

    it("links the employee number and the row action `Lihat Rincian` to the detail page", () => {
        renderList();
        expect(screen.getByRole("link", { name: "EMP-0123" }).getAttribute("href")).toBe(`/cuti/saldo/${BUDI_ID}`);
        expect(screen.getByRole("link", { name: "Lihat Rincian" }).getAttribute("href")).toBe(`/cuti/saldo/${BUDI_ID}`);
    });

    it("shows a dash when no lot lapses", () => {
        mocks.query.data = { items: [row({ next_expiry_on: null })], total: 1, page: 1, take: 25 };
        renderList();
        expect(within(screen.getAllByRole("row")[1] as HTMLElement).getAllByRole("cell")[5]?.textContent).toBe("—");
    });

    it("shows the primary action `Unggah Penyesuaian` only with leave:balance:adjust (AC20)", () => {
        renderList();
        expect(screen.getByRole("link", { name: /Unggah Penyesuaian/ }).getAttribute("href")).toBe("/cuti/penyesuaian/unggah");
        cleanup();
        renderList({ page: 1 }, [PERMISSIONS.leave.balanceRead]);
        expect(screen.queryByRole("link", { name: /Unggah Penyesuaian/ })).toBeNull();
    });

    it("shows the skeleton while loading and `Coba Lagi` on an error", () => {
        mocks.query.isLoading = true;
        mocks.query.data = undefined;
        renderList();
        // The skeleton is a table of placeholder cells: placeholders show, and no header text or row data does (tofe-r1-s38-F3).
        expect(document.querySelectorAll('[data-slot="skeleton"]').length).toBeGreaterThan(0);
        expect(screen.queryByText("Nomor Karyawan")).toBeNull();
        expect(screen.queryByText("EMP-0123")).toBeNull();
        cleanup();
        Object.assign(mocks.query, { isLoading: false, isError: true });
        renderList();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.query.refetch).toHaveBeenCalledTimes(1);
    });

    it("shows the empty text with `Reset Filter` when a filter hides every row, and resets to page 1", () => {
        mocks.query.data = { items: [], total: 0, page: 1, take: 25 };
        const { onSearch } = renderList({ page: 2, status: "ACTIVE" });
        expect(screen.getByText("Tidak ada karyawan untuk filter ini")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Reset Filter" }));
        expect(onSearch).toHaveBeenCalledWith({ page: 1 });
    });

    it("shows no `Reset Filter` when nothing is filtered and the list is empty", () => {
        mocks.query.data = { items: [], total: 0, page: 1, take: 25 };
        renderList();
        expect(screen.getByText("Belum ada saldo cuti.")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Reset Filter" })).toBeNull();
    });

    it("offers the employee lookup and shows the chosen employee number from the URL (tofe-r1-s5-F1)", () => {
        renderList({ page: 1, search: "EMP-0001" });
        expect(screen.getByLabelText("Cari Karyawan").textContent).toContain("EMP-0001");
        expect(mocks.lookup).toHaveBeenCalledWith({ take: 20 });
    });

    it("picks Budi from page 3 with the status filter: the URL gets page 1, his number, and the status (AC24, tofe-r2-r2-s12-F1)", () => {
        const { onSearch } = renderList({ page: 3, status: "ACTIVE" });
        fireEvent.click(screen.getByRole("combobox", { name: "Cari Karyawan" }));
        fireEvent.click(screen.getByRole("option", { name: "EMP-0001 · Budi" }));
        expect(onSearch).toHaveBeenCalledTimes(1);
        expect(onSearch).toHaveBeenCalledWith({ page: 1, status: "ACTIVE", search: "EMP-0001" });
    });

    it("shows the cause and `Coba Lagi` when the first employee lookup fails, and retries it (FU04, tofe-r2-r2-s1-F2)", () => {
        Object.assign(mocks.lookupResult, { data: undefined, isError: true });
        renderList();
        expect(screen.getByText("Daftar karyawan tidak dapat dimuat.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.lookupResult.refetch).toHaveBeenCalledTimes(1);
    });

    it("keeps the options and shows no lookup error when a later answer fails (FU04, tofe-r2-r2-s1-F2)", () => {
        Object.assign(mocks.lookupResult, { isError: true });
        renderList();
        expect(screen.queryByText("Daftar karyawan tidak dapat dimuat.")).toBeNull();
        // The earlier options stay pickable (tofe-r3-r3-s1-F2).
        fireEvent.click(screen.getByRole("combobox", { name: "Cari Karyawan" }));
        expect(screen.getByRole("option", { name: "EMP-0001 · Budi" })).toBeTruthy();
    });

    it("keeps the pager and asks for the last page when the page lies behind the rows (tofe-r1-s5-F3)", () => {
        mocks.query.data = { items: [], total: 1, page: 2, take: 25 };
        const { onSearch } = renderList({ page: 2, status: "ACTIVE" });
        expect(screen.queryByText("Belum ada saldo cuti.")).toBeNull();
        expect(onSearch).toHaveBeenCalledWith({ page: 1, status: "ACTIVE" });
    });

    it("asks for page 1 with take 25 first, then moves to page 2 and keeps the filters (AC24, tofe-r1-s38-F2)", () => {
        const { onSearch } = renderList({ page: 1, status: "ACTIVE" });
        expect(mocks.listArgs).toHaveBeenLastCalledWith({ page: 1, take: 25, status: "ACTIVE" });

        fireEvent.click(screen.getByRole("button", { name: "Halaman berikutnya" }));

        expect(onSearch).toHaveBeenCalledWith({ page: 2, status: "ACTIVE" });
    });

    it("asks the hook for the page of the URL: page 2 gives page 2 with take 25 (AC24, tofe-r1-s38-F2)", () => {
        renderList({ page: 2, status: "ACTIVE" });
        expect(mocks.listArgs).toHaveBeenLastCalledWith({ page: 2, take: 25, status: "ACTIVE" });
    });

    it("counts the active filters on the `Filter` button", () => {
        renderList({ page: 1, status: "ACTIVE", company_id: "c1" });
        expect(screen.getByRole("button", { name: /Filter \(2\)/ })).toBeTruthy();
    });
});

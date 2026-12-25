/** @vitest-environment jsdom */
// T38: the employee list `/employee` (employee/ui.md; E-AC34, E-AC24, E-AC25). The real component, columns, and `DataTable`;
// fakes only for the data hooks, the router link, and the page title.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { ResponseEmployeeListItemDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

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
    query: {
        items: [] as unknown[],
        total: 0,
        isLoading: false,
        isFetching: false,
        isError: false,
        refetch: vi.fn(),
    },
    useEmployeeQuery: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => vi.fn(),
    Link: ({ to, params, children }: { to: string; params?: { id?: string }; children: ReactNode }) =>
        createElement("a", { href: params?.id ? to.replace("$id", params.id) : to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/employee/use.employee", () => ({
    EMPLOYEE_LIST_TAKE: 25,
    useEmployeeTableState: () => mocks.table,
    useEmployeeQuery: (params: unknown) => {
        mocks.useEmployeeQuery(params);
        return mocks.query;
    },
    // The bulk actions of T25 are idle here; `employee-account-link-list.test.tsx` covers them.
    useActionAccountLinkBulk: () => ({ mutateAsync: vi.fn(), isPending: false }),
    useActionAccountLinkPreview: () => ({ mutate: vi.fn(), reset: vi.fn(), data: undefined, isError: false }),
    useActionAccountLinkSelection: () => ({ mutateAsync: vi.fn(), isPending: false }),
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupCompanies: () => ({ data: { pages: [{ items: [{ id: "co-1", name: "PT Maju", code: "MJ" }] }] }, isLoading: false }),
    useLookupLocations: () => ({ data: { pages: [{ items: [{ id: "loc-1", name: "Jakarta", code: "JKT" }] }] }, isLoading: false }),
}));
vi.mock("@/features/organization/use.organization", () => ({
    useDivisionLookup: () => ({ data: { items: [{ id: "div-1", name: "Produksi", active: true }] }, isLoading: false }),
}));

import { EmployeeList } from "@/features/employee/components/employee-list";

const ROW: ResponseEmployeeListItemDTO = {
    id: "emp-1",
    employee_number: "MDL202612220042",
    full_name: "Budi Santoso",
    preferred_name: "Budi",
    company: { id: "co-1", name: "PT Maju" },
    status: "ACTIVE",
    join_date: "2026-01-05",
    division: { id: "div-1", name: "Produksi" },
    position: { id: "pos-1", name: "Operator" },
    location: null,
    account_state: "NOT_ACTIVATED",
} as ResponseEmployeeListItemDTO;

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
    return render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <EmployeeList />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

// The select popover (Radix, cmdk) needs these in jsdom.
globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

beforeEach(() => {
    Object.assign(mocks.table, { search: "", page: 1, take: 25, queryParams: { page: 1, take: 25 } });
    Object.assign(mocks.query, { items: [ROW], total: 1, isLoading: false, isFetching: false, isError: false });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("employee list rows (E-AC24, E-AC25)", () => {
    it("has one h1 and shows the row values with the status as a label", () => {
        renderList();
        expect(screen.getAllByRole("heading", { level: 1 }).map((h) => h.textContent)).toEqual(["Daftar Karyawan"]);
        const row = screen.getByRole("row", { name: /MDL202612220042/ });
        expect(within(row).getByText("Budi Santoso")).toBeTruthy();
        expect(within(row).getByText("PT Maju")).toBeTruthy();
        expect(within(row).getByText("Produksi")).toBeTruthy();
        expect(within(row).getByText("Operator")).toBeTruthy();
        expect(within(row).getByText("Aktif")).toBeTruthy();
    });

    it("shows a dash for a missing assignment value (DS-G, ux-writing)", () => {
        renderList();
        const row = screen.getByRole("row", { name: /MDL202612220042/ });
        expect(within(row).getByText("—")).toBeTruthy();
    });

    it("opens the detail from the employee number link", () => {
        renderList();
        const link = screen.getByRole("link", { name: "MDL202612220042" });
        expect(link.getAttribute("href")).toBe("/employee/emp-1");
    });

    it("puts the identifier first and the status last", () => {
        renderList();
        // The manager's checkbox column has no header text: skip it.
        const headers = screen
            .getAllByRole("columnheader")
            .map((h) => h.textContent?.trim())
            .filter(Boolean);
        expect(headers[0]).toMatch(/Nomor/);
        expect(headers.at(-2)).toMatch(/^Status$/i);
        expect(headers.at(-1)).toMatch(/Status Akun/i);
    });
});

describe("filtered result (E-AC34, DS-G01, FD04)", () => {
    it("asks the query hook with the URL state, so the table shows the filtered result", () => {
        mocks.table.queryParams = { page: 1, take: 25, status: "ACTIVE", company_id: "co-1" };
        renderList();
        expect(mocks.useEmployeeQuery).toHaveBeenLastCalledWith({ page: 1, take: 25, status: "ACTIVE", company_id: "co-1" });
        expect(screen.getByText("Budi Santoso")).toBeTruthy();
    });

    it("sends the search text to the table state", () => {
        renderList();
        fireEvent.change(screen.getByPlaceholderText("Cari nama atau nomor"), { target: { value: "budi" } });
        expect(mocks.table.setSearch).toHaveBeenCalledWith("budi");
    });

    it("sets the status filter at once from the Status select", () => {
        renderList();
        fireEvent.click(screen.getByRole("combobox", { name: "Status" }));
        fireEvent.click(screen.getByText("Aktif", { selector: "[cmdk-item], [role=option], [role=option] *" }));
        expect(mocks.table.setStatus).toHaveBeenCalledWith("ACTIVE");
    });

    it("shows Reset only while a filter is active, and Reset clears every filter", () => {
        const { unmount } = renderList();
        expect(screen.queryByRole("button", { name: /Reset/ })).toBeNull();
        unmount();

        mocks.table.queryParams = { page: 1, take: 25, status: "ACTIVE", division_id: "div-1" };
        renderList();
        fireEvent.click(screen.getByRole("button", { name: /Reset/ }));
        expect(mocks.table.setSearch).toHaveBeenCalledWith("");
        expect(mocks.table.setStatus).toHaveBeenCalledWith(undefined);
        expect(mocks.table.setCompany).toHaveBeenCalledWith(undefined);
        expect(mocks.table.setDivision).toHaveBeenCalledWith(undefined);
        expect(mocks.table.setLocation).toHaveBeenCalledWith(undefined);
    });

    it("toggles the sort from the Nama header: asc first, then desc", () => {
        const { unmount } = renderList();
        fireEvent.click(screen.getByRole("button", { name: /Nama/ }));
        expect(mocks.table.setSort).toHaveBeenCalledWith("full_name", "asc");
        unmount();

        mocks.table.queryParams = { page: 1, take: 25, sortBy: "full_name", sortOrder: "asc" };
        renderList();
        fireEvent.click(screen.getByRole("button", { name: /Nama/ }));
        expect(mocks.table.setSort).toHaveBeenLastCalledWith("full_name", "desc");
    });

    it("goes to the next page through the pager", () => {
        mocks.query.total = 60;
        renderList();
        fireEvent.click(screen.getByRole("button", { name: "Halaman berikutnya" }));
        expect(mocks.table.setPage).toHaveBeenCalledWith(2);
    });
});

describe("permission matrix for + Tambah Karyawan (AC11)", () => {
    it("shows the link beside the title for employee:manage", () => {
        renderList([PERMISSIONS.employee.read, PERMISSIONS.employee.manage]);
        expect(screen.getByRole("link", { name: /Tambah Karyawan/ }).getAttribute("href")).toBe("/employee/new");
    });

    it("hides the link for employee:read only", () => {
        renderList([PERMISSIONS.employee.read]);
        expect(screen.queryByRole("link", { name: /Tambah Karyawan/ })).toBeNull();
        expect(screen.getByText("Budi Santoso")).toBeTruthy();
    });
});

describe("states (DS-G06, DS-M)", () => {
    it("shows the no-object text with the create link for employee:manage", () => {
        Object.assign(mocks.query, { items: [], total: 0 });
        renderList();
        expect(screen.getByText("Belum ada karyawan.")).toBeTruthy();
        expect(screen.getAllByRole("link", { name: /Tambah Karyawan/ })).toHaveLength(2);
    });

    it("shows the no-object text without a create link for employee:read only", () => {
        Object.assign(mocks.query, { items: [], total: 0 });
        renderList([PERMISSIONS.employee.read]);
        expect(screen.getByText("Belum ada karyawan.")).toBeTruthy();
        expect(screen.queryByRole("link", { name: /Tambah Karyawan/ })).toBeNull();
    });

    it("shows a separate text when a filter returns nothing (E-AC34)", () => {
        Object.assign(mocks.query, { items: [], total: 0 });
        mocks.table.queryParams = { page: 1, take: 25, status: "SUSPENDED" };
        renderList();
        expect(screen.getByText("Tidak ada karyawan yang cocok. Ubah pencarian atau filter.")).toBeTruthy();
        expect(screen.queryByText("Belum ada karyawan.")).toBeNull();
    });

    it("shows the load error with Coba Lagi, and the title and filters stay", () => {
        mocks.query.isError = true;
        renderList();
        expect(screen.getByText("Gagal memuat data karyawan. Silakan coba lagi.")).toBeTruthy();
        expect(screen.getByRole("heading", { level: 1, name: "Daftar Karyawan" })).toBeTruthy();
        expect(screen.getByPlaceholderText("Cari nama atau nomor")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.query.refetch).toHaveBeenCalledTimes(1);
    });
});

describe("menu Lainnya: the entry to the import (T30; AC51 UI)", () => {
    const READ = [PERMISSIONS.employee.read, PERMISSIONS.employee.manage];

    it("shows both items to a holder of employee:import", () => {
        renderList([...READ, PERMISSIONS.employee.import]);
        fireEvent.click(screen.getByRole("button", { name: "Lainnya" }));
        const menu = screen.getByRole("dialog", { name: "Aksi Lainnya" });
        expect(within(menu).getByRole("link", { name: "Impor Karyawan" }).getAttribute("href")).toBe("/employee/import");
        expect(within(menu).getByRole("link", { name: "Riwayat Impor" }).getAttribute("href")).toBe("/employee/import/batches");
    });

    it("shows only Riwayat Impor to a holder of the approve key", () => {
        renderList([...READ, PERMISSIONS.employee.importApprove]);
        fireEvent.click(screen.getByRole("button", { name: "Lainnya" }));
        const menu = screen.getByRole("dialog", { name: "Aksi Lainnya" });
        expect(within(menu).queryByRole("link", { name: "Impor Karyawan" })).toBeNull();
        expect(within(menu).getByRole("link", { name: "Riwayat Impor" })).toBeTruthy();
    });

    it("hides the menu when no item shows", () => {
        renderList(READ);
        expect(screen.queryByRole("button", { name: "Lainnya" })).toBeNull();
    });
});

/** @vitest-environment jsdom */
// T44: the worklist `/organization/contracts/expiring` (organization/ui.md; O-AC30, O-AC32). The real component, columns, and
// `DataTable`; fakes only for the data hooks, the lookups, the router link, and the page title.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
    table: {
        queryParams: { page: 1 } as Record<string, unknown>,
        page: 1,
        setPage: vi.fn(),
        setWithinDays: vi.fn(),
        setCompany: vi.fn(),
    },
    query: {
        data: undefined as undefined | { items: unknown[]; total: number },
        isLoading: false,
        isFetching: false,
        isError: false,
        refetch: vi.fn(),
    },
    useExpiringContracts: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, params, children }: { to: string; params?: { id?: string }; children: ReactNode }) =>
        createElement("a", { href: params?.id ? to.replace("$id", params.id) : to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/organization/use.organization", () => ({
    useExpiringTableState: () => mocks.table,
    useExpiringContracts: (params: unknown) => {
        mocks.useExpiringContracts(params);
        return mocks.query;
    },
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupCompanies: () => ({ data: { pages: [{ items: [{ id: "co-1", name: "PT Maju", code: "MJ" }] }] }, isLoading: false }),
}));

import { ExpiringList } from "@/features/organization/components/expiring-list";

const ROW = {
    id: "c-1",
    employee_id: "emp-1",
    employee_number: "MDL202612220042",
    full_name: "Budi Santoso",
    company: { id: "co-1", code: "MJ", name: "PT Maju" },
    contract_type: { id: "t-1", name: "PKWT 12 bulan" },
    contract_number: "K-001",
    last_day: "2026-12-31",
    days_left: 9,
};
const TODAY_ROW = { ...ROW, id: "c-2", employee_id: "emp-2", employee_number: "MDL202612220043", full_name: "Sari Dewi", days_left: 0 };

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

beforeEach(() => {
    Object.assign(mocks.table, { queryParams: { page: 1 }, page: 1 });
    Object.assign(mocks.query, { data: { items: [ROW, TODAY_ROW], total: 2 }, isLoading: false, isFetching: false, isError: false });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("worklist rows (O-AC30)", () => {
    it("has one h1 and no primary action (DS-F02)", () => {
        render(<ExpiringList />);
        expect(screen.getAllByRole("heading", { level: 1 }).map((h) => h.textContent)).toEqual(["Kontrak Segera Habis"]);
        expect(screen.queryByRole("button", { name: /Tambah/ })).toBeNull();
    });

    it("shows number, name, contract type, last day, and days left", () => {
        render(<ExpiringList />);
        const row = screen.getByRole("row", { name: /MDL202612220042/ });
        expect(within(row).getByText("Budi Santoso")).toBeTruthy();
        expect(within(row).getByText("PKWT 12 bulan")).toBeTruthy();
        expect(within(row).getByText("31/12/2026")).toBeTruthy();
        expect(within(row).getByText("9 hari")).toBeTruthy();
    });

    it("says Hari ini when zero days are left (last day is included)", () => {
        render(<ExpiringList />);
        const row = screen.getByRole("row", { name: /MDL202612220043/ });
        expect(within(row).getByText("Hari ini")).toBeTruthy();
    });

    it("opens the employee from the number link", () => {
        render(<ExpiringList />);
        expect(screen.getByRole("link", { name: "MDL202612220042" }).getAttribute("href")).toBe("/employee/emp-1");
    });

    it("puts the identifier first and the days left last (DS-G02, DS-G03)", () => {
        render(<ExpiringList />);
        const headers = screen.getAllByRole("columnheader").map((h) => h.textContent?.trim());
        expect(headers[0]).toMatch(/Nomor/);
        expect(headers.at(-1)).toMatch(/Sisa Hari/);
    });
});

describe("filters in the URL (O-AC32, FD04)", () => {
    it("asks the query hook with the URL state", () => {
        mocks.table.queryParams = { page: 1, within_days: 30, company_id: "co-1" };
        render(<ExpiringList />);
        expect(mocks.useExpiringContracts).toHaveBeenLastCalledWith({ page: 1, within_days: 30, company_id: "co-1" });
        expect(screen.getByLabelText("Habis dalam (hari)")).toHaveProperty("value", "30");
    });

    it("sends a valid window to the URL state after the typing stops", async () => {
        render(<ExpiringList />);
        fireEvent.change(screen.getByLabelText("Habis dalam (hari)"), { target: { value: "45" } });
        await waitFor(() => expect(mocks.table.setWithinDays).toHaveBeenCalledWith(45));
    });

    it("sends no window when the box is empty, and ignores a value outside 1 to 365", async () => {
        mocks.table.queryParams = { page: 1, within_days: 30 };
        render(<ExpiringList />);
        const input = screen.getByLabelText("Habis dalam (hari)");
        fireEvent.change(input, { target: { value: "400" } });
        fireEvent.change(input, { target: { value: "" } });
        await waitFor(() => expect(mocks.table.setWithinDays).toHaveBeenCalledWith(undefined));
        expect(mocks.table.setWithinDays).not.toHaveBeenCalledWith(400);
    });

    it("sets the company filter at once from the Perusahaan select", () => {
        render(<ExpiringList />);
        fireEvent.click(screen.getByRole("combobox", { name: "Perusahaan" }));
        fireEvent.click(screen.getByText("PT Maju", { selector: "[cmdk-item], [role=option], [role=option] *" }));
        expect(mocks.table.setCompany).toHaveBeenCalledWith("co-1");
    });

    it("shows Reset only while a filter is active, and Reset clears both", () => {
        const { unmount } = render(<ExpiringList />);
        expect(screen.queryByRole("button", { name: /Reset/ })).toBeNull();
        unmount();

        mocks.table.queryParams = { page: 1, within_days: 30, company_id: "co-1" };
        render(<ExpiringList />);
        fireEvent.click(screen.getByRole("button", { name: /Reset/ }));
        expect(mocks.table.setWithinDays).toHaveBeenCalledWith(undefined);
        expect(mocks.table.setCompany).toHaveBeenCalledWith(undefined);
    });

    it("goes to the next page through the pager; the page size is 25 (O-AC32)", () => {
        mocks.query.data = { items: [ROW], total: 60 };
        render(<ExpiringList />);
        fireEvent.click(screen.getByRole("button", { name: "Halaman berikutnya" }));
        expect(mocks.table.setPage).toHaveBeenCalledWith(2);
    });
});

describe("states (DS-G06, DS-M)", () => {
    it("shows the no-object text", () => {
        mocks.query.data = { items: [], total: 0 };
        render(<ExpiringList />);
        expect(screen.getByText("Tidak ada kontrak yang segera habis.")).toBeTruthy();
    });

    it("shows a separate text when a filter returns nothing", () => {
        mocks.query.data = { items: [], total: 0 };
        mocks.table.queryParams = { page: 1, within_days: 7 };
        render(<ExpiringList />);
        expect(screen.getByText("Tidak ada kontrak yang cocok. Ubah filter.")).toBeTruthy();
        expect(screen.queryByText("Tidak ada kontrak yang segera habis.")).toBeNull();
    });

    it("shows the load error with Coba Lagi, and the title and filters stay", () => {
        mocks.query.isError = true;
        render(<ExpiringList />);
        expect(screen.getByText("Gagal memuat data kontrak. Silakan coba lagi.")).toBeTruthy();
        expect(screen.getByRole("heading", { level: 1, name: "Kontrak Segera Habis" })).toBeTruthy();
        expect(screen.getByLabelText("Habis dalam (hari)")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.query.refetch).toHaveBeenCalledTimes(1);
    });
});

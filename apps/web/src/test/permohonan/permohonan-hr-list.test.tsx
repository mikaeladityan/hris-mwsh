/** @vitest-environment jsdom */
// AC20, AC11 (permohonan ui.md → HR list): the real list, columns, and `DataTable`; fakes only for the data hooks, the lookups, the
// router link, the row menu, and the page title. The server pages and counts: the screen shows them.
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { PermohonanRequestRowDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
    list: { data: undefined as unknown, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() },
    listCalls: [] as unknown[],
    lookup: {} as { data: unknown; isLoading: boolean; isError: boolean; refetch: () => void },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, params, children }: { to: string; params?: Record<string, string>; children: ReactNode }) =>
        createElement("a", { href: Object.entries(params ?? {}).reduce((path, [key, value]) => path.replace(`$${key}`, value), to) }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/permohonan/use.permohonan", () => ({
    usePermohonanList: (query: unknown) => {
        mocks.listCalls.push(query);
        return mocks.list;
    },
    usePermohonanEmployeeLookup: () => mocks.lookup,
}));
// The Radix menu needs a layout engine. The double renders every item at once.
vi.mock("@/components/ui/dropdown-menu", () => ({
    DropdownMenu: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuTrigger: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuContent: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuItem: ({ children }: { children: ReactNode }) => createElement("div", null, children),
}));

import { PermohonanHrList } from "@/features/permohonan/components/permohonan-hr-list";
import type { HrListSearch } from "@/features/permohonan/permohonan-hr.search";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

const ID = "11111111-1111-4111-8111-111111111111";
const row = (over: Partial<PermohonanRequestRowDTO> = {}): PermohonanRequestRowDTO => ({
    id: ID,
    reference: "PMH-0001",
    kind: "TIME_OFF",
    status: "PENDING",
    employee_id: "22222222-2222-4222-8222-222222222222",
    employee_name: "Budi Santoso",
    type_name: "Cuti Tahunan",
    start_date: "2027-01-11",
    end_date: "2027-01-13",
    units: 6,
    submitted_at: "2027-01-05T02:00:00.000Z",
    current_step: { step_order: 1, approver_kind: "ATASAN", approver_name: "Siti Aminah" },
    ...over,
});

function renderList(search: HrListSearch = { page: 1 }, permissions: string[] = [PERMISSIONS.permohonan.read, PERMISSIONS.permohonan.createOnbehalf]) {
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
            <PermohonanHrList search={search} onSearch={onSearch} />
        </JotaiProvider>,
    );
    return { onSearch };
}

beforeEach(() => {
    Object.assign(mocks.list, { data: { items: [row()], total: 60, page: 1, take: 25 }, isLoading: false, isFetching: false, isError: false });
    mocks.lookup = { data: { items: [{ id: "e1", employee_number: "EMP-0001", name: "Budi Santoso" }] }, isLoading: false, isError: false, refetch: vi.fn() };
    mocks.list.refetch.mockReset();
    mocks.listCalls.length = 0;
});
afterEach(() => cleanup());

describe("HrRequestList", () => {
    it("shows the number first, then the employee, kind, dates, days, status, and current step", () => {
        renderList();
        const headers = screen.getAllByRole("columnheader").map((header) => header.textContent);
        expect(headers.slice(0, 8)).toEqual(["Nomor Permohonan", "Karyawan", "Jenis", "Tanggal", "Hari", "Status", "Langkah Saat Ini", "Aksi"]);
        const cells = within(screen.getAllByRole("row")[1] as HTMLElement).getAllByRole("cell");
        expect(cells.map((cell) => cell.textContent).slice(0, 7)).toEqual(["PMH-0001", "Budi Santoso", "Cuti Tahunan", "11-13 Jan 2027", "3 hari", "Menunggu", "Siti Aminah"]);
    });

    it("links the number and the row action to the HR detail", () => {
        renderList();
        expect(screen.getByRole("link", { name: "PMH-0001" }).getAttribute("href")).toBe(`/permohonan/${ID}`);
        expect(screen.getByRole("link", { name: "Lihat Detail" }).getAttribute("href")).toBe(`/permohonan/${ID}`);
    });

    it("shows the kind name and dashes for a row without a type, days, or current step", () => {
        mocks.list.data = {
            items: [row({ kind: "ATTENDANCE", type_name: null, units: null, end_date: null, status: "APPROVED", current_step: null })],
            total: 1,
            page: 1,
            take: 25,
        };
        renderList();
        const cells = within(screen.getAllByRole("row")[1] as HTMLElement).getAllByRole("cell");
        expect(cells.map((cell) => cell.textContent).slice(0, 7)).toEqual(["PMH-0001", "Budi Santoso", "Perbaikan Absensi", "11 Jan 2027", "-", "Disetujui", "-"]);
    });

    it("sends the URL search as the wire query with take 25", () => {
        renderList({ page: 2, status: "PENDING", employee_id: ID, from: "2027-01-01", to: "2027-01-31" });
        expect(mocks.listCalls[0]).toEqual({ page: 2, take: 25, status: "PENDING", employee_id: ID, from: "2027-01-01", to: "2027-01-31" });
    });

    it("shows the primary action `Buat untuk Karyawan` only with permohonan:create:onbehalf (AC11)", () => {
        renderList();
        expect(screen.getByRole("link", { name: /Buat untuk Karyawan/ }).getAttribute("href")).toBe("/permohonan/buat");
        cleanup();
        renderList({ page: 1 }, [PERMISSIONS.permohonan.read]);
        expect(screen.queryByRole("link", { name: /Buat untuk Karyawan/ })).toBeNull();
    });

    it("shows the empty state, and `Reset Filter` only when a filter is set", () => {
        mocks.list.data = { items: [], total: 0, page: 1, take: 25 };
        renderList();
        expect(screen.getByText("Belum ada permohonan")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Reset Filter" })).toBeNull();
        cleanup();
        const { onSearch } = renderList({ page: 3, status: "REJECTED" });
        expect(screen.getByText("Tidak ada permohonan untuk filter ini")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Reset Filter" }));
        expect(onSearch).toHaveBeenCalledWith({ page: 1 });
    });

    it("shows the count of active filters on the Filter button", () => {
        renderList({ page: 1, status: "PENDING", kind: "TIME_OFF" });
        expect(screen.getByRole("button", { name: /Filter \(2\)/ })).toBeTruthy();
    });

    it("shows `Coba Lagi` on a load error and refetches", () => {
        Object.assign(mocks.list, { isError: true, data: undefined });
        renderList();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.list.refetch).toHaveBeenCalledTimes(1);
    });

    it("sends the take of the URL (tofe-r1-s28-F1)", () => {
        renderList({ page: 2, take: 10 });
        expect(mocks.listCalls[0]).toEqual({ page: 2, take: 10 });
    });

    it("keeps the pager and asks for the last page when the page lies behind the rows (tofe-r1-s26-F1)", () => {
        // 60 rows with 25 per page: the last page is 3, not 1 (tofe-r2-r2-s19-F3).
        Object.assign(mocks.list, { data: { items: [], total: 60, page: 4, take: 25 } });
        const { onSearch } = renderList({ page: 4 });
        expect(screen.queryByText("Belum ada permohonan")).toBeNull();
        expect(screen.getByRole("button", { name: "Halaman sebelumnya" })).toBeTruthy();
        expect(onSearch).toHaveBeenCalledWith({ page: 3 });
    });

    it("shows a failure with `Coba Lagi` in the filter when the employee lookup fails (tofe-r1-s25-F4)", () => {
        mocks.lookup = { data: undefined, isLoading: false, isError: true, refetch: vi.fn() };
        renderList({ page: 1 });
        fireEvent.click(screen.getByRole("button", { name: /Filter/ }));
        expect(screen.getByText("Daftar karyawan tidak dapat dimuat.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.lookup.refetch).toHaveBeenCalledTimes(1);
    });

    it("offers no employee filter and no `Coba Lagi` to a reader without `permohonan:create:onbehalf`, whose lookup would answer 403 (FS01, tofe-r2-r2-s7-F1)", () => {
        mocks.lookup = { data: undefined, isLoading: false, isError: true, refetch: vi.fn() };
        renderList({ page: 1 }, [PERMISSIONS.permohonan.read]);
        fireEvent.click(screen.getByRole("button", { name: /Filter/ }));
        expect(screen.getByRole("combobox", { name: "Status" })).toBeTruthy();
        expect(screen.queryByRole("combobox", { name: "Karyawan" })).toBeNull();
        expect(screen.queryByText("Daftar karyawan tidak dapat dimuat.")).toBeNull();
        expect(screen.queryByRole("button", { name: "Coba Lagi" })).toBeNull();
    });

    it("shows a shared `employee_id` to a reader without the picker and removes it alone (FD04, tofe-r3-r3-s0-F1)", () => {
        const { onSearch } = renderList({ page: 2, status: "PENDING", employee_id: ID }, [PERMISSIONS.permohonan.read]);
        fireEvent.click(screen.getByRole("button", { name: /Filter/ }));
        expect(screen.getByText("Filter karyawan aktif")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Hapus filter karyawan" }));
        expect(onSearch).toHaveBeenCalledWith({ page: 1, status: "PENDING", employee_id: undefined });
    });

    it("shows no employee marker when the URL holds no `employee_id`", () => {
        renderList({ page: 1 }, [PERMISSIONS.permohonan.read]);
        fireEvent.click(screen.getByRole("button", { name: /Filter/ }));
        expect(screen.queryByText("Filter karyawan aktif")).toBeNull();
    });

    it("offers the employee filter to a holder of `permohonan:create:onbehalf` (FS01, tofe-r2-r2-s7-F1)", () => {
        renderList({ page: 1 });
        fireEvent.click(screen.getByRole("button", { name: /Filter/ }));
        expect(screen.getByRole("combobox", { name: "Karyawan" })).toBeTruthy();
    });

    it("goes to the next page through the URL search", () => {
        const { onSearch } = renderList({ page: 1, status: "PENDING" });
        fireEvent.click(screen.getByRole("button", { name: /Halaman berikutnya|Berikutnya|next/i }));
        expect(onSearch).toHaveBeenCalledWith({ page: 2, status: "PENDING" });
    });
});

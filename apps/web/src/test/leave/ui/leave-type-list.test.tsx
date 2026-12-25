/** @vitest-environment jsdom */
// AC14: the leave type list `/data-master/jenis-cuti` (leave ui.md → Leave types). The real list, columns, and `DataTable`; fakes
// only for the data hook, the row toggle, the router link, and the page title.
import { cleanup, render, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { LeaveTypeDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
    query: { data: undefined as unknown, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, params, children }: { to: string; params?: { id?: string }; children: ReactNode }) =>
        createElement("a", { href: params?.id ? to.replace("$id", params.id) : to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/leave/use.leave", () => ({ useLeaveTypeList: () => mocks.query, useLeaveTypeToggleSlot: () => ({}) }));
vi.mock("@/features/leave/components/leave-type-toggle", () => ({
    LeaveTypeToggle: ({ type }: { type: LeaveTypeDTO }) => createElement("span", null, type.active ? "toggle-off" : "toggle-on"),
    LeaveTypeResendNotice: () => createElement("span", null, "resend-notice"),
    LeaveTypeToggleSlotContext: { Provider: ({ children }: { children: ReactNode }) => createElement("div", null, children) },
}));
vi.mock("@/components/ui/dropdown-menu", () => ({
    DropdownMenu: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuTrigger: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuContent: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuItem: ({ children }: { children: ReactNode }) => createElement("div", null, children),
}));

import { LeaveTypeList } from "@/features/leave/components/leave-type-list";

const TYPE_ID = "11111111-1111-4111-8111-111111111111";
const row = (over: Partial<LeaveTypeDTO> = {}): LeaveTypeDTO => ({
    id: TYPE_ID,
    code: "cuti_tahunan",
    name: "Cuti Tahunan",
    sort_order: 10,
    active: true,
    deducts: "ANNUAL",
    paid: true,
    document_rule: "NEVER",
    count_basis: "WORK_DAYS",
    allows_half_day: true,
    excuses_attendance: true,
    eligible_gender: null,
    ...over,
});

const MANAGER = [PERMISSIONS.masterData.manage, PERMISSIONS.company.accessAll];

function renderList(permissions: string[] = MANAGER, search = { page: 1 } as Parameters<typeof LeaveTypeList>[0]["search"]) {
    const onSearch = vi.fn();
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "manager",
        permissions,
        is_system: false,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    render(
        <JotaiProvider store={store}>
            <LeaveTypeList search={search} onSearch={onSearch} />
        </JotaiProvider>,
    );
    return { onSearch };
}

beforeEach(() => {
    Object.assign(mocks.query, { data: { items: [row()], total: 1, page: 1, take: 25 }, isLoading: false, isFetching: false, isError: false });
    mocks.query.refetch.mockReset();
});
afterEach(() => cleanup());

describe("LeaveTypeList", () => {
    it("shows the code first, then the name, the rules, and the status", () => {
        renderList();
        const headers = screen.getAllByRole("columnheader").map((header) => header.textContent);
        expect(headers.slice(0, 7)).toEqual(["Kode", "Nama", "Mengurangi Saldo", "Berbayar", "Dokumen", "Status", "Aksi"]);
        const cells = within(screen.getAllByRole("row")[1] as HTMLElement).getAllByRole("cell");
        expect(cells.slice(0, 6).map((cell) => cell.textContent)).toEqual(["cuti_tahunan", "Cuti Tahunan", "Cuti Tahunan", "Ya", "Tidak Perlu", "Aktif"]);
    });

    it("links the code to the type page", () => {
        renderList();
        expect(screen.getByRole("link", { name: "cuti_tahunan" }).getAttribute("href")).toBe(`/data-master/jenis-cuti/${TYPE_ID}`);
    });

    it("shows `Tambah Jenis` and the row actions only with all-company access (AC14)", () => {
        renderList();
        expect(screen.getByRole("link", { name: /Tambah Jenis/ }).getAttribute("href")).toBe("/data-master/jenis-cuti/baru");
        expect(screen.getByText("toggle-off")).toBeTruthy();
        cleanup();
        renderList([PERMISSIONS.masterData.manage]);
        expect(screen.queryByRole("link", { name: /Tambah Jenis/ })).toBeNull();
        expect(screen.queryByText("toggle-off")).toBeNull();
        // The list stays readable for a one-company manager.
        expect(screen.getByRole("link", { name: "cuti_tahunan" })).toBeTruthy();
    });

    it("shows `Belum ada jenis cuti` when the list is empty", () => {
        mocks.query.data = { items: [], total: 0, page: 1, take: 25 };
        renderList();
        expect(screen.getByText("Belum ada jenis cuti")).toBeTruthy();
    });

    it("keeps the pager and asks for the last page when the page lies behind the rows (tofe-r1-s8-F2)", () => {
        mocks.query.data = { items: [], total: 25, page: 2, take: 25 };
        const { onSearch } = renderList(MANAGER, { page: 2, active: true } as Parameters<typeof LeaveTypeList>[0]["search"]);
        expect(screen.queryByText("Belum ada jenis cuti")).toBeNull();
        expect(onSearch).toHaveBeenCalledWith({ page: 1, active: true });
    });

    it("shows the resend notice outside the table (tofe-r1-s8-F1)", () => {
        mocks.query.data = { items: [], total: 0, page: 1, take: 25 };
        renderList();
        expect(screen.getByText("resend-notice")).toBeTruthy();
    });

    it("shows `Coba Lagi` on an error", () => {
        Object.assign(mocks.query, { isError: true, data: undefined });
        renderList();
        expect(screen.getByRole("button", { name: "Coba Lagi" })).toBeTruthy();
    });
});

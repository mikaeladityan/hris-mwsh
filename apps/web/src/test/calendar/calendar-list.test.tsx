/** @vitest-environment jsdom */
// T33: the calendar list `/calendar` (calendar/ui.md → List; C-AC1, C-AC2). The real component, columns, and `DataTable`;
// fakes only for the data hooks, the lookups, the panel, the router link, and the page title.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseCalendarListItemDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";

const mocks = vi.hoisted(() => ({
    table: {
        search: "",
        setSearch: vi.fn(),
        queryParams: { page: 1, take: 20 } as Record<string, unknown>,
        page: 1,
        take: 20,
        setPage: vi.fn(),
        setCompany: vi.fn(),
        setActive: vi.fn(),
    },
    query: { items: [] as unknown[], total: 0, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() },
    update: vi.fn(),
    panelProps: [] as Array<Record<string, unknown>>,
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, params, children }: { to: string; params?: { id?: string }; children: ReactNode }) =>
        createElement("a", { href: params?.id ? to.replace("$id", params.id) : to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/calendar/use.calendar", () => ({
    CALENDAR_LIST_TAKE: 20,
    useCalendarTableState: () => mocks.table,
    useCalendarList: () => mocks.query,
    useFormCalendar: () => ({ update: { mutateAsync: mocks.update, isPending: false } }),
}));
vi.mock("@/features/calendar/components/calendar-panel", () => ({
    CalendarPanel: (props: Record<string, unknown>) => {
        mocks.panelProps.push(props);
        return props.open ? createElement("div", { role: "dialog", "aria-label": "Panel Kalender" }, String(props.mode)) : null;
    },
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupCompanies: () => ({ data: { pages: [{ items: [{ id: "co-1", name: "PT Maju", code: "MJ" }] }] }, isLoading: false }),
}));

import { CalendarList } from "@/features/calendar/components/calendar-list";

const ROW = {
    id: "cal-1",
    company: { id: "co-1", name: "PT Maju" },
    name: "Kalender Kantor",
    is_default: true,
    follows_source: true,
    active: true,
    location_count: 3,
} as ResponseCalendarListItemDTO;

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

let store = createStore();
function renderList(permissions: string[] = [PERMISSIONS.calendar.read, PERMISSIONS.calendar.manage]) {
    store = createStore();
    store.set(currentUserAtom, {
        id: "me", email: "me@example.test", status: "ACTIVE", role: "hr", permissions,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    return render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <CalendarList />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

beforeEach(() => {
    Object.assign(mocks.table, { search: "", page: 1, take: 20, queryParams: { page: 1, take: 20 } });
    Object.assign(mocks.query, { items: [ROW], total: 1, isLoading: false, isFetching: false, isError: false });
    mocks.update.mockResolvedValue(ROW);
    mocks.panelProps.length = 0;
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("calendar list rows (C-AC1)", () => {
    it("has one h1 and shows name, company, default, follow-source, location count, and status", () => {
        renderList();
        expect(screen.getAllByRole("heading", { level: 1 }).map((h) => h.textContent)).toEqual(["Kalender"]);
        const row = screen.getByRole("row", { name: /Kalender Kantor/ });
        expect(within(row).getByRole("link", { name: "Kalender Kantor" }).getAttribute("href")).toBe("/calendar/cal-1");
        expect(within(row).getByText("PT Maju")).toBeTruthy();
        expect(within(row).getByText("Default")).toBeTruthy();
        expect(within(row).getByText("3")).toBeTruthy();
        expect(within(row).getByText("Aktif")).toBeTruthy();
        const headers = screen.getAllByRole("columnheader").map((header) => header.textContent);
        expect(headers).toEqual(expect.arrayContaining(["Nama", "Perusahaan", "Default", "Ikuti Sumber", "Lokasi", "Status"]));
    });

    it("shows the empty state with the add action, and the reset state with a filter", () => {
        Object.assign(mocks.query, { items: [], total: 0 });
        renderList();
        expect(screen.getByText("Belum ada kalender.")).toBeTruthy();
        cleanup();
        Object.assign(mocks.table, { queryParams: { page: 1, take: 20, search: "zzz" }, search: "zzz" });
        renderList();
        expect(screen.getByText("Tidak ada kalender yang cocok. Ubah pencarian atau filter.")).toBeTruthy();
    });

    it("shows a retry state on a load error", () => {
        Object.assign(mocks.query, { isError: true });
        renderList();
        fireEvent.click(screen.getByRole("button", { name: /Coba Lagi/ }));
        expect(mocks.query.refetch).toHaveBeenCalledTimes(1);
    });
});

describe("filters live in the URL state (C-AC1)", () => {
  it("typing in search, picking Perusahaan and Status call the table state setters", () => {
        renderList();
        fireEvent.change(screen.getByRole("textbox", { name: "Cari kalender" }), { target: { value: "pusat" } });
        expect(mocks.table.setSearch).toHaveBeenCalledWith("pusat");

        fireEvent.click(screen.getByRole("combobox", { name: "Perusahaan" }));
        fireEvent.click(screen.getByText("PT Maju", { selector: "span.font-medium" }));
        expect(mocks.table.setCompany).toHaveBeenCalledWith("co-1");

        fireEvent.click(screen.getByRole("combobox", { name: "Status" }));
        fireEvent.click(screen.getByText("Nonaktif", { selector: "span.font-medium" }));
        expect(mocks.table.setActive).toHaveBeenCalledWith(false);
    });
});

describe("+ Tambah Kalender and the row menu need calendar:manage (C-AC1, C-AC2)", () => {
    it("a reader sees neither the add button nor the row menu", () => {
        renderList([PERMISSIONS.calendar.read]);
        expect(screen.queryByRole("button", { name: /Tambah Kalender/ })).toBeNull();
        expect(screen.queryByRole("button", { name: "Aksi" })).toBeNull();
    });

    it("a manager opens the panel in create mode from the one primary button", () => {
        renderList();
        fireEvent.click(screen.getByRole("button", { name: /Tambah Kalender/ }));
        expect(screen.getByRole("dialog", { name: "Panel Kalender" }).textContent).toBe("create");
    });

    it("Ubah opens the panel in edit mode with the row", () => {
        renderList();
        fireEvent.pointerDown(screen.getByRole("button", { name: "Aksi" }), { button: 0, ctrlKey: false });
        fireEvent.click(screen.getByRole("menuitem", { name: "Ubah" }));
        expect(screen.getByRole("dialog", { name: "Panel Kalender" }).textContent).toBe("edit");
        expect(mocks.panelProps.at(-1)?.calendar).toMatchObject({ id: "cal-1" });
    });
});

describe("Nonaktifkan (C-AC2)", () => {
    const deactivate = () => {
        fireEvent.pointerDown(screen.getByRole("button", { name: "Aksi" }), { button: 0, ctrlKey: false });
        fireEvent.click(screen.getByRole("menuitem", { name: "Nonaktifkan" }));
    };

    it("patches active false for the row", async () => {
        renderList();
        deactivate();
        await waitFor(() => expect(mocks.update).toHaveBeenCalledTimes(1));
        expect(mocks.update).toHaveBeenCalledWith({ id: "cal-1", body: { active: false } });
    });

    it("409 CALENDAR_IN_USE shows the refusal toast and keeps the row", async () => {
        mocks.update.mockRejectedValueOnce(
            new ApiClientError(409, "in use", { success: false, code: "CALENDAR_IN_USE", message: "in use" }),
        );
        renderList();
        deactivate();
        await waitFor(() =>
            expect(store.get(errorAtom).message).toBe("Kalender masih dipakai. Lepas lokasi atau pilih kalender default lain dulu."),
        );
        expect(screen.getByText("Kalender Kantor")).toBeTruthy();
    });

    it("an inactive row offers Aktifkan, not Nonaktifkan", () => {
        Object.assign(mocks.query, { items: [{ ...ROW, active: false }] });
        renderList();
        fireEvent.pointerDown(screen.getByRole("button", { name: "Aksi" }), { button: 0, ctrlKey: false });
        expect(screen.getByRole("menuitem", { name: "Aktifkan" })).toBeTruthy();
        expect(screen.queryByRole("menuitem", { name: "Nonaktifkan" })).toBeNull();
    });
});

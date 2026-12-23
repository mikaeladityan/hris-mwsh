/** @vitest-environment jsdom */
// T30, AC1 (list) and AC30: the work pattern list `/schedule/patterns` (schedule/ui.md → Pola Kerja). The real component,
// columns, and `DataTable`; fakes only for the data hooks, the router link, the filter row, and the page title.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { ResponseSchedulePatternListItemDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
    table: {
        search: "",
        setSearch: vi.fn(),
        queryParams: { page: 1, take: 25 } as Record<string, unknown>,
        page: 1,
        take: 25,
        setPage: vi.fn(),
        setSort: vi.fn(),
    },
    query: { items: [] as unknown[], total: 0, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() },
    setActive: { mutate: vi.fn(), isPending: false, variables: undefined as { id: string } | undefined },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, params, children }: { to: string; params?: { id?: string }; children: ReactNode }) =>
        createElement("a", { href: params?.id ? to.replace("$id", params.id) : to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/schedule/schedule.queries", () => ({ SCHEDULE_LIST_TAKE: 25 }));
vi.mock("@/features/schedule/use.schedule", () => ({
    useSchedulePatternTableState: () => mocks.table,
    useSchedulePatternQuery: () => mocks.query,
}));
vi.mock("@/features/schedule/use.schedule-form", () => ({ useActionSchedulePattern: () => ({ setActive: mocks.setActive }) }));
vi.mock("@/features/schedule/components/pattern-list-filters", () => ({ PatternListFilters: () => null }));

import { PatternList } from "@/features/schedule/components/pattern-list";

const ROW: ResponseSchedulePatternListItemDTO = {
    id: "pat-1",
    name: "Pola Kerja",
    pattern_type: "FIXED",
    company: { id: "co-1", name: "PT Maju" },
    active: true,
    current_version_start: "2027-01-04",
    created_at: "2026-12-23T03:00:00Z",
} as ResponseSchedulePatternListItemDTO;

function renderList(permissions: string[] = [PERMISSIONS.schedule.read, PERMISSIONS.schedule.manage]) {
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
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    return render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <PatternList />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

beforeEach(() => {
    Object.assign(mocks.table, { search: "", page: 1, take: 25, queryParams: { page: 1, take: 25 } });
    Object.assign(mocks.query, { items: [ROW], total: 1, isLoading: false, isFetching: false, isError: false });
    Object.assign(mocks.setActive, { isPending: false, variables: undefined });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("AC1: the pattern list rows", () => {
    it("has one h1 and shows the name, the type FIXED as Tetap, the company, the version start, and the status", () => {
        renderList();
        expect(screen.getAllByRole("heading", { level: 1 }).map((h) => h.textContent)).toEqual(["Pola Kerja"]);
        const row = screen.getByRole("row", { name: /PT Maju/ });
        expect(within(row).getByText("Pola Kerja")).toBeTruthy();
        expect(within(row).getByText("Tetap")).toBeTruthy();
        expect(within(row).getByText("PT Maju")).toBeTruthy();
        expect(within(row).getByText("Aktif")).toBeTruthy();
        expect(within(row).getByText("04/01/2027")).toBeTruthy();
    });

    it("shows a dash when no version is current", () => {
        mocks.query.items = [{ ...ROW, current_version_start: null }];
        renderList();
        expect(within(screen.getByRole("row", { name: /PT Maju/ })).getByText("—")).toBeTruthy();
    });

    it("puts the name first and links it to the detail", () => {
        renderList();
        const headers = screen.getAllByRole("columnheader").map((h) => h.textContent?.trim());
        expect(headers[0]).toMatch(/Nama/);
        expect(screen.getByRole("link", { name: "Pola Kerja" }).getAttribute("href")).toBe("/schedule/patterns/pat-1");
    });
});

describe("AC1: the actions follow schedule:manage", () => {
    it("shows Tambah Pola and the row action to a manager", () => {
        renderList();
        expect(screen.getByRole("link", { name: /Tambah Pola/ }).getAttribute("href")).toBe("/schedule/patterns/new");
        expect(screen.getByRole("button", { name: "Nonaktifkan" })).toBeTruthy();
    });

    it("shows Duplikat on a Tetap row to a manager and hides it from a reader", () => {
        renderList();
        expect(screen.getByRole("link", { name: "Duplikat" })).toBeTruthy();
        cleanup();
        renderList([PERMISSIONS.schedule.read]);
        expect(screen.queryByRole("link", { name: "Duplikat" })).toBeNull();
    });

    it("hides every action from a user with schedule:read only", () => {
        renderList([PERMISSIONS.schedule.read]);
        expect(screen.queryByRole("link", { name: /Tambah Pola/ })).toBeNull();
        expect(screen.queryByRole("button", { name: /Nonaktifkan|Aktifkan/ })).toBeNull();
    });

    it("turns an inactive pattern on with Aktifkan", () => {
        mocks.query.items = [{ ...ROW, active: false }];
        renderList();
        fireEvent.click(screen.getByRole("button", { name: "Aktifkan" }));
        expect(mocks.setActive.mutate).toHaveBeenCalledWith({ id: "pat-1", active: true });
    });

    it("turns an active pattern off with Nonaktifkan", () => {
        renderList();
        fireEvent.click(screen.getByRole("button", { name: "Nonaktifkan" }));
        expect(mocks.setActive.mutate).toHaveBeenCalledWith({ id: "pat-1", active: false });
    });
});

describe("states of the pattern list (FU04)", () => {
    it("shows skeleton cells while loading, and no data row or empty text", () => {
        Object.assign(mocks.query, { items: [], isLoading: true });
        const { container } = renderList();
        // TableSkeleton renders a table of skeleton cells.
        expect(container.querySelectorAll('[data-slot="skeleton"]').length).toBeGreaterThan(0);
        expect(screen.queryByText("Belum ada pola kerja.")).toBeNull();
    });

    it("shows the empty text with a create action for a manager", () => {
        Object.assign(mocks.query, { items: [], total: 0 });
        renderList();
        expect(screen.getByText("Belum ada pola kerja.")).toBeTruthy();
        expect(screen.getAllByRole("link", { name: /Tambah Pola/ })).toHaveLength(2);
    });

    it("shows the filter empty text when a filter is set", () => {
        Object.assign(mocks.query, { items: [], total: 0 });
        mocks.table.queryParams = { page: 1, take: 25, pattern_type: "SHIFT" };
        renderList();
        expect(screen.getByText("Tidak ada pola kerja yang cocok. Ubah pencarian atau filter.")).toBeTruthy();
    });

    it("shows a retry on error", () => {
        mocks.query.isError = true;
        renderList();
        fireEvent.click(screen.getByRole("button", { name: /Coba Lagi/ }));
        expect(mocks.query.refetch).toHaveBeenCalledTimes(1);
    });
});

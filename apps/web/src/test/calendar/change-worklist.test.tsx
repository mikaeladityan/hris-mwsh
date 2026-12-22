/** @vitest-environment jsdom */
// T35: the worklist `/calendar/changes` (calendar/ui.md → Worklist; C-AC28, C-AC37). The real component, columns, and
// `DataTable`; fakes only for the data hooks, the router link, and the page title.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { ResponseCalendarChangeListItemDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
    table: { scope: "waiting_me", queryParams: { scope: "waiting_me", page: 1, take: 25 }, page: 1, take: 25, canApprove: true, setScope: vi.fn(), setPage: vi.fn() },
    query: { data: undefined as unknown, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, params, children, ...rest }: { to: string; params?: { id?: string }; children: ReactNode }) =>
        createElement("a", { ...rest, href: params?.id ? to.replace("$id", params.id) : to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/calendar/use.calendar", () => ({
    CHANGE_LIST_TAKE: 25,
    useCalendarChangeTableState: () => mocks.table,
    useCalendarChangeList: () => mocks.query,
}));

import { ChangeWorklist } from "@/features/calendar/components/change-worklist";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const CHANGE = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
const row = (patch: Partial<ResponseCalendarChangeListItemDTO> = {}): ResponseCalendarChangeListItemDTO => ({
    id: CHANGE, calendar: { id: "cal-1", name: "Kalender Kantor" }, maker: { id: "u-2", name: "Budi" }, origin: "MANUAL",
    submitted_at: "2026-12-20T03:00:00.000Z", item_count: 3, current_step: 1, status: "PENDING", ...patch,
});
const answer = (items: ResponseCalendarChangeListItemDTO[]) => ({
    items, counts: { waiting_me: 2, mine: 1, decided: 0 }, total: items.length, page: 1, take: 25,
});

function renderWorklist(permissions: string[] = [PERMISSIONS.calendar.read, PERMISSIONS.calendar.approve]) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me", email: "me@example.test", status: "ACTIVE", role: "hr", permissions,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    return render(
        <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
            <JotaiProvider store={store}>
                <ChangeWorklist />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

beforeEach(() => {
    Object.assign(mocks.table, { scope: "waiting_me", canApprove: true });
    Object.assign(mocks.query, { data: answer([row()]), isLoading: false, isFetching: false, isError: false });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("tabs with counts and no filter row (C-AC28)", () => {
    it("shows the three tabs with their counts and no search or filter control", () => {
        renderWorklist();
        expect(screen.getByRole("tab", { name: "Menunggu Saya (2)" })).toBeTruthy();
        expect(screen.getByRole("tab", { name: "Saya Ajukan (1)" })).toBeTruthy();
        expect(screen.getByRole("tab", { name: "Selesai (0)" })).toBeTruthy();
        expect(screen.queryByRole("searchbox")).toBeNull();
        expect(screen.queryByRole("textbox")).toBeNull();
        // The only select is the page-size control of the shared pagination; any other one is a filter.
        expect(screen.queryAllByRole("combobox").map((box) => box.textContent)).toEqual(["25"]);
    });

    it("hides 'Menunggu Saya' for an account without an approver key", () => {
        Object.assign(mocks.table, { scope: "mine", canApprove: false });
        renderWorklist([PERMISSIONS.calendar.read]);
        expect(screen.queryByRole("tab", { name: /Menunggu Saya/ })).toBeNull();
        expect(screen.getByRole("tab", { name: /Saya Ajukan/ })).toBeTruthy();
    });

    it("a tab click writes the scope to the URL state", () => {
        renderWorklist();
        const tab = screen.getByRole("tab", { name: "Saya Ajukan (1)" });
        fireEvent.mouseDown(tab);
        fireEvent.click(tab);
        expect(mocks.table.setScope).toHaveBeenCalledWith("mine");
    });
});

describe("rows (C-AC37)", () => {
    it("shows the columns of ui.md and opens the request detail", () => {
        renderWorklist();
        expect(screen.getAllByRole("columnheader").map((header) => header.textContent)).toEqual(
            expect.arrayContaining(["Diajukan", "Kalender", "Pengaju", "Ringkasan", "Langkah", "Status"]),
        );
        const line = screen.getByRole("row", { name: /Kalender Kantor/ });
        expect(within(line).getByText("Budi")).toBeTruthy();
        expect(within(line).getByText("3 item")).toBeTruthy();
        expect(within(line).getByText("Menunggu")).toBeTruthy();
        expect(within(line).getByRole("link", { name: "Kalender Kantor" }).getAttribute("href")).toBe(`/calendar/changes/${CHANGE}`);
    });

    it("a SYNC request shows 'Sistem (sinkronisasi)' as its maker (C-AC37)", () => {
        Object.assign(mocks.query, { data: answer([row({ origin: "SYNC", maker: null })]) });
        renderWorklist();
        expect(within(screen.getByRole("row", { name: /Kalender Kantor/ })).getByText("Sistem (sinkronisasi)")).toBeTruthy();
    });

    it.each([
        ["waiting_me", "Tidak ada perubahan yang menunggu Anda."],
        ["mine", "Anda belum mengajukan perubahan."],
        ["decided", "Belum ada perubahan yang selesai."],
    ])("the empty tab %s shows its message", (scope, message) => {
        Object.assign(mocks.table, { scope });
        Object.assign(mocks.query, { data: answer([]) });
        renderWorklist();
        expect(screen.getByText(message)).toBeTruthy();
    });
});

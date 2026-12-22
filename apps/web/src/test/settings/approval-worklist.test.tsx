/** @vitest-environment jsdom */
import { fireEvent, render, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { PERMISSIONS } from "@/shared/permissions";
import { change, userWith } from "./approval-fixtures";

const hooks = vi.hoisted(() => ({
    list: vi.fn(),
    count: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ children, to, params: _params, ...rest }: { children: React.ReactNode; to: string; params?: unknown }) => (
        <a href={to} {...rest}>
            {children}
        </a>
    ),
}));
vi.mock("@/features/settings/approval/use.approval", () => ({
    useApprovalList: (filters: unknown, enabled?: boolean) => hooks.list(filters, enabled),
    useApprovalCount: (filters: unknown, enabled?: boolean) => hooks.count(filters, enabled),
}));

import { ApprovalWorklist } from "@/features/settings/approval/components/approval-worklist";

const page = (items = [change()]) => ({
    data: { pages: [{ items, total: items.length, page: 1, take: 50, query: {} }] },
    isLoading: false, isError: false, isFetching: false, hasNextPage: false, isFetchingNextPage: false,
    fetchNextPage: vi.fn(), refetch: vi.fn(),
});

const CHECKER = [PERMISSIONS.settings.read, PERMISSIONS.settings.approve];
const VIEWER = [PERMISSIONS.settings.read];
const MAKER = [PERMISSIONS.settings.read, PERMISSIONS.settings.manage];

function renderWorklist(permissions: string[], tab: "mine" | "submitted" | "pending" | "decided" | undefined = undefined, onTabChange = vi.fn()) {
    const store = createStore();
    store.set(currentUserAtom, userWith(permissions));
    render(
        <JotaiProvider store={store}>
            <ApprovalWorklist tab={tab} onTabChange={onTabChange} />
        </JotaiProvider>,
    );
    return { onTabChange };
}

beforeEach(() => {
    hooks.list.mockReset();
    hooks.list.mockReturnValue(page());
    hooks.count.mockReset();
    hooks.count.mockImplementation((filters: { assigned_to_me?: boolean; made_by_me?: boolean; status?: string }) => ({
        data: filters.assigned_to_me ? 3 : filters.made_by_me ? 2 : 5,
    }));
});
afterEach(() => vi.clearAllMocks());

describe("approvals worklist: tabs by permission with counts (DS-F02)", () => {
    it("shows Menunggu Saya, Semua Menunggu, and Selesai to a checker, with counts on the first two", () => {
        renderWorklist(CHECKER);

        const tabs = screen.getAllByRole("tab").map((tab) => tab.textContent);
        expect(tabs).toEqual(["Menunggu Saya3", "Semua Menunggu5", "Selesai"]);
    });

    it("shows Diajukan Saya to a maker and hides Menunggu Saya", () => {
        renderWorklist(MAKER);

        const tabs = screen.getAllByRole("tab").map((tab) => tab.textContent);
        expect(tabs).toEqual(["Diajukan Saya2", "Semua Menunggu5", "Selesai"]);
    });

    it("shows only Semua Menunggu and Selesai to a viewer, and has no filter row", () => {
        renderWorklist(VIEWER);

        expect(screen.getAllByRole("tab").map((tab) => tab.textContent)).toEqual(["Semua Menunggu5", "Selesai"]);
        expect(screen.queryByRole("textbox")).toBeNull();
    });

    it("loads the first visible tab when the URL has no tab, with the filters of that tab", () => {
        renderWorklist(CHECKER);

        expect(hooks.list).toHaveBeenCalledWith({ status: "pending", assigned_to_me: true }, true);
    });

    it("falls back to the first visible tab when the URL tab needs a missing permission", () => {
        renderWorklist(VIEWER, "mine");

        expect(hooks.list).toHaveBeenCalledWith({ status: "pending" }, true);
    });

    it("asks the route to change the tab", () => {
        const { onTabChange } = renderWorklist(CHECKER);

        fireEvent.mouseDown(screen.getByRole("tab", { name: /Selesai/ }));

        expect(onTabChange).toHaveBeenCalledWith("decided");
    });
});

describe("approvals worklist: rows and states", () => {
    it("shows the columns of ui.md with the key linked to the detail", () => {
        renderWorklist(CHECKER);

        const headers = screen.getAllByRole("columnheader").map((cell) => cell.textContent);
        expect(headers).toEqual(["Perubahan", "Jenis", "Cakupan", "Berlaku Mulai", "Pengaju", "Langkah", "Batas Waktu"]);
        const row = screen.getAllByRole("row")[1] as HTMLElement;
        expect(within(row).getByRole("link", { name: "test.rate" }).getAttribute("href")).toBe("/system-settings/approvals/$changeId");
        expect(within(row).getByText("Parameter")).toBeTruthy();
        expect(within(row).getByText("Perusahaan · Perusahaan A")).toBeTruthy();
        expect(within(row).getByText("Maker Satu")).toBeTruthy();
        expect(within(row).getByText("1 dari 2")).toBeTruthy();
    });

    it("shows the status column on the Selesai tab", () => {
        hooks.list.mockReturnValue(page([change({ status: "expired" })]));
        renderWorklist(VIEWER, "decided");

        expect(screen.getByText("Kedaluwarsa")).toBeTruthy();
    });

    it("shows the empty state of Menunggu Saya", () => {
        hooks.list.mockReturnValue(page([]));
        renderWorklist(CHECKER);

        expect(screen.getByText("Tidak ada perubahan yang menunggu Anda")).toBeTruthy();
    });

    it("shows the empty state of the other tabs", () => {
        hooks.list.mockReturnValue(page([]));
        renderWorklist(VIEWER);

        expect(screen.getByText("Belum ada perubahan")).toBeTruthy();
    });

    it("shows the error state with Coba Lagi", () => {
        const failed = { ...page(), data: undefined, isError: true };
        hooks.list.mockReturnValue(failed);
        renderWorklist(CHECKER);

        expect(screen.getByText("Persetujuan gagal dimuat.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(failed.refetch).toHaveBeenCalled();
    });

    // The four tabs share one component, so one tab covers loading; a second tab shows the same error state.
    it("shows the table skeleton while the list loads", () => {
        hooks.list.mockReturnValue({ ...page(), data: undefined, isLoading: true });
        renderWorklist(CHECKER);

        expect(document.querySelectorAll('[data-slot="skeleton"]').length).toBeGreaterThan(0);
        expect(screen.queryByText("Tidak ada perubahan yang menunggu Anda")).toBeNull();
    });

    it("shows the error state with Coba Lagi on the Selesai tab, which is not Menunggu Saya", () => {
        const failed = { ...page(), data: undefined, isError: true };
        hooks.list.mockReturnValue(failed);
        renderWorklist(VIEWER, "decided");

        expect(hooks.list).toHaveBeenCalledWith({ status: "decided" }, true);
        expect(screen.getByText("Persetujuan gagal dimuat.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(failed.refetch).toHaveBeenCalled();
    });
});

/** @vitest-environment jsdom */
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { createElement, useState, type ReactNode } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createStore, Provider as JotaiProvider } from "jotai";
import { ActivityLogPage } from "@/features/activity-log/components";

const { useActivityLogsMock, refetchMock } = vi.hoisted(() => ({
    useActivityLogsMock: vi.fn(),
    refetchMock: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useRouter: () => ({ invalidate: vi.fn(() => Promise.resolve()) }),
    Link: ({ children }: { children: ReactNode }) => createElement("a", { href: "/" }, children),
}));

vi.mock("@/features/activity-log/use.activity-log", () => ({
    useActivityLogs: useActivityLogsMock,
    useActivityLogTableState: () => ({
        filters: { search: "alpha" },
        queryParams: { page: 1, take: 20 },
        setFilters: vi.fn(),
        setSearch: vi.fn(),
        setEmail: vi.fn(),
        resetFilters: vi.fn(),
        setPage: vi.fn(),
        setPageSize: vi.fn(),
    }),
    useActionCleanActivityLogs: () => ({ mutate: vi.fn(), isPending: false, jobId: null, resetJob: vi.fn() }),
    useCleanStatus: () => ({ data: undefined }),
}));

function Wrapper({ children }: { children: ReactNode }) {
    const [qc] = useState(() => new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } }));
    const [store] = useState(() => createStore());
    return createElement(QueryClientProvider, { client: qc }, createElement(JotaiProvider, { store }, children));
}

const ERROR_TEXT = "Gagal memuat data log aktivitas. Silakan coba lagi.";

// `TableSkeleton` is a table of skeleton cells; the old placeholder was one `h-64` block.
const tableSkeletonCells = (container: HTMLElement) => container.querySelectorAll("table tbody [data-slot='skeleton']").length;

describe("ActivityLogPage list states (BR2, BR3, D3 row 1)", () => {
    afterEach(() => {
        cleanup();
        vi.clearAllMocks();
    });

    it("shows the error text and Coba Lagi when the list fails; the header and the search field stay", () => {
        useActivityLogsMock.mockReturnValue({ data: undefined, isLoading: false, isError: true, refetch: refetchMock });

        render(createElement(ActivityLogPage), { wrapper: Wrapper });

        expect(screen.getByText(ERROR_TEXT)).toBeTruthy();
        expect(screen.getByRole("heading", { name: "Log Aktivitas" })).toBeTruthy();
        expect((screen.getByPlaceholderText("Cari deskripsi...") as HTMLInputElement).value).toBe("alpha");
        expect(screen.queryByText(/HTTP|500|Request gagal/)).toBeNull();
    });

    it("calls refetch once when the user clicks Coba Lagi", () => {
        useActivityLogsMock.mockReturnValue({ data: undefined, isLoading: false, isError: true, refetch: refetchMock });
        render(createElement(ActivityLogPage), { wrapper: Wrapper });

        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));

        expect(refetchMock).toHaveBeenCalledTimes(1);
    });

    it("shows TableSkeleton, not the old block, while the list loads", () => {
        useActivityLogsMock.mockReturnValue({ data: undefined, isLoading: true, isError: false, refetch: refetchMock });

        const { container } = render(createElement(ActivityLogPage), { wrapper: Wrapper });

        expect(tableSkeletonCells(container)).toBeGreaterThan(0);
        expect(container.querySelector(".h-64")).toBeNull();
        expect(screen.queryByText(ERROR_TEXT)).toBeNull();
    });
});

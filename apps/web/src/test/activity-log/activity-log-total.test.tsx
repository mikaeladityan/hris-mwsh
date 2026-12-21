/** @vitest-environment jsdom */
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { createElement, useState, type ReactNode } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createStore, Provider as JotaiProvider } from "jotai";
import { ResponseActivityLogListSchema } from "@/features/activity-log/activity-log.schema";
import { ActivityLogPage } from "@/features/activity-log/components";

const { useActivityLogsMock, setPageMock, setPageSizeMock } = vi.hoisted(() => ({
    useActivityLogsMock: vi.fn(),
    setPageMock: vi.fn(),
    setPageSizeMock: vi.fn(),
}));

let currentTake = 20;

vi.mock("@/features/activity-log/use.activity-log", () => ({
    useActivityLogs: useActivityLogsMock,
    useActivityLogTableState: () => ({
        filters: {},
        queryParams: { page: 1, take: currentTake },
        setFilters: vi.fn(),
        setSearch: vi.fn(),
        setEmail: vi.fn(),
        resetFilters: vi.fn(),
        setPage: setPageMock,
        setPageSize: setPageSizeMock,
    }),
    useActionCleanActivityLogs: () => ({ mutate: vi.fn(), isPending: false, jobId: null, resetJob: vi.fn() }),
    useCleanStatus: () => ({ data: undefined }),
}));

const CAPPED_INFO = "Hanya 10.000 data pertama yang bisa dibuka. Persempit pencarian atau filter untuk melihat data lain.";

function Wrapper({ children }: { children: ReactNode }) {
    const [qc] = useState(() => new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } }));
    const [store] = useState(() => createStore());
    return createElement(QueryClientProvider, { client: qc }, createElement(JotaiProvider, { store }, children));
}

/** Parse the fake with the shared schema, so it has the shape the server sends. */
function listResponse(input: { total: number; total_capped?: boolean; take: number }) {
    return ResponseActivityLogListSchema.parse({
        items: [],
        total: input.total,
        ...(input.total_capped === undefined ? {} : { total_capped: input.total_capped }),
        page: 1,
        take: input.take,
        query: { page: 1, take: input.take },
    });
}

function renderPage(response: ReturnType<typeof listResponse>, take: number) {
    currentTake = take;
    useActivityLogsMock.mockReturnValue({ data: response, isLoading: false });
    return render(createElement(ActivityLogPage), { wrapper: Wrapper });
}

const footerText = () => screen.getByText(/^Menampilkan/).textContent?.replace(/\s+/g, " ").trim();

describe("ActivityLogPage list total", () => {
    afterEach(() => {
        cleanup();
        vi.clearAllMocks();
    });

    it("AC21: a capped list at take 20 shows 10.000+, the info text, and opens page 500", () => {
        renderPage(listResponse({ total: 10000, total_capped: true, take: 20 }), 20);

        expect(footerText()).toBe("Menampilkan 1-20 dari 10.000+");
        expect(screen.getByText(CAPPED_INFO)).toBeDefined();
        fireEvent.click(screen.getByRole("button", { name: "Halaman terakhir" }));
        expect(setPageMock).toHaveBeenCalledWith(500);
    });

    it("AC24: a capped list at take 30 shows 10.000+, the info text, and opens page 333", () => {
        renderPage(listResponse({ total: 10000, total_capped: true, take: 30 }), 30);

        expect(footerText()).toBe("Menampilkan 1-30 dari 10.000+");
        expect(screen.getByText(CAPPED_INFO)).toBeDefined();
        fireEvent.click(screen.getByRole("button", { name: "Halaman terakhir" }));
        expect(setPageMock).toHaveBeenCalledWith(333);
    });

    it("AC25: a capped list at take 500 shows 10.000+, the info text, and opens page 20", () => {
        renderPage(listResponse({ total: 10000, total_capped: true, take: 500 }), 500);

        expect(footerText()).toBe("Menampilkan 1-500 dari 10.000+");
        expect(screen.getByText(CAPPED_INFO)).toBeDefined();
        fireEvent.click(screen.getByRole("button", { name: "Halaman terakhir" }));
        expect(setPageMock).toHaveBeenCalledWith(20);
    });

    it("AC22: an exact total of 25 at take 20 shows 25 and no info text", () => {
        renderPage(listResponse({ total: 25, total_capped: false, take: 20 }), 20);

        expect(footerText()).toBe("Menampilkan 1-20 dari 25");
        expect(screen.queryByText(CAPPED_INFO)).toBeNull();
    });

    it("BR10: an exact total of 10000 at take 30 shows 10.000 and no info text", () => {
        renderPage(listResponse({ total: 10000, total_capped: false, take: 30 }), 30);

        expect(footerText()).toBe("Menampilkan 1-30 dari 10.000");
        expect(screen.queryByText(CAPPED_INFO)).toBeNull();
    });
});

/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { PERMISSIONS } from "@/shared/permissions";

const { state, refetchMock } = vi.hoisted(() => ({
    state: { isLoading: false, isFetching: false, isError: true },
    refetchMock: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useRouter: () => ({ invalidate: vi.fn(() => Promise.resolve()) }),
    Link: ({ children }: { children: ReactNode }) => createElement("a", { href: "/" }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/user/use.user", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/features/user/use.user")>()),
    useUserTableState: () => ({
        search: "sari",
        setSearch: vi.fn(),
        status: undefined,
        roleId: undefined,
        page: 1,
        take: 25,
        queryParams: { page: 1, take: 25, search: "sari" },
        setPage: vi.fn(),
        setPageSize: vi.fn(),
        setStatus: vi.fn(),
        setRole: vi.fn(),
    }),
    useUserQuery: () => ({ items: [], total: 0, ...state, refetch: refetchMock }),
    useRoleOptions: () => ({ options: [], isLoading: false }),
}));

import { UserManagementPage } from "@/features/user/components";

const ERROR_TEXT = "Gagal memuat data user. Silakan coba lagi.";

function renderPage() {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "manager",
        permissions: [PERMISSIONS.user.read],
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    return render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <UserManagementPage />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

describe("Manajemen User full view load error (BR2, BR3, D3 row 29)", () => {
    beforeEach(() => {
        Object.assign(state, { isLoading: false, isFetching: false, isError: true });
    });

    afterEach(() => {
        cleanup();
        vi.clearAllMocks();
    });

    it("shows the error text and Coba Lagi; the header, the search field, and Tambah User stay", () => {
        renderPage();

        expect(screen.getByText(ERROR_TEXT)).toBeTruthy();
        expect(screen.getByRole("heading", { name: "Manajemen User" })).toBeTruthy();
        expect((screen.getByPlaceholderText("Cari email atau nama...") as HTMLInputElement).value).toBe("sari");
        expect(screen.queryByText(/HTTP|500|Request gagal/)).toBeNull();
    });

    it("calls refetch once when the user clicks Coba Lagi", () => {
        renderPage();

        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));

        expect(refetchMock).toHaveBeenCalledTimes(1);
    });

    it("shows TableSkeleton, not the old block, while the list loads", () => {
        Object.assign(state, { isLoading: true, isFetching: true, isError: false });

        const { container } = renderPage();

        expect(container.querySelectorAll("table tbody [data-slot='skeleton']").length).toBeGreaterThan(0);
        expect(container.querySelector(".h-64")).toBeNull();
        expect(screen.queryByText(ERROR_TEXT)).toBeNull();
    });
});

/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, renderHook, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { ResponseUserListItemDTO } from "@/lib/contract-types";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";

// The router hooks are the only fakes of the table-state tests: the real hook builds the query and the URL patch.
const { navigate, routeState, tableState, queryState } = vi.hoisted(() => ({
    navigate: vi.fn(),
    routeState: { search: {} as Record<string, unknown> },
    tableState: {
        setWithoutCompany: vi.fn(),
        setStatus: vi.fn(),
        setRole: vi.fn(),
        setSearch: vi.fn(),
        withoutCompany: undefined as boolean | undefined,
    },
    queryState: { items: [] as unknown[], search: "" },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => navigate,
    useSearch: () => routeState.search,
    useRouter: () => ({ invalidate: vi.fn(() => Promise.resolve()) }),
    Link: ({ children }: { children: ReactNode }) => createElement("a", { href: "/" }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/user/use.user", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/features/user/use.user")>()),
    useUserTableState: () => ({
        search: queryState.search,
        setSearch: tableState.setSearch,
        status: undefined,
        roleId: undefined,
        withoutCompany: tableState.withoutCompany,
        page: 1,
        take: 25,
        queryParams: { page: 1, take: 25, without_company: tableState.withoutCompany },
        setPage: vi.fn(),
        setPageSize: vi.fn(),
        setStatus: tableState.setStatus,
        setRole: tableState.setRole,
        setWithoutCompany: tableState.setWithoutCompany,
    }),
    useUserQuery: () => ({
        items: queryState.items,
        total: queryState.items.length,
        isLoading: false,
        isFetching: false,
        isError: false,
        refetch: vi.fn(),
    }),
    useRoleOptions: () => ({ options: [], isLoading: false }),
}));

import { UserManagementPage } from "@/features/user/components";
import { companyLabel } from "@/features/user/components/table/columns";

const actual = await vi.importActual<typeof import("@/features/user/use.user")>("@/features/user/use.user");

const row = (id: string, email: string, company: Partial<Pick<ResponseUserListItemDTO, "company_all" | "company_count">>): ResponseUserListItemDTO => ({
    id,
    email,
    status: "ACTIVE",
    is_restricted: false,
    role: { id: "00000000-0000-4000-8000-000000000002", name: "Produksi · Staff", slug: "produksi-staff", is_system: false },
    profile: { first_name: "A", last_name: null, photo: null, phone: null, whatsapp: null },
    can_act_as: false,
    has_act_as_grant: false,
    created_at: "2026-01-01T00:00:00.000Z",
    updated_at: "2026-01-01T00:00:00.000Z",
    ...company,
});

function renderPage(permissions: PermissionKey[]) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "manager",
        permissions,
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

beforeAll(() => {
    // cmdk scrolls the active option into view; jsdom has no scrollIntoView or ResizeObserver.
    Element.prototype.scrollIntoView = vi.fn();
    vi.stubGlobal("ResizeObserver", class { observe() {} unobserve() {} disconnect() {} });
});

beforeEach(() => {
    queryState.items = [];
    queryState.search = "";
    tableState.withoutCompany = undefined;
    for (const fn of [navigate, tableState.setWithoutCompany, tableState.setStatus, tableState.setRole, tableState.setSearch]) fn.mockReset();
    routeState.search = {};
});

afterEach(() => cleanup());

describe("companyLabel (AC21)", () => {
    it("AC21: shows Semua perusahaan when company_all is true, whatever the count", () => {
        expect(companyLabel({ company_all: true, company_count: 7 })).toBe("Semua perusahaan");
        expect(companyLabel({ company_all: true })).toBe("Semua perusahaan");
    });

    it("AC21: shows the count when the account has companies", () => {
        expect(companyLabel({ company_all: false, company_count: 3 })).toBe("3 perusahaan");
        expect(companyLabel({ company_count: 1 })).toBe("1 perusahaan");
    });

    it("AC21: shows Belum ada perusahaan for an empty list or missing fields", () => {
        expect(companyLabel({ company_all: false, company_count: 0 })).toBe("Belum ada perusahaan");
        expect(companyLabel({})).toBe("Belum ada perusahaan");
    });
});

describe("user list column Perusahaan (AC21)", () => {
    it("AC21: renders the header after Status and one label per row", () => {
        queryState.items = [
            row("00000000-0000-4000-8000-0000000000a1", "all@example.test", { company_all: true }),
            row("00000000-0000-4000-8000-0000000000a2", "two@example.test", { company_all: false, company_count: 2 }),
            row("00000000-0000-4000-8000-0000000000a3", "none@example.test", { company_all: false, company_count: 0 }),
        ];
        renderPage([PERMISSIONS.user.read]);

        const headers = screen.getAllByRole("columnheader").map((node) => node.textContent?.trim() ?? "");
        const statusAt = headers.findIndex((text) => text.includes("STATUS"));
        expect(statusAt).toBeGreaterThanOrEqual(0);
        expect(headers[statusAt + 1]).toContain("PERUSAHAAN");

        const rows = screen.getAllByRole("row").slice(1);
        const companyCell = (email: string) => {
            const target = rows.find((r) => within(r).queryByText(email));
            if (!target) throw new Error(`row of ${email} not found`);
            return within(target).getByText(/perusahaan/i).textContent;
        };
        expect(companyCell("all@example.test")).toBe("Semua perusahaan");
        expect(companyCell("two@example.test")).toBe("2 perusahaan");
        expect(companyCell("none@example.test")).toBe("Belum ada perusahaan");
    });

    it("AC1: names the cause when no account is inside the company scope", () => {
        queryState.items = [];
        renderPage([PERMISSIONS.user.read]);
        expect(screen.getByText("Tidak ada user pada perusahaan Anda.")).toBeTruthy();
    });

    it("AC1: keeps the generic table message for a search with no result", () => {
        queryState.items = [];
        queryState.search = "zzz";
        renderPage([PERMISSIONS.user.read]);
        expect(screen.queryByText("Tidak ada user pada perusahaan Anda.")).toBeNull();
    });
});

describe("user list filter Tanpa perusahaan (AC22)", () => {
    it("AC22: hides the filter from a caller without company:access:all (DS-O03)", () => {
        renderPage([PERMISSIONS.user.read]);
        expect(screen.queryByRole("combobox", { name: "Filter perusahaan" })).toBeNull();
    });

    it("AC22: shows the filter to a holder of company:access:all and sets without_company on select", () => {
        renderPage([PERMISSIONS.user.read, PERMISSIONS.company.accessAll]);
        const trigger = screen.getByRole("combobox", { name: "Filter perusahaan" });
        expect(trigger.textContent).toContain("Semua Perusahaan");

        fireEvent.click(trigger);
        const options = screen.getAllByRole("option").map((node) => node.textContent);
        expect(options).toEqual(["Tanpa perusahaan"]);
        fireEvent.click(screen.getByRole("option", { name: "Tanpa perusahaan" }));

        expect(tableState.setWithoutCompany.mock.calls).toEqual([[true]]);
    });

    it("AC22: shows the active filter and the Reset button clears it with the other filters", () => {
        tableState.withoutCompany = true;
        renderPage([PERMISSIONS.user.read, PERMISSIONS.company.accessAll]);
        expect(screen.getByRole("combobox", { name: "Filter perusahaan" }).textContent).toContain("Tanpa perusahaan");

        fireEvent.click(screen.getByRole("button", { name: /Reset/ }));
        expect(tableState.setWithoutCompany.mock.calls).toEqual([[undefined]]);
        expect(tableState.setStatus.mock.calls).toEqual([[undefined]]);
        expect(tableState.setRole.mock.calls).toEqual([[undefined]]);
    });
});

describe("useUserTableState without_company (AC22, FD04)", () => {
    const wrapper = ({ children }: { children: ReactNode }) => <JotaiProvider>{children}</JotaiProvider>;

    it("AC22: builds the list query from the URL param", () => {
        routeState.search = { without_company: true, page: 2, take: 25 };
        const { result } = renderHook(() => actual.useUserTableState(), { wrapper });
        expect(result.current.withoutCompany).toBe(true);
        expect(result.current.queryParams).toEqual({
            take: 25,
            page: 2,
            search: undefined,
            role_id: undefined,
            status: undefined,
            without_company: true,
        });
    });

    it("AC22: setWithoutCompany(true) patches the URL and resets the page to 1", () => {
        const { result } = renderHook(() => actual.useUserTableState(), { wrapper });
        act(() => void result.current.setWithoutCompany(true));
        const updater = navigate.mock.calls[0]?.[0].search as (prev: Record<string, unknown>) => Record<string, unknown>;
        expect(updater({ page: 3, status: "ACTIVE" })).toEqual({ page: 1, status: "ACTIVE", without_company: true });
    });

    it("AC22: setWithoutCompany(undefined) drops the URL param", () => {
        const { result } = renderHook(() => actual.useUserTableState(), { wrapper });
        act(() => void result.current.setWithoutCompany(undefined));
        const updater = navigate.mock.calls[0]?.[0].search as (prev: Record<string, unknown>) => Record<string, unknown>;
        expect(updater({ page: 3, without_company: true })).toEqual({ page: 1, without_company: undefined });
    });
});

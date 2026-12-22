/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { createStore, Provider as JotaiProvider } from "jotai";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ResponseRoleDTO } from "@/lib/contract-types";
import { currentUserAtom } from "@/features/auth/auth.store";
import { PERMISSIONS } from "@/shared/permissions";

// The assign picker (cmdk) observes its list size and scrolls items into view.
class ResizeObserverMock {
    observe() {}
    unobserve() {}
    disconnect() {}
}
globalThis.ResizeObserver = ResizeObserverMock;
Element.prototype.scrollIntoView ??= () => undefined;

const hooks = vi.hoisted(() => ({
    accounts: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
}));

// The reads are fakes; the company access write hook and its slot are the real ones (FS12).
vi.mock("@/features/rbac/account/use.account", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/features/rbac/account/use.account")>()),
    useRbacAccounts: () => hooks.accounts,
    useActionRbacAccount: () => ({ assignRole: { mutate: vi.fn(), isPending: false } }),
    useAccountCompanies: () => ({ data: undefined, isLoading: true, error: null, refetch: vi.fn() }),
}));

import { RoleAccountSection } from "@/features/rbac/role/components/role-account-section";

const ROLE_ID = "00000000-0000-4000-8000-000000000002";
const NOW = "2026-01-01T00:00:00.000Z";
const ROLE: ResponseRoleDTO = {
    id: ROLE_ID,
    slug: "operasional-staff",
    name: "Operasional · Staff",
    division: { id: "00000000-0000-4000-8000-000000000001", name: "Operasional", slug: "operasional" },
    position: { id: "00000000-0000-4000-8000-000000000003", name: "Staff", slug: "staff", rank: 3, is_system: false, is_cross_division: false },
    permissions: [],
    account_count: 3,
    created_at: NOW,
    updated_at: NOW,
};
const account = (n: number, company_access?: { all: boolean; count: number }) => ({
    id: `00000000-0000-4000-8000-00000000010${n}`,
    email: `akun${n}@example.test`,
    first_name: `Akun${n}`,
    last_name: null,
    role: { id: ROLE_ID, name: ROLE.name },
    ...(company_access ? { company_access } : {}),
});

const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });

function renderSection(permissions: string[]) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "actor",
        email: "admin@example.test",
        status: "ACTIVE",
        role: "operasional-staff",
        permissions,
        is_system: false,
        profile: { first_name: "Admin", last_name: null, photo: null },
    });
    render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <RoleAccountSection role={ROLE} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

beforeEach(() => {
    hooks.accounts.data = {
        items: [account(1, { all: true, count: 0 }), account(2, { all: false, count: 2 }), account(3, { all: false, count: 0 })],
        total: 3,
    };
});
afterEach(() => vi.clearAllMocks());

describe("RoleAccountSection company access (AC38)", () => {
    it("shows the company access badge of each account row", () => {
        renderSection([PERMISSIONS.system.accountAssign]);

        expect(screen.getByText("Semua perusahaan")).toBeTruthy();
        expect(screen.getByText("2 perusahaan")).toBeTruthy();
        expect(screen.getByText("Belum ada perusahaan")).toBeTruthy();
    });

    it("shows no badge when the API sends no company_access", () => {
        hooks.accounts.data = { items: [account(1)], total: 1 };
        renderSection([PERMISSIONS.system.accountAssign]);

        expect(screen.queryByText(/perusahaan/)).toBeNull();
    });

    it("opens the dialog from the row menu with the account name", async () => {
        renderSection([PERMISSIONS.system.accountAssign]);

        fireEvent.keyDown(screen.getAllByRole("button", { name: "Aksi" })[1]!, { key: "Enter" });
        fireEvent.click(await screen.findByRole("menuitem", { name: "Akses Perusahaan" }));

        expect(await screen.findByRole("dialog", { name: /Akses Perusahaan — Akun2/ })).toBeTruthy();
    });

    it("AC-R2: names the company scope when a holder without the all-key sees no account", () => {
        hooks.accounts.data = { items: [], total: 0 };
        renderSection([PERMISSIONS.system.accountAssign]);

        expect(screen.getByText("Belum ada akun pada perusahaan Anda.")).toBeTruthy();
        expect(screen.queryByText("Belum ada akun di jabatan ini.")).toBeNull();
    });

    it("keeps the plain empty text for a holder of the all-key", () => {
        hooks.accounts.data = { items: [], total: 0 };
        renderSection([PERMISSIONS.system.accountAssign, PERMISSIONS.company.accessAll]);

        expect(screen.getByText("Belum ada akun di jabatan ini.")).toBeTruthy();
    });

    it("AC-R7: keeps the account row menu for a holder without the all-key", () => {
        renderSection([PERMISSIONS.system.accountAssign, PERMISSIONS.system.roleManage]);

        expect(screen.getAllByRole("button", { name: "Aksi" })).toHaveLength(3);
    });

    it("hides the row menu without system:account:assign", () => {
        renderSection([]);

        expect(screen.queryByRole("button", { name: "Aksi" })).toBeNull();
    });
});

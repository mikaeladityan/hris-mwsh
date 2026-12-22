// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, render, renderHook, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...await importOriginal<typeof import("@tanstack/react-router")>(),
    useNavigate: () => vi.fn(),
    useSearch: () => ({}),
    // The create panel (T24) mounts the unsaved-changes guard, which needs a router blocker.
    useBlocker: () => ({ status: "idle", proceed: vi.fn(), reset: vi.fn() }),
}));
vi.mock("@/features/settings/lookup/lookup.service", () => ({
    companies: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, take: 20, query: {} }),
    locations: vi.fn(),
    referenceItems: vi.fn(),
}));

vi.mock("@/features/user/user.service", () => ({
    list: vi.fn(),
    detail: vi.fn(),
    create: vi.fn(),
    updateProfile: vi.fn(),
    changeRole: vi.fn(),
    changeStatus: vi.fn(),
    resetPassword: vi.fn(),
    hardDelete: vi.fn(),
}));

import * as userService from "@/features/user/user.service";
import * as userHooks from "@/features/user/use.user";
import { useActionUser, useFormUser, useUserQuery } from "@/features/user/use.user";
import { CreateUserDialog } from "@/features/user/components/dialogs/create";
import { ChangeRoleDialog } from "@/features/user/components/dialogs/change-role";
import type { ResponseUserDTO } from "@/features/user/user.schema";

const ROLE_ID = "22222222-2222-4222-8222-222222222222";
const user: ResponseUserDTO = {
    id: "11111111-1111-4111-8111-111111111111",
    email: "staff@example.test",
    status: "ACTIVE",
    is_restricted: false,
    role: { id: ROLE_ID, slug: "produksi-staff", name: "Produksi · Staff", is_system: false },
    profile: { first_name: "Staff", last_name: null, photo: null, phone: null, whatsapp: null },
    created_at: "2026-10-16T00:00:00.000Z",
    updated_at: "2026-10-16T00:00:00.000Z",
};

afterEach(() => { cleanup(); vi.resetAllMocks(); });

it("changeRole PATCHes through the service and refreshes the user list and detail", async () => {
    vi.mocked(userService.changeRole).mockResolvedValue(user);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const invalidate = vi.spyOn(client, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>;

    const { result } = renderHook(() => useActionUser("u1"), { wrapper });
    await act(async () => { await result.current.changeRole.mutateAsync({ role_id: ROLE_ID }); });

    expect(userService.changeRole).toHaveBeenCalledWith("u1", { role_id: ROLE_ID });
    expect(invalidate.mock.calls.map(([filters]) => filters?.queryKey)).toEqual([
        ["user.list"], ["user.detail", "u1"], ["rbac.division"], ["rbac.role"], ["rbac.account"],
    ]);
});

it("create refreshes the user list and the RBAC chart, Role and account views", async () => {
    vi.mocked(userService.create).mockResolvedValue(user);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const invalidate = vi.spyOn(client, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>;

    const { result } = renderHook(() => useFormUser(), { wrapper });
    await act(async () => {
        await result.current.create.mutateAsync({ email: "baru@example.test", password: "Passw0rd!", role_id: ROLE_ID, first_name: "Baru" });
    });

    expect(invalidate.mock.calls.map(([filters]) => filters?.queryKey)).toEqual([
        ["user.list"], ["rbac.division"], ["rbac.role"], ["rbac.account"],
    ]);
});

it("CreateUserDialog excludes system Roles by requesting excludeSystem: true", () => {
    const spy = vi.spyOn(userHooks, "useRoleOptions").mockReturnValue({ options: [], isLoading: false });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>;

    render(<CreateUserDialog open={true} onClose={() => {}} />, { wrapper });
    expect(spy).toHaveBeenCalledWith({ excludeSystem: true });
});

it("ChangeRoleDialog excludes system Roles by requesting excludeSystem: true", () => {
    const spy = vi.spyOn(userHooks, "useRoleOptions").mockReturnValue({ options: [], isLoading: false });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>;

    render(<ChangeRoleDialog user={user} open={true} onClose={() => {}} />, { wrapper });
    expect(spy).toHaveBeenCalledWith({ excludeSystem: true });
});

it("defaults the user table to 25 rows", () => {
    const { result } = renderHook(() => userHooks.useUserTableState());
    expect(result.current.take).toBe(25);
    expect(result.current.queryParams.take).toBe(25);
});

it("useUserQuery refetch runs the list request again after a failure and the rows show (BR3, D3 row 29)", async () => {
    const page = { items: [user], total: 1, page: 1, take: 25, query: {} };
    vi.mocked(userService.list).mockRejectedValueOnce(new Error("boom")).mockResolvedValueOnce(page as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>;

    const { result } = renderHook(() => useUserQuery({ page: 1, take: 25 }), { wrapper });
    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(result.current.items).toEqual([]);

    await act(async () => { await result.current.refetch(); });

    await waitFor(() => expect(result.current.items).toEqual([user]));
    expect(userService.list).toHaveBeenCalledTimes(2);
    expect(result.current.isError).toBe(false);
});

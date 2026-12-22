/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/rbac/account/account.service", () => ({
    list: vi.fn(),
    assignRole: vi.fn(),
    companies: vi.fn(),
    replaceCompanies: vi.fn(),
}));

import { createStore, Provider } from "jotai";
import * as accountService from "@/features/rbac/account/account.service";
import { RBAC_KEYS } from "@/features/rbac/rbac-keys";
import { useAccountCompanies, useFormAccountCompanies } from "@/features/rbac/account/use.account";
import { currentUserAtom } from "@/features/auth/auth.store";
import { PERMISSIONS } from "@/shared/permissions";

function makeWrapper(permissions: string[] = [PERMISSIONS.system.accountAssign]) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "actor", email: "admin@example.test", status: "ACTIVE", role: "produksi-manager",
        permissions, is_system: false, profile: { first_name: "Admin", last_name: null, photo: null },
    });
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    vi.spyOn(qc, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => (
        <Provider store={store}><QueryClientProvider client={qc}>{children}</QueryClientProvider></Provider>
    );
    return { qc, wrapper };
}
afterEach(() => vi.resetAllMocks());

const ACCOUNT = "11111111-1111-4111-8111-111111111111";
const COMPANY = "33333333-3333-4333-8333-333333333333";
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
const saved = { company_ids: [COMPANY], has_all_companies: false, companies: [] };

describe("useAccountCompanies", () => {
    it("does not fetch while disabled or without an id, and loads the access when enabled", async () => {
        const { wrapper } = makeWrapper();
        vi.mocked(accountService.companies).mockResolvedValue(saved);
        renderHook(() => useAccountCompanies(ACCOUNT, false), { wrapper });
        renderHook(() => useAccountCompanies(undefined, true), { wrapper });
        expect(accountService.companies).not.toHaveBeenCalled();
        const { result } = renderHook(() => useAccountCompanies(ACCOUNT, true), { wrapper });
        await waitFor(() => expect(result.current.data?.company_ids).toEqual([COMPANY]));
        expect(vi.mocked(accountService.companies).mock.calls).toEqual([[ACCOUNT]]);
    });

    it("does not fetch without the system:account:assign permission", () => {
        const { wrapper } = makeWrapper([]);
        vi.mocked(accountService.companies).mockResolvedValue(saved);
        renderHook(() => useAccountCompanies(ACCOUNT, true), { wrapper });
        expect(accountService.companies).not.toHaveBeenCalled();
    });
});

describe("useFormAccountCompanies", () => {
    it("sends one UUID key per payload, reuses it after a failure, and renews it after success", async () => {
        vi.mocked(accountService.replaceCompanies)
            .mockRejectedValueOnce(new Error("lost answer"))
            .mockResolvedValue(saved);
        const { qc, wrapper } = makeWrapper();
        const { result } = renderHook(() => useFormAccountCompanies(), { wrapper });
        const vars = { id: ACCOUNT, company_ids: [COMPANY] };
        await act(async () => { await result.current.replaceCompanies.mutateAsync(vars).catch(() => undefined); });
        await act(async () => { await result.current.replaceCompanies.mutateAsync(vars); });
        await act(async () => { await result.current.replaceCompanies.mutateAsync(vars); });
        const calls = vi.mocked(accountService.replaceCompanies).mock.calls;
        expect(calls.map((c) => c[0])).toEqual([ACCOUNT, ACCOUNT, ACCOUNT]);
        expect(calls[0]?.[1].idempotency_key).toMatch(UUID);
        expect(calls[1]?.[1].idempotency_key).toBe(calls[0]?.[1].idempotency_key);
        expect(calls[2]?.[1].idempotency_key).not.toBe(calls[1]?.[1].idempotency_key);
        expect(calls[0]?.[1].company_ids).toEqual([COMPANY]);
        expect(qc.invalidateQueries).toHaveBeenCalledWith({ queryKey: RBAC_KEYS.account, type: "all" });
    });

    it("sends a new key after resetKey", async () => {
        vi.mocked(accountService.replaceCompanies).mockRejectedValue(new Error("lost answer"));
        const { wrapper } = makeWrapper();
        const { result } = renderHook(() => useFormAccountCompanies(), { wrapper });
        const vars = { id: ACCOUNT, company_ids: [] };
        await act(async () => { await result.current.replaceCompanies.mutateAsync(vars).catch(() => undefined); });
        act(() => result.current.resetKey());
        await act(async () => { await result.current.replaceCompanies.mutateAsync(vars).catch(() => undefined); });
        const calls = vi.mocked(accountService.replaceCompanies).mock.calls;
        expect(calls[1]?.[1].idempotency_key).not.toBe(calls[0]?.[1].idempotency_key);
    });
});

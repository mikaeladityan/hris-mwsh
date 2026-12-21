/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/user/act-as-grant/act-as-grant.service", () => ({
    get: vi.fn(),
    save: vi.fn(),
    revoke: vi.fn(),
}));

import * as grantService from "@/features/user/act-as-grant/act-as-grant.service";
import { ACT_AS_GRANT_KEY } from "@/features/user/act-as-grant/act-as-grant.queries";
import { useActAsGrant, useActionActAsGrant, useFormActAsGrant } from "@/features/user/act-as-grant/use.act-as-grant";
import { notificationAtom } from "@/shared/store";

function makeWrapper() {
    const store = createStore();
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    vi.spyOn(qc, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>{children}</JotaiProvider>
        </QueryClientProvider>
    );
    return { store, qc, wrapper };
}

const ACCOUNT_ID = "7b0b8f0e-6f43-4a53-9d0a-1f2f4a1f0c11";
const DIVISION_ID = "1c1f6d6a-9d62-4d09-8f43-2a8f5f0f3d22";
const GRANT = {
    account_id: ACCOUNT_ID,
    division_ids: [DIVISION_ID],
    divisions: [{ id: DIVISION_ID, name: "Gudang" }],
    granted_by: "admin@example.test",
    created_at: new Date("2026-11-17T09:00:00.000Z"),
};

afterEach(() => vi.clearAllMocks());

describe("act-as grant hooks", () => {
    it("reads the grant of an account", async () => {
        const { wrapper } = makeWrapper();
        vi.mocked(grantService.get).mockResolvedValueOnce(GRANT);

        const { result } = renderHook(() => useActAsGrant(ACCOUNT_ID), { wrapper });

        await waitFor(() => expect(result.current.data?.division_ids).toEqual([DIVISION_ID]));
        expect(grantService.get).toHaveBeenCalledWith(ACCOUNT_ID);
    });

    it("does not read without an account id (skipToken)", () => {
        const { wrapper } = makeWrapper();

        renderHook(() => useActAsGrant(undefined), { wrapper });

        expect(grantService.get).not.toHaveBeenCalled();
    });

    it("save sends the Divisions, invalidates the grant and the user list, and sets the toast", async () => {
        const { wrapper, qc, store } = makeWrapper();
        vi.mocked(grantService.save).mockResolvedValueOnce(GRANT);

        const { result } = renderHook(() => useFormActAsGrant(ACCOUNT_ID), { wrapper });
        result.current.save.mutate({ division_ids: [DIVISION_ID] });

        await waitFor(() => expect(result.current.save.isSuccess).toBe(true));
        expect(grantService.save).toHaveBeenCalledWith(ACCOUNT_ID, { division_ids: [DIVISION_ID] });
        expect(qc.invalidateQueries).toHaveBeenCalledWith({ queryKey: [ACT_AS_GRANT_KEY], type: "all" });
        expect(qc.invalidateQueries).toHaveBeenCalledWith({ queryKey: ["user.list"], type: "all" });
        expect(store.get(notificationAtom)?.message).toBe("Hak act-as disimpan");
    });

    it("revoke invalidates the grant and the user list, and sets the toast", async () => {
        const { wrapper, qc, store } = makeWrapper();
        vi.mocked(grantService.revoke).mockResolvedValueOnce(undefined);

        const { result } = renderHook(() => useActionActAsGrant(ACCOUNT_ID), { wrapper });
        result.current.revoke.mutate();

        await waitFor(() => expect(result.current.revoke.isSuccess).toBe(true));
        expect(grantService.revoke).toHaveBeenCalledWith(ACCOUNT_ID);
        expect(qc.invalidateQueries).toHaveBeenCalledWith({ queryKey: [ACT_AS_GRANT_KEY], type: "all" });
        expect(qc.invalidateQueries).toHaveBeenCalledWith({ queryKey: ["user.list"], type: "all" });
        expect(store.get(notificationAtom)?.message).toBe("Hak act-as dicabut");
    });
});

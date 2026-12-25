/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider, QueryObserver, onlineManager } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";

vi.mock("@/features/rbac/account/account.service", () => ({
    list: vi.fn(),
    assignRole: vi.fn(),
    companies: vi.fn(),
    replaceCompanies: vi.fn(),
}));

import { createStore, Provider } from "jotai";
import * as accountService from "@/features/rbac/account/account.service";
import { RBAC_KEYS } from "@/features/rbac/rbac-keys";
import { useAccountCompanies, useCompanyAccessSlot, useFormAccountCompanies } from "@/features/rbac/account/use.account";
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
    return { qc, store, wrapper };
}
afterEach(() => {
    vi.resetAllMocks();
    onlineManager.setOnline(true);
});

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

// FQ08: the company access save uses the outcome layer (FS12) on the five required paths.
// Resend codes: none. The PUT answers 404 and 403 for the account before its replay check, and 404 and the generic
// 422 for the companies after it, so no code proves that the replay check ran first.
describe("useFormAccountCompanies (FQ08)", () => {
    const LOST = () => new ApiOutcomeUnknownError("network", new Error("offline"));
    const failure = (status: number, code: string, details?: unknown) =>
        new ApiClientError(status, "Gagal", { code, ...(details ? { details } : {}) });
    const payload = { id: ACCOUNT, company_ids: [COMPANY] };
    const replace = () => vi.mocked(accountService.replaceCompanies);
    const keyOf = (call: number) => replace().mock.calls[call]?.[1].idempotency_key;

    function setup(accountId = "actor") {
        const ctx = makeWrapper();
        ctx.store.set(currentUserAtom, { ...ctx.store.get(currentUserAtom)!, id: accountId });
        return { ...ctx, ...renderHook(() => useFormAccountCompanies(useCompanyAccessSlot(), ACCOUNT), { wrapper: ctx.wrapper }) };
    }

    it("unlocks the form after a server rejection", async () => {
        replace().mockRejectedValueOnce(failure(422, "VALIDATION_ERROR", [{ path: "company_ids", message: "Perusahaan tidak aktif" }]));
        const { result } = setup();

        await act(async () => {
            await expect(result.current.submit(payload)).rejects.toBeInstanceOf(ApiClientError);
        });

        expect(result.current.status).toBe("failure");
        expect(result.current.canResend).toBe(false);
    });

    it("sends the same key and payload on Kirim Ulang after a lost answer, and returns the replay", async () => {
        replace().mockRejectedValueOnce(LOST()).mockResolvedValueOnce(saved);
        const { result, store } = setup();

        await act(async () => {
            await expect(result.current.submit(payload)).rejects.toBeInstanceOf(ApiOutcomeUnknownError);
        });
        expect(result.current.status).toBe("uncertain");
        expect(result.current.canResend).toBe(true);
        await act(async () => {
            expect((await result.current.resend()).sent).toBe(true);
        });

        expect(replace()).toHaveBeenCalledTimes(2);
        expect(replace().mock.calls[1]).toEqual(replace().mock.calls[0]);
        expect(keyOf(0)).toMatch(UUID);
        expect(replace().mock.calls[0]?.[1].company_ids).toEqual([COMPANY]);
        expect(result.current.status).toBe("success");
        expect(store.get(notificationAtom).message).toBe("Akses perusahaan disimpan");
    });

    it.each([
        ["429", failure(429, "TOO_MANY_REQUESTS")],
        ["generic 422", failure(422, "VALIDATION_ERROR")],
        ["404", failure(404, "NOT_FOUND")],
    ])("keeps the uncertain state after a resend rejected with %s", async (_label, rejection) => {
        replace().mockRejectedValueOnce(LOST()).mockRejectedValueOnce(rejection);
        const { result } = setup();
        await act(async () => { await result.current.submit(payload).catch(() => undefined); });

        await act(async () => { await result.current.resend().catch(() => undefined); });

        expect(result.current.status).toBe("uncertain");
        await act(async () => {
            expect((await result.current.submit({ id: ACCOUNT, company_ids: [] })).sent).toBe(false);
        });
        expect(replace()).toHaveBeenCalledTimes(2);
    });

    it("sends nothing when the identity changed before the resend", async () => {
        replace().mockRejectedValueOnce(LOST());
        const { result, store } = setup();
        await act(async () => { await result.current.submit(payload).catch(() => undefined); });

        act(() => store.set(currentUserAtom, { ...store.get(currentUserAtom)!, id: "other" }));
        await act(async () => { await result.current.resend().catch(() => undefined); });

        expect(replace()).toHaveBeenCalledTimes(1);
    });

    it("sends nothing when the identity changes after a resend tapped offline, and nothing leaves when the network returns", async () => {
        replace().mockRejectedValueOnce(LOST());
        const { result, store } = setup();
        await act(async () => { await result.current.submit(payload).catch(() => undefined); });

        onlineManager.setOnline(false);
        await act(async () => { await result.current.resend().catch(() => undefined); });
        act(() => store.set(currentUserAtom, { ...store.get(currentUserAtom)!, id: "other" }));
        onlineManager.setOnline(true);
        await act(async () => { await new Promise((resolve) => setTimeout(resolve, 20)); });

        expect(replace()).toHaveBeenCalledTimes(1);
    });

    it("keeps the success and shows the saved-but-stale notice when the refresh stays paused", async () => {
        replace().mockImplementationOnce(async () => {
            onlineManager.setOnline(false);
            return saved;
        });
        const { result, qc, store } = setup();
        const queryKey = [...RBAC_KEYS.account, "actor", "list"];
        const observer = new QueryObserver(qc, { queryKey, queryFn: async () => "old" });
        const unsubscribe = observer.subscribe(() => undefined);
        await waitFor(() => expect(observer.getCurrentResult().data).toBe("old"));

        await act(async () => {
            expect((await result.current.submit(payload)).sent).toBe(true);
        });

        await waitFor(() => expect(result.current.status).toBe("refresh-failed"));
        expect(qc.getQueryState(queryKey)?.fetchStatus).toBe("paused");
        expect(store.get(errorAtom).message).toBeFalsy();
        expect(store.get(notificationAtom).message).toMatch(/Tersimpan, tetapi data terbaru gagal dimuat/);
        unsubscribe();
    });

    it("keeps the success and shows the saved-but-stale notice when the refresh fails", async () => {
        replace().mockResolvedValueOnce(saved);
        const { result, qc, store } = setup();
        let fail = false;
        // A mounted read: its observer makes the query active, so the refresh targets it.
        const observer = new QueryObserver(qc, {
            queryKey: [...RBAC_KEYS.account, "actor", "list"],
            queryFn: async () => {
                if (fail) throw new Error("read failed");
                return "old";
            },
        });
        const unsubscribe = observer.subscribe(() => undefined);
        await waitFor(() => expect(observer.getCurrentResult().data).toBe("old"));
        fail = true;

        await act(async () => {
            expect((await result.current.submit(payload)).sent).toBe(true);
        });

        await waitFor(() => expect(result.current.status).toBe("refresh-failed"));
        expect(store.get(errorAtom).message).toBeFalsy();
        expect(store.get(notificationAtom).message).toMatch(/Tersimpan, tetapi data terbaru gagal dimuat/);
        unsubscribe();
    });

    it("marks the account reads stale after the commit (type all, no fetch of its own)", async () => {
        replace().mockResolvedValueOnce(saved);
        const { result, qc } = setup();

        await act(async () => { await result.current.submit(payload); });

        expect(qc.invalidateQueries).toHaveBeenCalledWith({ queryKey: RBAC_KEYS.account, type: "all", refetchType: "none" });
    });

    it("keeps one key through confirmed rejections, and renews it after a success and after IDEMPOTENCY_KEY_REUSED (FS10)", async () => {
        replace()
            .mockRejectedValueOnce(failure(422, "VALIDATION_ERROR", [{ path: "company_ids", message: "x" }]))
            .mockResolvedValueOnce(saved)
            .mockResolvedValueOnce(saved)
            .mockRejectedValueOnce(failure(409, "IDEMPOTENCY_KEY_REUSED"))
            .mockResolvedValueOnce(saved);
        const { result } = setup();
        const send = async () => {
            await act(async () => {
                await result.current.submit(payload).catch(() => undefined);
                result.current.settle();
            });
        };

        await send(); // rejected: the slot goes, the key stays for the same payload
        await send(); // same payload, same key, success
        await send(); // after success: a new key
        await send(); // 409 IDEMPOTENCY_KEY_REUSED: the key is released
        await send(); // so the next send has a new key

        expect(keyOf(1)).toBe(keyOf(0));
        expect(keyOf(2)).not.toBe(keyOf(1));
        expect(keyOf(4)).not.toBe(keyOf(3));
    });

    it("blocks the save of another account while one attempt waits for its outcome (one slot)", async () => {
        replace().mockRejectedValueOnce(LOST());
        const ctx = makeWrapper();
        const { result } = renderHook(
            () => {
                const slot = useCompanyAccessSlot();
                return { mine: useFormAccountCompanies(slot, ACCOUNT), other: useFormAccountCompanies(slot, "55555555-5555-4555-8555-555555555555") };
            },
            { wrapper: ctx.wrapper },
        );
        await act(async () => { await result.current.mine.submit(payload).catch(() => undefined); });

        expect(result.current.other.lockedByOther).toBe(true);
        await act(async () => {
            expect((await result.current.other.submit({ id: "55555555-5555-4555-8555-555555555555", company_ids: [] })).sent).toBe(false);
        });
        expect(replace()).toHaveBeenCalledTimes(1);
    });
});

/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/privacy-notice/privacy-notice.service", () => ({
    list: vi.fn(), create: vi.fn(), detail: vi.fn(), update: vi.fn(), remove: vi.fn(), submit: vi.fn(),
    approve: vi.fn(), reject: vi.fn(), mine: vi.fn(), acknowledge: vi.fn(),
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { PRIVACY_NOTICE_KEY, privacyNoticeQueries } from "@/features/privacy-notice/privacy-notice.queries";
import * as service from "@/features/privacy-notice/privacy-notice.service";
import {
    useActionPrivacyNotice,
    useActionPrivacyNoticeAcknowledge,
    useFormPrivacyNotice,
    useFormPrivacyNoticeSubmit,
    useMePrivacyNotice,
    usePrivacyNoticeList,
    usePrivacyNoticeSubmitSlot,
    usePrivacyNoticeVersion,
} from "@/features/privacy-notice/use.privacy-notice";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import type { ResponsePrivacyNoticeVersionDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";

const ID = "11111111-1111-4111-8111-111111111111";
const HASH = "b".repeat(64);
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
const saved = { id: ID } as ResponsePrivacyNoticeVersionDTO;

const user = (permissions: string[]): AuthUser => ({
    id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
});

function setup(permissions: string[] = [PERMISSIONS.privacyNotice.read, PERMISSIONS.privacyNotice.manage]) {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const store = createStore();
    store.set(currentUserAtom, user(permissions));
    const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={qc}><JotaiProvider store={store}>{children}</JotaiProvider></QueryClientProvider>
    );
    return { qc, store, wrapper };
}

afterEach(() => vi.clearAllMocks());

describe("reads are gated by privacy-notice:read (L073)", () => {
    it("the list and the version call the service for a holder of the key", async () => {
        const { wrapper } = setup();
        vi.mocked(service.list).mockResolvedValue({ items: [], counts: { waiting_me: 0 }, total: 0, page: 1, take: 20, query: {} } as never);
        vi.mocked(service.detail).mockResolvedValue(saved);
        const list = renderHook(() => usePrivacyNoticeList({ page: 1, take: 20 }), { wrapper });
        const detail = renderHook(() => usePrivacyNoticeVersion(ID), { wrapper });
        await waitFor(() => expect(list.result.current.isSuccess).toBe(true));
        await waitFor(() => expect(detail.result.current.isSuccess).toBe(true));
        expect(vi.mocked(service.list).mock.calls).toEqual([[{ page: 1, take: 20 }]]);
        expect(vi.mocked(service.detail).mock.calls).toEqual([[ID]]);
    });

    it("a user without the key makes no request", () => {
        const { wrapper } = setup([]);
        renderHook(() => usePrivacyNoticeList({ page: 1, take: 20 }), { wrapper });
        renderHook(() => usePrivacyNoticeVersion(ID), { wrapper });
        expect(service.list).not.toHaveBeenCalled();
        expect(service.detail).not.toHaveBeenCalled();
    });

    it("the employee status needs no key (api.md endpoint 9, P-AC12)", async () => {
        const { wrapper } = setup([]);
        vi.mocked(service.mine).mockResolvedValue({ applicable: true, required: true, compliant: false } as never);
        const { result } = renderHook(() => useMePrivacyNotice(), { wrapper });
        await waitFor(() => expect(result.current.isSuccess).toBe(true));
        expect(service.mine).toHaveBeenCalledTimes(1);
    });
});

describe("useFormPrivacyNotice invalidates the root with type all (P-AC1)", () => {
    it("create and update send the body and invalidate", async () => {
        const { qc, wrapper } = setup();
        vi.mocked(service.create).mockResolvedValueOnce(saved);
        vi.mocked(service.update).mockResolvedValueOnce(saved);
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(() => useFormPrivacyNotice(), { wrapper });
        const body = { title: "Kebijakan Privasi", body: "Isi", company_ids: [ID], employee_type_ids: [], category_ids: [ID] };

        await act(async () => { await result.current.create.mutateAsync(body); });
        await act(async () => { await result.current.update.mutateAsync({ id: ID, body: { title: "Baru" } }); });

        expect(vi.mocked(service.create).mock.calls).toEqual([[body]]);
        expect(vi.mocked(service.update).mock.calls).toEqual([[ID, { title: "Baru" }]]);
        expect(spy).toHaveBeenCalledWith({ queryKey: [...PRIVACY_NOTICE_KEY], type: "all" });
    });
});

type Target = { versionId: string };
function useSubmitHarness() {
    const slot = usePrivacyNoticeSubmitSlot<Target>();
    return useFormPrivacyNoticeSubmit(slot, { versionId: ID });
}

describe("useFormPrivacyNoticeSubmit keeps one idempotency_key (P-AC34, DS-M07)", () => {
    it("sends the version with a UUID idempotency_key and marks the root stale", async () => {
        const { qc, wrapper } = setup();
        vi.mocked(service.submit).mockResolvedValueOnce(saved);
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(useSubmitHarness, { wrapper });

        await act(async () => { await result.current.submit({ id: ID }); });

        const calls = vi.mocked(service.submit).mock.calls;
        expect(calls).toHaveLength(1);
        expect(calls[0]).toEqual([ID, { idempotency_key: expect.stringMatching(UUID) }]);
        await waitFor(() => expect(result.current.status).toBe("success"));
        expect(spy).toHaveBeenCalledWith({ queryKey: [...PRIVACY_NOTICE_KEY], type: "all", refetchType: "none" });
    });

    it("P-AC34 Kirim Ulang after a lost answer resends the same key", async () => {
        const { wrapper } = setup();
        vi.mocked(service.submit)
            .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new TypeError("offline")))
            .mockResolvedValueOnce(saved);
        const { result } = renderHook(useSubmitHarness, { wrapper });

        await act(async () => { await result.current.submit({ id: ID }).catch(() => undefined); });
        expect(result.current.status).toBe("uncertain");
        await act(async () => { await result.current.resend(); });

        const [first, second] = vi.mocked(service.submit).mock.calls;
        expect(second?.[1].idempotency_key).toBe(first?.[1].idempotency_key);
        await waitFor(() => expect(result.current.status).toBe("success"));
    });

    it("a confirmed rejection (422 WORKFLOW_STEP_NO_APPROVER) is a failure and gives no resend (P-AC6)", async () => {
        const { wrapper } = setup();
        vi.mocked(service.submit).mockRejectedValueOnce(
            new ApiClientError(422, "Langkah 2 belum punya penyetuju", { success: false, code: "WORKFLOW_STEP_NO_APPROVER", message: "x" }),
        );
        const { result } = renderHook(useSubmitHarness, { wrapper });

        await act(async () => { await result.current.submit({ id: ID }).catch(() => undefined); });

        expect(result.current.status).toBe("failure");
        expect(result.current.canResend).toBe(false);
    });

    it("a new submit after a success uses a new key", async () => {
        const { wrapper } = setup();
        vi.mocked(service.submit).mockResolvedValue(saved);
        const { result } = renderHook(useSubmitHarness, { wrapper });

        await act(async () => { await result.current.submit({ id: ID }); });
        await waitFor(() => expect(result.current.status).toBe("success"));
        await act(async () => { await result.current.submit({ id: ID }); });

        const [first, second] = vi.mocked(service.submit).mock.calls;
        expect(second?.[1].idempotency_key).not.toBe(first?.[1].idempotency_key);
    });
});

describe("useActionPrivacyNotice (P-AC1, P-AC3, P-AC4)", () => {
    it("remove, approve, and reject call the service and invalidate the root", async () => {
        const { qc, wrapper } = setup();
        vi.mocked(service.remove).mockResolvedValueOnce(null);
        vi.mocked(service.approve).mockResolvedValueOnce(saved);
        vi.mocked(service.reject).mockResolvedValueOnce(saved);
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(() => useActionPrivacyNotice(), { wrapper });

        await act(async () => { await result.current.remove.mutateAsync(ID); });
        await act(async () => { await result.current.approve.mutateAsync(ID); });
        await act(async () => { await result.current.reject.mutateAsync({ id: ID, body: { reason: "Perlu revisi" } }); });

        expect(vi.mocked(service.remove).mock.calls).toEqual([[ID]]);
        expect(vi.mocked(service.approve).mock.calls).toEqual([[ID]]);
        expect(vi.mocked(service.reject).mock.calls).toEqual([[ID, { reason: "Perlu revisi" }]]);
        expect(spy).toHaveBeenCalledWith({ queryKey: [...PRIVACY_NOTICE_KEY], type: "all" });
    });

    it("approve: a STEP_NOT_CURRENT answer surfaces as ApiClientError and still invalidates, so the screen reads the new state", async () => {
        const { qc, wrapper } = setup();
        vi.mocked(service.approve).mockRejectedValueOnce(new ApiClientError(409, "Bukan langkah ini", { success: false, code: "STEP_NOT_CURRENT", message: "x" }));
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(() => useActionPrivacyNotice(), { wrapper });

        await act(async () => { await result.current.approve.mutateAsync(ID).catch(() => undefined); });

        await waitFor(() => expect(result.current.approve.error).toBeInstanceOf(ApiClientError));
        await waitFor(() => expect(spy).toHaveBeenCalledWith({ queryKey: [...PRIVACY_NOTICE_KEY], type: "all" }));
    });
});

describe("useActionPrivacyNoticeAcknowledge", () => {
    it("P-AC18 sends only version_id and content_hash, even when the caller passes more", async () => {
        const { wrapper } = setup([]);
        vi.mocked(service.acknowledge).mockResolvedValueOnce({ version_id: ID } as never);
        const { result } = renderHook(() => useActionPrivacyNoticeAcknowledge(), { wrapper });
        const input = { version_id: ID, content_hash: HASH, employee_id: "x" } as { version_id: string; content_hash: string };

        await act(async () => { await result.current.acknowledge.mutateAsync(input); });

        expect(vi.mocked(service.acknowledge).mock.calls).toEqual([[{ version_id: ID, content_hash: HASH }]]);
    });

    it("P-AC35 a success invalidates the root, so the page shows the acknowledged state", async () => {
        const { qc, wrapper } = setup([]);
        vi.mocked(service.acknowledge).mockResolvedValueOnce({ version_id: ID } as never);
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(() => useActionPrivacyNoticeAcknowledge(), { wrapper });

        await act(async () => { await result.current.acknowledge.mutateAsync({ version_id: ID, content_hash: HASH }); });

        expect(spy).toHaveBeenCalledWith({ queryKey: [...PRIVACY_NOTICE_KEY], type: "all" });
    });

    it("P-AC21 VERSION_NOT_CURRENT reloads the employee status and sets no error toast", async () => {
        const { qc, store, wrapper } = setup([]);
        vi.mocked(service.acknowledge).mockRejectedValueOnce(new ApiClientError(409, "Versi sudah berganti", { success: false, code: "VERSION_NOT_CURRENT", message: "x" }));
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(() => useActionPrivacyNoticeAcknowledge(), { wrapper });

        await act(async () => { await result.current.acknowledge.mutateAsync({ version_id: ID, content_hash: HASH }).catch(() => undefined); });

        await waitFor(() => expect(spy).toHaveBeenCalledWith({ queryKey: [...privacyNoticeQueries.mine().queryKey], type: "all" }));
        expect(store.get(errorAtom).message).toBe("");
    });

    it("another error goes to the error toast", async () => {
        const { store, wrapper } = setup([]);
        vi.mocked(service.acknowledge).mockRejectedValueOnce(new ApiClientError(500, "Gagal", { success: false, code: "INTERNAL", message: "Gagal" }));
        const { result } = renderHook(() => useActionPrivacyNoticeAcknowledge(), { wrapper });

        await act(async () => { await result.current.acknowledge.mutateAsync({ version_id: ID, content_hash: HASH }).catch(() => undefined); });

        await waitFor(() => expect(store.get(errorAtom).message).toBe("Gagal"));
    });
});

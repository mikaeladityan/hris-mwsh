/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

vi.mock("@/features/me/notification/push.service", () => ({
    config: vi.fn(),
    register: vi.fn(),
    status: vi.fn(),
    remove: vi.fn(),
}));

import * as pushService from "@/features/me/notification/push.service";
import { PUSH_KEY, pushQueries } from "@/features/me/notification/push.queries";
import { useActionPushRemove, useFormPushRegister, usePushConfig, usePushStatus } from "@/features/me/notification/use.push";

const HASH = "d395ac524dac9139c469d2b782e9933fe7574b117a28ba61bf44291640ce27ce";
const summary = { endpoint_hash: HASH, created_at: "2026-12-22T01:00:00.000Z" };

function makeWrapper() {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    vi.spyOn(qc, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    );
    return { qc, wrapper };
}

afterEach(() => vi.resetAllMocks());

describe("push query factory (ui.md: no list screen, so no list mode)", () => {
    it("nests every key under the me.push root", () => {
        expect(PUSH_KEY).toBe("me.push");
        expect(pushQueries.config().queryKey).toEqual(["me.push", "config"]);
        expect(pushQueries.status(HASH).queryKey).toEqual(["me.push", "status", HASH]);
    });

    it("sets a staleTime on the config and status queries", () => {
        expect(pushQueries.config().staleTime).toBe(300_000);
        expect(pushQueries.status(HASH).staleTime).toBe(30_000);
    });

    it("maps a 404 of the status check to null (off), and rethrows any other error", async () => {
        vi.mocked(pushService.status).mockRejectedValueOnce(new ApiClientError(404, "Not found"));
        const fetchNotFound = pushQueries.status(HASH).queryFn as () => Promise<unknown>;
        expect(await fetchNotFound()).toBeNull();

        vi.mocked(pushService.status).mockRejectedValueOnce(new ApiClientError(500, "boom"));
        await expect(fetchNotFound()).rejects.toMatchObject({ status: 500 });
        expect(pushService.status).toHaveBeenCalledWith(HASH);
    });
});

describe("READ hooks", () => {
    it("usePushConfig returns the config answer", async () => {
        vi.mocked(pushService.config).mockResolvedValueOnce({ enabled: true, public_key: "BKey" });
        const { wrapper } = makeWrapper();
        const { result } = renderHook(() => usePushConfig(), { wrapper });
        await waitFor(() => expect(result.current.data).toEqual({ enabled: true, public_key: "BKey" }));
    });

    it("usePushStatus does not call the service while the hash is unknown (skipToken)", async () => {
        const { wrapper } = makeWrapper();
        const { result } = renderHook(() => usePushStatus(null), { wrapper });
        expect(result.current.fetchStatus).toBe("idle");
        expect(pushService.status).not.toHaveBeenCalled();
    });

    it("usePushStatus reads the row for a known hash", async () => {
        vi.mocked(pushService.status).mockResolvedValueOnce(summary);
        const { wrapper } = makeWrapper();
        const { result } = renderHook(() => usePushStatus(HASH), { wrapper });
        await waitFor(() => expect(result.current.data).toEqual(summary));
        expect(pushService.status).toHaveBeenCalledWith(HASH);
    });
});

describe("WRITE and ACTION hooks", () => {
    const body = {
        endpoint: "https://fcm.googleapis.com/fcm/send/abc123",
        keys: { p256dh: "p".repeat(87), auth: "a".repeat(22) },
        application_server_key: "BKey",
    };

    it("useFormPushRegister sends the body and invalidates the me.push root with type all (AC53)", async () => {
        vi.mocked(pushService.register).mockResolvedValueOnce(summary);
        const { qc, wrapper } = makeWrapper();
        const { result } = renderHook(() => useFormPushRegister(), { wrapper });
        await act(async () => {
            await result.current.mutateAsync(body);
        });
        expect(pushService.register).toHaveBeenCalledWith(body);
        expect(qc.invalidateQueries).toHaveBeenCalledWith({ queryKey: ["me.push"], type: "all" });
    });

    it("useFormPushRegister exposes the ApiClientError of a refused register and does not invalidate", async () => {
        vi.mocked(pushService.register).mockRejectedValueOnce(new ApiClientError(422, "Device limit"));
        const { qc, wrapper } = makeWrapper();
        const { result } = renderHook(() => useFormPushRegister(), { wrapper });
        await act(async () => {
            await result.current.mutateAsync(body).catch(() => undefined);
        });
        await waitFor(() => expect(result.current.error).toBeInstanceOf(ApiClientError));
        expect(result.current.error?.status).toBe(422);
        expect(qc.invalidateQueries).not.toHaveBeenCalled();
    });

    it("useActionPushRemove deletes by hash and invalidates the me.push root with type all (AC68)", async () => {
        vi.mocked(pushService.remove).mockResolvedValueOnce({ endpoint_hash: HASH });
        const { qc, wrapper } = makeWrapper();
        const { result } = renderHook(() => useActionPushRemove(), { wrapper });
        await act(async () => {
            await result.current.mutateAsync(HASH);
        });
        expect(pushService.remove).toHaveBeenCalledWith(HASH);
        expect(qc.invalidateQueries).toHaveBeenCalledWith({ queryKey: ["me.push"], type: "all" });
    });
});

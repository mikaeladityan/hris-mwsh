import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

vi.mock("@/features/me/notification/push.functions", () => ({
    pushConfigFn: vi.fn(),
    pushRegisterFn: vi.fn(),
    pushStatusFn: vi.fn(),
    pushRemoveFn: vi.fn(),
}));

import * as fns from "@/features/me/notification/push.functions";
import * as pushService from "@/features/me/notification/push.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
const HASH = "d395ac524dac9139c469d2b782e9933fe7574b117a28ba61bf44291640ce27ce";
afterEach(() => vi.resetAllMocks());

describe("push service transport (api.md → Web Push routes)", () => {
    it("calls the four server functions with the exact arguments", async () => {
        const body = {
            endpoint: "https://fcm.googleapis.com/fcm/send/abc123",
            keys: { p256dh: "p".repeat(87), auth: "a".repeat(22) },
            application_server_key: "BKey",
        };
        vi.mocked(fns.pushConfigFn).mockResolvedValueOnce(ok({ enabled: true, public_key: "BKey" }));
        vi.mocked(fns.pushRegisterFn).mockResolvedValueOnce(ok({ endpoint_hash: HASH, created_at: "2026-12-22T01:00:00Z" }));
        vi.mocked(fns.pushStatusFn).mockResolvedValueOnce(ok({ endpoint_hash: HASH, created_at: "2026-12-22T01:00:00Z" }));
        vi.mocked(fns.pushRemoveFn).mockResolvedValueOnce(ok({ endpoint_hash: HASH }));

        expect(await pushService.config()).toEqual({ enabled: true, public_key: "BKey" });
        expect(await pushService.register(body)).toEqual({ endpoint_hash: HASH, created_at: "2026-12-22T01:00:00Z" });
        expect(await pushService.status(HASH)).toEqual({ endpoint_hash: HASH, created_at: "2026-12-22T01:00:00Z" });
        expect(await pushService.remove(HASH)).toEqual({ endpoint_hash: HASH });

        expect(vi.mocked(fns.pushConfigFn).mock.calls).toEqual([[{ data: {} }]]);
        expect(vi.mocked(fns.pushRegisterFn).mock.calls).toEqual([[{ data: { body } }]]);
        expect(vi.mocked(fns.pushStatusFn).mock.calls).toEqual([[{ data: { params: { endpoint_hash: HASH } } }]]);
        expect(vi.mocked(fns.pushRemoveFn).mock.calls).toEqual([[{ data: { params: { endpoint_hash: HASH } } }]]);
    });

    it("throws ApiClientError with the status for a failed answer (404 of the status check)", async () => {
        vi.mocked(fns.pushStatusFn).mockResolvedValueOnce({ ok: false, status: 404, message: "Not found" } as never);
        const error = await pushService.status(HASH).catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ApiClientError);
        expect((error as ApiClientError).status).toBe(404);
    });

    it("throws ApiClientError 422 for a refused register", async () => {
        vi.mocked(fns.pushRegisterFn).mockResolvedValueOnce({
            ok: false,
            status: 422,
            message: "Device limit",
            body: { code: "PUSH_DEVICE_LIMIT" },
        } as never);
        const error = await pushService
            .register({ endpoint: "https://x.example/p", keys: { p256dh: "p".repeat(87), auth: "a".repeat(22) }, application_server_key: "K" })
            .catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ApiClientError);
        expect((error as ApiClientError).status).toBe(422);
    });
});

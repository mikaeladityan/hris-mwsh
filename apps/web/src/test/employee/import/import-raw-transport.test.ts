// T25: the raw-response transport of the CSV downloads (template, credentials). `call()` stays the JSON path.
import { describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { ApiPathError, BFF_CLIENT_IP_HEADER, BFF_SECRET_HEADER, createApiClient } from "@/lib/api.server";
import type { SessionData } from "@/lib/session.server";
import { callRawAsSession, type SessionCallContext } from "@/lib/session-call.server";

const API_URL = "http://127.0.0.1:8080";
const BATCH_ID = "3f9a12bc-0d4e-4b7a-9c1e-5a6b7c8d9e0f";
const CSV = "employee_number,full_name\n0001,Mika\n";

const csvResponse = (status = 200) =>
    new Response(CSV, {
        status,
        headers: { "Content-Type": "text/csv; charset=utf-8", "Content-Disposition": 'attachment; filename="t.csv"', "Cache-Control": "no-store", "Set-Cookie": "x=1" },
    });

const setup = (respond: () => Response = csvResponse) => {
    const fetchSpy = vi.fn(async (_input: string, _init?: RequestInit) => respond());
    const client = createApiClient({ apiUrl: API_URL, bffSecret: "s3cret", fetch: fetchSpy });
    return { client, fetchSpy };
};

describe("createApiClient.callRaw: what it sends", () => {
    it("sends Bearer, the secret, and the client IP, and fills the path params", async () => {
        const { client, fetchSpy } = setup();
        await client.callRaw("/api/app/employee/import/batches/{id}/credentials", "get", {
            accessToken: "tok-1",
            clientIp: "203.0.113.9",
            params: { id: BATCH_ID },
        });
        const [url, init] = fetchSpy.mock.calls[0];
        expect(url).toBe(`${API_URL}/api/app/employee/import/batches/${BATCH_ID}/credentials`);
        expect(init?.method).toBe("GET");
        const headers = new Headers(init?.headers);
        expect(headers.get("Authorization")).toBe("Bearer tok-1");
        expect(headers.get(BFF_SECRET_HEADER)).toBe("s3cret");
        expect(headers.get(BFF_CLIENT_IP_HEADER)).toBe("203.0.113.9");
    });

    it("returns the response with its body unread", async () => {
        const { client } = setup();
        const response = await client.callRaw("/api/app/employee/import/template", "get", { accessToken: "t", clientIp: "1.1.1.1" });
        expect(response.bodyUsed).toBe(false);
        expect(await response.text()).toBe(CSV);
    });

    it("refuses a path that is not in the allowlist before any network call", async () => {
        const { client, fetchSpy } = setup();
        await expect(
            client.callRaw("/api/app/not-a-path" as never, "get" as never, { accessToken: "t", clientIp: "1.1.1.1" } as never),
        ).rejects.toBeInstanceOf(ApiPathError);
        expect(fetchSpy).not.toHaveBeenCalled();
    });

    it("refuses a method that the path does not define", async () => {
        const { client, fetchSpy } = setup();
        await expect(
            client.callRaw("/api/app/employee/import/template", "delete" as never, { accessToken: "t", clientIp: "1.1.1.1" } as never),
        ).rejects.toBeInstanceOf(ApiPathError);
        expect(fetchSpy).not.toHaveBeenCalled();
    });

    it("throws ApiClientError with the status and the JSON body for a non-2xx answer", async () => {
        const { client } = setup(() => new Response(JSON.stringify({ message: "Berkas tidak ditemukan", code: "NOT_FOUND" }), { status: 404 }));
        const error = await client
            .callRaw("/api/app/employee/import/batches/{id}/credentials", "get", { accessToken: "t", clientIp: "1.1.1.1", params: { id: BATCH_ID } })
            .catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ApiClientError);
        expect(error).toMatchObject({ status: 404, message: "Berkas tidak ditemukan" });
    });

    it("keeps the JSON path of call() unchanged", async () => {
        const { client } = setup(() => new Response(JSON.stringify({ status: "success", data: { ok: 1 } }), { status: 200 }));
        expect(await client.call("/api/app/employee/import/config", "get", { accessToken: "t", clientIp: "1.1.1.1" })).toEqual({ ok: 1 });
    });
});

const session: SessionData = {
    accountId: "22222222-2222-4222-8222-222222222222",
    accessToken: "own-token",
    refreshToken: "refresh-token",
    accessExpiresAt: Date.now() + 600_000,
    refreshExpiresAt: Date.now() + 3_600_000,
};
const context: SessionCallContext = { sessionId: "a".repeat(64), session, clientIp: "203.0.113.7" };

const rawDeps = (callRaw: ReturnType<typeof vi.fn>) => {
    const destroy = vi.fn(async () => undefined);
    const clear = vi.fn();
    return {
        destroy,
        clear,
        deps: { api: { callRaw } as never, store: { destroy } as never, cookies: { write: vi.fn(), clear }, now: () => Date.now() },
    };
};

describe("callRawAsSession: the session rules of a raw call", () => {
    it("returns the response in ok and sends the effective token", async () => {
        const response = csvResponse();
        const callRaw = vi.fn(async () => response);
        const { deps } = rawDeps(callRaw);
        const result = await callRawAsSession(deps, context, "/api/app/employee/import/template", "get");
        expect(result).toEqual({ ok: true, response });
        expect(callRaw).toHaveBeenCalledWith("/api/app/employee/import/template", "get", { accessToken: "own-token", clientIp: "203.0.113.7" });
    });

    it("turns an API failure into a value that keeps status and body", async () => {
        const callRaw = vi.fn(async () => {
            throw new ApiClientError(404, "Berkas tidak ditemukan", { code: "NOT_FOUND" });
        });
        const { deps, destroy } = rawDeps(callRaw);
        const result = await callRawAsSession(deps, context, "/api/app/employee/import/batches/{id}/credentials", "get", { params: { id: BATCH_ID } });
        expect(result).toEqual({ ok: false, status: 404, message: "Berkas tidak ditemukan", body: { code: "NOT_FOUND" } });
        expect(destroy).not.toHaveBeenCalled();
    });

    it("ends the session on a 401 and clears the cookie", async () => {
        const callRaw = vi.fn(async () => {
            throw new ApiClientError(401, "Sesi berakhir", null);
        });
        const { deps, destroy, clear } = rawDeps(callRaw);
        const result = await callRawAsSession(deps, context, "/api/app/employee/import/template", "get");
        expect(result).toMatchObject({ ok: false, status: 401 });
        expect(destroy).toHaveBeenCalledWith(context.sessionId);
        expect(clear).toHaveBeenCalledTimes(1);
    });

    it("rethrows an error that is not an ApiClientError", async () => {
        const callRaw = vi.fn(async () => {
            throw new Error("network");
        });
        const { deps } = rawDeps(callRaw);
        await expect(callRawAsSession(deps, context, "/api/app/employee/import/template", "get")).rejects.toThrow("network");
    });
});

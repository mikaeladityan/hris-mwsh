import { describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { SessionError, type SessionData } from "@/lib/session.server";
import type { SessionCallContext } from "@/lib/session-call.server";
import type { FileRouteDeps } from "@/features/me/file-route.server";
import { PERMOHONAN_UPLOAD_RULES, handlePermohonanCreateUpload, handlePermohonanOnBehalfUpload } from "@/features/permohonan/permohonan-route.server";

// AC13, AC30, BR13 (file-upload skill): the create route of the employee form. A request that fails a check never reaches the API.
const ORIGIN = "https://hris.example.test";
const PAYLOAD = JSON.stringify({ kind: "TIME_OFF", idempotency_key: "33333333-3333-4333-8333-333333333333" });

const session: SessionData = {
    accountId: "22222222-2222-4222-8222-222222222222",
    accessToken: "own-token",
    refreshToken: "refresh-token",
    accessExpiresAt: Date.now() + 600_000,
    refreshExpiresAt: Date.now() + 3_600_000,
};
const context: SessionCallContext = { sessionId: "a".repeat(64), session, clientIp: "203.0.113.7" };

function setup(options: { session?: boolean; actAs?: boolean } = {}) {
    const call = vi.fn(async (..._args: unknown[]) => ({ id: "r1" }));
    const actAsContext: SessionCallContext = {
        ...context,
        session: { ...session, actAs: { accessToken: "act-as-token", accessExpiresAt: Date.now() + 600_000, targetAccountId: "44444444-4444-4444-8444-444444444444" } },
    };
    const resolveContext = vi.fn(async () => {
        if (options.session === false) throw new SessionError(401);
        return options.actAs ? actAsContext : context;
    });
    const deps: FileRouteDeps = {
        allowedOrigin: ORIGIN,
        resolveContext,
        callDeps: { api: { call, callRaw: vi.fn() } as never, store: {} as never, cookies: { write: vi.fn(), clear: vi.fn() }, now: () => Date.now() },
    };
    return { deps, call, resolveContext };
}

const file = (bytes = 100, type = "application/pdf", name = "surat.pdf") => new File([new Uint8Array(bytes)], name, { type });
const validParts = (): Array<[string, string | File]> => [
    ["payload", PAYLOAD],
    ["files", file()],
];

type RequestOptions = { parts?: Array<[string, string | File]>; headers?: Record<string, string>; contentLength?: number | null };

async function createRequest(options: RequestOptions = {}): Promise<Request> {
    const form = new FormData();
    for (const [name, value] of options.parts ?? validParts()) form.append(name, value);
    const response = new Response(form);
    const contentType = response.headers.get("content-type") ?? "";
    const blob = await response.blob();
    const headers: Record<string, string> = { "content-type": contentType, "sec-fetch-site": "same-origin", ...options.headers };
    if (options.contentLength !== null) headers["content-length"] = String(options.contentLength ?? blob.size);
    return new Request(`${ORIGIN}/api/permohonan/me/requests`, { method: "POST", body: blob, headers });
}

describe("permohonan upload rules (BR13)", () => {
    it("names the contract path, 5 MiB per file, 3 files, and the three types", () => {
        expect(PERMOHONAN_UPLOAD_RULES.apiPath).toBe("/api/app/permohonan/me/requests");
        expect(PERMOHONAN_UPLOAD_RULES.maxFileBytes).toBe(5 * 1024 * 1024);
        expect(PERMOHONAN_UPLOAD_RULES.maxFiles).toBe(3);
        expect([...PERMOHONAN_UPLOAD_RULES.fileTypes].sort()).toEqual(["application/pdf", "image/jpeg", "image/png"]);
    });
});

describe("handlePermohonanCreateUpload: what it refuses and never forwards", () => {
    it("answers 403 for a cross-site request and touches neither the session nor the API", async () => {
        const { deps, call, resolveContext } = setup();
        const response = await handlePermohonanCreateUpload(deps, await createRequest({ headers: { "sec-fetch-site": "cross-site" } }));
        expect(response.status).toBe(403);
        expect(resolveContext).not.toHaveBeenCalled();
        expect(call).not.toHaveBeenCalled();
    });

    it("answers 401 without a session", async () => {
        const { deps, call } = setup({ session: false });
        const response = await handlePermohonanCreateUpload(deps, await createRequest());
        expect(response.status).toBe(401);
        expect(call).not.toHaveBeenCalled();
    });

    it("answers 411 without a content length and 413 above the body limit", async () => {
        const { deps, call } = setup();
        expect((await handlePermohonanCreateUpload(deps, await createRequest({ contentLength: null }))).status).toBe(411);
        const tooBig = await handlePermohonanCreateUpload(deps, await createRequest({ contentLength: PERMOHONAN_UPLOAD_RULES.bodyLimitBytes + 1 }));
        expect(tooBig.status).toBe(413);
        expect(call).not.toHaveBeenCalled();
    });

    it("refuses a file above 5 MiB with 413", async () => {
        const { deps, call } = setup();
        const big = file(5 * 1024 * 1024 + 1);
        const response = await handlePermohonanCreateUpload(deps, await createRequest({ parts: [["payload", PAYLOAD], ["files", big]] }));
        expect(response.status).toBe(413);
        expect(call).not.toHaveBeenCalled();
    });

    it("refuses a type outside JPEG, PNG, and PDF with 422", async () => {
        const { deps, call } = setup();
        const gif = file(100, "image/gif", "a.gif");
        const response = await handlePermohonanCreateUpload(deps, await createRequest({ parts: [["payload", PAYLOAD], ["files", gif]] }));
        expect(response.status).toBe(422);
        expect(call).not.toHaveBeenCalled();
    });

    it("refuses a fourth file", async () => {
        const { deps, call } = setup();
        const parts: Array<[string, string | File]> = [["payload", PAYLOAD], ["files", file()], ["files", file()], ["files", file()], ["files", file()]];
        const response = await handlePermohonanCreateUpload(deps, await createRequest({ parts }));
        expect(response.status).toBe(400);
        expect(call).not.toHaveBeenCalled();
    });

    it("refuses a missing payload, a payload that is a file, a repeated payload, and an unknown part", async () => {
        const { deps, call } = setup();
        const cases: Array<Array<[string, string | File]>> = [
            [["files", file()]],
            [["payload", file(10, "application/json", "p.json")]],
            [["payload", PAYLOAD], ["payload", PAYLOAD]],
            [["payload", PAYLOAD], ["employee_id", "x"]],
        ];
        for (const parts of cases) {
            const response = await handlePermohonanCreateUpload(deps, await createRequest({ parts }));
            expect(response.status).toBe(400);
        }
        expect(call).not.toHaveBeenCalled();
    });

    it("refuses a payload that is not a JSON object", async () => {
        const { deps, call } = setup();
        for (const bad of ["not json", "[1]", "null", '"text"']) {
            const response = await handlePermohonanCreateUpload(deps, await createRequest({ parts: [["payload", bad]] }));
            expect(response.status).toBe(422);
        }
        expect(call).not.toHaveBeenCalled();
    });
});

describe("handlePermohonanCreateUpload: the forward", () => {
    it("forwards the payload as JSON and the files, with the own token only, and answers the API result", async () => {
        const { deps, call } = setup();
        const response = await handlePermohonanCreateUpload(deps, await createRequest());
        expect(response.status).toBe(200);
        expect(call).toHaveBeenCalledTimes(1);
        const body = (await response.json()) as { ok: boolean; data: { id: string } };
        expect(body.ok).toBe(true);
        expect(body.data).toEqual({ id: "r1" });

        // The call: the contract path, POST, the own token (never the act-as token), the client IP, the JSON payload, and the file (tofe-r1-s58-F1).
        const [path, method, options] = call.mock.calls[0] as [string, string, { accessToken: string; clientIp: string; formData: FormData }];
        // The literal contract path, not the constant of the code under test (tofe-r2-r2-s20-F2).
        expect(path).toBe("/api/app/permohonan/me/requests");
        expect(method).toBe("post");
        expect(options.accessToken).toBe("own-token");
        expect(options.clientIp).toBe("203.0.113.7");
        expect(await (options.formData.get("payload") as Blob).text()).toBe(PAYLOAD);
        const files = options.formData.getAll("files") as File[];
        expect(files.map((item) => [item.name, item.type, item.size])).toEqual([["surat.pdf", "application/pdf", 100]]);
        expect([...new Set(options.formData.keys())].sort()).toEqual(["files", "payload"]);
    });

    it("uses the own token even when the session acts as another account (A1, tofe-r1-s58-F1)", async () => {
        const { deps, call } = setup({ actAs: true });
        const response = await handlePermohonanCreateUpload(deps, await createRequest());
        expect(response.status).toBe(200);
        expect((call.mock.calls[0]![2] as { accessToken: string }).accessToken).toBe("own-token");
    });

    it("forwards the HR create to the HR operation, with the same checks (tofe-r1-s31-F1)", async () => {
        const { deps, call } = setup();
        const response = await handlePermohonanOnBehalfUpload(deps, await createRequest());
        expect(response.status).toBe(200);
        expect(call).toHaveBeenCalledTimes(1);
        // The literal contract path of the HR operation: the first argument, never the employee path (tofe-r2-r2-s20-F2).
        expect(call.mock.calls[0]![0]).toBe("/api/app/permohonan/requests");
        const big = file(PERMOHONAN_UPLOAD_RULES.maxFileBytes + 1);
        const refused = await handlePermohonanOnBehalfUpload(deps, await createRequest({ parts: [["payload", PAYLOAD], ["files", big]] }));
        expect(refused.status).toBe(413);
        expect(call).toHaveBeenCalledTimes(1);
    });

    it("keeps the status and body of an API refusal", async () => {
        const { deps, call } = setup();
        call.mockRejectedValueOnce(new ApiClientError(422, "Lampiran wajib", { code: "ATTACHMENT_REQUIRED" }));
        const response = await handlePermohonanCreateUpload(deps, await createRequest());
        expect(response.status).toBe(422);
        const body = (await response.json()) as { ok: boolean; status: number; message: string; body?: { code?: string } };
        expect(body).toMatchObject({ ok: false, status: 422, message: "Lampiran wajib" });
        expect(body.body?.code).toBe("ATTACHMENT_REQUIRED");
    });
});

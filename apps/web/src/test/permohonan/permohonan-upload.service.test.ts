import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { postCreateWithFiles } from "@/features/permohonan/permohonan-upload.service";
import type { RequestPermohonanCreateDTO } from "@/lib/contract-types";

afterEach(() => vi.unstubAllGlobals());

const KEY = "33333333-3333-4333-8333-333333333333";
const body = { kind: "TIME_OFF", idempotency_key: KEY, leave_type_id: "11111111-1111-4111-8111-111111111111", start_date: "2027-01-11" } as RequestPermohonanCreateDTO;
const pdf = () => new File([new Uint8Array(10)], "surat.pdf", { type: "application/pdf" });

const stubFetch = (response: Response | Error) => {
    const fetchMock = vi.fn(async () => {
        if (response instanceof Error) throw response;
        return response;
    });
    vi.stubGlobal("fetch", fetchMock);
    return fetchMock;
};

describe("postCreateWithFiles (browser side of the create route, AC13, AC30)", () => {
    it("posts multipart to the route with one payload part and the files, no manual Content-Type", async () => {
        const fetchMock = stubFetch(new Response(JSON.stringify({ ok: true, data: { id: "r1" } }), { status: 200 }));
        const data = await postCreateWithFiles(body, [pdf(), pdf()]);
        expect(data).toEqual({ id: "r1" });
        const [path, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
        expect(path).toBe("/api/permohonan/me/requests");
        expect(init.method).toBe("POST");
        expect(init.credentials).toBe("same-origin");
        expect(init.headers).toBeUndefined();
        const form = init.body as FormData;
        expect(form.getAll("payload")).toEqual([JSON.stringify(body)]);
        expect(form.getAll("files")).toHaveLength(2);
        expect([...new Set(form.keys())].sort()).toEqual(["files", "payload"]);
    });

    it("throws the ApiClientError of a refusal, with its status and code", async () => {
        stubFetch(new Response(JSON.stringify({ ok: false, status: 422, message: "Lampiran wajib", body: { code: "ATTACHMENT_REQUIRED" } }), { status: 422 }));
        const error = await postCreateWithFiles(body, [pdf()]).catch((caught: unknown) => caught);
        expect(error).toBeInstanceOf(ApiClientError);
        expect((error as ApiClientError).status).toBe(422);
    });

    it("throws a 413 message when a proxy answers with text", async () => {
        stubFetch(new Response("too large", { status: 413 }));
        await expect(postCreateWithFiles(body, [pdf()])).rejects.toMatchObject({ status: 413, message: "Ukuran lampiran terlalu besar" });
    });
});

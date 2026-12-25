import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import { postCreateOnBehalfWithFiles, postCreateWithFiles } from "@/features/permohonan/permohonan-upload.service";
import type { RequestPermohonanCreateDTO, RequestPermohonanCreateOnBehalfDTO } from "@/lib/contract-types";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";

afterEach(() => vi.unstubAllGlobals());

const KEY = "33333333-3333-4333-8333-333333333333";
const body = { kind: "TIME_OFF", idempotency_key: KEY, leave_type_id: "11111111-1111-4111-8111-111111111111", start_date: "2027-01-11" } as RequestPermohonanCreateDTO;
const pdf = () => new File([new Uint8Array(10)], "surat.pdf", { type: "application/pdf" });
const REQUEST_ID = "44444444-4444-4444-8444-444444444444";
const OTHER_REQUEST_ID = "55555555-5555-4555-8555-555555555555";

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
        const fetchMock = stubFetch(new Response(JSON.stringify({ ok: true, data: { id: REQUEST_ID } }), { status: 200 }));
        const data = await postCreateWithFiles(body, [pdf(), pdf()]);
        expect(data).toEqual({ id: REQUEST_ID });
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

    it("treats a success without the stored request as a lost answer, not as a confirmation (tofe-r1-s29-F2)", async () => {
        stubFetch(new Response(JSON.stringify({ ok: true }), { status: 200 }));
        const error = await postCreateWithFiles(body, [pdf()]).catch((caught: unknown) => caught);
        expect(error).toBeInstanceOf(Error);
        expect(error).not.toBeInstanceOf(ApiClientError);
        expect(classifyMutationOutcome(error)).toBe("uncertain");
    });

    it("treats a blank or non-GUID id as a lost answer on both routes, so `Kirim Ulang` keeps its key and files (FS12, tofe-r2-r2-s9-F1)", async () => {
        for (const id of [" ", "r1", "not-a-guid", "44444444-4444-4444-8444-44444444444", 42, null]) {
            for (const send of [() => postCreateWithFiles(body, [pdf()]), () => postCreateOnBehalfWithFiles({ ...body, employee_id: OTHER_REQUEST_ID, on_behalf_reason: "Karyawan sakit dan tidak bisa mengajukan" } as RequestPermohonanCreateOnBehalfDTO, [pdf()])]) {
                // A body can be read once: each send gets its own answer.
                stubFetch(new Response(JSON.stringify({ ok: true, data: { id } }), { status: 200 }));
                const error = await send().catch((caught: unknown) => caught);
                expect(error, String(id)).toBeInstanceOf(Error);
                expect(error, String(id)).not.toBeInstanceOf(ApiClientError);
                expect(classifyMutationOutcome(error), String(id)).toBe("uncertain");
            }
        }
    });

    it("posts the HR create to the HR route (tofe-r1-s29-F1)", async () => {
        const fetchMock = stubFetch(new Response(JSON.stringify({ ok: true, data: { id: OTHER_REQUEST_ID } }), { status: 200 }));
        const hrBody = { ...body, employee_id: "22222222-2222-4222-8222-222222222222", on_behalf_reason: "Karyawan sakit dan tidak bisa mengajukan" } as RequestPermohonanCreateOnBehalfDTO;
        await expect(postCreateOnBehalfWithFiles(hrBody, [pdf()])).resolves.toEqual({ id: OTHER_REQUEST_ID });
        const [path, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
        expect(path).toBe("/api/permohonan/requests");
        expect((init.body as FormData).getAll("payload")).toEqual([JSON.stringify(hrBody)]);
        expect((init.body as FormData).getAll("files")).toHaveLength(1);
    });

    it("throws the ApiClientError of a refusal, with its status and code", async () => {
        stubFetch(new Response(JSON.stringify({ ok: false, status: 422, message: "Lampiran wajib", body: { code: "ATTACHMENT_REQUIRED" } }), { status: 422 }));
        const error = await postCreateWithFiles(body, [pdf()]).catch((caught: unknown) => caught);
        expect(error).toBeInstanceOf(ApiClientError);
        expect((error as ApiClientError).status).toBe(422);
        expect((error as ApiClientError).message).toBe("Lampiran wajib");
        expect(apiErrorCode(error)).toBe("ATTACHMENT_REQUIRED");
    });

    it("throws a 413 message when a proxy answers with text", async () => {
        stubFetch(new Response("too large", { status: 413 }));
        await expect(postCreateWithFiles(body, [pdf()])).rejects.toMatchObject({ status: 413, message: "Ukuran lampiran terlalu besar" });
    });
});

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseEmployeeImportBatchDTO } from "@/lib/contract-types";
import * as fns from "@/features/employee/import/import.functions";
import * as importService from "@/features/employee/import/import.service";

vi.mock("@/features/employee/import/import.functions", () => ({
    importConfigFn: vi.fn(),
    importListFn: vi.fn(),
    importDetailFn: vi.fn(),
    importRowsFn: vi.fn(),
    importSubmitFn: vi.fn(),
    importApproveFn: vi.fn(),
    importRejectFn: vi.fn(),
    importCancelFn: vi.fn(),
}));

const ID = "3f9a12bc-0d4e-4b7a-9c1e-5a6b7c8d9e0f";
const ok = <T>(data: T) => ({ ok: true as const, data });
const fail = (status: number, message: string, body?: { code: string }) => ({ ok: false as const, status, message, ...(body ? { body } : {}) });

beforeEach(() => {
    vi.mocked(fns.importConfigFn).mockReset();
    vi.mocked(fns.importListFn).mockReset();
    vi.mocked(fns.importDetailFn).mockReset();
    vi.mocked(fns.importRowsFn).mockReset();
    vi.mocked(fns.importSubmitFn).mockReset();
    vi.mocked(fns.importApproveFn).mockReset();
    vi.mocked(fns.importRejectFn).mockReset();
    vi.mocked(fns.importCancelFn).mockReset();
});
afterEach(() => vi.unstubAllGlobals());

describe("import.service: the server function calls (FQ07)", () => {
    it("config sends no input", async () => {
        vi.mocked(fns.importConfigFn).mockResolvedValue(ok({ columns: [], template_version: 2, max_file_bytes: 5_242_880, max_rows: 1000 }) as never);
        const data = await importService.config();
        expect(data.max_rows).toBe(1000);
        expect(vi.mocked(fns.importConfigFn).mock.calls).toEqual([[{ data: {} }]]);
    });

    it("listBatches converts the URL filters to the generated query", async () => {
        vi.mocked(fns.importListFn).mockResolvedValue(ok({ items: [], total: 0 }) as never);
        await importService.listBatches({ status: "PUBLISHING", uploader: "me", page: 2, take: 25, sortBy: "created_at", sortOrder: "desc" });
        expect(vi.mocked(fns.importListFn).mock.calls).toEqual([
            [{ data: { query: { status: "PUBLISHING", uploader: "me", page: 2, take: 25, sortBy: "created_at", sortOrder: "desc" } } }],
        ]);
    });

    it("detail and rows pass the id as a path param", async () => {
        vi.mocked(fns.importDetailFn).mockResolvedValue(ok({ id: ID }) as never);
        vi.mocked(fns.importRowsFn).mockResolvedValue(ok({ items: [], total: 0 }) as never);
        await importService.detail(ID);
        await importService.rows(ID, { state: "error", page: 3, take: 25 });
        expect(vi.mocked(fns.importDetailFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
        expect(vi.mocked(fns.importRowsFn).mock.calls).toEqual([[{ data: { params: { id: ID }, query: { state: "error", page: 3, take: 25 } } }]]);
    });

    it("submit, approve, reject, and cancel send the body that the contract asks for", async () => {
        const batch = { id: ID };
        vi.mocked(fns.importSubmitFn).mockResolvedValue(ok(batch) as never);
        vi.mocked(fns.importApproveFn).mockResolvedValue(ok(batch) as never);
        vi.mocked(fns.importRejectFn).mockResolvedValue(ok(batch) as never);
        vi.mocked(fns.importCancelFn).mockResolvedValue(ok(batch) as never);
        await importService.submit(ID, { content_hash: "h1", warnings_acknowledged: true });
        await importService.approve(ID, { content_hash: "h1" });
        await importService.reject(ID, { reason: "Data salah" });
        await importService.cancel(ID);
        expect(vi.mocked(fns.importSubmitFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { content_hash: "h1", warnings_acknowledged: true } } }]]);
        expect(vi.mocked(fns.importApproveFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { content_hash: "h1" } } }]]);
        expect(vi.mocked(fns.importRejectFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { reason: "Data salah" } } }]]);
        expect(vi.mocked(fns.importCancelFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });

    it("AC81 a 403 FORBIDDEN of a submit throws ApiClientError with the status and the code", async () => {
        vi.mocked(fns.importSubmitFn).mockResolvedValue(fail(403, "Bukan pengunggah", { code: "FORBIDDEN" }) as never);
        const error = await importService.submit(ID, { content_hash: "h", warnings_acknowledged: false }).catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ApiClientError);
        expect(error).toMatchObject({ status: 403, body: { code: "FORBIDDEN" } });
    });

    it("a 409 IMPORT_CONTENT_CHANGED of an approve throws ApiClientError", async () => {
        vi.mocked(fns.importApproveFn).mockResolvedValue(fail(409, "Isi berubah", { code: "IMPORT_CONTENT_CHANGED" }) as never);
        const error = await importService.approve(ID, { content_hash: "old" }).catch((e: unknown) => e);
        expect(error).toMatchObject({ status: 409, body: { code: "IMPORT_CONTENT_CHANGED" } });
    });
});

const batchBody: Partial<ResponseEmployeeImportBatchDTO> = { id: ID, status: "STAGED" };
const jsonResponse = (value: unknown, status: number) =>
    new Response(JSON.stringify(value), { status, headers: { "Content-Type": "application/json" } });

describe("import.service.upload: the file route", () => {
    it("posts the file and the Talenta fields as multipart to /api/files/employee-import and returns the batch", async () => {
        const fetchSpy = vi.fn(async (_url: string, _init?: RequestInit) => jsonResponse({ ok: true, data: batchBody }, 201));
        vi.stubGlobal("fetch", fetchSpy);
        const file = new File(["a,b\n"], "karyawan.csv", { type: "text/csv" });
        const data = await importService.upload(file, { company_code: "MWSH", work_arrangement: "WFO" });
        expect(data).toEqual(batchBody);
        const [url, init] = fetchSpy.mock.calls[0];
        expect(url).toBe("/api/files/employee-import");
        expect(init?.method).toBe("POST");
        expect(init?.credentials).toBe("same-origin");
        const form = init?.body as FormData;
        expect(form.get("company_code")).toBe("MWSH");
        expect(form.get("work_arrangement")).toBe("WFO");
        expect((form.get("file") as File).name).toBe("karyawan.csv");
    });

    it("sends no empty Talenta field", async () => {
        const fetchSpy = vi.fn(async (_url: string, _init?: RequestInit) => jsonResponse({ ok: true, data: batchBody }, 201));
        vi.stubGlobal("fetch", fetchSpy);
        await importService.upload(new File(["x"], "a.csv"));
        const form = fetchSpy.mock.calls[0][1]?.body as FormData;
        expect([...form.keys()]).toEqual(["file"]);
    });

    it("AC93 maps 400 IMPORT_PARAMETERS_REQUIRED to ApiClientError with the code", async () => {
        vi.stubGlobal("fetch", vi.fn(async () => jsonResponse({ ok: false, status: 400, message: "Parameter wajib", body: { code: "IMPORT_PARAMETERS_REQUIRED" } }, 400)));
        const error = await importService.upload(new File(["x"], "a.csv")).catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ApiClientError);
        expect(error).toMatchObject({ status: 400, body: { code: "IMPORT_PARAMETERS_REQUIRED" } });
    });

    // BR66 (row changed, BR67): the upload goes through the shared `uploadCsv`, so its texts for an answer without a BFF body.
    it("AC47 maps a 413 answer that is not JSON to the size message of the shared upload helper", async () => {
        vi.stubGlobal("fetch", vi.fn(async () => new Response("too big", { status: 413 })));
        const error = await importService.upload(new File(["x"], "a.csv")).catch((e: unknown) => e);
        expect(error).toMatchObject({ status: 413, message: "Berkas melebihi batas ukuran" });
    });

    it("maps another answer that is not JSON to a status message of the shared upload helper", async () => {
        vi.stubGlobal("fetch", vi.fn(async () => new Response("<html>", { status: 502 })));
        const error = await importService.upload(new File(["x"], "a.csv")).catch((e: unknown) => e);
        expect(error).toMatchObject({ status: 502, message: "Unggah gagal (502)" });
    });

    it("AC141 keeps the file code of a refused file, so the screen can show the fixed text", async () => {
        vi.stubGlobal("fetch", vi.fn(async () => jsonResponse({ ok: false, status: 400, message: "invalid header", body: { code: "IMPORT_HEADER_INVALID" } }, 400)));
        const error = await importService.upload(new File(["x"], "a.csv")).catch((e: unknown) => e);
        expect(error).toMatchObject({ status: 400, message: "invalid header", body: { code: "IMPORT_HEADER_INVALID" } });
    });
});

const csvResponse = () =>
    new Response("a,b\n1,2\n", { status: 200, headers: { "Content-Type": "text/csv", "Content-Disposition": 'attachment; filename="kredensial-batch.csv"' } });

describe("import.service: the CSV downloads", () => {
    it("downloadTemplate reads /api/files/employee-import-template with GET and returns the blob and the file name", async () => {
        const fetchSpy = vi.fn(async (_url: string, _init?: RequestInit) => csvResponse());
        vi.stubGlobal("fetch", fetchSpy);
        const file = await importService.downloadTemplate();
        expect(fetchSpy.mock.calls[0][0]).toBe("/api/files/employee-import-template");
        expect(fetchSpy.mock.calls[0][1]?.method).toBe("GET");
        expect(file.filename).toBe("kredensial-batch.csv");
        expect(await file.blob.text()).toBe("a,b\n1,2\n");
    });

    it("downloadTemplate falls back to a fixed file name without Content-Disposition", async () => {
        vi.stubGlobal("fetch", vi.fn(async () => new Response("x", { headers: { "Content-Type": "text/csv" } })));
        expect((await importService.downloadTemplate()).filename).toBe("template-impor-karyawan.csv");
    });

    it("downloadCredentials POSTs to the credentials route with the batch id in the query", async () => {
        const fetchSpy = vi.fn(async (_url: string, _init?: RequestInit) => csvResponse());
        vi.stubGlobal("fetch", fetchSpy);
        await importService.downloadCredentials(ID);
        expect(fetchSpy.mock.calls[0][0]).toBe(`/api/files/employee-import-credentials?batch=${ID}`);
        expect(fetchSpy.mock.calls[0][1]?.method).toBe("POST");
        expect(fetchSpy.mock.calls[0][1]?.credentials).toBe("same-origin");
    });

    it("AB32 a second download answers 404 and throws ApiClientError with the status", async () => {
        vi.stubGlobal("fetch", vi.fn(async () => jsonResponse({ ok: false, status: 404, message: "Berkas tidak ditemukan" }, 404)));
        const error = await importService.downloadCredentials(ID).catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ApiClientError);
        expect(error).toMatchObject({ status: 404 });
    });
});

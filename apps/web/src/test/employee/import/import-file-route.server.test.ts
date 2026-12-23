import { describe, expect, it, vi } from "vitest";
import { SessionError, type SessionData } from "@/lib/session.server";
import type { SessionCallContext } from "@/lib/session-call.server";
import {
    IMPORT_FILE_LIMIT_BYTES,
    handleImportCredentials,
    handleImportTemplate,
    handleImportUpload,
    type ImportFileRouteDeps,
} from "@/features/employee/import/import-file-route.server";

// BR66, AC147: these tests call the production handlers that the two route files call, so a wrong rule fails them. The
// route files themselves are tested at the end of this file through their `Route` object. The credential route keeps its own
// handler (BR55).

// The real route files take their deps from this module; the wiring tests below replace it with the fake deps of `setup`.
const routeDeps = vi.hoisted(() => ({ current: undefined as unknown }));
vi.mock("@/features/employee/import/import-file-route-deps.server", () => ({ importFileRouteDeps: () => routeDeps.current }));

const ORIGIN = "https://hris.example.test";
const MIB = 1024 * 1024;
const BATCH_ID = "3f9a12bc-0d4e-4b7a-9c1e-5a6b7c8d9e0f";
const CSV = "employee_number,full_name\n0001,Mika\n";

const session: SessionData = {
    accountId: "22222222-2222-4222-8222-222222222222",
    accessToken: "own-token",
    refreshToken: "refresh-token",
    accessExpiresAt: Date.now() + 600_000,
    refreshExpiresAt: Date.now() + 3_600_000,
};
const context: SessionCallContext = { sessionId: "a".repeat(64), session, clientIp: "203.0.113.7" };

function setup(options: { session?: boolean } = {}) {
    const call = vi.fn();
    const callRaw = vi.fn();
    const resolveContext = vi.fn(async () => {
        if (options.session === false) throw new SessionError(401);
        return context;
    });
    const store = { destroy: vi.fn(async () => undefined) };
    const base = { store: store as never, cookies: { write: vi.fn(), clear: vi.fn() }, now: () => Date.now() };
    const deps: ImportFileRouteDeps = {
        allowedOrigin: ORIGIN,
        resolveContext,
        callDeps: { ...base, api: { call, callRaw } as never },
        rawCallDeps: { ...base, api: { callRaw } as never },
    };
    return { deps, call, callRaw, resolveContext };
}

type UploadOptions = {
    files?: File[];
    fields?: Record<string, string>;
    /** Text fields in order, to send the same name twice. */
    pairs?: [string, string][];
    headers?: Record<string, string>;
    contentLength?: number | null;
};

/** A multipart POST with a real body, a boundary, and a content length, as a browser sends it. */
async function uploadRequest(options: UploadOptions = {}): Promise<Request> {
    const form = new FormData();
    for (const file of options.files ?? [new File([CSV], "karyawan.csv", { type: "text/csv" })]) form.append("file", file);
    for (const [key, value] of Object.entries(options.fields ?? {})) form.append(key, value);
    for (const [key, value] of options.pairs ?? []) form.append(key, value);
    const response = new Response(form);
    const contentType = response.headers.get("content-type") ?? "";
    const blob = await response.blob();
    const headers: Record<string, string> = { "content-type": contentType, "sec-fetch-site": "same-origin", ...options.headers };
    if (options.contentLength !== null) headers["content-length"] = String(options.contentLength ?? blob.size);
    return new Request(`${ORIGIN}/api/files/employee-import`, { method: "POST", body: blob, headers });
}

const bodyOf = async (response: Response) => (await response.json()) as Record<string, unknown>;

describe("handleImportUpload: what it refuses (BR24, BR45)", () => {
    it("answers 401 without a session and calls no API", async () => {
        const { deps, call } = setup({ session: false });
        const response = await handleImportUpload(deps, await uploadRequest());
        expect(response.status).toBe(401);
        expect(call).not.toHaveBeenCalled();
    });

    it("answers 403 for a cross-site request and checks neither the session nor the API", async () => {
        const { deps, call, resolveContext } = setup();
        const response = await handleImportUpload(deps, await uploadRequest({ headers: { "sec-fetch-site": "cross-site" } }));
        expect(response.status).toBe(403);
        expect(resolveContext).not.toHaveBeenCalled();
        expect(call).not.toHaveBeenCalled();
    });

    it("answers 411 without a content length", async () => {
        const { deps, call } = setup();
        expect((await handleImportUpload(deps, await uploadRequest({ contentLength: null }))).status).toBe(411);
        expect(call).not.toHaveBeenCalled();
    });

    it("AC47 answers 413 by the declared length, before the body is read (the platform code PAYLOAD_TOO_LARGE)", async () => {
        const { deps, call } = setup();
        const response = await handleImportUpload(deps, await uploadRequest({ contentLength: 6 * MIB + 1 }));
        expect(response.status).toBe(413);
        expect(await bodyOf(response)).toMatchObject({ ok: false, status: 413, body: { code: "PAYLOAD_TOO_LARGE" } });
        expect(call).not.toHaveBeenCalled();
    });

    it("AC47 answers 413 for a file over 5 MiB inside a small envelope", async () => {
        const { deps, call } = setup();
        const big = new File([new Uint8Array(IMPORT_FILE_LIMIT_BYTES + 1)], "besar.csv", { type: "text/csv" });
        const response = await handleImportUpload(deps, await uploadRequest({ files: [big] }));
        expect(response.status).toBe(413);
        expect(call).not.toHaveBeenCalled();
    });

    it("accepts a file of exactly 5 MiB", async () => {
        const { deps, call } = setup();
        call.mockResolvedValue({ ok: true });
        const edge = new File([new Uint8Array(IMPORT_FILE_LIMIT_BYTES)], "pas.csv", { type: "text/csv" });
        const response = await handleImportUpload(deps, await uploadRequest({ files: [edge] }));
        expect(response.status).toBe(200);
    });

    it("AC147 answers 400 for no file and for two files, and calls no API", async () => {
        const { deps, call } = setup();
        expect((await handleImportUpload(deps, await uploadRequest({ files: [] }))).status).toBe(400);
        const two = [new File([CSV], "a.csv"), new File([CSV], "b.csv")];
        expect((await handleImportUpload(deps, await uploadRequest({ files: two }))).status).toBe(400);
        expect(call).not.toHaveBeenCalled();
    });

    it("AC147 AB41 answers 400 for an extra field `role` and calls no API", async () => {
        const { deps, call } = setup();
        const response = await handleImportUpload(deps, await uploadRequest({ fields: { company_code: "MDL", role: "admin" } }));
        expect(response.status).toBe(400);
        expect(await bodyOf(response)).toMatchObject({ ok: false, status: 400 });
        expect(call).not.toHaveBeenCalled();
    });

    it("AC147 AB41 answers 400 for a repeated company_code and calls no API", async () => {
        const { deps, call } = setup();
        const response = await handleImportUpload(deps, await uploadRequest({ pairs: [["company_code", "MDL"], ["company_code", "FLB"]] }));
        expect(response.status).toBe(400);
        expect(await bodyOf(response)).toMatchObject({ ok: false, status: 400 });
        expect(call).not.toHaveBeenCalled();
    });

    it("answers 400 for a Talenta parameter over the field limit of the platform (2,048 bytes)", async () => {
        const { deps, call } = setup();
        const response = await handleImportUpload(deps, await uploadRequest({ fields: { company_code: "X".repeat(2049) } }));
        expect(response.status).toBe(400);
        expect(call).not.toHaveBeenCalled();
    });

    it("answers 400 UNSUPPORTED_FILE_TYPE for a file that is not CSV", async () => {
        const { deps, call } = setup();
        const response = await handleImportUpload(deps, await uploadRequest({ files: [new File(["x"], "data.xlsx", { type: "application/vnd.ms-excel" })] }));
        expect(response.status).toBe(400);
        expect(await bodyOf(response)).toMatchObject({ body: { code: "UNSUPPORTED_FILE_TYPE" } });
        expect(call).not.toHaveBeenCalled();
    });
});

describe("handleImportUpload: what it forwards", () => {
    it("AC147 forwards the file and the two Talenta fields and answers 200 with the BffResult when the API answers 201", async () => {
        const { deps, call } = setup();
        const batch = { id: BATCH_ID, status: "STAGED" };
        call.mockResolvedValue(batch);
        const response = await handleImportUpload(deps, await uploadRequest({ fields: { company_code: "MWSH", work_arrangement: "WFO" } }));
        expect(response.status).toBe(200);
        expect(response.headers.get("Cache-Control")).toBe("private, no-store");
        expect(await bodyOf(response)).toEqual({ ok: true, data: batch });

        expect(call).toHaveBeenCalledTimes(1);
        const [path, method, options] = call.mock.calls[0] as [string, string, { formData: FormData }];
        expect([path, method]).toEqual(["/api/app/employee/import/batches", "post"]);
        expect([...options.formData.keys()].sort()).toEqual(["company_code", "file", "work_arrangement"]);
        expect(options.formData.get("company_code")).toBe("MWSH");
        expect(options.formData.get("work_arrangement")).toBe("WFO");
    });

    it("forwards only the file when the browser sends no Talenta field (an HRIS file)", async () => {
        const { deps, call } = setup();
        call.mockResolvedValue({ id: BATCH_ID });
        await handleImportUpload(deps, await uploadRequest());
        const options = call.mock.calls[0][2] as { formData: FormData };
        expect([...options.formData.keys()]).toEqual(["file"]);
    });

    it("AC93 keeps the status and the code of an API refusal", async () => {
        const { deps, call } = setup();
        const { ApiClientError } = await import("@/lib/api-error");
        call.mockRejectedValue(new ApiClientError(400, "Parameter Talenta wajib diisi", { code: "IMPORT_PARAMETERS_REQUIRED" }));
        const response = await handleImportUpload(deps, await uploadRequest());
        expect(response.status).toBe(400);
        expect(await bodyOf(response)).toMatchObject({ ok: false, status: 400, body: { code: "IMPORT_PARAMETERS_REQUIRED" } });
    });
});

const csvAnswer = () =>
    new Response(CSV, {
        status: 200,
        headers: { "Content-Type": "text/csv; charset=utf-8", "Content-Disposition": 'attachment; filename="x.csv"', "Cache-Control": "max-age=60", "Set-Cookie": "a=1", "X-Other": "1" },
    });

const getRequest = (path: string, headers: Record<string, string> = {}) =>
    new Request(`${ORIGIN}${path}`, { method: "GET", headers: { "sec-fetch-site": "same-origin", ...headers } });
const postRequest = (path: string, headers: Record<string, string> = {}) =>
    new Request(`${ORIGIN}${path}`, { method: "POST", headers: { "sec-fetch-site": "same-origin", ...headers } });

// BR66, AC142 (row changed, BR67): the template route is `handleCsvDownload`. The answer is always `private, no-store`;
// the old route passed the Cache-Control of the API.
describe("handleImportTemplate", () => {
    it("AC142 passes the bytes of the API (BOM included) and only Content-Type and Content-Disposition", async () => {
        const { deps, callRaw } = setup();
        const bom = new Uint8Array([0xef, 0xbb, 0xbf]);
        const bytes = new Uint8Array([...bom, ...new TextEncoder().encode("company_code,full_name\r\n")]);
        callRaw.mockResolvedValue(
            new Response(bytes, {
                status: 200,
                headers: { "Content-Type": "text/csv; charset=utf-8", "Content-Disposition": 'attachment; filename="x.csv"', "Cache-Control": "max-age=60", "Set-Cookie": "a=1", "X-Other": "1" },
            }),
        );
        const response = await handleImportTemplate(deps, getRequest("/api/files/employee-import-template"));
        expect(response.status).toBe(200);
        expect(response.headers.get("Content-Type")).toBe("text/csv; charset=utf-8");
        expect(response.headers.get("Content-Disposition")).toBe('attachment; filename="x.csv"');
        expect(response.headers.get("Cache-Control")).toBe("private, no-store");
        expect(response.headers.get("Set-Cookie")).toBeNull();
        expect(response.headers.get("X-Other")).toBeNull();
        expect(new Uint8Array(await response.arrayBuffer())).toEqual(bytes);
        expect(callRaw.mock.calls[0].slice(0, 2)).toEqual(["/api/app/employee/import/template", "get"]);
    });

    it("AC52 answers 401 without a session and calls no API", async () => {
        const { deps, callRaw } = setup({ session: false });
        expect((await handleImportTemplate(deps, getRequest("/api/files/employee-import-template"))).status).toBe(401);
        expect(callRaw).not.toHaveBeenCalled();
    });

    it("keeps the status of an API refusal as a JSON value", async () => {
        const { deps, callRaw } = setup();
        const { ApiClientError } = await import("@/lib/api-error");
        callRaw.mockRejectedValue(new ApiClientError(403, "Akses ditolak", { code: "FORBIDDEN" }));
        const response = await handleImportTemplate(deps, getRequest("/api/files/employee-import-template"));
        expect(response.status).toBe(403);
        expect(await bodyOf(response)).toMatchObject({ ok: false, status: 403 });
    });
});

describe("handleImportCredentials (BR55, AB32)", () => {
    const url = `/api/files/employee-import-credentials?batch=${BATCH_ID}`;

    it("streams the file with no-store whatever the API says, and keeps no copy", async () => {
        const { deps, callRaw } = setup();
        callRaw.mockResolvedValue(csvAnswer());
        const response = await handleImportCredentials(deps, postRequest(url));
        expect(response.status).toBe(200);
        expect(response.headers.get("Cache-Control")).toBe("no-store");
        expect(response.headers.get("Content-Disposition")).toBe('attachment; filename="x.csv"');
        expect(await response.text()).toBe(CSV);
        expect(callRaw.mock.calls[0].slice(0, 2)).toEqual(["/api/app/employee/import/batches/{id}/credentials", "get"]);
        expect(callRaw.mock.calls[0][2]).toMatchObject({ params: { id: BATCH_ID } });
    });

    it("refuses a GET and a cross-site POST: the first success deletes the stored file", async () => {
        const { deps, callRaw } = setup();
        expect((await handleImportCredentials(deps, getRequest(url))).status).toBe(405);
        expect((await handleImportCredentials(deps, postRequest(url, { "sec-fetch-site": "cross-site" }))).status).toBe(403);
        expect(callRaw).not.toHaveBeenCalled();
    });

    it("answers 400 for a missing or malformed batch id and calls no API", async () => {
        const { deps, callRaw } = setup();
        expect((await handleImportCredentials(deps, postRequest("/api/files/employee-import-credentials"))).status).toBe(400);
        expect((await handleImportCredentials(deps, postRequest("/api/files/employee-import-credentials?batch=../x"))).status).toBe(400);
        expect(callRaw).not.toHaveBeenCalled();
    });

    it("AB32 passes a 404 (second download) to the browser as a JSON value", async () => {
        const { deps, callRaw } = setup();
        const { ApiClientError } = await import("@/lib/api-error");
        callRaw.mockRejectedValue(new ApiClientError(404, "Berkas tidak ditemukan", { code: "NOT_FOUND" }));
        const response = await handleImportCredentials(deps, postRequest(url));
        expect(response.status).toBe(404);
        expect(await bodyOf(response)).toMatchObject({ ok: false, status: 404, message: "Berkas tidak ditemukan" });
    });

    it("answers 401 without a session and calls no API", async () => {
        const { deps, callRaw } = setup({ session: false });
        expect((await handleImportCredentials(deps, postRequest(url))).status).toBe(401);
        expect(callRaw).not.toHaveBeenCalled();
    });
});

// AC147, BR66: the two route files, called through their `Route` object with fake deps. A route that calls a wrong handler or
// a wrong rule fails here.
type RouteHandlers = { server: { handlers: Record<string, (context: { request: Request }) => Promise<Response>> } };
const handlersOf = (route: unknown) => (route as { options: RouteHandlers }).options.server.handlers;

describe("the route files of the employee import (AC147)", () => {
    it("POST /api/files/employee-import refuses an undeclared field and forwards a valid upload to the batches path", async () => {
        const { deps, call } = setup();
        routeDeps.current = deps;
        call.mockResolvedValue({ id: BATCH_ID });
        const { Route } = await import("@/app/api/files/employee-import");
        const post = handlersOf(Route).POST;
        expect((await post({ request: await uploadRequest({ fields: { role: "ADMIN" } }) })).status).toBe(400);
        expect(call).not.toHaveBeenCalled();
        expect((await post({ request: await uploadRequest({ fields: { company_code: "MWSH" } }) })).status).toBe(200);
        expect(call.mock.calls[0].slice(0, 2)).toEqual(["/api/app/employee/import/batches", "post"]);
    });

    it("GET /api/files/employee-import-template reads the template path of the API", async () => {
        const { deps, callRaw } = setup();
        routeDeps.current = deps;
        callRaw.mockResolvedValue(csvAnswer());
        const { Route } = await import("@/app/api/files/employee-import-template");
        const response = await handlersOf(Route).GET({ request: getRequest("/api/files/employee-import-template") });
        expect(response.status).toBe(200);
        expect(callRaw.mock.calls[0].slice(0, 2)).toEqual(["/api/app/employee/import/template", "get"]);
    });
});

import { describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { SessionError, type SessionData } from "@/lib/session.server";
import type { SessionCallContext } from "@/lib/session-call.server";
import type { FileRouteDeps } from "@/features/me/file-route.server";
import {
  handleCsvDownload,
  handleCsvUpload,
  MAX_CSV_FIELD_BYTES,
  type CsvDownloadRule,
  type CsvUploadRule,
} from "@/lib/import-file-route.server";

const ORIGIN = "https://hris.example.test";
const KIB = 1024;

const session: SessionData = {
  accountId: "22222222-2222-4222-8222-222222222222",
  accessToken: "own-token",
  refreshToken: "refresh-token",
  accessExpiresAt: Date.now() + 600_000,
  refreshExpiresAt: Date.now() + 3_600_000,
};
const context: SessionCallContext = { sessionId: "a".repeat(64), session, clientIp: "203.0.113.7" };

// A real contract path stands in for a module import route: the module routes come with the module plans.
const uploadRule: CsvUploadRule = {
  apiPath: "/api/app/me/photo",
  bodyLimitBytes: 64 * KIB,
  maxFileBytes: 32 * KIB,
  fields: ["reason"],
};
const downloadRule: CsvDownloadRule = { apiPath: "/api/app/me/photo" };

function setup(options: { session?: boolean } = {}) {
  const call = vi.fn();
  const callRaw = vi.fn();
  const resolveContext = vi.fn(async () => {
    if (options.session === false) throw new SessionError(401);
    return context;
  });
  const deps: FileRouteDeps = {
    allowedOrigin: ORIGIN,
    resolveContext,
    callDeps: {
      api: { call, callRaw } as never,
      store: {} as never,
      cookies: { write: vi.fn(), clear: vi.fn() },
      now: () => Date.now(),
    },
  };
  return { deps, call, callRaw, resolveContext };
}

type Part = [name: string, value: string | File];
type RequestOptions = { parts?: Part[]; headers?: Record<string, string>; contentLength?: number | null };

const csv = (name = "data.csv", type = "text/csv", content = "A,B\r\n1,2\r\n") => new File([content], name, { type });

/** A multipart POST with a real body, a boundary, and a content length, as a browser sends it. */
async function uploadRequest(options: RequestOptions = {}): Promise<Request> {
  const form = new FormData();
  for (const [name, value] of options.parts ?? [["file", csv()]]) form.append(name, value);
  const response = new Response(form);
  const contentType = response.headers.get("content-type") ?? "";
  const blob = await response.blob();
  const headers: Record<string, string> = { "content-type": contentType, "sec-fetch-site": "same-origin", ...options.headers };
  if (options.contentLength !== null) headers["content-length"] = String(options.contentLength ?? blob.size);
  return new Request(`${ORIGIN}/api/files/x-import`, { method: "POST", body: blob, headers });
}

const bodyOf = async (response: Response) => (await response.json()) as Record<string, unknown>;

describe("handleCsvUpload: what it refuses (FS08, FQ07, FF05)", () => {
  it("answers 403 for a cross-site request and checks neither the session nor the API", async () => {
    const { deps, call, resolveContext } = setup();
    const request = await uploadRequest({ headers: { "sec-fetch-site": "cross-site" } });
    const response = await handleCsvUpload(deps, request, uploadRule);
    expect(response.status).toBe(403);
    expect(resolveContext).not.toHaveBeenCalled();
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 401 without a session and calls no API", async () => {
    const { deps, call } = setup({ session: false });
    const response = await handleCsvUpload(deps, await uploadRequest(), uploadRule);
    expect(response.status).toBe(401);
    expect(await bodyOf(response)).toMatchObject({ ok: false, status: 401 });
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 411 without a content length", async () => {
    const { deps, call } = setup();
    const response = await handleCsvUpload(deps, await uploadRequest({ contentLength: null }), uploadRule);
    expect(response.status).toBe(411);
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 413 when the declared length is over the body limit, before it reads the body", async () => {
    const { deps, call } = setup();
    const request = await uploadRequest({ contentLength: uploadRule.bodyLimitBytes + 1 });
    const response = await handleCsvUpload(deps, request, uploadRule);
    expect(response.status).toBe(413);
    // s19-F1: the refusal comes from the declared length. A handler that parsed the multipart body first would use it.
    expect(request.bodyUsed).toBe(false);
    expect(await bodyOf(response)).toMatchObject({ ok: false, status: 413, body: { code: "PAYLOAD_TOO_LARGE" } });
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 413 when the file is over the file limit", async () => {
    const { deps, call } = setup();
    const big = csv("data.csv", "text/csv", "x".repeat(uploadRule.maxFileBytes + 1));
    const response = await handleCsvUpload(deps, await uploadRequest({ parts: [["file", big]] }), uploadRule);
    expect(response.status).toBe(413);
    expect(call).not.toHaveBeenCalled();
  });

  it.each([
    ["no file", [] as Part[]],
    ["two files", [["file", csv()], ["file", csv("b.csv")]] as Part[]],
    ["a text value in the file field", [["file", "A,B"]] as Part[]],
  ])("answers 400 for %s", async (_label, parts) => {
    const { deps, call } = setup();
    const response = await handleCsvUpload(deps, await uploadRequest({ parts }), uploadRule);
    expect(response.status).toBe(400);
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 400 for a file that is not a CSV by name or type", async () => {
    const { deps, call } = setup();
    const sheet = csv("data.xlsx", "application/octet-stream");
    const response = await handleCsvUpload(deps, await uploadRequest({ parts: [["file", sheet]] }), uploadRule);
    expect(response.status).toBe(400);
    expect(call).not.toHaveBeenCalled();
  });

  // s15-F1 (T14): the name must end in .csv. A CSV media type alone does not make a spreadsheet name pass.
  it("answers 400 for a .xlsx name that the browser types as text/csv", async () => {
    const { deps, call } = setup();
    const sheet = csv("data.xlsx", "text/csv");
    const response = await handleCsvUpload(deps, await uploadRequest({ parts: [["file", sheet]] }), uploadRule);
    expect(response.status).toBe(400);
    expect(await bodyOf(response)).toMatchObject({ body: { code: "UNSUPPORTED_FILE_TYPE" } });
    expect(call).not.toHaveBeenCalled();
  });

  // s15-F2 (BR25, AC27): a refused text field answers with the same code as the API (IMPORT_FILE_INVALID).
  it.each([
    ["an undeclared field", [["other", "x"], ["file", csv()]] as Part[]],
    ["a repeated field", [["reason", "a"], ["reason", "b"], ["file", csv()]] as Part[]],
    ["a field over 2,048 bytes", [["reason", "é".repeat(1025)], ["file", csv()]] as Part[]],
  ])("answers 400 IMPORT_FILE_INVALID for %s", async (_label, parts) => {
    const { deps, call } = setup();
    const response = await handleCsvUpload(deps, await uploadRequest({ parts }), uploadRule);
    expect(response.status).toBe(400);
    expect(await bodyOf(response)).toMatchObject({ ok: false, status: 400, body: { code: "IMPORT_FILE_INVALID" } });
    expect(call).not.toHaveBeenCalled();
  });

  it("accepts a .csv name that the browser types as application/vnd.ms-excel", async () => {
    const { deps, call } = setup();
    call.mockResolvedValue({ ok: true });
    const excelTyped = csv("data.CSV", "application/vnd.ms-excel");
    const response = await handleCsvUpload(deps, await uploadRequest({ parts: [["file", excelTyped]] }), uploadRule);
    expect(response.status).toBe(200);
  });

  it("answers 400 for a text field that the rule does not declare", async () => {
    const { deps, call } = setup();
    const parts: Part[] = [["file", csv()], ["owner", "someone"]];
    const response = await handleCsvUpload(deps, await uploadRequest({ parts }), uploadRule);
    expect(response.status).toBe(400);
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 400 for a declared field that is a file", async () => {
    const { deps, call } = setup();
    const parts: Part[] = [["file", csv()], ["reason", csv("r.csv")]];
    const response = await handleCsvUpload(deps, await uploadRequest({ parts }), uploadRule);
    expect(response.status).toBe(400);
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 400 for a declared field that is repeated", async () => {
    const { deps, call } = setup();
    const parts: Part[] = [["file", csv()], ["reason", "a"], ["reason", "b"]];
    const response = await handleCsvUpload(deps, await uploadRequest({ parts }), uploadRule);
    expect(response.status).toBe(400);
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 400 for a declared field over 2,048 bytes", async () => {
    const { deps, call } = setup();
    expect(MAX_CSV_FIELD_BYTES).toBe(2048);
    const parts: Part[] = [["file", csv()], ["reason", "x".repeat(MAX_CSV_FIELD_BYTES + 1)]];
    const response = await handleCsvUpload(deps, await uploadRequest({ parts }), uploadRule);
    expect(response.status).toBe(400);
    expect(call).not.toHaveBeenCalled();
  });

  it("counts the bytes of a declared field, not its characters", async () => {
    const { deps, call } = setup();
    const parts: Part[] = [["file", csv()], ["reason", "é".repeat(MAX_CSV_FIELD_BYTES / 2 + 1)]];
    const response = await handleCsvUpload(deps, await uploadRequest({ parts }), uploadRule);
    expect(response.status).toBe(400);
    expect(call).not.toHaveBeenCalled();
  });

  it("refuses every text field when the rule declares none", async () => {
    const { deps, call } = setup();
    const parts: Part[] = [["file", csv()], ["reason", "a"]];
    const response = await handleCsvUpload(deps, await uploadRequest({ parts }), { ...uploadRule, fields: undefined });
    expect(response.status).toBe(400);
    expect(call).not.toHaveBeenCalled();
  });
});

describe("handleCsvUpload: what it forwards", () => {
  it("forwards the file and the declared field, with the session token (AC27)", async () => {
    const { deps, call } = setup();
    call.mockResolvedValue({ import_id: "i1" });
    const parts: Part[] = [["file", csv()], ["reason", "Libur nasional"]];
    const response = await handleCsvUpload(deps, await uploadRequest({ parts }), uploadRule);

    expect(response.status).toBe(200);
    expect(await bodyOf(response)).toEqual({ ok: true, data: { import_id: "i1" } });
    expect(call).toHaveBeenCalledTimes(1);
    const [path, method, options] = call.mock.calls[0] as [string, string, { formData: FormData; accessToken: string; clientIp: string }];
    expect(path).toBe(uploadRule.apiPath);
    expect(method).toBe("post");
    expect(options.accessToken).toBe("own-token");
    expect(options.clientIp).toBe("203.0.113.7");
    expect([...options.formData.keys()].sort()).toEqual(["file", "reason"]);
    expect(options.formData.get("reason")).toBe("Libur nasional");
    expect(await (options.formData.get("file") as File).text()).toBe("A,B\r\n1,2\r\n");
  });

  it("forwards only the file when no declared field is sent", async () => {
    const { deps, call } = setup();
    call.mockResolvedValue({});
    await handleCsvUpload(deps, await uploadRequest(), uploadRule);
    const options = call.mock.calls[0]?.[2] as { formData: FormData };
    expect([...options.formData.keys()]).toEqual(["file"]);
  });

  it("returns the API refusal with its status and body", async () => {
    const { deps, call } = setup();
    call.mockRejectedValue(new ApiClientError(400, "bad header", { code: "IMPORT_HEADER_INVALID" }));
    const response = await handleCsvUpload(deps, await uploadRequest(), uploadRule);
    expect(response.status).toBe(400);
    expect(await bodyOf(response)).toMatchObject({ ok: false, status: 400, body: { code: "IMPORT_HEADER_INVALID" } });
  });
});

describe("path params of a rule (a module route with a {list} segment)", () => {
  it("passes the rule params to the upload call", async () => {
    const { deps, call } = setup();
    call.mockResolvedValue({ import_id: "i1" });
    await handleCsvUpload(deps, await uploadRequest(), { ...uploadRule, params: { list: "locations" } });
    const options = call.mock.calls[0]?.[2] as { params: Record<string, string> };
    expect(options.params).toEqual({ list: "locations" });
  });

  it("passes the rule params to the download call", async () => {
    const { deps, callRaw } = setup();
    callRaw.mockResolvedValue(new Response(new Uint8Array([65])));
    const request = new Request(`${ORIGIN}/api/files/x-import-template`, { method: "GET" });
    await handleCsvDownload(deps, request, { ...downloadRule, params: { list: "locations" } });
    const options = callRaw.mock.calls[0]?.[2] as { params: Record<string, string> };
    expect(options.params).toEqual({ list: "locations" });
  });
});

describe("handleCsvDownload", () => {
  const getRequest = () => new Request(`${ORIGIN}/api/files/x-import-template`, { method: "GET" });

  it("answers 401 without a session and calls no API", async () => {
    const { deps, callRaw } = setup({ session: false });
    const response = await handleCsvDownload(deps, getRequest(), downloadRule);
    expect(response.status).toBe(401);
    expect(callRaw).not.toHaveBeenCalled();
  });

  it("streams the raw body and keeps the API headers", async () => {
    const { deps, callRaw } = setup();
    callRaw.mockResolvedValue(
      new Response("\uFEFFA,B\r\n", {
        headers: { "Content-Type": "text/csv; charset=utf-8", "Content-Disposition": 'attachment; filename="templat.csv"' },
      }),
    );
    const response = await handleCsvDownload(deps, getRequest(), downloadRule);

    expect(response.status).toBe(200);
    expect(response.headers.get("Content-Type")).toBe("text/csv; charset=utf-8");
    expect(response.headers.get("Content-Disposition")).toBe('attachment; filename="templat.csv"');
    expect(response.headers.get("Cache-Control")).toBe("private, no-store");
    // Compare bytes: `text()` would drop the BOM.
    expect(new Uint8Array(await response.arrayBuffer())).toEqual(new TextEncoder().encode("\uFEFFA,B\r\n"));
    const [path, method, options] = callRaw.mock.calls[0] as [string, string, { accessToken: string }];
    expect(path).toBe(downloadRule.apiPath);
    expect(method).toBe("get");
    expect(options.accessToken).toBe("own-token");
  });

  it("falls back to a CSV content type and an attachment disposition when the API sends none", async () => {
    const { deps, callRaw } = setup();
    // A binary body: a string body would add a `text/plain` type of its own.
    callRaw.mockResolvedValue(new Response(new Uint8Array([65])));
    const response = await handleCsvDownload(deps, getRequest(), downloadRule);
    expect(response.headers.get("Content-Type")).toBe("text/csv; charset=utf-8");
    expect(response.headers.get("Content-Disposition")).toBe("attachment");
  });

  it("returns an API refusal as a BffResult with its status", async () => {
    const { deps, callRaw } = setup();
    callRaw.mockRejectedValue(new ApiClientError(403, "Forbidden", { code: "FORBIDDEN" }));
    const response = await handleCsvDownload(deps, getRequest(), downloadRule);
    expect(response.status).toBe(403);
    expect(await bodyOf(response)).toMatchObject({ ok: false, status: 403 });
  });
});

import { describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { SessionError, type SessionData } from "@/lib/session.server";
import type { SessionCallContext } from "@/lib/session-call.server";
import { FILE_RULES, handleFileUpload, type FileRouteDeps } from "@/features/me/file-route.server";

const ORIGIN = "https://hris.example.test";
const MIB = 1024 * 1024;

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
  const resolveContext = vi.fn(async () => {
    if (options.session === false) throw new SessionError(401);
    return context;
  });
  const clear = vi.fn();
  const deps: FileRouteDeps = {
    allowedOrigin: ORIGIN,
    resolveContext,
    callDeps: { api: { call } as never, store: {} as never, cookies: { write: vi.fn(), clear }, now: () => Date.now() },
  };
  return { deps, call, resolveContext, clear };
}

type RequestOptions = {
  files?: File[];
  headers?: Record<string, string>;
  contentLength?: number | null;
};

/** A multipart POST with a real body, a boundary, and a content length, as a browser sends it. */
async function uploadRequest(options: RequestOptions = {}): Promise<Request> {
  const form = new FormData();
  for (const file of options.files ?? [new File(["x"], "a.png", { type: "image/png" })]) form.append("file", file);
  const response = new Response(form);
  const contentType = response.headers.get("content-type") ?? "";
  const blob = await response.blob();
  const headers: Record<string, string> = {
    "content-type": contentType,
    "sec-fetch-site": "same-origin",
    ...options.headers,
  };
  if (options.contentLength !== null) headers["content-length"] = String(options.contentLength ?? blob.size);
  return new Request(`${ORIGIN}/api/files/avatar`, { method: "POST", body: blob, headers });
}

const bodyOf = async (response: Response) => (await response.json()) as Record<string, unknown>;

describe("handleFileUpload: what it refuses (ADR 0033 §10, BR4, BR5)", () => {
  it("answers 401 without a session and calls no API", async () => {
    const { deps, call } = setup({ session: false });
    const response = await handleFileUpload(deps, await uploadRequest(), "avatar");
    expect(response.status).toBe(401);
    expect(response.headers.get("Cache-Control")).toBe("private, no-store");
    expect(await bodyOf(response)).toMatchObject({ ok: false, status: 401 });
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 503 and calls no API when the refresh lock stayed busy (T21 finding 8)", async () => {
    const { deps, call } = setup();
    deps.resolveContext = vi.fn(async () => {
      throw new SessionError(503, "Sesi sedang disegarkan, coba lagi");
    });
    const response = await handleFileUpload(deps, await uploadRequest(), "avatar");
    expect(response.status).toBe(503);
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 403 for a cross-site request and checks neither the session nor the API", async () => {
    const { deps, call, resolveContext } = setup();
    const response = await handleFileUpload(deps, await uploadRequest({ headers: { "sec-fetch-site": "cross-site" } }), "avatar");
    expect(response.status).toBe(403);
    expect(resolveContext).not.toHaveBeenCalled();
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 403 for a request with neither Sec-Fetch-Site nor Origin", async () => {
    const { deps, call } = setup();
    const request = await uploadRequest({ headers: { "sec-fetch-site": "" } });
    request.headers.delete("sec-fetch-site");
    expect((await handleFileUpload(deps, request, "avatar")).status).toBe(403);
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 403 for an Origin that is not this app when Sec-Fetch-Site is missing", async () => {
    const { deps, call } = setup();
    const request = await uploadRequest({ headers: { origin: "https://evil.example.test" } });
    request.headers.delete("sec-fetch-site");
    expect((await handleFileUpload(deps, request, "avatar")).status).toBe(403);
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 413 before it reads the body when the content length is over the body limit", async () => {
    const { deps, call } = setup();
    const request = await uploadRequest({ contentLength: FILE_RULES.avatar.bodyLimitBytes + 1 });
    const response = await handleFileUpload(deps, request, "avatar");
    expect(response.status).toBe(413);
    expect(await bodyOf(response)).toMatchObject({ ok: false, status: 413, body: { code: "PAYLOAD_TOO_LARGE" } });
    expect(request.bodyUsed).toBe(false);
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 411 when the request has no content length", async () => {
    const { deps, call } = setup();
    expect((await handleFileUpload(deps, await uploadRequest({ contentLength: null }), "avatar")).status).toBe(411);
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 413 IMAGE_TOO_LARGE for a file over the image limit", async () => {
    const { deps, call } = setup();
    const big = new File([new Uint8Array(FILE_RULES.signature.maxFileBytes + 1)], "s.png", { type: "image/png" });
    const response = await handleFileUpload(deps, await uploadRequest({ files: [big] }), "signature");
    expect(response.status).toBe(413);
    expect(await bodyOf(response)).toMatchObject({ body: { code: "IMAGE_TOO_LARGE" } });
    expect(call).not.toHaveBeenCalled();
  });

  it("applies each kind its own limits", () => {
    expect(FILE_RULES.avatar).toMatchObject({ bodyLimitBytes: 6 * MIB, maxFileBytes: 5 * MIB, apiPath: "/api/app/me/photo" });
    expect(FILE_RULES.signature).toMatchObject({ bodyLimitBytes: 3 * MIB, maxFileBytes: 2 * MIB, apiPath: "/api/app/me/signature" });
  });

  it("answers 422 for a file type that is not JPEG, PNG, or WebP", async () => {
    const { deps, call } = setup();
    const file = new File(["<svg/>"], "a.svg", { type: "image/svg+xml" });
    const response = await handleFileUpload(deps, await uploadRequest({ files: [file] }), "avatar");
    expect(response.status).toBe(422);
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 400 for a request with no file and for a request with two files", async () => {
    const { deps, call } = setup();
    expect((await handleFileUpload(deps, await uploadRequest({ files: [] }), "avatar")).status).toBe(400);
    const two = [new File(["x"], "a.png", { type: "image/png" }), new File(["y"], "b.png", { type: "image/png" })];
    expect((await handleFileUpload(deps, await uploadRequest({ files: two }), "avatar")).status).toBe(400);
    expect(call).not.toHaveBeenCalled();
  });
});

describe("handleFileUpload: what it forwards", () => {
  it("sends the file to the photo operation with the token of the session and the client IP", async () => {
    const { deps, call } = setup();
    call.mockResolvedValueOnce({ photo: "https://cdn.example.test/p.webp" });
    const response = await handleFileUpload(deps, await uploadRequest(), "avatar");

    expect(response.status).toBe(200);
    expect(response.headers.get("Cache-Control")).toBe("private, no-store");
    expect(await bodyOf(response)).toEqual({ ok: true, data: { photo: "https://cdn.example.test/p.webp" } });
    expect(call).toHaveBeenCalledTimes(1);
    const [path, method, options] = call.mock.calls[0]!;
    expect(path).toBe("/api/app/me/photo");
    expect(method).toBe("post");
    expect(options.accessToken).toBe("own-token");
    expect(options.clientIp).toBe("203.0.113.7");
    expect([...(options.formData as FormData).keys()]).toEqual(["file"]);
  });

  it("sends a signature to the signature operation", async () => {
    const { deps, call } = setup();
    call.mockResolvedValueOnce({ id: "x" });
    await handleFileUpload(deps, await uploadRequest(), "signature");
    expect(call.mock.calls[0]?.[0]).toBe("/api/app/me/signature");
  });

  it("returns the status and body of an API refusal", async () => {
    const { deps, call } = setup();
    call.mockRejectedValueOnce(new ApiClientError(409, "Upload bersamaan", { code: "SIGNATURE_UPLOAD_CONFLICT" }));
    const response = await handleFileUpload(deps, await uploadRequest(), "signature");
    expect(response.status).toBe(409);
    expect(await bodyOf(response)).toEqual({
      ok: false,
      status: 409,
      message: "Upload bersamaan",
      body: { code: "SIGNATURE_UPLOAD_CONFLICT" },
    });
  });
});

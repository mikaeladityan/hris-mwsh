import { describe, expect, it, vi } from "vitest";
import { SessionError, type SessionData } from "@/lib/session.server";
import type { SessionCallContext } from "@/lib/session-call.server";
import type { FileRouteDeps } from "@/features/me/file-route.server";
import { handleSourceCsvUpload, SOURCE_CSV_MAX_BYTES } from "@/features/calendar/source-csv-route.server";

const ORIGIN = "https://hris.example.test";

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
  const deps: FileRouteDeps = {
    allowedOrigin: ORIGIN,
    resolveContext,
    callDeps: { api: { call } as never, store: {} as never, cookies: { write: vi.fn(), clear: vi.fn() }, now: () => Date.now() },
  };
  return { deps, call, resolveContext };
}

const CSV = "date,kind,name\n2027-01-01,NATIONAL_HOLIDAY,Tahun Baru\n";

function csvRequest(options: { body?: string; headers?: Record<string, string>; contentLength?: number | null } = {}): Request {
  const body = options.body ?? CSV;
  const headers: Record<string, string> = { "content-type": "text/csv", "sec-fetch-site": "same-origin", ...options.headers };
  if (options.contentLength !== null) headers["content-length"] = String(options.contentLength ?? new TextEncoder().encode(body).length);
  return new Request(`${ORIGIN}/api/calendar/source-csv`, { method: "POST", body, headers });
}

const bodyOf = async (response: Response) => (await response.json()) as Record<string, unknown>;

describe("handleSourceCsvUpload: what it refuses (C-AC49)", () => {
  it("C-AC49 answers 401 without a session and calls no API", async () => {
    const { deps, call } = setup({ session: false });
    const response = await handleSourceCsvUpload(deps, csvRequest());
    expect(response.status).toBe(401);
    expect(response.headers.get("Cache-Control")).toBe("private, no-store");
    expect(call).not.toHaveBeenCalled();
  });

  it("C-AC49 answers 403 for a cross-site request and does not read the session", async () => {
    const { deps, call, resolveContext } = setup();
    const response = await handleSourceCsvUpload(deps, csvRequest({ headers: { "sec-fetch-site": "cross-site" } }));
    expect(response.status).toBe(403);
    expect(resolveContext).not.toHaveBeenCalled();
    expect(call).not.toHaveBeenCalled();
  });

  it("C-AC49 answers 415 for a body that is not text/csv", async () => {
    const { deps, call } = setup();
    const response = await handleSourceCsvUpload(deps, csvRequest({ headers: { "content-type": "application/json" } }));
    expect(response.status).toBe(415);
    expect(call).not.toHaveBeenCalled();
  });

  it("C-AC49 answers 413 for a body over 64 KiB that has no Content-Length, and stops reading at the cap", async () => {
    const { deps, call } = setup();
    let pulled = 0;
    const chunk = new TextEncoder().encode("a".repeat(16 * 1024));
    const stream = new ReadableStream<Uint8Array>({
      pull(controller) {
        pulled += 1;
        controller.enqueue(chunk);
        if (pulled >= 100) controller.close();
      },
    });
    const request = new Request(`${ORIGIN}/api/calendar/source-csv`, {
      method: "POST",
      body: stream,
      headers: { "content-type": "text/csv", "sec-fetch-site": "same-origin" },
      duplex: "half",
    } as RequestInit);
    expect(request.headers.get("content-length")).toBeNull();
    const response = await handleSourceCsvUpload(deps, request);
    expect(response.status).toBe(413);
    expect(await bodyOf(response)).toMatchObject({ ok: false, status: 413, body: { code: "PAYLOAD_TOO_LARGE" } });
    expect(pulled).toBeLessThan(100);
    expect(call).not.toHaveBeenCalled();
  });

  it("C-AC49 answers 413 before it reads the body when the declared length is over 64 KiB", async () => {
    const { deps, call } = setup();
    const request = csvRequest({ contentLength: SOURCE_CSV_MAX_BYTES + 1 });
    const response = await handleSourceCsvUpload(deps, request);
    expect(response.status).toBe(413);
    expect(await bodyOf(response)).toMatchObject({ ok: false, status: 413, body: { code: "PAYLOAD_TOO_LARGE" } });
    expect(request.bodyUsed).toBe(false);
    expect(call).not.toHaveBeenCalled();
  });

  it("C-AC49 answers 413 when the real body is over 64 KiB although the declared length is small", async () => {
    const { deps, call } = setup();
    const response = await handleSourceCsvUpload(deps, csvRequest({ body: "a".repeat(SOURCE_CSV_MAX_BYTES + 1), contentLength: 10 }));
    expect(response.status).toBe(413);
    expect(call).not.toHaveBeenCalled();
  });
});

describe("handleSourceCsvUpload: what it forwards (C-AC49)", () => {
  it("C-AC49 forwards a valid file that has no Content-Length (a streamed body)", async () => {
    const { deps, call } = setup();
    call.mockResolvedValue({ id: "run-2" });
    const bytes = new TextEncoder().encode(CSV);
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(bytes.slice(0, 10));
        controller.enqueue(bytes.slice(10));
        controller.close();
      },
    });
    const request = new Request(`${ORIGIN}/api/calendar/source-csv`, {
      method: "POST",
      body: stream,
      headers: { "content-type": "text/csv", "sec-fetch-site": "same-origin" },
      duplex: "half",
    } as RequestInit);
    expect(request.headers.get("content-length")).toBeNull();
    const response = await handleSourceCsvUpload(deps, request);
    expect(response.status).toBe(200);
    expect(call.mock.calls[0][2]).toMatchObject({ textBody: CSV });
  });

  it("C-AC49 forwards only the text as text/csv to the allowlisted path with the session token", async () => {
    const { deps, call } = setup();
    call.mockResolvedValue({ id: "run-1" });
    const response = await handleSourceCsvUpload(deps, csvRequest());
    expect(response.status).toBe(200);
    expect(await bodyOf(response)).toEqual({ ok: true, data: { id: "run-1" } });
    expect(call).toHaveBeenCalledTimes(1);
    const [path, method, options] = call.mock.calls[0];
    expect(path).toBe("/api/app/calendar/source/csv");
    expect(method).toBe("post");
    expect(options).toMatchObject({ textBody: CSV, accessToken: "own-token", clientIp: "203.0.113.7" });
    expect(options.body).toBeUndefined();
  });
});

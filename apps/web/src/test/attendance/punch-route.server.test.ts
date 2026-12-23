import { describe, expect, it, vi } from "vitest";
import { SessionError, type SessionData } from "@/lib/session.server";
import type { SessionCallContext } from "@/lib/session-call.server";
import type { FileRouteDeps } from "@/features/me/file-route.server";
import { PUNCH_FIELDS, PUNCH_RULES, handlePunchUpload } from "@/features/attendance/punch-route.server";

const ORIGIN = "https://hris.example.test";
const KEY = "33333333-3333-4333-8333-333333333333";

const session: SessionData = {
  accountId: "22222222-2222-4222-8222-222222222222",
  accessToken: "own-token",
  refreshToken: "refresh-token",
  accessExpiresAt: Date.now() + 600_000,
  refreshExpiresAt: Date.now() + 3_600_000,
};
const context: SessionCallContext = { sessionId: "a".repeat(64), session, clientIp: "203.0.113.7" };

function setup(options: { session?: boolean } = {}) {
  const call = vi.fn(async (..._args: unknown[]) => ({ punch_id: "p1" }));
  const resolveContext = vi.fn(async () => {
    if (options.session === false) throw new SessionError(401);
    return context;
  });
  const deps: FileRouteDeps = {
    allowedOrigin: ORIGIN,
    resolveContext,
    callDeps: { api: { call, callRaw: vi.fn() } as never, store: {} as never, cookies: { write: vi.fn(), clear: vi.fn() }, now: () => Date.now() },
  };
  return { deps, call, resolveContext };
}

const photo = (bytes = 100, type = "image/jpeg") => new File([new Uint8Array(bytes)], "selfie.jpg", { type });

const validParts = (): Array<[string, string | File]> => [
  ["photo", photo()],
  ["challenge", "c".repeat(32)],
  ["latitude", "-6.2"],
  ["longitude", "106.8"],
  ["accuracy_m", "12"],
  ["position_at", "2027-01-05T02:00:00Z"],
  ["device_id", "d".repeat(32)],
  ["idempotency_key", KEY],
];

type RequestOptions = { parts?: Array<[string, string | File]>; headers?: Record<string, string>; contentLength?: number | null };

/** A multipart POST with a real body, a boundary, and a content length, as a browser sends it. */
async function punchRequest(options: RequestOptions = {}): Promise<Request> {
  const form = new FormData();
  for (const [name, value] of options.parts ?? validParts()) form.append(name, value);
  const response = new Response(form);
  const contentType = response.headers.get("content-type") ?? "";
  const blob = await response.blob();
  const headers: Record<string, string> = { "content-type": contentType, "sec-fetch-site": "same-origin", ...options.headers };
  if (options.contentLength !== null) headers["content-length"] = String(options.contentLength ?? blob.size);
  return new Request(`${ORIGIN}/api/attendance/clock-in`, { method: "POST", body: blob, headers });
}

const bodyOf = async (response: Response) => (await response.json()) as Record<string, unknown>;

describe("punch rules (BR45, BR2, BR35)", () => {
  it("names the contract paths of Clock In and Clock Out, a 2 MiB photo, and the declared fields only", () => {
    expect(PUNCH_RULES["clock-in"].apiPath).toBe("/api/app/attendance/me/clock-in");
    expect(PUNCH_RULES["clock-out"].apiPath).toBe("/api/app/attendance/me/clock-out");
    expect(PUNCH_RULES.maxPhotoBytes).toBe(2 * 1024 * 1024);
    expect([...PUNCH_FIELDS].sort()).toEqual(
      ["accuracy_m", "challenge", "device_id", "idempotency_key", "latitude", "longitude", "note", "position_at"].sort(),
    );
  });

  it("declares no time, zone result, employee id, period number, or flag field", () => {
    for (const name of ["time", "server_at", "zone_result", "employee_id", "occurrence_no", "flags", "status", "work_mode"]) {
      expect(PUNCH_FIELDS).not.toContain(name);
    }
  });
});

describe("handlePunchUpload: what it refuses and never forwards", () => {
  it("answers 403 for a cross-site request and touches neither the session nor the API", async () => {
    const { deps, call, resolveContext } = setup();
    const response = await handlePunchUpload(deps, await punchRequest({ headers: { "sec-fetch-site": "cross-site" } }), "clock-in");
    expect(response.status).toBe(403);
    expect(resolveContext).not.toHaveBeenCalled();
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 403 for a wrong Origin when Sec-Fetch-Site is absent, and for a request with neither header (BR5)", async () => {
    const cases: Array<Record<string, string>> = [
      { "sec-fetch-site": "", origin: "https://evil.example.test" },
      { origin: "https://evil.example.test" },
      {},
    ];
    for (const headers of cases) {
      const { deps, call, resolveContext } = setup();
      const request = await punchRequest({ headers });
      // `Request` drops an empty header value: a test header that is empty is removed to model a missing one.
      request.headers.delete("sec-fetch-site");
      const response = await handlePunchUpload(deps, request, "clock-in");
      expect(response.status).toBe(403);
      expect(resolveContext).not.toHaveBeenCalled();
      expect(call).not.toHaveBeenCalled();
    }
  });

  it("passes the exact Origin of the app when Sec-Fetch-Site is absent", async () => {
    const { deps, call } = setup();
    const request = await punchRequest({ headers: { origin: ORIGIN } });
    request.headers.delete("sec-fetch-site");
    expect((await handlePunchUpload(deps, request, "clock-in")).status).toBe(200);
    expect(call).toHaveBeenCalledTimes(1);
  });

  it("answers 401 without a session and calls no API", async () => {
    const { deps, call } = setup({ session: false });
    const response = await handlePunchUpload(deps, await punchRequest(), "clock-in");
    expect(response.status).toBe(401);
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 411 with no content length and 413 above the body limit, before the body is read", async () => {
    const { deps, call } = setup();
    expect((await handlePunchUpload(deps, await punchRequest({ contentLength: null }), "clock-in")).status).toBe(411);
    const big = await handlePunchUpload(deps, await punchRequest({ contentLength: PUNCH_RULES.bodyLimitBytes + 1 }), "clock-in");
    expect(big.status).toBe(413);
    expect(await bodyOf(big)).toMatchObject({ ok: false, status: 413, body: { code: "PAYLOAD_TOO_LARGE" } });
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 413 for a photo of 2 MiB plus 1 and passes one of exactly 2 MiB (AC58)", async () => {
    const { deps, call } = setup();
    const parts = (size: number): Array<[string, string | File]> => [["photo", photo(size)], ...validParts().slice(1)];
    const over = await handlePunchUpload(deps, await punchRequest({ parts: parts(PUNCH_RULES.maxPhotoBytes + 1) }), "clock-in");
    expect(over.status).toBe(413);
    expect(call).not.toHaveBeenCalled();
    const exact = await handlePunchUpload(deps, await punchRequest({ parts: parts(PUNCH_RULES.maxPhotoBytes) }), "clock-in");
    expect(exact.status).toBe(200);
    expect(call).toHaveBeenCalledTimes(1);
  });

  it("answers 422 for a photo type that is not JPEG, PNG, or WebP", async () => {
    const { deps, call } = setup();
    const parts: Array<[string, string | File]> = [["photo", photo(100, "application/pdf")], ...validParts().slice(1)];
    expect((await handlePunchUpload(deps, await punchRequest({ parts }), "clock-in")).status).toBe(422);
    expect(call).not.toHaveBeenCalled();
  });

  it("answers 400 for no photo, two photos, or a photo sent as text", async () => {
    const { deps, call } = setup();
    const rest = validParts().slice(1);
    expect((await handlePunchUpload(deps, await punchRequest({ parts: rest }), "clock-in")).status).toBe(400);
    expect((await handlePunchUpload(deps, await punchRequest({ parts: [["photo", photo()], ["photo", photo()], ...rest] }), "clock-in")).status).toBe(400);
    expect((await handlePunchUpload(deps, await punchRequest({ parts: [["photo", "not a file"], ...rest] }), "clock-in")).status).toBe(400);
    expect(call).not.toHaveBeenCalled();
  });

  it.each(["time", "server_at", "zone_result", "employee_id", "occurrence_no", "flags", "file"])(
    "answers 422 VALIDATION_ERROR for the field %s and forwards nothing (AC3, AC45, AC59)",
    async (name) => {
      const { deps, call } = setup();
      const response = await handlePunchUpload(deps, await punchRequest({ parts: [...validParts(), [name, "x"]] }), "clock-in");
      expect(response.status).toBe(422);
      expect(await bodyOf(response)).toMatchObject({ ok: false, status: 422, body: { code: "VALIDATION_ERROR" } });
      expect(call).not.toHaveBeenCalled();
    },
  );

  it("answers 422 for a repeated text field, a file in a text field, and a field above 2048 bytes", async () => {
    const { deps, call } = setup();
    expect((await handlePunchUpload(deps, await punchRequest({ parts: [...validParts(), ["challenge", "again"]] }), "clock-in")).status).toBe(422);
    const asFile: Array<[string, string | File]> = [...validParts().filter(([n]) => n !== "challenge"), ["challenge", photo()]];
    expect((await handlePunchUpload(deps, await punchRequest({ parts: asFile }), "clock-in")).status).toBe(422);
    const long: Array<[string, string | File]> = [...validParts().filter(([n]) => n !== "note"), ["note", "n".repeat(2049)]];
    expect((await handlePunchUpload(deps, await punchRequest({ parts: long }), "clock-in")).status).toBe(422);
    expect(call).not.toHaveBeenCalled();
  });
});

describe("handlePunchUpload: what it forwards", () => {
  it("forwards the photo and the declared fields to the contract path of the kind, as the session", async () => {
    const { deps, call } = setup();
    const parts: Array<[string, string | File]> = [...validParts(), ["note", "Macet di jalan tol"]];
    const response = await handlePunchUpload(deps, await punchRequest({ parts }), "clock-out");
    expect(response.status).toBe(200);
    expect(response.headers.get("cache-control")).toBe("private, no-store");
    expect(call).toHaveBeenCalledTimes(1);
    const [path, method, options] = call.mock.calls[0] as unknown as [string, string, { formData: FormData; accessToken: string; clientIp: string }];
    expect(path).toBe("/api/app/attendance/me/clock-out");
    expect(method).toBe("post");
    expect(options.accessToken).toBe("own-token");
    expect(options.clientIp).toBe("203.0.113.7");
    expect([...options.formData.keys()].sort()).toEqual([...PUNCH_FIELDS, "photo"].sort());
    expect(options.formData.get("note")).toBe("Macet di jalan tol");
    expect(options.formData.get("idempotency_key")).toBe(KEY);
  });

  it("punches with the own token, never the act-as token: an acting admin cannot punch for the target (BR35, T1)", async () => {
    const { deps, call, resolveContext } = setup();
    resolveContext.mockResolvedValueOnce({
      ...context,
      session: { ...session, actAs: { accessToken: "target-token" } as never },
    });
    const response = await handlePunchUpload(deps, await punchRequest(), "clock-in");
    expect(response.status).toBe(200);
    const options = call.mock.calls[0]?.[2] as unknown as { accessToken: string };
    expect(options.accessToken).toBe("own-token");
  });

  it("an API refusal passes its status and body (NOTE_REQUIRED keeps its code)", async () => {
    const { deps, call } = setup();
    const { ApiClientError } = await import("@/lib/api-error");
    call.mockRejectedValueOnce(new ApiClientError(422, "Catatan wajib", { code: "NOTE_REQUIRED" }));
    const response = await handlePunchUpload(deps, await punchRequest(), "clock-in");
    expect(response.status).toBe(422);
    expect(await bodyOf(response)).toMatchObject({ ok: false, status: 422, body: { code: "NOTE_REQUIRED" } });
  });
});

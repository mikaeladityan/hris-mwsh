import { describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { SessionError, type SessionData } from "@/lib/session.server";
import type { SessionCallContext } from "@/lib/session-call.server";
import type { FileRouteDeps } from "@/features/me/file-route.server";
import { EXPORT_QUERY_KEYS, handleAttendanceExport } from "@/features/attendance/export-route.server";

const ORIGIN = "https://hris.example.test";
const DIVISION = "11111111-1111-4111-8111-111111111111";

const session: SessionData = {
  accountId: "22222222-2222-4222-8222-222222222222",
  accessToken: "own-token",
  refreshToken: "refresh-token",
  accessExpiresAt: Date.now() + 600_000,
  refreshExpiresAt: Date.now() + 3_600_000,
};
const context: SessionCallContext = { sessionId: "a".repeat(64), session, clientIp: "203.0.113.7" };

function setup(options: { session?: boolean } = {}) {
  const callRaw = vi.fn(async (..._args: unknown[]) => new Response("\uFEFFa,b\r\n1,2\r\n", { headers: { "Content-Type": "text/csv; charset=utf-8", "Content-Disposition": 'attachment; filename="absensi.csv"' } }));
  const resolveContext = vi.fn(async () => {
    if (options.session === false) throw new SessionError(401);
    return context;
  });
  const deps: FileRouteDeps = {
    allowedOrigin: ORIGIN,
    resolveContext,
    callDeps: { api: { call: vi.fn(), callRaw } as never, store: {} as never, cookies: { write: vi.fn(), clear: vi.fn() }, now: () => Date.now() },
  };
  return { deps, callRaw, resolveContext };
}

const request = (query: string, headers: Record<string, string> = { "sec-fetch-site": "same-origin" }) =>
  new Request(`${ORIGIN}/api/attendance/export?${query}`, { method: "GET", headers });
const VALID = "from=2027-01-01&until=2027-01-31";

describe("the declared keys (S18)", () => {
  it("are the three of the contract and no format key", () => {
    expect([...EXPORT_QUERY_KEYS].sort()).toEqual(["division_id", "from", "until"]);
  });
});

describe("handleAttendanceExport: what it refuses", () => {
  it("answers 401 without a session and calls no API", async () => {
    const { deps, callRaw } = setup({ session: false });
    const response = await handleAttendanceExport(deps, request(VALID));
    expect(response.status).toBe(401);
    expect(callRaw).not.toHaveBeenCalled();
  });

  it("answers 403 for a cross-site request: the pull writes an activity line, so a link of another site may not start it", async () => {
    const { deps, callRaw, resolveContext } = setup();
    const response = await handleAttendanceExport(deps, request(VALID, { "sec-fetch-site": "cross-site" }));
    expect(response.status).toBe(403);
    expect(resolveContext).not.toHaveBeenCalled();
    expect(callRaw).not.toHaveBeenCalled();
  });

  it("answers 403 for a wrong Origin when Sec-Fetch-Site is absent", async () => {
    const { deps, callRaw } = setup();
    expect((await handleAttendanceExport(deps, request(VALID, { origin: "https://evil.example.test" }))).status).toBe(403);
    expect(callRaw).not.toHaveBeenCalled();
  });

  it("passes a request with the exact Origin and no Sec-Fetch-Site", async () => {
    const { deps } = setup();
    expect((await handleAttendanceExport(deps, request(VALID, { origin: ORIGIN }))).status).toBe(200);
  });

  it.each(["format=xlsx", "employee_id=x", "limit=10"])("answers 422 for the key %s and forwards nothing (AC40)", async (extra) => {
    const { deps, callRaw } = setup();
    const response = await handleAttendanceExport(deps, request(`${VALID}&${extra}`));
    expect(response.status).toBe(422);
    expect(await response.json()).toMatchObject({ ok: false, status: 422, body: { code: "VALIDATION_ERROR" } });
    expect(callRaw).not.toHaveBeenCalled();
  });

  it("answers 422 for a repeated key, a missing range, a bad date, and a bad division", async () => {
    const { deps, callRaw } = setup();
    for (const query of [`${VALID}&from=2027-01-02`, "from=2027-01-01", "until=2027-01-31", "from=2027-02-30&until=2027-03-01", "from=0000-01-01&until=2027-01-31", `${VALID}&division_id=budi`]) {
      expect((await handleAttendanceExport(deps, request(query))).status).toBe(422);
    }
    expect(callRaw).not.toHaveBeenCalled();
  });
});

describe("handleAttendanceExport: what it forwards and returns", () => {
  it("forwards only the declared query to the contract path, as the session", async () => {
    const { deps, callRaw } = setup();
    await handleAttendanceExport(deps, request(`${VALID}&division_id=${DIVISION}`));
    const [path, method, options] = callRaw.mock.calls[0] as unknown as [string, string, { query: unknown; accessToken: string; clientIp: string }];
    expect(path).toBe("/api/app/attendance/export");
    expect(method).toBe("get");
    expect(options.query).toEqual({ from: "2027-01-01", until: "2027-01-31", division_id: DIVISION });
    expect(options.accessToken).toBe("own-token");
    expect(options.clientIp).toBe("203.0.113.7");
  });

  it("streams the CSV with the headers of the API and never caches it", async () => {
    const { deps } = setup();
    const response = await handleAttendanceExport(deps, request(VALID));
    expect(response.status).toBe(200);
    expect(response.headers.get("content-type")).toBe("text/csv; charset=utf-8");
    expect(response.headers.get("content-disposition")).toBe('attachment; filename="absensi.csv"');
    expect(response.headers.get("cache-control")).toBe("private, no-store");
    // The bytes pass unchanged, with the BOM (`text()` would drop it) and the CRLF.
    const bytes = new Uint8Array(await response.arrayBuffer());
    expect([...bytes.slice(0, 3)]).toEqual([0xef, 0xbb, 0xbf]);
    expect(new TextDecoder("utf-8", { ignoreBOM: true }).decode(bytes)).toBe("\uFEFFa,b\r\n1,2\r\n");
  });

  it.each([
    ['inline; filename="absensi.csv"', 'attachment; filename="absensi.csv"'],
    ['attachment; filename="../etc/passwd"', 'attachment; filename="absensi.csv"'],
    ['attachment; filename="a b.csv"; x=1', 'attachment; filename="absensi.csv"'],
    ['attachment; filename="absensi-2027.csv"', 'attachment; filename="absensi-2027.csv"'],
  ])("lets only a plain attachment name of the API reach the browser: %s", async (given, expected) => {
    const { deps, callRaw } = setup();
    callRaw.mockResolvedValueOnce(new Response("a\r\n", { headers: { "Content-Type": "text/csv", "Content-Disposition": given } }));
    const response = await handleAttendanceExport(deps, request(VALID));
    expect(response.headers.get("content-disposition")).toBe(expected);
  });

  it("serves the body as CSV whatever type the API names, so the browser never renders it as a page", async () => {
    const { deps, callRaw } = setup();
    callRaw.mockResolvedValueOnce(new Response("<script>x</script>", { headers: { "Content-Type": "text/html" } }));
    const response = await handleAttendanceExport(deps, request(VALID));
    expect(response.headers.get("content-type")).toBe("text/csv; charset=utf-8");
    expect(response.headers.get("x-content-type-options")).toBe("nosniff");
  });

  it("passes an API refusal with its status and body (RANGE_TOO_LONG, 403)", async () => {
    const { deps, callRaw } = setup();
    callRaw.mockRejectedValueOnce(new ApiClientError(422, "Rentang terlalu panjang", { code: "RANGE_TOO_LONG" }));
    const response = await handleAttendanceExport(deps, request(VALID));
    expect(response.status).toBe(422);
    expect(await response.json()).toMatchObject({ ok: false, status: 422, body: { code: "RANGE_TOO_LONG" } });
    callRaw.mockRejectedValueOnce(new ApiClientError(403, "Forbidden", { code: "FORBIDDEN" }));
    expect((await handleAttendanceExport(deps, request(VALID))).status).toBe(403);
  });
});

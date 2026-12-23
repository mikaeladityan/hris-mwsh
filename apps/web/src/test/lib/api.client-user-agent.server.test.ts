// T11 (session persistence): the BFF forwards the browser user agent in X-Client-User-Agent (api.md OI3, ARC decision).
// The API trusts the header only on a request that passed the BFF credential.
import { describe, expect, it, vi } from "vitest";
import { BFF_CLIENT_USER_AGENT_HEADER, createApiClient } from "@/lib/api.server";

const envelope = () => new Response(JSON.stringify({ status: "success", data: {} }), { status: 200, headers: { "Content-Type": "application/json" } });

const send = async (clientUserAgent?: string) => {
  const fetchSpy = vi.fn(async (_input: string | URL | Request, _init?: RequestInit) => envelope());
  const client = createApiClient({ apiUrl: "http://127.0.0.1:8080", bffSecret: "s3cret", fetch: fetchSpy });
  await client.call("/api/app/me", "get", { accessToken: "t", clientIp: "203.0.113.9", ...(clientUserAgent === undefined ? {} : { clientUserAgent }) });
  return new Headers(fetchSpy.mock.calls[0]?.[1]?.headers);
};

describe("X-Client-User-Agent", () => {
  it("has the name that the Go API reads", () => {
    expect(BFF_CLIENT_USER_AGENT_HEADER).toBe("X-Client-User-Agent");
  });

  it("sends the browser user agent", async () => {
    const headers = await send("Mozilla/5.0 (iPhone; CPU iPhone OS 17_0) Safari/604.1");
    expect(headers.get(BFF_CLIENT_USER_AGENT_HEADER)).toBe("Mozilla/5.0 (iPhone; CPU iPhone OS 17_0) Safari/604.1");
  });

  it("omits the header when no user agent is known", async () => {
    expect((await send()).has(BFF_CLIENT_USER_AGENT_HEADER)).toBe(false);
    expect((await send("")).has(BFF_CLIENT_USER_AGENT_HEADER)).toBe(false);
    expect((await send("   ")).has(BFF_CLIENT_USER_AGENT_HEADER)).toBe(false);
  });

  it("cuts the value at 500 characters (the contract limit)", async () => {
    const headers = await send("A".repeat(900));
    expect(headers.get(BFF_CLIENT_USER_AGENT_HEADER)).toBe("A".repeat(500));
  });

  it("drops control characters, so a value cannot split the header", async () => {
    const headers = await send("Mozilla/5.0\r\nX-Evil: 1\u0000 Safari");
    const value = headers.get(BFF_CLIENT_USER_AGENT_HEADER) ?? "";
    expect(value).not.toMatch(/[\r\n\u0000]/);
    expect(headers.has("X-Evil")).toBe(false);
  });
});

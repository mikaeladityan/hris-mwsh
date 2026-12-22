import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it, vi } from "vitest";
import { API_PATHS } from "@/lib/api-paths";
import {
  ApiPathError,
  BFF_CLIENT_IP_HEADER,
  BFF_SECRET_HEADER,
  createApiClient,
  resolveClientIp,
} from "@/lib/api.server";
import { ApiClientError } from "@/lib/api-error";

const API_URL = "http://127.0.0.1:8080";

describe("header names (the Go API reads exactly these)", () => {
  it("sends the secret in X-BFF-Secret and the client IP in X-Client-IP", () => {
    expect(BFF_SECRET_HEADER).toBe("X-BFF-Secret");
    expect(BFF_CLIENT_IP_HEADER).toBe("X-Client-IP");
  });
});

const envelope = (data: unknown, status = 200) =>
  new Response(JSON.stringify({ status: "success", data }), { status, headers: { "Content-Type": "application/json" } });

const setup = (respond: () => Response = () => envelope({ ok: true })) => {
  const fetchSpy = vi.fn(async (_input: string | URL | Request, _init?: RequestInit) => respond());
  const client = createApiClient({ apiUrl: API_URL, bffSecret: "s3cret", fetch: fetchSpy });
  return { client, fetchSpy };
};

const headersOf = (init?: RequestInit) => new Headers(init?.headers);

describe("createApiClient: what the wrapper sends (ADR 0033 §8, BR3, BR7)", () => {
  it("sends Bearer, the shared secret, and the client IP, and fills path params", async () => {
    const { client, fetchSpy } = setup();
    await client.call("/api/app/users/{id}", "get", { accessToken: "tok-1", clientIp: "203.0.113.9", params: { id: "u 1" } });

    expect(fetchSpy).toHaveBeenCalledTimes(1);
    const [url, init] = fetchSpy.mock.calls[0];
    expect(String(url)).toBe(`${API_URL}/api/app/users/u%201`);
    expect(init?.method).toBe("GET");
    const headers = headersOf(init);
    expect(headers.get("Authorization")).toBe("Bearer tok-1");
    expect(headers.get(BFF_SECRET_HEADER)).toBe("s3cret");
    expect(headers.get(BFF_CLIENT_IP_HEADER)).toBe("203.0.113.9");
  });

  it("sends a JSON body and a query string, and returns the envelope data", async () => {
    const { client, fetchSpy } = setup(() => envelope({ items: [] }));
    const data = await client.call("/api/app/users", "get", { accessToken: "t", clientIp: "1.1.1.1", query: { page: 2 } });
    expect(data).toEqual({ items: [] });
    expect(String(fetchSpy.mock.calls[0][0])).toBe(`${API_URL}/api/app/users?page=2`);

    await client.call("/api/auth/login", "post", { clientIp: "1.1.1.1", body: { email: "a@b.id", password: "pw" } });
    const init = fetchSpy.mock.calls[1][1];
    expect(init?.body).toBe(JSON.stringify({ email: "a@b.id", password: "pw" }));
    expect(headersOf(init).get("Content-Type")).toBe("application/json");
    expect(headersOf(init).get("Authorization")).toBeNull();
  });

  it("never forwards the browser cookie or a browser-set forwarding header", async () => {
    const { client, fetchSpy } = setup();
    await client.call("/api/app/me", "get", { accessToken: "t", clientIp: "198.51.100.4" });
    const headers = headersOf(fetchSpy.mock.calls[0][1]);
    expect(headers.get("Cookie")).toBeNull();
    expect(headers.get(BFF_CLIENT_IP_HEADER)).toBe("198.51.100.4");
  });

  it("throws ApiClientError with the status and the error body for a non-2xx answer", async () => {
    const body = { success: false, error: "UnauthorizedError", message: "Invalid credentials", code: "UNAUTHORIZED" };
    const { client } = setup(() => new Response(JSON.stringify(body), { status: 401 }));
    const err = await client.call("/api/auth/me", "get", { accessToken: "t", clientIp: "1.1.1.1" }).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiClientError);
    expect(err).toMatchObject({ status: 401, message: "Invalid credentials", body });
  });
});

describe("createApiClient: what the wrapper refuses (BR6, X3, AC7)", () => {
  const refused = async (path: string, params?: Record<string, string>) => {
    const { client, fetchSpy } = setup();
    const call = client.call(path as never, "get" as never, { accessToken: "t", clientIp: "1.1.1.1", params } as never);
    await expect(call).rejects.toBeInstanceOf(ApiPathError);
    expect(fetchSpy).not.toHaveBeenCalled();
  };

  it("refuses an absolute URL", () => refused("https://evil.example/api/app/users"));
  it("refuses a protocol-relative URL", () => refused("//evil.example/api/app/users"));
  it("refuses a URL with the API host inside it", () => refused(`${API_URL}/api/app/users`));
  it("refuses a path that is not a key of paths", () => refused("/api/app/not-in-the-contract"));
  it("refuses a path with a dot segment", () => refused("/api/app/users/../../admin"));
  it("refuses a path with an encoded host trick", () => refused("/api/app/users@evil.example"));
  it("refuses a param that climbs the path", () => refused("/api/app/users/{id}", { id: ".." }));
  it("refuses an empty param", () => refused("/api/app/users/{id}", { id: "" }));
  it("refuses a missing param", () => refused("/api/app/users/{id}", {}));

  it("refuses a method that the contract does not define for the path", async () => {
    const { client, fetchSpy } = setup();
    await expect(
      client.call("/api/auth/login" as never, "delete" as never, { clientIp: "1.1.1.1" } as never),
    ).rejects.toBeInstanceOf(ApiPathError);
    expect(fetchSpy).not.toHaveBeenCalled();
  });
});

describe("API_PATHS", () => {
  it("lists exactly the keys of paths in the locked contract", () => {
    const yamlPath = resolve(__dirname, "../../../../../packages/contract/openapi.bundled.yaml");
    const text = readFileSync(yamlPath, "utf8");
    const block = text.slice(text.indexOf("\npaths:\n") + 8, text.indexOf("\ncomponents:\n"));
    const fromSpec = [...block.matchAll(/^ {2}(\/[^\s:]*):\s*$/gm)].map((m) => m[1]).sort();
    expect([...API_PATHS].sort()).toEqual(fromSpec);
    expect(fromSpec.length).toBeGreaterThan(40);
  });
});

describe("createApiClient: a text/csv body (calendar source upload, C-AC49)", () => {
  it("sends the text as the body with Content-Type text/csv, and keeps the allowlist", async () => {
    const { client, fetchSpy } = setup(() => envelope({ id: "r1" }, 201));
    const csv = "date,kind,name\n2027-01-01,NATIONAL_HOLIDAY,Tahun Baru\n";
    const data = await client.call("/api/app/calendar/source/csv", "post", { accessToken: "t", clientIp: "1.1.1.1", textBody: csv });
    expect(data).toEqual({ id: "r1" });
    const [url, init] = fetchSpy.mock.calls[0];
    expect(String(url)).toBe(`${API_URL}/api/app/calendar/source/csv`);
    expect(init?.method).toBe("POST");
    expect(init?.body).toBe(csv);
    expect(headersOf(init).get("Content-Type")).toBe("text/csv");
    expect(headersOf(init).get("Authorization")).toBe("Bearer t");

    await expect(
      client.call("/api/app/calendar/source/csv", "get" as never, { clientIp: "1.1.1.1", textBody: csv }),
    ).rejects.toBeInstanceOf(ApiPathError);
  });

  it("sends no Content-Type of its own for a call without a text body", async () => {
    const { client, fetchSpy } = setup();
    await client.call("/api/app/users", "get", { accessToken: "t", clientIp: "1.1.1.1" });
    expect(headersOf(fetchSpy.mock.calls[0][1]).get("Content-Type")).toBeNull();
  });
});

describe("X-Client-IP syntax (T21 finding 9, BR7)", () => {
  it("sends X-Client-IP only for a valid IPv4 or IPv6 address", async () => {
    for (const ip of ["203.0.113.9", "2001:db8::1"]) {
      const { client, fetchSpy } = setup();
      await client.call("/api/app/me", "get", { accessToken: "t", clientIp: ip });
      expect(headersOf(fetchSpy.mock.calls[0]?.[1]).get(BFF_CLIENT_IP_HEADER)).toBe(ip);
    }
  });

  it("omits X-Client-IP for a value that is not an IP (a spoofed or broken header, the unknown placeholder)", async () => {
    for (const ip of ["unknown", "6.6.6.6, evil", "1.1.1.1\r\nX-Evil: 1", "<script>", ""]) {
      const { client, fetchSpy } = setup();
      await client.call("/api/app/me", "get", { accessToken: "t", clientIp: ip });
      expect(headersOf(fetchSpy.mock.calls[0]?.[1]).has(BFF_CLIENT_IP_HEADER)).toBe(false);
    }
  });

  it("resolveClientIp ignores a trusted-proxy address that is not an IP and uses the socket address", () => {
    expect(resolveClientIp({ socketIp: "10.0.0.2", forwardedFor: "6.6.6.6, not-an-ip", trustedProxy: true })).toBe("10.0.0.2");
  });
});

describe("createApiClient.callRaw: a file answer", () => {
  const csvResponse = () => new Response("\uFEFFA,B\r\n", { headers: { "Content-Type": "text/csv; charset=utf-8" } });

  it("sends the same credentials as call, asks for CSV, and returns the response with its body unread", async () => {
    const { client, fetchSpy } = setup(csvResponse);
    const response = await client.callRaw("/api/app/users", "get", { accessToken: "tok-1", clientIp: "203.0.113.9" });

    const [url, init] = fetchSpy.mock.calls[0];
    expect(String(url)).toBe(`${API_URL}/api/app/users`);
    const headers = headersOf(init);
    expect(headers.get("Accept")).toBe("text/csv, application/json");
    expect(headers.get("Authorization")).toBe("Bearer tok-1");
    expect(headers.get(BFF_SECRET_HEADER)).toBe("s3cret");
    expect(headers.get(BFF_CLIENT_IP_HEADER)).toBe("203.0.113.9");
    expect(response.bodyUsed).toBe(false);
    expect(new Uint8Array(await response.arrayBuffer())).toEqual(new TextEncoder().encode("\uFEFFA,B\r\n"));
  });

  it("throws ApiClientError with the API message and body for a non-2xx answer", async () => {
    const { client } = setup(() => new Response(JSON.stringify({ message: "Forbidden", code: "FORBIDDEN" }), { status: 403 }));
    const error = await client.callRaw("/api/app/users", "get", { clientIp: "203.0.113.9" }).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiClientError);
    expect(error).toMatchObject({ status: 403, message: "Forbidden" });
  });

  it("uses a generic message when the error body is not JSON", async () => {
    const { client } = setup(() => new Response("<html>", { status: 502 }));
    const error = await client.callRaw("/api/app/users", "get", { clientIp: "203.0.113.9" }).catch((e: unknown) => e);
    expect(error).toMatchObject({ status: 502, message: "API request failed (502)" });
  });

  it("refuses a path that is not in the contract before any network call", async () => {
    const { client, fetchSpy } = setup(csvResponse);
    // reason: the test proves the runtime check against a path that the types already refuse.
    await expect(client.callRaw("/api/evil" as never, "get" as never, { clientIp: "203.0.113.9" } as never)).rejects.toBeInstanceOf(ApiPathError);
    expect(fetchSpy).not.toHaveBeenCalled();
  });
});

describe("resolveClientIp (ADR 0033 §8)", () => {
  it("uses the socket address when no trusted proxy is configured and ignores a browser X-Forwarded-For", () => {
    expect(resolveClientIp({ socketIp: "203.0.113.7", forwardedFor: "10.9.9.9", trustedProxy: false })).toBe("203.0.113.7");
  });

  it("uses the last address that the trusted proxy added", () => {
    expect(resolveClientIp({ socketIp: "10.0.0.2", forwardedFor: "6.6.6.6, 198.51.100.20", trustedProxy: true })).toBe("198.51.100.20");
  });

  it("falls back to the socket address when the trusted proxy sent no header, and to a placeholder when both are absent", () => {
    expect(resolveClientIp({ socketIp: "10.0.0.2", forwardedFor: null, trustedProxy: true })).toBe("10.0.0.2");
    expect(resolveClientIp({ socketIp: null, forwardedFor: null, trustedProxy: false })).toBe("unknown");
  });
});

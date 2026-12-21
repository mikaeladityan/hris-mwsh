import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api";
import * as authService from "@/features/auth/auth.service";

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

// In the node test env backendOrigin() resolves to the server fallback.
const BASE = "http://localhost:3000/api/auth";

afterEach(() => {
  vi.restoreAllMocks();
});

describe("auth.service", () => {
  it("login posts to /api/auth/login and unwraps the success envelope", async () => {
    const data = { user: { id: "u1" }, accessToken: "a", refreshToken: "r" };
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValue(jsonResponse(200, { status: "success", data }));

    const result = await authService.login({ email: "a@b.com", password: "x" });

    expect(result).toEqual(data);
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe(`${BASE}/login`);
    expect(init?.method).toBe("POST");
    expect(init?.body).toBe(JSON.stringify({ email: "a@b.com", password: "x" }));
  });

  it("me sends a GET with the Authorization: Bearer header", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValue(jsonResponse(200, { status: "success", data: { account: { id: "u1" } } }));

    await authService.me("ACCESS-TOKEN");

    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe(`${BASE}/me`);
    expect(init?.method).toBe("GET");
    const headers = (init?.headers ?? {}) as Record<string, string>;
    expect(headers.Authorization).toBe("Bearer ACCESS-TOKEN");
  });

  it("throws ApiClientError carrying status + server message on a non-2xx response", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse(401, { success: false, message: "Invalid credentials" }),
    );

    await expect(authService.login({ email: "a@b.com", password: "x" })).rejects.toMatchObject({
      status: 401,
      message: "Invalid credentials",
    });
    await expect(authService.login({ email: "a@b.com", password: "x" })).rejects.toBeInstanceOf(
      ApiClientError,
    );
  });

  it("refresh posts to /api/auth/refresh (cookie fallback, empty body)", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValue(jsonResponse(200, { status: "success", data: { accessToken: "a" } }));

    await authService.refresh();

    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe(`${BASE}/refresh`);
    expect(init?.method).toBe("POST");
    expect(init?.body).toBe(JSON.stringify({}));
  });

  it("logout posts to /api/auth/logout", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValue(jsonResponse(200, { status: "success", data: { ok: true } }));

    await authService.logout();

    expect(fetchMock.mock.calls[0][0]).toBe(`${BASE}/logout`);
    expect(fetchMock.mock.calls[0][1]?.method).toBe("POST");
  });
});

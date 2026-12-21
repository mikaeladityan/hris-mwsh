import { afterEach, describe, expect, it, vi } from "vitest";
import { apiFetch, ApiClientError, setAuthBridge, type AuthBridge } from "@/lib/api";

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

/** Build a full AuthBridge with no-op defaults; override only what a test needs. */
function makeBridge(overrides: Partial<AuthBridge> = {}): AuthBridge {
  return {
    getToken: () => null,
    refresh: async () => {},
    onAuthFail: () => {},
    onAccountInactive: () => {},
    ...overrides,
  };
}

afterEach(() => {
  vi.restoreAllMocks();
  // Reset bridge to a no-op between tests.
  setAuthBridge(makeBridge());
});

describe("apiFetch", () => {
  it("attaches Authorization: Bearer when a token is present", async () => {
    setAuthBridge(makeBridge({ getToken: () => "TOK" }));
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValue(jsonResponse(200, { status: "success", data: { ok: 1 } }));

    const data = await apiFetch<{ ok: number }>("/ping");

    expect(data).toEqual({ ok: 1 });
    const headers = (fetchMock.mock.calls[0][1]?.headers ?? {}) as Record<string, string>;
    expect(headers.Authorization).toBe("Bearer TOK");
  });

  it("on 401 refreshes once and retries with the new token", async () => {
    let token = "OLD";
    setAuthBridge(
      makeBridge({
        getToken: () => token,
        refresh: async () => {
          token = "NEW";
        },
      }),
    );
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(jsonResponse(401, { success: false, message: "expired" }))
      .mockResolvedValueOnce(jsonResponse(200, { status: "success", data: { ok: 2 } }));

    const data = await apiFetch<{ ok: number }>("/ping");

    expect(data).toEqual({ ok: 2 });
    expect(fetchMock).toHaveBeenCalledTimes(2);
    const retryHeaders = (fetchMock.mock.calls[1][1]?.headers ?? {}) as Record<string, string>;
    expect(retryHeaders.Authorization).toBe("Bearer NEW");
  });

  it("on 401 with failing refresh calls onAuthFail and throws", async () => {
    const onAuthFail = vi.fn();
    setAuthBridge(
      makeBridge({
        getToken: () => "OLD",
        refresh: async () => {
          throw new Error("refresh failed");
        },
        onAuthFail,
      }),
    );
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse(401, { success: false, message: "expired" }),
    );

    await expect(apiFetch("/ping")).rejects.toBeInstanceOf(ApiClientError);
    expect(onAuthFail).toHaveBeenCalledTimes(1);
  });

  it("on 401 where refresh succeeds but retry still 401s, calls onAuthFail and throws", async () => {
    const onAuthFail = vi.fn();
    setAuthBridge(makeBridge({ getToken: () => "OLD", onAuthFail }));
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse(401, { success: false, message: "still expired" }),
    );

    await expect(apiFetch("/ping")).rejects.toBeInstanceOf(ApiClientError);
    expect(onAuthFail).toHaveBeenCalledTimes(1);
  });

  it("on 403 'Account is not active' calls onAccountInactive and throws", async () => {
    const onAccountInactive = vi.fn();
    setAuthBridge(makeBridge({ getToken: () => "TOK", onAccountInactive }));
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse(403, { success: false, message: "Account is not active" }),
    );

    await expect(apiFetch("/ping")).rejects.toBeInstanceOf(ApiClientError);
    expect(onAccountInactive).toHaveBeenCalledTimes(1);
  });

  it("on 401 with refresh rate-limited (429) throws the 429 and does NOT call onAuthFail", async () => {
    const onAuthFail = vi.fn();
    setAuthBridge(
      makeBridge({
        getToken: () => "OLD",
        refresh: async () => {
          throw new ApiClientError(429, "Too many requests");
        },
        onAuthFail,
      }),
    );
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse(401, { success: false, message: "expired" }),
    );

    const err = await apiFetch("/ping").catch((e) => e);

    expect(err).toBeInstanceOf(ApiClientError);
    expect((err as ApiClientError).status).toBe(429);
    expect(onAuthFail).not.toHaveBeenCalled();
  });

  it("on 403 permission-denied throws locally without redirecting the current page", async () => {
    const onAccountInactive = vi.fn();
    setAuthBridge(makeBridge({ getToken: () => "TOK", onAccountInactive }));
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse(403, { success: false, message: "Permission required: item:fg:read" }),
    );

    await expect(apiFetch("/ping")).rejects.toBeInstanceOf(ApiClientError);
    expect(onAccountInactive).not.toHaveBeenCalled();
  });
});

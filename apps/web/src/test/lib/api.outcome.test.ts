import { afterEach, describe, expect, it, vi } from "vitest";
import {
  ApiClientError,
  ApiOutcomeUnknownError,
  StaleSessionError,
  apiFetch,
  setAuthBridge,
  type AuthBridge,
} from "@/lib/api";

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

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
  setAuthBridge(makeBridge());
});

describe("apiFetch mutation outcome option", () => {
  it("wraps a rejected fetch with its network cause when opted in", async () => {
    const cause = new TypeError("Failed to fetch");
    vi.spyOn(globalThis, "fetch").mockRejectedValueOnce(cause);

    const error = await apiFetch("/shipments", { method: "POST", throwOnUnknownOutcome: true }).catch((value: unknown) => value);

    expect(error).toBeInstanceOf(ApiOutcomeUnknownError);
    expect(error).toMatchObject({ reason: "network", cause });
  });

  it("wraps an unreadable successful body when opted in", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(new Response("<html>saved</html>", { status: 201 }));

    const error = await apiFetch("/shipments", { method: "POST", throwOnUnknownOutcome: true }).catch((value: unknown) => value);

    expect(error).toBeInstanceOf(ApiOutcomeUnknownError);
    expect(error).toMatchObject({ reason: "unreadable", cause: expect.any(SyntaxError) });
  });

  it("wraps an identity check that fails after the send", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(jsonResponse(201, { status: "success", data: { id: 1 } }));

    const error = await apiFetch("/shipments", {
      method: "POST",
      throwOnUnknownOutcome: true,
      isCurrent: () => false,
    }).catch((value: unknown) => value);

    expect(error).toBeInstanceOf(ApiOutcomeUnknownError);
    expect(error).toMatchObject({ reason: "identity", cause: expect.any(ApiClientError) });
    expect((error as ApiOutcomeUnknownError).cause).toMatchObject({ status: 401 });
  });

  it("wraps a stale refresh session as an unknown identity outcome for opted-in writes", async () => {
    const onAuthFail = vi.fn();
    setAuthBridge(makeBridge({ getToken: () => "access-token", refresh: async () => { throw new StaleSessionError(); }, onAuthFail }));
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(jsonResponse(401, { success: false, code: "UNAUTHORIZED", message: "Sesi berubah" }));

    const error = await apiFetch("/shipments", { method: "POST", throwOnUnknownOutcome: true }).catch((value: unknown) => value);

    expect(error).toBeInstanceOf(ApiOutcomeUnknownError);
    expect(error).toMatchObject({ reason: "identity", cause: { status: 401 } });
    expect(onAuthFail).not.toHaveBeenCalled();
  });

  it("keeps rejected fetches and unreadable successful bodies unchanged without the option", async () => {
    const cause = new TypeError("Failed to fetch");
    const fetchMock = vi.spyOn(globalThis, "fetch").mockRejectedValueOnce(cause);

    await expect(apiFetch("/legacy-write", { method: "POST" })).rejects.toBe(cause);

    fetchMock.mockResolvedValueOnce(new Response("<html>saved</html>", { status: 201 }));
    await expect(apiFetch("/legacy-write", { method: "POST" })).resolves.toBeNull();
  });

  it("keeps an opted-in 204 as a readable empty success", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(new Response(null, { status: 204 }));

    await expect(apiFetch("/shipments", { method: "POST", throwOnUnknownOutcome: true })).resolves.toBeNull();
  });
});

import { describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { redeemAccountLink } from "@/features/auth/auth-link.server";

const BODY = { token: "A".repeat(43), password: "Abcdef1!" };

describe("redeemAccountLink (public: no session, AA-BR7, AA-BR8)", () => {
  it("calls the redeem route with the body and the client IP, and no access token", async () => {
    const call = vi.fn().mockResolvedValue({ purpose: "ACTIVATE", account_active: true });
    const result = await redeemAccountLink({ api: { call }, clientIp: "203.0.113.9" }, BODY);
    expect(result).toEqual({ ok: true, data: { purpose: "ACTIVATE", account_active: true } });
    expect(call).toHaveBeenCalledTimes(1);
    const [path, method, options] = call.mock.calls[0] ?? [];
    expect(path).toBe("/api/auth/link/redeem");
    expect(method).toBe("post");
    expect(options).toEqual({ clientIp: "203.0.113.9", body: BODY });
    expect(options).not.toHaveProperty("accessToken");
  });

  it("returns the uniform 404 as a value with its status and body", async () => {
    const call = vi.fn().mockRejectedValue(new ApiClientError(404, "Link invalid", { code: "LINK_INVALID" }));
    const result = await redeemAccountLink({ api: { call }, clientIp: "203.0.113.9" }, BODY);
    expect(result).toEqual({ ok: false, status: 404, message: "Link invalid", body: { code: "LINK_INVALID" } });
  });

  it("returns 422, 429, and 503 as values", async () => {
    for (const status of [422, 429, 503]) {
      const call = vi.fn().mockRejectedValue(new ApiClientError(status, "x", { code: "C" }));
      const result = await redeemAccountLink({ api: { call }, clientIp: "203.0.113.9" }, BODY);
      expect(result).toMatchObject({ ok: false, status });
    }
  });

  it("rethrows a network failure so the browser sees an unknown outcome (AA-AC32)", async () => {
    const call = vi.fn().mockRejectedValue(new TypeError("fetch failed"));
    await expect(redeemAccountLink({ api: { call }, clientIp: "203.0.113.9" }, BODY)).rejects.toBeInstanceOf(TypeError);
  });
});

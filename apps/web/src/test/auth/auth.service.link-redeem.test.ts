import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";

const fns = vi.hoisted(() => ({ linkRedeemFn: vi.fn(), loginFn: vi.fn(), logoutFn: vi.fn(), shellSessionFn: vi.fn(), actAsMeFn: vi.fn() }));
vi.mock("@/features/auth/auth.functions", () => fns);

import * as authService from "@/features/auth/auth.service";

const REQUEST = { token: "B".repeat(43), password: "Abcdef1!" };

afterEach(() => vi.clearAllMocks());

describe("auth.service redeemLink (AA-BR7)", () => {
  it("sends token and password to the public server function and returns the answer", async () => {
    fns.linkRedeemFn.mockResolvedValue({ ok: true, data: { purpose: "RESET", account_active: true } });
    await expect(authService.redeemLink(REQUEST)).resolves.toEqual({ purpose: "RESET", account_active: true });
    expect(fns.linkRedeemFn).toHaveBeenCalledWith({ data: REQUEST });
  });

  it("throws ApiClientError with status and body for the uniform 404, without any session handler", async () => {
    fns.linkRedeemFn.mockResolvedValue({ ok: false, status: 404, message: "Not found", body: { code: "LINK_INVALID" } });
    const error = await authService.redeemLink(REQUEST).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiClientError);
    expect(error).toMatchObject({ status: 404, body: { code: "LINK_INVALID" } });
    expect(classifyMutationOutcome(error)).toBe("failure");
  });

  it("keeps the 422 body so the form can map the field error", async () => {
    const body = { code: "VALIDATION_ERROR", details: [{ field: "password", message: "Terlalu lemah" }] };
    fns.linkRedeemFn.mockResolvedValue({ ok: false, status: 422, message: "Validation", body });
    await expect(authService.redeemLink(REQUEST)).rejects.toMatchObject({ status: 422, body });
  });

  it("lets a lost send reject with a non-API error that classifies as uncertain (AA-AC32)", async () => {
    fns.linkRedeemFn.mockRejectedValue(new TypeError("Failed to fetch"));
    const error = await authService.redeemLink(REQUEST).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(TypeError);
    expect(classifyMutationOutcome(error)).toBe("uncertain");
  });
});

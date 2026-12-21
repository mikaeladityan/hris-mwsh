import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ACT_AS_BLOCKED_MESSAGE, ApiClientError } from "@/lib/api-error";
import { ACT_AS_ENDED_CODE, setBffHandlers, unwrapBff, type BffResult } from "@/lib/bff-result";

const handlers = {
  onSessionEnded: vi.fn(),
  onAccountInactive: vi.fn(),
  onActAsBlocked: vi.fn(),
  onActAsEnded: vi.fn(),
};

beforeEach(() => setBffHandlers(handlers));
afterEach(() => vi.clearAllMocks());

const failure = (status: number, message: string, body?: { [key: string]: string }): BffResult<never> => ({
  ok: false,
  status,
  message,
  ...(body ? { body } : {}),
});

const thrownBy = (result: BffResult<unknown>): unknown => {
  try {
    unwrapBff(result);
  } catch (error) {
    return error;
  }
  return undefined;
};

describe("unwrapBff", () => {
  it("returns the data of a success and runs no handler", () => {
    expect(unwrapBff({ ok: true, data: { id: 1 } })).toEqual({ id: 1 });
    for (const handler of Object.values(handlers)) expect(handler).not.toHaveBeenCalled();
  });

  it("throws ApiClientError with the status, message, and body of a failure", () => {
    const error = thrownBy(failure(409, "Conflict", { code: "POSITION_ORDER_STALE" }));
    expect(error).toBeInstanceOf(ApiClientError);
    expect(error).toMatchObject({ status: 409, message: "Conflict", body: { code: "POSITION_ORDER_STALE" } });
    for (const handler of Object.values(handlers)) expect(handler).not.toHaveBeenCalled();
  });

  it("tells the app that the session ended on a 401", () => {
    expect(thrownBy(failure(401, "Unauthorized"))).toMatchObject({ status: 401 });
    expect(handlers.onSessionEnded).toHaveBeenCalledTimes(1);
    expect(handlers.onActAsEnded).not.toHaveBeenCalled();
  });

  it("runs no session handler for a 401 that the BFF marks as sessionKept (wrong current password)", () => {
    const error = thrownBy({ ok: false, status: 401, message: "Current password is incorrect", sessionKept: true });
    expect(error).toMatchObject({ status: 401, message: "Current password is incorrect" });
    for (const handler of Object.values(handlers)) expect(handler).not.toHaveBeenCalled();
  });

  it("tells the app that only the act-as state ended when the BFF says so", () => {
    expect(thrownBy(failure(401, "Sesi act-as berakhir", { code: ACT_AS_ENDED_CODE }))).toMatchObject({ status: 401 });
    expect(handlers.onActAsEnded).toHaveBeenCalledTimes(1);
    expect(handlers.onSessionEnded).not.toHaveBeenCalled();
  });

  it("tells the app that the account is inactive on the exact requireActive message", () => {
    thrownBy(failure(403, "Account is not active"));
    expect(handlers.onAccountInactive).toHaveBeenCalledTimes(1);
  });

  it("does not end the session for a 403 requirePerm", () => {
    thrownBy(failure(403, "Permission required: user:read"));
    expect(handlers.onAccountInactive).not.toHaveBeenCalled();
    expect(handlers.onSessionEnded).not.toHaveBeenCalled();
  });

  it("replaces the message of ACT_AS_BLOCKED and shows the notice, and the session stays", () => {
    const error = thrownBy(failure(403, "act-as blocked by the API", { code: "ACT_AS_BLOCKED" }));
    expect(error).toMatchObject({ status: 403, message: ACT_AS_BLOCKED_MESSAGE });
    expect(ACT_AS_BLOCKED_MESSAGE).toBe("Aksi ini tidak tersedia saat act-as");
    expect(handlers.onActAsBlocked).toHaveBeenCalledTimes(1);
    expect(handlers.onSessionEnded).not.toHaveBeenCalled();
  });
});

// T11 (session persistence): the service of the device list and the step-up (SP-AC13..SP-AC15, SP-AB6, SP-AB11).
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/me/sessions/sessions.functions", () => ({
  sessionsListFn: vi.fn(),
  sessionEndFn: vi.fn(),
  sessionsEndOthersFn: vi.fn(),
  reauthFn: vi.fn(),
}));

import * as fns from "@/features/me/sessions/sessions.functions";
import * as sessionsService from "@/features/me/sessions/sessions.service";
import { isReauthRequired } from "@/features/me/sessions/sessions.reauth";
import { ApiClientError } from "@/lib/api-error";
import { setBffHandlers } from "@/lib/bff-result";

const ok = (data: unknown) => ({ ok: true, data }) as never;
const fail = (status: number, message: string, extra: Record<string, unknown> = {}) => ({ ok: false, status, message, ...extra }) as never;
const ID = "7b0b8f0e-6f43-4a53-9d0a-1f2f4a1f0c11";

afterEach(() => {
  vi.clearAllMocks();
  setBffHandlers({ onSessionEnded: () => undefined, onAccountInactive: () => undefined, onActAsBlocked: () => undefined, onActAsEnded: () => undefined });
});

describe("sessionsService", () => {
  it("list calls sessionsListFn without input and returns the wire list", async () => {
    const list = { items: [{ id: ID, device_label: "Chrome di Android", current: true }], step_up_valid_until: null };
    vi.mocked(fns.sessionsListFn).mockResolvedValueOnce(ok(list));
    await expect(sessionsService.list()).resolves.toEqual(list);
    expect(fns.sessionsListFn).toHaveBeenCalledWith({ data: {} });
  });

  it("end sends the session ID as the path param", async () => {
    vi.mocked(fns.sessionEndFn).mockResolvedValueOnce(ok({ ok: true }));
    await sessionsService.end(ID);
    expect(fns.sessionEndFn).toHaveBeenCalledWith({ data: { params: { id: ID } } });
  });

  it("endOthers calls the delete-all function and returns the count", async () => {
    vi.mocked(fns.sessionsEndOthersFn).mockResolvedValueOnce(ok({ ended: 2 }));
    await expect(sessionsService.endOthers()).resolves.toEqual({ ended: 2 });
  });

  it("reauth sends the password in the body", async () => {
    vi.mocked(fns.reauthFn).mockResolvedValueOnce(ok({ valid_until: "2026-12-23T10:05:00.000Z" }));
    await expect(sessionsService.reauth({ password: "pw" })).resolves.toEqual({ valid_until: "2026-12-23T10:05:00.000Z" });
    expect(fns.reauthFn).toHaveBeenCalledWith({ data: { body: { password: "pw" } } });
  });

  it("a wrong step-up password throws ApiClientError 401 and does NOT run the session-ended handler (the session stays)", async () => {
    const onSessionEnded = vi.fn();
    setBffHandlers({ onSessionEnded, onAccountInactive: vi.fn(), onActAsBlocked: vi.fn(), onActAsEnded: vi.fn() });
    vi.mocked(fns.reauthFn).mockResolvedValueOnce(fail(401, "Invalid credentials", { sessionKept: true }));
    const error = await sessionsService.reauth({ password: "bad" }).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiClientError);
    expect(error).toMatchObject({ status: 401 });
    expect(onSessionEnded).not.toHaveBeenCalled();
  });

  it("an end without step-up throws 403 that isReauthRequired recognizes (SP-AC15)", async () => {
    vi.mocked(fns.sessionEndFn).mockResolvedValueOnce(fail(403, "Recent authentication required", { body: { code: "REAUTH_REQUIRED" } }));
    const error = await sessionsService.end(ID).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiClientError);
    expect(isReauthRequired(error)).toBe(true);
  });

  it("an end of a session of another account answers 404 and is not a reauth case (SP-AC14, SP-AB6)", async () => {
    vi.mocked(fns.sessionEndFn).mockResolvedValueOnce(fail(404, "Not found"));
    const error = await sessionsService.end(ID).catch((e: unknown) => e);
    expect(error).toMatchObject({ status: 404 });
    expect(isReauthRequired(error)).toBe(false);
  });
});

describe("isReauthRequired", () => {
  it("is true only for 403 with code REAUTH_REQUIRED", () => {
    expect(isReauthRequired(new ApiClientError(403, "x", { code: "REAUTH_REQUIRED" }))).toBe(true);
    expect(isReauthRequired(new ApiClientError(403, "x", { code: "FORBIDDEN" }))).toBe(false);
    expect(isReauthRequired(new ApiClientError(401, "x", { code: "REAUTH_REQUIRED" }))).toBe(false);
    expect(isReauthRequired(new Error("x"))).toBe(false);
    expect(isReauthRequired(undefined)).toBe(false);
  });
});

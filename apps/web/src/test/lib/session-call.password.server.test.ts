// T11 (session persistence): the password change answers the new session of this device; the BFF stores it and rotates the cookie.
// SP-BR10, SP-BR15; the step-up entry keeps the session on a wrong password (SP-BR13).
import { describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { changePasswordAsSession, callAsSession, type SessionCallContext, type SessionCallDeps } from "@/lib/session-call.server";
import { createSessionStore, sessionKey, type SessionData } from "@/lib/session.server";
import { createFakeRedis } from "./session.fixtures";

const NOW = 1_800_000_000_000;
const DAY = 86_400;

const baseSession = (extra: Partial<SessionData> = {}): SessionData => ({
  accountId: "acc-1",
  accessToken: "OLD-ACCESS",
  refreshToken: "OLD-REFRESH",
  accessExpiresAt: NOW + 600_000,
  refreshExpiresAt: NOW + 7 * DAY * 1000,
  ...extra,
});

const newSessionAnswer = {
  user: { id: "acc-1" },
  accessToken: "NEW-ACCESS-SECRET",
  refreshToken: "NEW-REFRESH-SECRET",
  accessTokenExpiresIn: 900,
  refreshTokenExpiresIn: 7 * DAY,
  sessionExpiresIn: 90 * DAY,
};

async function setup(extra: Partial<SessionData> = {}) {
  const redis = createFakeRedis(() => NOW);
  const store = createSessionStore(redis, { now: () => NOW, lockWaitMs: 1 });
  const session = baseSession(extra);
  const sessionId = await store.create(session);
  const call = vi.fn();
  const cookies = { write: vi.fn(), clear: vi.fn() };
  const deps: SessionCallDeps = { api: { call, callRaw: vi.fn() } as never, store, cookies, now: () => NOW, refresh: vi.fn() };
  const ctx: SessionCallContext = { sessionId, session, clientIp: "203.0.113.7", clientUserAgent: "UA" };
  return { redis, store, call, cookies, deps, ctx, sessionId };
}

describe("changePasswordAsSession (SP-BR10)", () => {
  it("stores the new tokens under a NEW session ID, deletes the old key at once, and writes the cookie with sessionExpiresIn", async () => {
    const { deps, ctx, call, store, redis, sessionId, cookies } = await setup();
    call.mockResolvedValueOnce(newSessionAnswer);

    const result = await changePasswordAsSession(deps, ctx, { current_password: "old", new_password: "New-Pass-1!", confirm_password: "New-Pass-1!" } as never);

    expect(result).toEqual({ ok: true, data: { changed: true } });
    expect(cookies.write).toHaveBeenCalledTimes(1);
    const [newId, maxAge] = cookies.write.mock.calls[0] as [string, number];
    expect(newId).not.toBe(sessionId);
    expect(maxAge).toBe(90 * DAY);
    expect(await store.read(newId)).toMatchObject({ accountId: "acc-1", accessToken: "NEW-ACCESS-SECRET", refreshToken: "NEW-REFRESH-SECRET" });
    // The old family is dead on the API. The old key holds no token: only a 15 s pointer to the new session (retro s19-F3).
    const pointer = JSON.parse(redis.data.get(sessionKey(sessionId)) ?? "{}") as Record<string, unknown>;
    expect(Object.keys(pointer)).toEqual(["movedTo"]);
    expect(redis.ttlMs.get(sessionKey(sessionId))).toBe(15_000);
  });

  // Retro s19-F3: a request that left with the old cookie before the new cookie arrived must not answer 401. A 401 clears
  // the cookie of the browser, and the response that arrives last would remove the new cookie.
  it("a parallel request with the old ID finds the new session and does not end anything", async () => {
    const { deps, ctx, call, store, sessionId, cookies } = await setup();
    call.mockResolvedValueOnce(newSessionAnswer);
    await changePasswordAsSession(deps, ctx, { current_password: "old", new_password: "New-Pass-1!", confirm_password: "New-Pass-1!" } as never);

    const viaOldId = await store.read(sessionId);

    expect(viaOldId).toMatchObject({ accessToken: "NEW-ACCESS-SECRET", refreshToken: "NEW-REFRESH-SECRET" });
    expect(cookies.clear).not.toHaveBeenCalled();
  });

  it("returns no token and no user to the browser", async () => {
    const { deps, ctx, call } = await setup();
    call.mockResolvedValueOnce(newSessionAnswer);
    const result = await changePasswordAsSession(deps, ctx, { current_password: "old", new_password: "New-Pass-1!" } as never);
    const text = JSON.stringify(result);
    expect(text).not.toContain("SECRET");
    expect(text).not.toContain("accessToken");
    expect(text).not.toContain("refreshToken");
  });

  it("calls the API with the OWN token, the client IP, and the user agent", async () => {
    const { deps, ctx, call } = await setup({ actAs: { accessToken: "ACT", accessExpiresAt: NOW + 1000, targetAccountId: "t" } });
    call.mockResolvedValueOnce(newSessionAnswer);
    await changePasswordAsSession(deps, ctx, { current_password: "old", new_password: "x" } as never);
    expect(call.mock.calls[0]?.[0]).toBe("/api/app/me/password");
    expect(call.mock.calls[0]?.[1]).toBe("patch");
    expect(call.mock.calls[0]?.[2]).toMatchObject({ accessToken: "OLD-ACCESS", clientIp: "203.0.113.7", clientUserAgent: "UA" });
  });

  it("falls back to refreshTokenExpiresIn for the cookie when the answer has no sessionExpiresIn (rollout N1)", async () => {
    const { deps, ctx, call, cookies } = await setup();
    call.mockResolvedValueOnce({ ...newSessionAnswer, sessionExpiresIn: undefined });
    await changePasswordAsSession(deps, ctx, { current_password: "old", new_password: "x" } as never);
    expect(cookies.write.mock.calls[0]?.[1]).toBe(7 * DAY);
  });

  it("Redis cannot store the new session: 503 SESSION_UNAVAILABLE, a best-effort logout of the API session nobody holds, no cookie (review F1)", async () => {
    const { deps, ctx, call, cookies } = await setup();
    call.mockResolvedValueOnce(newSessionAnswer).mockResolvedValueOnce({});
    const boom = () => Promise.reject(new Error("ECONNREFUSED"));
    deps.store = createSessionStore({ get: boom, set: boom as never, expire: boom, del: boom, eval: boom }, { now: () => NOW });
    const result = await changePasswordAsSession(deps, ctx, { current_password: "old", new_password: "x" } as never);
    expect(result).toMatchObject({ ok: false, status: 503, body: { code: "SESSION_UNAVAILABLE" } });
    expect(call.mock.calls[1]?.[0]).toBe("/api/auth/logout");
    expect(call.mock.calls[1]?.[2]).toMatchObject({ body: { refreshToken: "NEW-REFRESH-SECRET" } });
    expect(cookies.write).not.toHaveBeenCalled();
    expect(JSON.stringify(result)).not.toContain("SECRET");
  });

  it("keeps the old session and the cookie on a wrong current password (401), and writes nothing new", async () => {
    const { deps, ctx, call, redis, sessionId, cookies } = await setup();
    call.mockRejectedValueOnce(new ApiClientError(401, "Current password is incorrect"));
    const result = await changePasswordAsSession(deps, ctx, { current_password: "bad", new_password: "x" } as never);
    expect(result).toEqual({ ok: false, status: 401, message: "Current password is incorrect", sessionKept: true });
    expect(redis.data.has(sessionKey(sessionId))).toBe(true);
    expect(cookies.write).not.toHaveBeenCalled();
    expect(cookies.clear).not.toHaveBeenCalled();
  });

  it("returns another failure as a value (422) and keeps the session", async () => {
    const { deps, ctx, call, redis, sessionId } = await setup();
    call.mockRejectedValueOnce(new ApiClientError(422, "Validation failed", { code: "VALIDATION_FAILED" }));
    const result = await changePasswordAsSession(deps, ctx, { current_password: "old", new_password: "x" } as never);
    expect(result).toMatchObject({ ok: false, status: 422 });
    expect(redis.data.has(sessionKey(sessionId))).toBe(true);
  });
});

describe("step-up entry: a wrong password keeps the session (SP-BR13, ui.md Dialog errors)", () => {
  it("returns 401 as a value with sessionKept and no refresh", async () => {
    const { deps, ctx, call, redis, sessionId, cookies } = await setup();
    call.mockRejectedValueOnce(new ApiClientError(401, "Invalid credentials"));
    const result = await callAsSession(deps, ctx, "/api/app/me/reauth", "post", { body: { password: "bad" }, keepSessionOn401: true });
    expect(result).toMatchObject({ ok: false, status: 401, sessionKept: true });
    expect(redis.data.has(sessionKey(sessionId))).toBe(true);
    expect(cookies.clear).not.toHaveBeenCalled();
    expect(deps.refresh).not.toHaveBeenCalled();
  });
});

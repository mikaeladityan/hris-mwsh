// T11 (session persistence): a 401 refreshes once and retries once; the browser user agent is forwarded.
// SP-BR12, SP-BR16, SP-BR24; SP-AC12 (BFF side), SP-AC25.
import { describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { callAsSession, callRawAsSession, openActAs, type SessionCallContext, type SessionCallDeps } from "@/lib/session-call.server";
import { createSessionStore, SessionError, sessionKey, type SessionData, type SessionTokens } from "@/lib/session.server";
import { createFakeRedis } from "./session.fixtures";

const NOW = 1_000_000;
const WEEK_MS = 7 * 24 * 3_600_000;

const baseSession = (extra: Partial<SessionData> = {}): SessionData => ({
  accountId: "22222222-2222-4222-8222-222222222222",
  accessToken: "access-1",
  refreshToken: "refresh-1",
  accessExpiresAt: NOW + 600_000,
  refreshExpiresAt: NOW + WEEK_MS,
  ...extra,
});

const fresh: SessionTokens = {
  accessToken: "access-2",
  refreshToken: "refresh-2",
  accessExpiresAt: NOW + 900_000,
  refreshExpiresAt: NOW + WEEK_MS,
};

async function setup(extra: Partial<SessionData> = {}) {
  const redis = createFakeRedis(() => NOW);
  const store = createSessionStore(redis, { now: () => NOW, lockWaitMs: 1 });
  const session = baseSession(extra);
  const sessionId = await store.create(session);
  const call = vi.fn();
  const refresh = vi.fn<(token: string, attemptId: string) => Promise<SessionTokens>>();
  const cookies = { write: vi.fn(), clear: vi.fn() };
  const deps: SessionCallDeps = { api: { call, callRaw: vi.fn() } as never, store, cookies, now: () => NOW, refresh };
  const ctx: SessionCallContext = { sessionId, session, clientIp: "203.0.113.7", clientUserAgent: "Mozilla/5.0 (iPhone)" };
  return { redis, store, call, refresh, cookies, deps, ctx, sessionId };
}

const unauthorized = () => new ApiClientError(401, "Unauthorized");

describe("401 then refresh once then retry once (SP-BR12, SP-AC12 BFF side)", () => {
  it("refreshes the session, retries the same call with the new token, and returns 200 data", async () => {
    const { deps, ctx, call, refresh, store, sessionId, cookies } = await setup();
    call.mockRejectedValueOnce(unauthorized()).mockResolvedValueOnce({ account: { id: "me" } });
    refresh.mockResolvedValueOnce(fresh);

    const result = await callAsSession(deps, ctx, "/api/app/me", "get", {});

    expect(result).toEqual({ ok: true, data: { account: { id: "me" } } });
    expect(refresh).toHaveBeenCalledTimes(1);
    expect(refresh.mock.calls[0]?.[0]).toBe("refresh-1");
    expect(call).toHaveBeenCalledTimes(2);
    expect(call.mock.calls[0]?.[2]).toMatchObject({ accessToken: "access-1" });
    expect(call.mock.calls[1]?.[2]).toMatchObject({ accessToken: "access-2" });
    expect((await store.read(sessionId))?.refreshToken).toBe("refresh-2");
    expect(cookies.clear).not.toHaveBeenCalled();
  });

  it("ends the session when the retry gets a second 401 (no third call)", async () => {
    const { deps, ctx, call, refresh, redis, sessionId, cookies } = await setup();
    call.mockRejectedValueOnce(unauthorized()).mockRejectedValueOnce(unauthorized());
    refresh.mockResolvedValueOnce(fresh);

    const result = await callAsSession(deps, ctx, "/api/app/me", "get", {});

    expect(result).toMatchObject({ ok: false, status: 401 });
    expect(call).toHaveBeenCalledTimes(2);
    expect(refresh).toHaveBeenCalledTimes(1);
    expect(redis.data.has(sessionKey(sessionId))).toBe(false);
    expect(cookies.clear).toHaveBeenCalledTimes(1);
  });

  it("answers 401 with the reason code and clears the cookie when the refresh is rejected", async () => {
    const { deps, ctx, call, refresh, redis, sessionId, cookies } = await setup();
    call.mockRejectedValueOnce(unauthorized());
    refresh.mockRejectedValueOnce(new ApiClientError(401, "Session idle", { code: "SESSION_IDLE_EXPIRED" }));

    const result = await callAsSession(deps, ctx, "/api/app/me", "get", {});

    expect(result).toMatchObject({ ok: false, status: 401, body: { code: "SESSION_IDLE_EXPIRED" } });
    expect(call).toHaveBeenCalledTimes(1);
    expect(redis.data.has(sessionKey(sessionId))).toBe(false);
    expect(cookies.clear).toHaveBeenCalledTimes(1);
  });

  it("answers 503 SESSION_BUSY and keeps the session and the cookie when the refresh fails on the network (SP-AC9)", async () => {
    const { deps, ctx, call, refresh, redis, sessionId, cookies } = await setup();
    call.mockRejectedValueOnce(unauthorized());
    refresh.mockRejectedValue(new TypeError("fetch failed"));

    const result = await callAsSession(deps, ctx, "/api/app/me", "get", {});

    expect(result).toMatchObject({ ok: false, status: 503, body: { code: "SESSION_BUSY" } });
    expect(redis.data.has(sessionKey(sessionId))).toBe(true);
    expect(cookies.clear).not.toHaveBeenCalled();
  });

  it("skips the refresh when another call refreshed already (the stored token differs): it retries with the stored token (SP-BR24)", async () => {
    const { deps, ctx, call, refresh, redis, sessionId } = await setup();
    // Another tab refreshed between our call and our 401: the record under the same ID holds the new tokens.
    await redis.set(sessionKey(sessionId), JSON.stringify({ ...baseSession(), ...fresh }), "EX", 3600);
    call.mockRejectedValueOnce(unauthorized()).mockResolvedValueOnce({ ok: 1 });
    const result = await callAsSession(deps, ctx, "/api/app/me", "get", {});
    expect(result).toEqual({ ok: true, data: { ok: 1 } });
    expect(refresh).not.toHaveBeenCalled();
    expect(call.mock.calls[1]?.[2]).toMatchObject({ accessToken: "access-2" });
  });

  it("two parallel calls that both got a 401 reach the refresh once and both retry with the new token (SP-AC25)", async () => {
    const { deps, ctx, call, refresh } = await setup();
    let release: () => void = () => undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    refresh.mockImplementation(async () => {
      await gate;
      return fresh;
    });
    call.mockImplementation(async (_path: string, _method: string, options: { accessToken?: string }) => {
      if (options.accessToken === "access-1") throw unauthorized();
      return { token: options.accessToken };
    });

    const a = callAsSession(deps, ctx, "/api/app/me", "get", {});
    const b = callAsSession(deps, ctx, "/api/app/me", "get", {});
    await new Promise((resolve) => setTimeout(resolve, 10));
    release();
    const [first, second] = await Promise.all([a, b]);

    expect(refresh).toHaveBeenCalledTimes(1);
    expect(first).toEqual({ ok: true, data: { token: "access-2" } });
    expect(second).toEqual({ ok: true, data: { token: "access-2" } });
  });

  it("does not refresh for a call that sets keepSessionOn401 (a refused business action)", async () => {
    const { deps, ctx, call, refresh } = await setup();
    call.mockRejectedValueOnce(new ApiClientError(401, "Current password is incorrect"));
    const result = await callAsSession(deps, ctx, "/api/app/me/password", "patch", { tokenKind: "own", keepSessionOn401: true });
    expect(result).toMatchObject({ ok: false, status: 401, sessionKept: true });
    expect(refresh).not.toHaveBeenCalled();
  });

  it("does not refresh for a 401 of the act-as token: only the act-as state ends", async () => {
    const { deps, ctx, call, refresh } = await setup({ actAs: { accessToken: "act-as", accessExpiresAt: NOW + 300_000, targetAccountId: "t-1" } });
    call.mockRejectedValueOnce(unauthorized());
    const result = await callAsSession(deps, { ...ctx, session: { ...ctx.session, actAs: { accessToken: "act-as", accessExpiresAt: NOW + 300_000, targetAccountId: "t-1" } } }, "/api/app/users", "get", {});
    expect(result).toMatchObject({ ok: false, status: 401, body: { code: "ACT_AS_ENDED" } });
    expect(refresh).not.toHaveBeenCalled();
  });

  it("refreshes and retries a file answer the same way", async () => {
    const { deps, ctx, refresh } = await setup();
    const callRaw = vi.fn().mockRejectedValueOnce(unauthorized()).mockResolvedValueOnce(new Response("A\r\n"));
    deps.api = { call: vi.fn(), callRaw } as never;
    refresh.mockResolvedValueOnce(fresh);
    const result = await callRawAsSession(deps, ctx, "/api/app/users", "get");
    expect(result.ok).toBe(true);
    expect(callRaw.mock.calls[1]?.[2]).toMatchObject({ accessToken: "access-2" });
  });
});

describe("act-as start refreshes a role-stale own token (retro s19-F1, SP-BR12)", () => {
  const actAsAnswer = {
    tokens: { accessToken: "act-token", accessTokenExpiresIn: 900 },
    target: { id: "target-1", email: "t@example.test", name: "Target" },
    started_at: "2026-12-24T00:00:00Z",
    expires_at: "2026-12-24T01:00:00Z",
  };

  it("refreshes once, retries with the new token, rotates the ID, and keeps the session", async () => {
    const { deps, ctx, call, refresh, cookies, store } = await setup();
    call.mockRejectedValueOnce(unauthorized()).mockResolvedValueOnce(actAsAnswer);
    refresh.mockResolvedValueOnce(fresh);

    const result = await openActAs(deps, ctx, { kind: "start", targetAccountId: "target-1" });

    expect(result).toMatchObject({ ok: true });
    expect(refresh).toHaveBeenCalledTimes(1);
    expect(call.mock.calls[1]?.[2]).toMatchObject({ accessToken: "access-2" });
    expect(cookies.clear).not.toHaveBeenCalled();
    const [newId] = cookies.write.mock.calls[0] as [string];
    // The new ID holds the refreshed tokens and the act-as state.
    expect(await store.read(newId)).toMatchObject({ refreshToken: "refresh-2", actAs: { targetAccountId: "target-1" } });
  });
});

describe("a failed reason read keeps the cookie (retro s19-F6, SP-BR23)", () => {
  it("answers 503 SESSION_UNAVAILABLE when the reason of an ended session cannot be read", async () => {
    const { deps, ctx, call, cookies, store } = await setup();
    call.mockRejectedValueOnce(unauthorized());
    deps.store = {
      ...store,
      withFreshTokens: async () => null,
      endedReason: async () => {
        throw new SessionError(503, "Layanan sesi tidak tersedia", "SESSION_UNAVAILABLE");
      },
    };

    const result = await callAsSession(deps, ctx, "/api/app/me", "get", {});

    expect(result).toMatchObject({ ok: false, status: 503, body: { code: "SESSION_UNAVAILABLE" } });
    expect(cookies.clear).not.toHaveBeenCalled();
  });
});

describe("the browser user agent is forwarded (api.md OI3)", () => {
  it("sends clientUserAgent to the API client with the client IP", async () => {
    const { deps, ctx, call } = await setup();
    call.mockResolvedValueOnce({});
    await callAsSession(deps, ctx, "/api/app/me", "get", {});
    expect(call.mock.calls[0]?.[2]).toMatchObject({ clientIp: "203.0.113.7", clientUserAgent: "Mozilla/5.0 (iPhone)" });
  });
});

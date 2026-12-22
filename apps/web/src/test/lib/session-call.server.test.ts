import { describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { ApiPathError } from "@/lib/api.server";
import { ACT_AS_ENDED_CODE } from "@/lib/bff-result";
import { callAsSession, callRawAsSession, closeActAs, openActAs, type SessionCallContext, type SessionCallDeps } from "@/lib/session-call.server";
import { createSessionStore, sessionKey, type SessionData } from "@/lib/session.server";
import { createFakeRedis } from "./session.fixtures";

const NOW = 1_000_000;
const OWN = "own-access-token";
const ACT_AS = "act-as-access-token";
const TARGET = { id: "11111111-1111-4111-8111-111111111111", email: "target@example.test", name: "Target" };

const baseSession = (extra: Partial<SessionData> = {}): SessionData => ({
  accountId: "22222222-2222-4222-8222-222222222222",
  accessToken: OWN,
  refreshToken: "refresh-token",
  accessExpiresAt: NOW + 600_000,
  refreshExpiresAt: NOW + 3_600_000,
  ...extra,
});

async function setup(extra: Partial<SessionData> = {}) {
  const redis = createFakeRedis(() => NOW);
  const store = createSessionStore(redis, { now: () => NOW });
  const session = baseSession(extra);
  const sessionId = await store.create(session);
  const call = vi.fn();
  const cookies = { write: vi.fn(), clear: vi.fn() };
  const deps: SessionCallDeps = { api: { call } as never, store, cookies, now: () => NOW };
  const ctx: SessionCallContext = { sessionId, session, clientIp: "203.0.113.7" };
  return { redis, store, call, cookies, deps, ctx, sessionId };
}

const withActAs = { actAs: { accessToken: ACT_AS, accessExpiresAt: NOW + 300_000, targetAccountId: TARGET.id } };

describe("callRawAsSession: a file answer in the name of the session", () => {
  it("sends the effective token and the client IP, and returns the response", async () => {
    const { deps, ctx } = await setup(withActAs);
    const callRaw = vi.fn().mockResolvedValueOnce(new Response("A\r\n"));
    deps.api = { call: vi.fn(), callRaw } as never;
    const result = await callRawAsSession(deps, ctx, "/api/app/users", "get");
    expect(result.ok).toBe(true);
    expect(callRaw).toHaveBeenCalledWith("/api/app/users", "get", { accessToken: ACT_AS, clientIp: "203.0.113.7" });
  });

  it("returns a failure as a value and ends the session on a 401 for the own token", async () => {
    const { deps, ctx, cookies, redis, sessionId } = await setup();
    deps.api = { call: vi.fn(), callRaw: vi.fn().mockRejectedValueOnce(new ApiClientError(401, "Unauthorized")) } as never;
    const result = await callRawAsSession(deps, ctx, "/api/app/users", "get");
    expect(result).toMatchObject({ ok: false, status: 401 });
    expect(cookies.clear).toHaveBeenCalledTimes(1);
    expect(await redis.get(sessionKey(sessionId))).toBeNull();
  });

  it("returns a 403 permission failure and keeps the session", async () => {
    const { deps, ctx, cookies } = await setup();
    deps.api = { call: vi.fn(), callRaw: vi.fn().mockRejectedValueOnce(new ApiClientError(403, "Forbidden")) } as never;
    const result = await callRawAsSession(deps, ctx, "/api/app/users", "get");
    expect(result).toMatchObject({ ok: false, status: 403, message: "Forbidden" });
    expect(cookies.clear).not.toHaveBeenCalled();
  });

  it("rethrows an error that is not an ApiClientError", async () => {
    const { deps, ctx } = await setup();
    deps.api = { call: vi.fn(), callRaw: vi.fn().mockRejectedValueOnce(new ApiPathError("bad")) } as never;
    await expect(callRawAsSession(deps, ctx, "/api/app/users", "get")).rejects.toBeInstanceOf(ApiPathError);
  });
});

describe("callAsSession: the token of a call", () => {
  it("sends the own token and the client IP when no act-as session is open", async () => {
    const { deps, ctx, call } = await setup();
    call.mockResolvedValueOnce({ items: [] });
    const result = await callAsSession(deps, ctx, "/api/app/users", "get", { query: { page: 1 } });
    expect(result).toEqual({ ok: true, data: { items: [] } });
    expect(call).toHaveBeenCalledWith("/api/app/users", "get", {
      query: { page: 1 },
      accessToken: OWN,
      clientIp: "203.0.113.7",
    });
  });

  it("sends the act-as token while an act-as session is open", async () => {
    const { deps, ctx, call } = await setup(withActAs);
    call.mockResolvedValueOnce({ items: [] });
    await callAsSession(deps, ctx, "/api/app/users", "get", {});
    expect(call.mock.calls[0]?.[2]).toMatchObject({ accessToken: ACT_AS });
  });

  it("sends the own token for a call that asks for it, also during act-as (A1)", async () => {
    const { deps, ctx, call } = await setup(withActAs);
    call.mockResolvedValueOnce({ can_start: true, session: null });
    await callAsSession(deps, ctx, "/api/app/me/act-as", "get", { tokenKind: "own" });
    const options = call.mock.calls[0]?.[2] as Record<string, unknown>;
    expect(options.accessToken).toBe(OWN);
    expect(options).not.toHaveProperty("tokenKind");
  });
});

describe("callAsSession: a failed call is a value", () => {
  it("returns the status, message, and body of an API error and keeps the session", async () => {
    const { deps, ctx, call, redis, cookies } = await setup();
    call.mockRejectedValueOnce(new ApiClientError(403, "Permission required: user:read", { code: "FORBIDDEN" }));
    const result = await callAsSession(deps, ctx, "/api/app/users", "get", {});
    expect(result).toEqual({ ok: false, status: 403, message: "Permission required: user:read", body: { code: "FORBIDDEN" } });
    expect(redis.data.has(sessionKey(ctx.sessionId))).toBe(true);
    expect(cookies.clear).not.toHaveBeenCalled();
  });

  it("deletes the session and clears the cookie when the own token gets a 401", async () => {
    const { deps, ctx, call, redis, cookies } = await setup();
    call.mockRejectedValueOnce(new ApiClientError(401, "Unauthorized"));
    const result = await callAsSession(deps, ctx, "/api/app/users", "get", {});
    expect(result).toMatchObject({ ok: false, status: 401 });
    expect(redis.data.has(sessionKey(ctx.sessionId))).toBe(false);
    expect(cookies.clear).toHaveBeenCalledTimes(1);
  });

  it("keeps the session and the cookie on a 401 of a call that sets keepSessionOn401 (wrong current password)", async () => {
    const { deps, ctx, call, redis, cookies } = await setup();
    call.mockRejectedValueOnce(new ApiClientError(401, "Current password is incorrect"));
    const result = await callAsSession(deps, ctx, "/api/app/me/password", "patch", {
      tokenKind: "own",
      keepSessionOn401: true,
    });
    expect(result).toEqual({ ok: false, status: 401, message: "Current password is incorrect", sessionKept: true });
    expect(redis.data.has(sessionKey(ctx.sessionId))).toBe(true);
    expect(cookies.clear).not.toHaveBeenCalled();
    expect(call.mock.calls[0]?.[2]).not.toHaveProperty("keepSessionOn401");
  });

  it("deletes the session when the account is not active", async () => {
    const { deps, ctx, call, redis, cookies } = await setup();
    call.mockRejectedValueOnce(new ApiClientError(403, "Account is not active"));
    await callAsSession(deps, ctx, "/api/app/users", "get", {});
    expect(redis.data.has(sessionKey(ctx.sessionId))).toBe(false);
    expect(cookies.clear).toHaveBeenCalledTimes(1);
  });

  it("ends only the act-as state when the act-as token gets a 401, under a new session ID", async () => {
    const { deps, ctx, call, redis, cookies, store } = await setup(withActAs);
    call.mockRejectedValueOnce(new ApiClientError(401, "Unauthorized"));
    const result = await callAsSession(deps, ctx, "/api/app/users", "get", {});
    expect(result).toMatchObject({ ok: false, status: 401, body: { code: ACT_AS_ENDED_CODE } });
    expect(cookies.clear).not.toHaveBeenCalled();
    expect(redis.ttlMs.get(sessionKey(ctx.sessionId))).toBe(15_000); // grace key, not DEL (finding 7)
    const newId = cookies.write.mock.calls[0]?.[0] as string;
    expect(newId).not.toBe(ctx.sessionId);
    const kept = await store.read(newId);
    expect(kept?.accessToken).toBe(OWN);
    expect(kept?.actAs).toBeUndefined();
  });

  it("rethrows an error that is not an API answer (a path outside the contract)", async () => {
    const { deps, ctx, call } = await setup();
    call.mockRejectedValueOnce(new ApiPathError("Path is not in the API contract"));
    await expect(callAsSession(deps, ctx, "/api/app/users", "get", {})).rejects.toBeInstanceOf(ApiPathError);
  });
});

describe("openActAs (ADR 0033 §3, §7, AC3, AC14)", () => {
  const answer = {
    tokens: { accessToken: ACT_AS, accessTokenExpiresIn: 300 },
    started_at: "2026-12-21T01:00:00.000Z",
    expires_at: "2026-12-21T01:05:00.000Z",
    target: TARGET,
  };

  it("starts with the own token, stores the act-as token in Redis, and rotates the session ID", async () => {
    const { deps, ctx, call, redis, cookies, store } = await setup();
    call.mockResolvedValueOnce(answer);
    const result = await openActAs(deps, ctx, { kind: "start", targetAccountId: TARGET.id });

    expect(call).toHaveBeenCalledWith("/api/app/me/act-as/session", "post", {
      clientIp: "203.0.113.7",
      accessToken: OWN,
      body: { target_account_id: TARGET.id },
    });
    const newId = cookies.write.mock.calls[0]?.[0] as string;
    expect(newId).not.toBe(ctx.sessionId);
    expect(redis.ttlMs.get(sessionKey(ctx.sessionId))).toBe(15_000);
    const stored = await store.read(newId);
    expect(stored?.actAs).toEqual({ accessToken: ACT_AS, accessExpiresAt: NOW + 300_000, targetAccountId: TARGET.id });
    expect(stored?.accessToken).toBe(OWN);
    expect(cookies.write.mock.calls[0]?.[1]).toBe(3600);

    // The browser gets the target and the dates and no token (BR2, AC3).
    expect(result).toEqual({ ok: true, data: { target: TARGET, started_at: answer.started_at, expires_at: answer.expires_at } });
    expect(JSON.stringify(result)).not.toContain(ACT_AS);
  });

  it("resumes through the resume path and stores the new act-as token the same way", async () => {
    const { deps, ctx, call, cookies, store } = await setup();
    call.mockResolvedValueOnce(answer);
    await openActAs(deps, ctx, { kind: "resume" });
    expect(call).toHaveBeenCalledWith("/api/app/me/act-as/session/resume", "post", { clientIp: "203.0.113.7", accessToken: OWN });
    const stored = await store.read(cookies.write.mock.calls[0]?.[0] as string);
    expect(stored?.actAs?.accessToken).toBe(ACT_AS);
  });

  it("returns the API failure and keeps the session ID when the start is refused", async () => {
    const { deps, ctx, call, cookies, redis } = await setup();
    call.mockRejectedValueOnce(new ApiClientError(403, "Not allowed", { code: "ACT_AS_FORBIDDEN" }));
    const result = await openActAs(deps, ctx, { kind: "start", targetAccountId: TARGET.id });
    expect(result).toMatchObject({ ok: false, status: 403 });
    expect(cookies.write).not.toHaveBeenCalled();
    expect(redis.data.has(sessionKey(ctx.sessionId))).toBe(true);
  });
});

describe("closeActAs (ADR 0033 §7, AC14)", () => {
  it("ends the session of the act-as token, drops the state, and rotates the session ID", async () => {
    const { deps, ctx, call, redis, cookies, store } = await setup(withActAs);
    call.mockResolvedValueOnce({ ended: true });
    const result = await closeActAs(deps, ctx);

    expect(call).toHaveBeenCalledWith("/api/app/me/act-as/session", "delete", { clientIp: "203.0.113.7", accessToken: ACT_AS });
    expect(result).toEqual({ ok: true, data: { ended: true } });
    expect(redis.ttlMs.get(sessionKey(ctx.sessionId))).toBe(15_000);
    const newId = cookies.write.mock.calls[0]?.[0] as string;
    expect(newId).not.toBe(ctx.sessionId);
    const kept = await store.read(newId);
    expect(kept?.actAs).toBeUndefined();
    expect(kept?.accessToken).toBe(OWN);
  });

  it("drops the state also when the API call fails", async () => {
    const { deps, ctx, call, cookies, store } = await setup(withActAs);
    call.mockRejectedValueOnce(new ApiClientError(401, "Unauthorized"));
    const result = await closeActAs(deps, ctx);
    expect(result).toEqual({ ok: true, data: { ended: true } });
    const kept = await store.read(cookies.write.mock.calls[0]?.[0] as string);
    expect(kept?.actAs).toBeUndefined();
  });

  it("calls the API with the own token and keeps the session ID when no act-as state exists", async () => {
    const { deps, ctx, call, cookies } = await setup();
    call.mockResolvedValueOnce({ ended: false });
    const result = await closeActAs(deps, ctx);
    expect(call.mock.calls[0]?.[2]).toMatchObject({ accessToken: OWN });
    expect(result).toEqual({ ok: true, data: { ended: false } });
    expect(cookies.write).not.toHaveBeenCalled();
  });
});

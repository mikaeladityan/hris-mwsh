// T11 (session persistence): sign-in cookie lifetime, fail-closed sign-in, the refresh body with attemptId, the forwarded user agent.
// SP-BR15, SP-BR23, SP-BR6; SP-AC23 (sign-in side), SP-AB5, SP-AB17.
import { describe, expect, it, vi } from "vitest";
import type { ApiClient } from "@/lib/api.server";
import { ApiClientError } from "@/lib/api-error";
import { createSessionStore, type RedisLike, type SessionData } from "@/lib/session.server";
import { loadShellSession, signIn, type AuthSessionDeps } from "@/features/auth/auth-session.server";
import { createFakeRedis } from "../lib/session.fixtures";

const NOW = 1_800_000_000_000;
const DAY = 86_400;

const USER = {
  id: "acc-1",
  email: "mika@example.com",
  status: "ACTIVE" as const,
  role: "staff",
  position: { name: "Staf", slug: "staf" },
  division: { name: "HR", slug: "hr" },
  permissions: ["user:read"],
  is_system: false,
  profile: { first_name: "Mika", last_name: null, photo: null },
};

const answer = (over: Record<string, unknown> = {}) => ({
  user: USER,
  accessToken: "ACCESS",
  refreshToken: "REFRESH",
  accessTokenExpiresIn: 900,
  refreshTokenExpiresIn: 7 * DAY,
  sessionExpiresIn: 90 * DAY,
  ...over,
});

function setup(handler: (path: string, options: Record<string, unknown>) => unknown, redisOverride?: RedisLike) {
  const redis = redisOverride ?? createFakeRedis(() => NOW);
  const store = createSessionStore(redis, { now: () => NOW, lockWaitMs: 1 });
  const call = vi.fn(async (path: string, _method: string, options: Record<string, unknown>) => handler(path, options));
  let cookie: string | undefined;
  const cookies = {
    read: () => cookie,
    write: vi.fn((id: string, _maxAge: number) => {
      cookie = id;
    }),
    clear: vi.fn(() => {
      cookie = undefined;
    }),
  };
  const deps: AuthSessionDeps = {
    store,
    api: { call } as unknown as ApiClient,
    cookies,
    clientIp: "203.0.113.9",
    clientUserAgent: "Mozilla/5.0 (Linux; Android 14) Chrome/126",
    now: () => NOW,
  };
  return { deps, call, cookies, store, setCookie: (v: string | undefined) => (cookie = v) };
}

describe("cookie Max-Age (SP-BR15, L1)", () => {
  it("uses sessionExpiresIn (the time to the absolute end), not the refresh token life", async () => {
    const { deps, cookies } = setup(() => answer());
    await signIn(deps, { identifier: "mika@example.com", password: "pw" });
    expect(cookies.write.mock.calls[0]?.[1]).toBe(90 * DAY);
  });

  it("falls back to refreshTokenExpiresIn when the API answer has no sessionExpiresIn (rollout order N1)", async () => {
    const { deps, cookies } = setup(() => answer({ sessionExpiresIn: undefined }));
    await signIn(deps, { identifier: "mika@example.com", password: "pw" });
    expect(cookies.write.mock.calls[0]?.[1]).toBe(7 * DAY);
  });

  it("keeps the Redis key TTL at the refresh token expiry, which is inside the absolute end", async () => {
    const redis = createFakeRedis(() => NOW);
    const { deps, cookies, store } = setup(() => answer(), redis);
    await signIn(deps, { identifier: "mika@example.com", password: "pw" });
    const id = cookies.write.mock.calls[0]?.[0] as string;
    expect((await store.read(id))?.refreshExpiresAt).toBe(NOW + 7 * DAY * 1000);
    expect([...redis.ttlMs.values()]).toContain(7 * DAY * 1000);
  });
});

describe("sign-in forwards the browser user agent", () => {
  it("sends clientUserAgent with the login call (the device label is made from it)", async () => {
    const { deps, call } = setup(() => answer());
    await signIn(deps, { identifier: "mika@example.com", password: "pw" });
    expect(call.mock.calls[0]?.[2]).toMatchObject({ clientUserAgent: "Mozilla/5.0 (Linux; Android 14) Chrome/126" });
  });
});

describe("sign-in fails closed when Redis is unreachable (SP-BR23, SP-AC23, SP-AB17)", () => {
  const brokenRedis = (): RedisLike => {
    const boom = () => Promise.reject(new Error("ECONNREFUSED"));
    return { get: boom, set: boom as RedisLike["set"], expire: boom, del: boom, eval: boom };
  };

  it("answers 503 SESSION_UNAVAILABLE and sets no cookie", async () => {
    const { deps, cookies } = setup(() => answer(), brokenRedis());
    const result = await signIn(deps, { identifier: "mika@example.com", password: "pw" });
    expect(result).toMatchObject({ ok: false, status: 503, code: "SESSION_UNAVAILABLE" });
    expect(cookies.write).not.toHaveBeenCalled();
  });

  // Retro s16-F1, SP-AC23: with Redis down at the start, the API gets no call at all. A right password must not create
  // an API session that nobody can use.
  it("makes no API call, for a right and for a wrong password", async () => {
    const right = setup(() => answer(), brokenRedis());
    const wrong = setup(() => {
      throw new ApiClientError(401, "Invalid credentials");
    }, brokenRedis());

    const rightResult = await signIn(right.deps, { identifier: "mika@example.com", password: "pw" });
    const wrongResult = await signIn(wrong.deps, { identifier: "mika@example.com", password: "bad" });

    expect(rightResult).toMatchObject({ ok: false, status: 503, code: "SESSION_UNAVAILABLE" });
    expect(wrongResult).toMatchObject({ ok: false, status: 503, code: "SESSION_UNAVAILABLE" });
    expect(right.call).not.toHaveBeenCalled();
    expect(wrong.call).not.toHaveBeenCalled();
  });

  // Redis answers a read and then fails the write: the API session exists, so the BFF ends it (best effort).
  const writeFailsRedis = (): RedisLike => {
    const base = createFakeRedis(() => NOW);
    const boom = () => Promise.reject(new Error("READONLY"));
    return { ...base, set: boom as RedisLike["set"] };
  };

  it("ends the API session that no BFF holds: a best-effort logout with the new refresh token (review F1)", async () => {
    const { deps, call } = setup((path) => (path === "/api/auth/logout" ? {} : answer()), writeFailsRedis());
    await signIn(deps, { identifier: "mika@example.com", password: "pw" });
    const logout = call.mock.calls.find((c) => c[0] === "/api/auth/logout");
    expect(logout?.[2]).toMatchObject({ body: { refreshToken: "REFRESH" } });
  });

  it("keeps the 503 answer when that logout fails too", async () => {
    const { deps } = setup((path) => {
      if (path === "/api/auth/logout") throw new TypeError("fetch failed");
      return answer();
    }, writeFailsRedis());
    const result = await signIn(deps, { identifier: "mika@example.com", password: "pw" });
    expect(result).toMatchObject({ ok: false, status: 503, code: "SESSION_UNAVAILABLE" });
  });

  it("returns no token in the failure value", async () => {
    const { deps } = setup(() => answer(), brokenRedis());
    const result = await signIn(deps, { identifier: "mika@example.com", password: "pw" });
    expect(JSON.stringify(result)).not.toContain("ACCESS");
    expect(JSON.stringify(result)).not.toContain("REFRESH");
  });
});

describe("the shell refresh sends attemptId and the user agent (SP-BR6)", () => {
  const expired = (over: Partial<SessionData> = {}): SessionData => ({
    accountId: "acc-1",
    accessToken: "OLD-ACCESS",
    refreshToken: "OLD-REFRESH",
    accessExpiresAt: NOW + 1_000,
    refreshExpiresAt: NOW + 7 * DAY * 1000,
    ...over,
  });

  it("sends a 32-hex attemptId in the refresh body, with the refresh token", async () => {
    const { deps, call, store, setCookie } = setup((path) => (path === "/api/auth/refresh" ? answer({ accessToken: "NEW-ACCESS", refreshToken: "NEW-REFRESH" }) : { account: { id: "acc-1" } }));
    setCookie(await store.create(expired()));
    await loadShellSession(deps);
    const refreshCall = call.mock.calls.find((c) => c[0] === "/api/auth/refresh");
    const body = refreshCall?.[2].body as { refreshToken: string; attemptId: string };
    expect(body.refreshToken).toBe("OLD-REFRESH");
    expect(body.attemptId).toMatch(/^[0-9a-f]{32}$/);
    expect(refreshCall?.[2]).toMatchObject({ clientUserAgent: "Mozilla/5.0 (Linux; Android 14) Chrome/126" });
  });

  it("keeps the cookie and throws 503 when the API is unreachable at refresh (the session is not destroyed)", async () => {
    const { deps, store, cookies, setCookie } = setup((path) => {
      if (path === "/api/auth/refresh") throw new TypeError("fetch failed");
      return {};
    });
    const id = await store.create(expired());
    setCookie(id);
    await expect(loadShellSession(deps)).rejects.toMatchObject({ status: 503, code: "SESSION_BUSY" });
    expect(cookies.clear).not.toHaveBeenCalled();
    expect(await store.read(id)).not.toBeNull();
  });

  it("returns anonymous with the reason notice when the refresh answers 401 with a reason", async () => {
    const { deps, store, cookies, setCookie } = setup((path) => {
      if (path === "/api/auth/refresh") throw new ApiClientError(401, "Session idle", { code: "SESSION_IDLE_EXPIRED" });
      return {};
    });
    setCookie(await store.create(expired()));
    const result = await loadShellSession(deps);
    expect(result).toEqual({ status: "anonymous", notice: "idle" });
    expect(cookies.clear).toHaveBeenCalledTimes(1);
  });
});

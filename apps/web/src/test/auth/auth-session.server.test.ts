import { describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ApiClient } from "@/lib/api.server";
import { createSessionStore, DESTROY_SESSION_SCRIPT, requireSession, SessionError, type SessionData } from "@/lib/session.server";
import { loadShellSession, signIn, signOut, type AuthSessionDeps } from "@/features/auth/auth-session.server";
import { createFakeRedis } from "../lib/session.fixtures";

const NOW = 1_800_000_000_000;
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

const AUTH_SESSION = {
  user: USER,
  accessToken: "ACCESS-TOKEN-SECRET",
  refreshToken: "REFRESH-TOKEN-SECRET",
  accessTokenExpiresIn: 900,
  refreshTokenExpiresIn: 604_800,
};

type Call = { path: string; method: string; accessToken?: string; body?: unknown };

function setup(handler: (call: Call) => unknown = () => ({})) {
  const ops: string[] = [];
  const calls: Call[] = [];
  const redis = createFakeRedis(() => NOW);
  const realDel = redis.del.bind(redis);
  redis.del = async (key: string) => {
    ops.push(`redis.del:${key.includes("lock") ? "lock" : "session"}`);
    return realDel(key);
  };
  // The logout deletes the session by the destroy script (retro s3-F1): that is the `redis.del:session` op.
  const realEval = redis.eval.bind(redis);
  redis.eval = async (script: string, numKeys: number, ...args: string[]) => {
    if (script === DESTROY_SESSION_SCRIPT) ops.push("redis.del:session");
    return realEval(script, numKeys, ...args);
  };
  const store = createSessionStore(redis, { now: () => NOW, lockWaitMs: 1 });
  const api = {
    call: vi.fn(async (path: string, method: string, options: { accessToken?: string; body?: unknown }) => {
      const call = { path, method, accessToken: options.accessToken, body: options.body };
      calls.push(call);
      ops.push(`api:${method} ${path}`);
      return handler(call);
    }),
  } as unknown as ApiClient;
  let cookie: string | undefined;
  const cookies = {
    read: () => cookie,
    write: vi.fn((id: string, maxAge: number) => {
      ops.push("cookie.write");
      cookie = id;
      void maxAge;
    }),
    clear: vi.fn(() => {
      ops.push("cookie.clear");
      cookie = undefined;
    }),
  };
  const warn = vi.fn();
  const deps: AuthSessionDeps = { store, api, cookies, clientIp: "203.0.113.9", now: () => NOW, warn };
  return { deps, ops, calls, redis, store, cookies, warn, setCookie: (v: string | undefined) => (cookie = v) };
}

const sessionOf = (over: Partial<SessionData> = {}): SessionData => ({
  accountId: "acc-1",
  accessToken: "ACCESS-TOKEN-SECRET",
  refreshToken: "REFRESH-TOKEN-SECRET",
  accessExpiresAt: NOW + 900_000,
  refreshExpiresAt: NOW + 604_800_000,
  ...over,
});

describe("signIn (ADR 0033 §2, §7; BR2, BR12; AC3, AC14)", () => {
  it("returns only the user to the browser and sets only the session cookie", async () => {
    const { deps, cookies } = setup(() => AUTH_SESSION);
    const result = await signIn(deps, { identifier: "mika@example.com", password: "pw" });

    expect(result).toEqual({ ok: true, user: USER });
    const text = JSON.stringify(result);
    expect(text).not.toContain("ACCESS-TOKEN-SECRET");
    expect(text).not.toContain("REFRESH-TOKEN-SECRET");
    expect(cookies.write).toHaveBeenCalledTimes(1);
    const [id, maxAge] = cookies.write.mock.calls[0];
    expect(id).toMatch(/^[0-9a-f]{64}$/);
    expect(maxAge).toBe(604_800);
  });

  it("keeps the tokens in Redis under the hash of the ID", async () => {
    const { deps, store, cookies } = setup(() => AUTH_SESSION);
    await signIn(deps, { identifier: "mika@example.com", password: "pw" });
    const id = cookies.write.mock.calls[0][0];
    expect(await store.read(id)).toMatchObject({ accountId: "acc-1", accessToken: "ACCESS-TOKEN-SECRET", refreshToken: "REFRESH-TOKEN-SECRET" });
  });

  it("calls the public login path without a Bearer token", async () => {
    const { deps, calls } = setup(() => AUTH_SESSION);
    await signIn(deps, { identifier: "mika@example.com", password: "pw" });
    expect(calls).toEqual([{ path: "/api/auth/login", method: "post", accessToken: undefined, body: { identifier: "mika@example.com", password: "pw" } }]);
  });

  it("rotates the ID when a session cookie exists: a new ID, and the old key is gone", async () => {
    const { deps, store, setCookie, cookies } = setup(() => AUTH_SESSION);
    const seeded = await store.create(sessionOf({ accountId: "someone-else" }));
    setCookie(seeded);

    await signIn(deps, { identifier: "mika@example.com", password: "pw" });

    const fresh = cookies.write.mock.calls[0][0];
    expect(fresh).not.toBe(seeded);
    expect(await store.read(seeded)).toBeNull();
    expect((await store.read(fresh))?.accountId).toBe("acc-1");
  });

  it("returns the status and message of a refused login, and sets no cookie", async () => {
    const { deps, cookies } = setup(() => {
      throw new ApiClientError(401, "Email atau kata sandi salah", { code: "UNAUTHORIZED" });
    });
    const result = await signIn(deps, { identifier: "mika@example.com", password: "bad" });
    expect(result).toEqual({ ok: false, status: 401, message: "Email atau kata sandi salah" });
    expect(cookies.write).not.toHaveBeenCalled();
  });

  it("returns a 429 so the form can show the rate limit", async () => {
    const { deps } = setup(() => {
      throw new ApiClientError(429, "Terlalu banyak percobaan", null);
    });
    expect(await signIn(deps, { identifier: "a@b.id", password: "x" })).toMatchObject({ ok: false, status: 429 });
  });

  it("rethrows an error that is not an API answer", async () => {
    const { deps } = setup(() => {
      throw new TypeError("fetch failed");
    });
    await expect(signIn(deps, { identifier: "a@b.id", password: "x" })).rejects.toBeInstanceOf(TypeError);
  });
});

describe("signOut (ADR 0033 §7, BR8, AC9)", () => {
  it("runs in order: API logout with the refresh token, then delete the Redis key, then clear the cookie", async () => {
    const { deps, ops, calls, store, setCookie } = setup(() => ({ ok: true }));
    const id = await store.create(sessionOf());
    setCookie(id);
    ops.length = 0;

    await signOut(deps);

    expect(ops).toEqual(["api:post /api/auth/logout", "redis.del:session", "cookie.clear"]);
    expect(calls[0].body).toEqual({ refreshToken: "REFRESH-TOKEN-SECRET" });
  });

  it("ends the act-as session with the act-as token first, then runs the logout steps", async () => {
    const { deps, ops, calls, store, setCookie } = setup(() => ({ ok: true }));
    const actAs = { accessToken: "ACT-AS-SECRET", accessExpiresAt: NOW + 300_000, targetAccountId: "acc-2" };
    const id = await store.create(sessionOf({ actAs }));
    setCookie(id);
    ops.length = 0;

    await signOut(deps);

    expect(ops).toEqual([
      "api:delete /api/app/me/act-as/session",
      "api:post /api/auth/logout",
      "redis.del:session",
      "cookie.clear",
    ]);
    expect(calls[0]).toMatchObject({ accessToken: "ACT-AS-SECRET" });
  });

  it("still logs out when the act-as end call fails", async () => {
    const { deps, ops, store, setCookie } = setup((call) => {
      if (call.method === "delete") throw new ApiClientError(401, "expired", null);
      return { ok: true };
    });
    const actAs = { accessToken: "ACT-AS-SECRET", accessExpiresAt: NOW - 1, targetAccountId: "acc-2" };
    const id = await store.create(sessionOf({ actAs }));
    setCookie(id);
    ops.length = 0;

    await expect(signOut(deps)).resolves.toBeUndefined();

    expect(ops).toEqual([
      "api:delete /api/app/me/act-as/session",
      "api:post /api/auth/logout",
      "redis.del:session",
      "cookie.clear",
    ]);
  });

  it("a cookie value copied before logout gets 401 after logout (AC9)", async () => {
    const { deps, store, setCookie } = setup(() => ({ ok: true }));
    const id = await store.create(sessionOf());
    setCookie(id);
    await signOut(deps);
    const refresh = vi.fn();
    await expect(requireSession(store, id, refresh)).rejects.toMatchObject({ status: 401 });
    expect(refresh).not.toHaveBeenCalled();
  });

  it("still deletes the key and clears the cookie when the API logout fails, and warns with the account ID and no token", async () => {
    const { deps, ops, store, setCookie, warn } = setup(() => {
      throw new ApiClientError(503, "down", null);
    });
    const id = await store.create(sessionOf());
    setCookie(id);
    ops.length = 0;

    await expect(signOut(deps)).resolves.toBeUndefined();

    expect(ops).toEqual(["api:post /api/auth/logout", "redis.del:session", "cookie.clear"]);
    expect(await store.read(id)).toBeNull();
    expect(warn).toHaveBeenCalledTimes(1);
    const logged = JSON.stringify(warn.mock.calls[0]);
    expect(logged).toContain("acc-1");
    expect(logged).not.toContain("TOKEN-SECRET");
  });

  it("without a session cookie it calls no API and only clears the cookie", async () => {
    const { deps, calls, cookies } = setup();
    await signOut(deps);
    expect(calls).toEqual([]);
    expect(cookies.clear).toHaveBeenCalledTimes(1);
  });

  it("for a cookie with no session it calls no API and clears the cookie", async () => {
    const { deps, calls, cookies, setCookie } = setup();
    setCookie("b".repeat(64));
    await signOut(deps);
    expect(calls).toEqual([]);
    expect(cookies.clear).toHaveBeenCalledTimes(1);
  });
});

describe("loadShellSession (BR4, BR16, AC5, AC18)", () => {
  it("rethrows a busy refresh lock (503) and keeps the cookie (T21 finding 8)", async () => {
    const { deps, cookies, setCookie } = setup();
    setCookie("a".repeat(64));
    deps.store = {
      withFreshTokens: async () => {
        throw new SessionError(503, "Sesi sedang disegarkan, coba lagi");
      },
    } as never;
    await expect(loadShellSession(deps)).rejects.toMatchObject({ status: 503 });
    expect(cookies.clear).not.toHaveBeenCalled();
  });

  it("is anonymous with no cookie and makes no API call", async () => {
    const { deps, calls } = setup();
    expect(await loadShellSession(deps)).toEqual({ status: "anonymous" });
    expect(calls).toEqual([]);
  });

  it("returns the account of /api/auth/me with the Bearer token of the session", async () => {
    const { deps, calls, store, setCookie } = setup(() => ({ account: { id: "acc-1", email: "mika@example.com" } }));
    setCookie(await store.create(sessionOf()));
    const result = await loadShellSession(deps);
    expect(result).toEqual({ status: "user", me: { account: { id: "acc-1", email: "mika@example.com" } } });
    expect(calls).toEqual([{ path: "/api/auth/me", method: "get", accessToken: "ACCESS-TOKEN-SECRET", body: undefined }]);
  });

  it("answers for the own account with the own token also while an act-as session is open", async () => {
    const { deps, calls, store, setCookie } = setup(() => ({ account: { id: "acc-1", email: "mika@example.com" } }));
    const actAs = { accessToken: "ACT-AS-SECRET", accessExpiresAt: NOW + 300_000, targetAccountId: "acc-2" };
    setCookie(await store.create(sessionOf({ actAs })));
    await loadShellSession(deps);
    expect(calls[0]).toMatchObject({ path: "/api/auth/me", accessToken: "ACCESS-TOKEN-SECRET" });
  });

  it("ends the session and reports inactive when the account is no longer active", async () => {
    const { deps, store, setCookie, cookies } = setup(() => {
      throw new ApiClientError(401, "Invalid credentials", null);
    });
    const id = await store.create(sessionOf());
    setCookie(id);
    expect(await loadShellSession(deps)).toEqual({ status: "inactive" });
    expect(await store.read(id)).toBeNull();
    expect(cookies.clear).toHaveBeenCalled();
  });

  it("ends the session and reports anonymous when the API answers 401 for another reason", async () => {
    const { deps, store, setCookie } = setup(() => {
      throw new ApiClientError(401, "Unauthorized", null);
    });
    const id = await store.create(sessionOf());
    setCookie(id);
    expect(await loadShellSession(deps)).toEqual({ status: "anonymous" });
    expect(await store.read(id)).toBeNull();
  });
});

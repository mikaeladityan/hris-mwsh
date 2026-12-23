import { describe, expect, it, vi } from "vitest";
import {
  createSessionStore,
  hashSessionId,
  newSessionId,
  requireSession,
  SESSION_COOKIE,
  SESSION_COOKIE_OPTIONS,
  SessionError,
  sessionKey,
  tokensFromAuthSession,
  type SessionData,
} from "@/lib/session.server";
import { createFakeRedis } from "./session.fixtures";

const NOW = 1_800_000_000_000;

const sessionData = (over: Partial<SessionData> = {}): SessionData => ({
  accountId: "acc-1",
  accessToken: "access-1",
  refreshToken: "refresh-1",
  accessExpiresAt: NOW + 15 * 60_000,
  refreshExpiresAt: NOW + 7 * 24 * 3_600_000,
  ...over,
});

const newStore = (now = () => NOW) => {
  const redis = createFakeRedis(now);
  return { redis, store: createSessionStore(redis, { now, lockWaitMs: 1 }) };
};

describe("session cookie (ADR 0033 §2, BR2)", () => {
  it("uses the __Host- name with Secure, HttpOnly, Path=/, SameSite=Lax, and no Domain", () => {
    expect(SESSION_COOKIE).toBe("__Host-hris_session");
    expect(SESSION_COOKIE_OPTIONS).toEqual({ httpOnly: true, secure: true, path: "/", sameSite: "lax" });
    expect("domain" in SESSION_COOKIE_OPTIONS).toBe(false);
  });
});

describe("tokensFromAuthSession", () => {
  it("turns the lifetimes in seconds of the contract AuthSession into expiry times in ms", () => {
    const tokens = tokensFromAuthSession(
      { accessToken: "a", refreshToken: "r", accessTokenExpiresIn: 900, refreshTokenExpiresIn: 604_800 },
      NOW,
    );
    expect(tokens).toEqual({ accessToken: "a", refreshToken: "r", accessExpiresAt: NOW + 900_000, refreshExpiresAt: NOW + 604_800_000 });
  });
});

describe("session ID (BR12, AC14)", () => {
  it("is 256 bits (64 hex characters) from a CSPRNG and differs per call", () => {
    const ids = new Set(Array.from({ length: 50 }, () => newSessionId()));
    expect(ids.size).toBe(50);
    for (const id of ids) expect(id).toMatch(/^[0-9a-f]{64}$/);
  });

  it("stores the session under the sha256 hash of the ID, never the ID", async () => {
    const { redis, store } = newStore();
    const id = await store.create(sessionData());
    const keys = [...redis.data.keys()];
    expect(keys).toEqual([`hris:bff:session:${hashSessionId(id)}`]);
    expect(sessionKey(id)).toBe(keys[0]);
    expect(keys[0]).not.toContain(id);
    expect(hashSessionId(id)).toMatch(/^[0-9a-f]{64}$/);
  });

  it("sets the key TTL to the refresh token expiry", async () => {
    const { redis, store } = newStore();
    const id = await store.create(sessionData());
    expect(redis.ttlMs.get(sessionKey(id))).toBe(7 * 24 * 3_600_000);
  });

  it("rotate gives a new ID and keeps the OLD key with its OLD data for 15 s (T21 finding 7, A1, BR12)", async () => {
    let now = NOW;
    const { redis, store } = newStore(() => now);
    const first = await store.create(sessionData());
    const second = await store.rotate(first, sessionData({ actAs: { accessToken: "act", accessExpiresAt: NOW + 60_000, targetAccountId: "t-1" } }));
    expect(second).not.toBe(first);
    // A request that the browser sent before the new cookie arrived still finds the old session.
    const old = await store.read(first);
    expect(old).not.toBeNull();
    expect(old?.actAs).toBeUndefined();
    expect(redis.ttlMs.get(sessionKey(first))).toBe(15_000);
    expect((await store.read(second))?.actAs?.targetAccountId).toBe("t-1");
    expect(redis.data.size).toBe(2);
    now += 15_001;
    expect(await store.read(first)).toBeNull();
  });

  it("rotate of an ID with no key writes only the new session", async () => {
    const { redis, store } = newStore();
    await store.rotate(newSessionId(), sessionData());
    expect(redis.data.size).toBe(1);
  });

  it("destroy removes the key, so a copied cookie finds no session (BR8, AC9)", async () => {
    const { store } = newStore();
    const id = await store.create(sessionData());
    await store.destroy(id);
    expect(await store.read(id)).toBeNull();
  });
});

describe("requireSession (BR4, AC5)", () => {
  it("throws 401 for a missing cookie and starts no refresh and no API call", async () => {
    const { store } = newStore();
    const refresh = vi.fn();
    await expect(requireSession(store, undefined, refresh)).rejects.toMatchObject({ status: 401 });
    await expect(requireSession(store, "", refresh)).rejects.toBeInstanceOf(SessionError);
    expect(refresh).not.toHaveBeenCalled();
  });

  it("throws 401 for an ID that has no session", async () => {
    const { store } = newStore();
    const refresh = vi.fn();
    await expect(requireSession(store, newSessionId(), refresh)).rejects.toMatchObject({ status: 401 });
    expect(refresh).not.toHaveBeenCalled();
  });

  it("throws 401 for a cookie value that is not a 64-hex ID, without a Redis read", async () => {
    const { redis, store } = newStore();
    const get = vi.spyOn(redis, "get");
    await expect(requireSession(store, "short", vi.fn())).rejects.toMatchObject({ status: 401 });
    expect(get).not.toHaveBeenCalled();
  });

  it("returns the session while the access token is far from expiry, with no refresh", async () => {
    const { store } = newStore();
    const id = await store.create(sessionData());
    const refresh = vi.fn();
    const session = await requireSession(store, id, refresh);
    expect(session.accessToken).toBe("access-1");
    expect(refresh).not.toHaveBeenCalled();
  });
});

describe("refresh under a Redis lock (ADR 0033 §6, ASSUMPTION A1)", () => {
  it("runs one refresh for two parallel calls; the second waits and reads the new tokens", async () => {
    const { store } = newStore();
    const id = await store.create(sessionData({ accessExpiresAt: NOW + 5_000 }));
    let release: () => void = () => undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    const refresh = vi.fn(async () => {
      await gate;
      return { accessToken: "access-2", refreshToken: "refresh-2", accessExpiresAt: NOW + 900_000, refreshExpiresAt: NOW + 7 * 24 * 3_600_000 };
    });

    const first = requireSession(store, id, refresh);
    const second = requireSession(store, id, refresh);
    await new Promise((resolve) => setTimeout(resolve, 10));
    release();
    const [a, b] = await Promise.all([first, second]);

    expect(refresh).toHaveBeenCalledTimes(1);
    // The refresh also gets the attemptId of the attempt (SP-BR6); `session-refresh.server.test.ts` covers it.
    expect(refresh).toHaveBeenCalledWith("refresh-1", expect.stringMatching(/^[0-9a-f]{32}$/));
    expect(a.accessToken).toBe("access-2");
    expect(b.accessToken).toBe("access-2");
    expect((await store.read(id))?.refreshToken).toBe("refresh-2");
  });

  it("releases the lock after the refresh, so the next expiry can refresh again", async () => {
    let now = NOW;
    const { redis, store } = newStore(() => now);
    const id = await store.create(sessionData({ accessExpiresAt: NOW + 1_000 }));
    const refresh = vi.fn(async (token: string) => ({
      accessToken: `a-${token}`,
      refreshToken: `${token}+`,
      accessExpiresAt: now + 2_000,
      refreshExpiresAt: NOW + 7 * 24 * 3_600_000,
    }));
    await requireSession(store, id, refresh);
    expect([...redis.data.keys()].filter((k) => k.includes("lock"))).toEqual([]);
    now += 5_000;
    await requireSession(store, id, refresh);
    expect(refresh).toHaveBeenCalledTimes(2);
  });

  it("ends the session with 401 when the API rejects the refresh token", async () => {
    const { store } = newStore();
    const id = await store.create(sessionData({ accessExpiresAt: NOW + 1_000 }));
    const refresh = vi.fn(async () => {
      throw Object.assign(new Error("revoked"), { status: 401 });
    });
    await expect(requireSession(store, id, refresh)).rejects.toMatchObject({ status: 401 });
    expect(await store.read(id)).toBeNull();
  });

  it("throws a 503 SessionError and keeps the session when the lock stays busy past the wait limit (T21 finding 8)", async () => {
    let clock = NOW;
    const now = () => (clock += 6_000);
    const redis = createFakeRedis(() => NOW);
    const store = createSessionStore(redis, { now, lockWaitMs: 1 });
    const id = await store.create(sessionData({ accessExpiresAt: NOW + 1_000, refreshExpiresAt: NOW + 7 * 24 * 3_600_000 }));
    await redis.set(`hris:bff:session-lock:${hashSessionId(id)}`, "1", "PX", 100_000, "NX");
    const refresh = vi.fn();
    const error = await requireSession(store, id, refresh).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(SessionError);
    expect(error).toMatchObject({ status: 503 });
    expect(refresh).not.toHaveBeenCalled();
    expect(await store.read(id)).not.toBeNull();
  });

  it("keeps the session and answers 503 SESSION_BUSY when the refresh fails for another reason (SP-BR16), and releases the lock", async () => {
    const { redis, store } = newStore();
    const id = await store.create(sessionData({ accessExpiresAt: NOW + 1_000 }));
    const boom = Object.assign(new Error("api down"), { status: 503 });
    await expect(requireSession(store, id, vi.fn(async () => { throw boom; }))).rejects.toMatchObject({ status: 503, code: "SESSION_BUSY" });
    expect(await store.read(id)).not.toBeNull();
    expect([...redis.data.keys()].filter((k) => k.includes("lock"))).toEqual([]);
  });
});

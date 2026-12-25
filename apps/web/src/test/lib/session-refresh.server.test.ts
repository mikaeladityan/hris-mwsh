// T11 (session persistence): the refresh rules of the BFF session store.
// SP-BR6 (attemptId), SP-BR16, SP-BR23, SP-BR24; SP-AC9, SP-AC23, SP-AC24, SP-AC25; SP-AB12, SP-AB17.
import { describe, expect, it, vi } from "vitest";
import {
  createSessionStore,
  REFRESH_WRITE_SCRIPT,
  requireSession,
  SessionError,
  sessionEndedError,
  sessionKey,
  type RedisLike,
  type SessionData,
  type SessionTokens,
} from "@/lib/session.server";
import { createFakeRedis } from "./session.fixtures";

const NOW = 1_800_000_000_000;
const WEEK_MS = 7 * 24 * 3_600_000;

const sessionData = (over: Partial<SessionData> = {}): SessionData => ({
  accountId: "acc-1",
  accessToken: "access-1",
  refreshToken: "refresh-1",
  accessExpiresAt: NOW + 5_000,
  refreshExpiresAt: NOW + WEEK_MS,
  ...over,
});

const tokens2: SessionTokens = {
  accessToken: "access-2",
  refreshToken: "refresh-2",
  accessExpiresAt: NOW + 900_000,
  refreshExpiresAt: NOW + WEEK_MS,
};

const newStore = (options: { refreshTimeoutMs?: number } = {}) => {
  const redis = createFakeRedis(() => NOW);
  const store = createSessionStore(redis, { now: () => NOW, lockWaitMs: 1, ...options });
  return { redis, store };
};

const apiError = (status: number, code?: string) => Object.assign(new Error(`api ${status}`), { status, body: code ? { code } : null });

describe("attemptId (SP-BR6)", () => {
  it("writes a 32-hex attemptId into the Redis record BEFORE the API call", async () => {
    const { store } = newStore();
    const id = await store.create(sessionData());
    let seenInRecord: string | undefined;
    let seenInCall: string | undefined;
    await requireSession(store, id, async (_token, attemptId) => {
      seenInRecord = (await store.read(id))?.attemptId;
      seenInCall = attemptId;
      return tokens2;
    });
    expect(seenInCall).toMatch(/^[0-9a-f]{32}$/);
    expect(seenInRecord).toBe(seenInCall);
  });

  it("clears the attemptId after a successful answer and stores the new tokens", async () => {
    const { store } = newStore();
    const id = await store.create(sessionData());
    await requireSession(store, id, async () => tokens2);
    const record = await store.read(id);
    expect(record?.refreshToken).toBe("refresh-2");
    expect(record).not.toHaveProperty("attemptId");
  });

  it("makes a new attemptId for each new refresh attempt", async () => {
    let now = NOW;
    const redis = createFakeRedis(() => now);
    const store = createSessionStore(redis, { now: () => now, lockWaitMs: 1 });
    const id = await store.create(sessionData());
    const seen: string[] = [];
    const refresh = async (_t: string, attemptId: string): Promise<SessionTokens> => {
      seen.push(attemptId);
      return { ...tokens2, accessExpiresAt: now + 1_000 };
    };
    await requireSession(store, id, refresh);
    now += 5_000;
    await requireSession(store, id, refresh);
    expect(seen).toHaveLength(2);
    expect(seen[0]).not.toBe(seen[1]);
  });
});

describe("a transient refresh failure keeps the session (SP-BR16, SP-AC9, SP-AC24)", () => {
  it("retries once with the SAME token and the SAME attemptId, then succeeds", async () => {
    const { store } = newStore();
    const id = await store.create(sessionData());
    const refresh = vi
      .fn<(token: string, attemptId: string) => Promise<SessionTokens>>()
      .mockRejectedValueOnce(apiError(503))
      .mockResolvedValueOnce(tokens2);
    const session = await requireSession(store, id, refresh);
    expect(refresh).toHaveBeenCalledTimes(2);
    expect(refresh.mock.calls[0]).toEqual(refresh.mock.calls[1]);
    expect(refresh.mock.calls[0]?.[0]).toBe("refresh-1");
    expect(session.accessToken).toBe("access-2");
  });

  it("treats a timeout as transient: the retry runs with the same token and attemptId", async () => {
    const { store } = newStore({ refreshTimeoutMs: 20 });
    const id = await store.create(sessionData());
    const refresh = vi
      .fn<(token: string, attemptId: string) => Promise<SessionTokens>>()
      .mockImplementationOnce(() => new Promise(() => undefined))
      .mockResolvedValueOnce(tokens2);
    const session = await requireSession(store, id, refresh);
    expect(refresh).toHaveBeenCalledTimes(2);
    expect(refresh.mock.calls[0]).toEqual(refresh.mock.calls[1]);
    expect(session.refreshToken).toBe("refresh-2");
  });

  it("answers 503 SESSION_BUSY after two failures, keeps the key, and keeps the attemptId for the next call", async () => {
    const { store } = newStore();
    const id = await store.create(sessionData());
    const refresh = vi.fn<(token: string, attemptId: string) => Promise<SessionTokens>>().mockRejectedValue(new TypeError("fetch failed"));
    const error = await requireSession(store, id, refresh).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(SessionError);
    expect(error).toMatchObject({ status: 503, code: "SESSION_BUSY" });
    expect(refresh).toHaveBeenCalledTimes(2);

    const kept = await store.read(id);
    expect(kept?.refreshToken).toBe("refresh-1");
    const firstAttempt = refresh.mock.calls[0]?.[1];
    expect(kept?.attemptId).toBe(firstAttempt);

    // The retry of the browser (within the 60 s grace of the API) sends the same token and the same attemptId.
    refresh.mockReset();
    refresh.mockResolvedValueOnce(tokens2);
    await requireSession(store, id, refresh);
    expect(refresh).toHaveBeenCalledWith("refresh-1", firstAttempt);
  });

  it("keeps the session when the refresh answered but the Redis write failed, and reuses the attemptId (L2)", async () => {
    const base = createFakeRedis(() => NOW);
    let failWrites = false;
    const redis: RedisLike = {
      ...base,
      get: base.get,
      set: base.set,
      expire: base.expire,
      del: base.del,
      eval: async (script, numKeys, ...args) => {
        // The attemptId write must pass; the compare-and-set that writes the answer must fail (retro sp-r2-r2-s2-F1).
        if (failWrites && script === REFRESH_WRITE_SCRIPT && String(args[numKeys + 2]).includes("refresh-2")) throw new Error("redis write failed");
        return base.eval(script, numKeys, ...args);
      },
    };
    const store = createSessionStore(redis, { now: () => NOW, lockWaitMs: 1 });
    const id = await store.create(sessionData());
    failWrites = true;
    const seen: string[] = [];
    const error = await requireSession(store, id, async (_t, attemptId) => {
      seen.push(attemptId);
      return tokens2;
    }).catch((e: unknown) => e);
    expect(error).toMatchObject({ status: 503 });
    failWrites = false;
    const kept = await store.read(id);
    expect(kept?.refreshToken).toBe("refresh-1");
    expect(kept?.attemptId).toBe(seen[0]);
  });
});

describe("a rejected refresh ends the session with its reason (SP-BR16, SP-BR17)", () => {
  it("destroys the key and throws 401 with the API code", async () => {
    const { store } = newStore();
    const id = await store.create(sessionData());
    const error = await requireSession(store, id, async () => {
      throw apiError(401, "SESSION_IDLE_EXPIRED");
    }).catch((e: unknown) => e);
    expect(error).toMatchObject({ status: 401, code: "SESSION_IDLE_EXPIRED" });
    expect(await store.read(id)).toBeNull();
  });

  it("does not retry a 401", async () => {
    const { store } = newStore();
    const id = await store.create(sessionData());
    const refresh = vi.fn(async () => {
      throw apiError(401, "SESSION_REUSE");
    });
    await requireSession(store, id, refresh).catch(() => undefined);
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it("keeps the reason for a short time, so a later call with the same cookie answers 401 with it", async () => {
    const { store } = newStore();
    const id = await store.create(sessionData());
    await requireSession(store, id, async () => {
      throw apiError(401, "SESSION_REMOTE_ENDED");
    }).catch(() => undefined);
    expect(await store.endedReason(id)).toBe("SESSION_REMOTE_ENDED");
    const error = await requireSession(store, id, vi.fn()).catch((e: unknown) => e);
    expect(error).toMatchObject({ status: 401, code: "SESSION_REMOTE_ENDED" });
  });

  it("has no reason for an ID that never had a session", async () => {
    const { store } = newStore();
    expect(await store.endedReason("a".repeat(64))).toBeUndefined();
  });
});

describe("one refresh at a time per session, two tabs (SP-BR24, SP-AC25, SP-AB12)", () => {
  it("outcome 1: two parallel calls reach the API once and both read the new tokens", async () => {
    const { store } = newStore();
    const id = await store.create(sessionData());
    let release: () => void = () => undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    const refresh = vi.fn(async () => {
      await gate;
      return tokens2;
    });
    const a = requireSession(store, id, refresh);
    const b = requireSession(store, id, refresh);
    await new Promise((resolve) => setTimeout(resolve, 10));
    release();
    const [first, second] = await Promise.all([a, b]);
    expect(refresh).toHaveBeenCalledTimes(1);
    expect(first.accessToken).toBe("access-2");
    expect(second.accessToken).toBe("access-2");
  });

  it("outcome 2: the first refresher fails on the network, the waiter refreshes with the same token and attemptId", async () => {
    const { store } = newStore();
    const id = await store.create(sessionData());
    const refresh = vi
      .fn<(token: string, attemptId: string) => Promise<SessionTokens>>()
      .mockRejectedValueOnce(new TypeError("fetch failed"))
      .mockRejectedValueOnce(new TypeError("fetch failed"))
      .mockResolvedValueOnce(tokens2);
    const results = await Promise.allSettled([requireSession(store, id, refresh), requireSession(store, id, refresh)]);
    expect(results.filter((r) => r.status === "rejected")).toHaveLength(1);
    expect(results.filter((r) => r.status === "fulfilled")).toHaveLength(1);
    expect(refresh).toHaveBeenCalledTimes(3);
    const [t1, a1] = refresh.mock.calls[0] ?? [];
    expect(refresh.mock.calls[1]).toEqual([t1, a1]);
    expect(refresh.mock.calls[2]).toEqual([t1, a1]);
    expect((await store.read(id))?.refreshToken).toBe("refresh-2");
  });

  it("outcome 3: the first refresher gets 401, so both calls answer 401 with the reason and no second API call runs", async () => {
    const { store } = newStore();
    const id = await store.create(sessionData());
    const refresh = vi.fn(async () => {
      throw apiError(401, "SESSION_ABSOLUTE_EXPIRED");
    });
    const results = await Promise.allSettled([requireSession(store, id, refresh), requireSession(store, id, refresh)]);
    for (const result of results) {
      expect(result.status).toBe("rejected");
      expect((result as PromiseRejectedResult).reason).toMatchObject({ status: 401, code: "SESSION_ABSOLUTE_EXPIRED" });
    }
    expect(refresh).toHaveBeenCalledTimes(1);
    expect(await store.read(id)).toBeNull();
  });

  it("a call that got a 401 skips the refresh when the stored access token is not the one that got the 401", async () => {
    const { store } = newStore();
    const id = await store.create(sessionData({ accessToken: "access-2", accessExpiresAt: NOW + 900_000 }));
    const refresh = vi.fn();
    const data = await store.withFreshTokens(id, refresh, { staleAccessToken: "access-1" });
    expect(refresh).not.toHaveBeenCalled();
    expect(data?.accessToken).toBe("access-2");
  });

  it("a call that got a 401 refreshes when the stored access token is the one that got the 401, even when it looks fresh", async () => {
    const { store } = newStore();
    const id = await store.create(sessionData({ accessToken: "access-1", accessExpiresAt: NOW + 900_000 }));
    const refresh = vi.fn(async () => tokens2);
    const data = await store.withFreshTokens(id, refresh, { staleAccessToken: "access-1" });
    expect(refresh).toHaveBeenCalledTimes(1);
    expect(data?.accessToken).toBe("access-2");
  });
});

describe("Redis unavailable: fail closed (SP-BR23, SP-AC23, SP-AB17)", () => {
  const brokenRedis = (): RedisLike => {
    const boom = () => Promise.reject(new Error("ECONNREFUSED"));
    return { get: boom, set: boom as RedisLike["set"], expire: boom, del: boom, eval: boom };
  };

  it("requireSession answers 503 SESSION_UNAVAILABLE and makes no refresh call", async () => {
    const store = createSessionStore(brokenRedis(), { now: () => NOW, lockWaitMs: 1 });
    const refresh = vi.fn();
    const error = await requireSession(store, "a".repeat(64), refresh).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(SessionError);
    expect(error).toMatchObject({ status: 503, code: "SESSION_UNAVAILABLE" });
    expect(refresh).not.toHaveBeenCalled();
  });

  it("sessionEndedError answers 503 SESSION_UNAVAILABLE when Redis cannot say why the session ended (R1 s30-F1)", async () => {
    const store = createSessionStore(brokenRedis(), { now: () => NOW });
    const error = await sessionEndedError(store, "a".repeat(64)).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(SessionError);
    expect(error).toMatchObject({ status: 503, code: "SESSION_UNAVAILABLE" });
  });

  it("create (sign-in) answers 503 SESSION_UNAVAILABLE", async () => {
    const store = createSessionStore(brokenRedis(), { now: () => NOW });
    await expect(store.create(sessionData())).rejects.toMatchObject({ status: 503, code: "SESSION_UNAVAILABLE" });
  });

  it("never falls back to a session held in memory: the next read after Redis returns uses Redis only", async () => {
    const base = createFakeRedis(() => NOW);
    let down = false;
    const redis: RedisLike = {
      get: (key) => (down ? Promise.reject(new Error("down")) : base.get(key)),
      set: ((...args: Parameters<RedisLike["set"]>) => (down ? Promise.reject(new Error("down")) : (base.set as (...a: unknown[]) => Promise<unknown>)(...args))) as RedisLike["set"],
      expire: base.expire,
      del: base.del,
      eval: base.eval,
    };
    const store = createSessionStore(redis, { now: () => NOW, lockWaitMs: 1 });
    const id = await store.create(sessionData({ accessExpiresAt: NOW + 900_000 }));
    down = true;
    await expect(requireSession(store, id, vi.fn())).rejects.toMatchObject({ status: 503, code: "SESSION_UNAVAILABLE" });
    down = false;
    // The same cookie works again: the key was never touched.
    await expect(requireSession(store, id, vi.fn())).resolves.toMatchObject({ accessToken: "access-1" });
    expect(base.data.has(sessionKey(id))).toBe(true);
  });
});

import { describe, expect, it, vi } from "vitest";
import { createSessionStore, type SessionData, type SessionTokens } from "@/lib/session.server";
import { createFakeRedis } from "./session.fixtures";

// Retro s21-F1 and s21-F5 (SP-BR24): the refresh lock has an owner, outlives the longest refresh, and a waiter that passed
// its 10 s deadline never takes a free lock.

const START = 1_800_000_000_000;
const WEEK_MS = 7 * 24 * 3_600_000;
const LOCK_PREFIX = "hris:bff:session-lock:";

const sessionData = (): SessionData => ({
  accountId: "acc-1",
  accessToken: "access-1",
  refreshToken: "refresh-1",
  accessExpiresAt: START + 5_000,
  refreshExpiresAt: START + WEEK_MS,
});

const tokens2: SessionTokens = {
  accessToken: "access-2",
  refreshToken: "refresh-2",
  accessExpiresAt: START + 900_000,
  refreshExpiresAt: START + WEEK_MS,
};

const setup = () => {
  const clock = { t: START };
  const redis = createFakeRedis(() => clock.t);
  const store = createSessionStore(redis, { now: () => clock.t, lockWaitMs: 1 });
  let release: () => void = () => undefined;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  const refresh = vi.fn(async () => {
    await gate;
    return tokens2;
  });
  const lockKey = () => [...redis.data.keys()].find((key) => key.startsWith(LOCK_PREFIX));
  const tick = () => new Promise((resolve) => setTimeout(resolve, 10));
  return { clock, redis, store, refresh, release: () => release(), lockKey, tick };
};

describe("refresh lock (SP-BR24, retro s21-F1, s21-F5)", () => {
  it("lives longer than two refresh attempts, so it cannot expire while its owner runs", async () => {
    const { redis, store, refresh, release, lockKey, tick } = setup();
    const id = await store.create(sessionData());
    const running = store.withFreshTokens(id, refresh);
    await tick();

    const key = lockKey();
    expect(key).toBeDefined();
    // Two attempts of 5 s each (the default refresh timeout) take 10 s: the lock must outlive them.
    expect(redis.ttlMs.get(key ?? "")).toBeGreaterThan(10_000);
    release();
    await running;
  });

  it("releases only its own lock: a lock that another call took after the expiry stays", async () => {
    const { redis, store, refresh, release, lockKey, tick } = setup();
    const id = await store.create(sessionData());
    const running = store.withFreshTokens(id, refresh);
    await tick();
    const key = lockKey() ?? "";
    // The lock of A expired and call B took it with its own value.
    redis.data.set(key, "owner-of-b");

    release();
    await running;

    expect(redis.data.get(key)).toBe("owner-of-b");
  });

  it("deletes the lock when its owner finishes", async () => {
    const { store, refresh, release, lockKey, tick } = setup();
    const id = await store.create(sessionData());
    const running = store.withFreshTokens(id, refresh);
    await tick();
    expect(lockKey()).toBeDefined();

    release();
    await running;

    expect(lockKey()).toBeUndefined();
  });

  it("a waiter past its deadline answers 503 SESSION_BUSY and does not take a lock that became free", async () => {
    const { clock, redis, store, refresh, release, lockKey, tick } = setup();
    const id = await store.create(sessionData());
    const first = store.withFreshTokens(id, refresh);
    await tick();
    const waiter = store.withFreshTokens(id, refresh).catch((error: unknown) => error);
    await tick();

    // The deadline passes and the lock is free at the moment the waiter wakes up.
    clock.t += 11_000;
    redis.data.delete(lockKey() ?? "");
    const outcome = await waiter;

    expect(outcome).toMatchObject({ status: 503, code: "SESSION_BUSY" });
    expect(refresh).toHaveBeenCalledTimes(1);
    release();
    await first;
  });
});

import { describe, expect, it, vi } from "vitest";
import {
  cookieMaxAgeOfSession,
  createSessionStore,
  sessionKey,
  type ActAsState,
  type SessionData,
  type SessionTokens,
} from "@/lib/session.server";
import { createFakeRedis } from "./session.fixtures";

// Retro s19-F4, s21-F2, s21-F3, s19-F5 (SP-BR6, SP-BR15, SP-BR24): one owner of the tokens across a rotation of the ID.

const NOW = 1_800_000_000_000;
const WEEK_MS = 7 * 24 * 3_600_000;
const DAY_MS = 24 * 3_600_000;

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

const actAs: ActAsState = { accessToken: "act-1", accessExpiresAt: NOW + 900_000, targetAccountId: "target-1" };

const setup = () => {
  const redis = createFakeRedis(() => NOW);
  const store = createSessionStore(redis, { now: () => NOW, lockWaitMs: 1 });
  let release: () => void = () => undefined;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  const seen: Array<{ token: string; attemptId: string }> = [];
  const gatedRefresh = vi.fn(async (token: string, attemptId: string) => {
    seen.push({ token, attemptId });
    await gate;
    return tokens2;
  });
  const tick = () => new Promise((resolve) => setTimeout(resolve, 10));
  return { redis, store, gatedRefresh, seen, release: () => release(), tick };
};

describe("rotateSession (retro s19-F4)", () => {
  it("takes the tokens that a parallel refresh stored, not the copy of the request start", async () => {
    const { store, gatedRefresh, release, tick } = setup();
    const id = await store.create(sessionData());
    const refreshing = store.withFreshTokens(id, gatedRefresh);
    await tick();
    // The act-as start waits for the lock of the running refresh.
    const rotating = store.rotateSession(id, (current) => ({ ...current, actAs }));
    await tick();

    release();
    await refreshing;
    const newId = await rotating;

    expect(newId).not.toBeNull();
    const moved = await store.read(newId ?? "");
    expect(moved?.refreshToken).toBe("refresh-2");
    expect(moved?.accessToken).toBe("access-2");
    expect(moved?.actAs).toEqual(actAs);
  });

  it("answers null when the session is gone", async () => {
    const { store } = setup();
    expect(await store.rotateSession("a".repeat(64), (current) => current)).toBeNull();
  });

  it("keeps the act-as state of the old ID apart from the new ID", async () => {
    const { store } = setup();
    const id = await store.create(sessionData({ accessExpiresAt: NOW + 900_000 }));

    const newId = (await store.rotateSession(id, (current) => ({ ...current, actAs }))) ?? "";

    expect((await store.read(newId))?.actAs).toEqual(actAs);
    expect((await store.read(id))?.actAs).toBeUndefined();
  });

  it("destroys the session behind a rotated ID too", async () => {
    const { redis, store } = setup();
    const id = await store.create(sessionData({ accessExpiresAt: NOW + 900_000 }));
    const newId = (await store.rotateSession(id, (current) => current)) ?? "";

    await store.destroy(id);

    expect(redis.data.has(sessionKey(id))).toBe(false);
    expect(redis.data.has(sessionKey(newId))).toBe(false);
  });
});

describe("two IDs of one session never refresh one token apart (retro s21-F2)", () => {
  it("the old and the new ID share one refresh, one attemptId, and one result", async () => {
    const { store, gatedRefresh, seen, release, tick } = setup();
    const id = await store.create(sessionData());
    const newId = (await store.rotateSession(id, (current) => ({ ...current, actAs }))) ?? "";

    const fromOld = store.withFreshTokens(id, gatedRefresh);
    const fromNew = store.withFreshTokens(newId, gatedRefresh);
    await tick();
    release();
    const [oldView, newView] = await Promise.all([fromOld, fromNew]);

    expect(gatedRefresh).toHaveBeenCalledTimes(1);
    expect(seen).toHaveLength(1);
    expect(oldView?.accessToken).toBe("access-2");
    expect(newView?.accessToken).toBe("access-2");
    // The old ID still has no act-as state.
    expect(oldView?.actAs).toBeUndefined();
    expect(newView?.actAs).toEqual(actAs);
  });
});

describe("a refresh answer never recreates a destroyed key (retro s21-F3)", () => {
  it("a logout during the API call stays final", async () => {
    const { redis, store, gatedRefresh, release, tick } = setup();
    const id = await store.create(sessionData());
    const refreshing = store.withFreshTokens(id, gatedRefresh);
    await tick();

    await store.destroy(id);
    release();
    await refreshing;

    expect(redis.data.has(sessionKey(id))).toBe(false);
    expect(await store.read(id)).toBeNull();
  });
});

describe("cookie Max-Age of a rotation (retro s19-F5, SP-BR15)", () => {
  it("counts to the absolute end, not to the idle expiry of the refresh token", () => {
    const data = sessionData({ refreshExpiresAt: NOW + WEEK_MS, sessionExpiresAt: NOW + 80 * DAY_MS });
    expect(cookieMaxAgeOfSession(data, NOW)).toBe(80 * 24 * 3600);
  });

  it("falls back to the refresh token life for a session stored before the field existed", () => {
    expect(cookieMaxAgeOfSession(sessionData(), NOW)).toBe(7 * 24 * 3600);
  });
});

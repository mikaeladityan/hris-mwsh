import { describe, expect, it } from "vitest";
import {
  createSessionStore,
  hashSessionId,
  REFRESH_WRITE_SCRIPT,
  RELEASE_LOCK_SCRIPT,
  ROTATE_SESSION_SCRIPT,
  sessionEndedError,
  sessionKey,
  type RedisLike,
  type SessionData,
  type SessionTokens,
} from "@/lib/session.server";
import { createFakeRedis } from "./session.fixtures";

// Review round 1 (retro sp-r1-r1-s3-F1 to F6): rotate, replace, and destroy are atomic scripts, so a logout, a password
// change, and a rotation never leave a half step. The fake Redis runs the same logic as the Lua (see session.fixtures.ts).

const START = 1_800_000_000_000;
const WEEK_MS = 7 * 24 * 3_600_000;
const SESSION_PREFIX = "hris:bff:session:";
const LOCK_PREFIX = "hris:bff:session-lock:";

const sessionData = (over: Partial<SessionData> = {}): SessionData => ({
  accountId: "acc-1",
  accessToken: "access-1",
  refreshToken: "refresh-1",
  accessExpiresAt: START + 5_000,
  refreshExpiresAt: START + WEEK_MS,
  ...over,
});

const tokens2: SessionTokens = {
  accessToken: "access-2",
  refreshToken: "refresh-2",
  accessExpiresAt: START + 900_000,
  refreshExpiresAt: START + WEEK_MS,
};

const setup = (wrap: (redis: ReturnType<typeof createFakeRedis>) => RedisLike = (redis) => redis) => {
  const clock = { t: START };
  const fake = createFakeRedis(() => clock.t);
  const store = createSessionStore(wrap(fake), { now: () => clock.t, lockWaitMs: 1 });
  const tick = () => new Promise((resolve) => setTimeout(resolve, 10));
  /** Keys of sessions and pointers that are alive (the lock and ended keys have other prefixes). */
  const sessionKeys = () => [...fake.data.keys()].filter((key) => key.startsWith(SESSION_PREFIX) && fake.remainingMs(key) !== undefined);
  /** Session records only: a pointer holds `movedTo`. */
  const ownerCount = () => sessionKeys().filter((key) => !String(fake.data.get(key)).includes("movedTo")).length;
  return { clock, fake, store, tick, sessionKeys, ownerCount };
};

/** A redis that runs `before` once, right before the script that `script` names (a request that sneaks in between). */
const interceptScript = (script: string, before: () => Promise<void>) => (redis: ReturnType<typeof createFakeRedis>): RedisLike => {
  let done = false;
  return {
    get: (key) => redis.get(key),
    set: ((...args: unknown[]) => (redis.set as (...a: unknown[]) => Promise<unknown>)(...args)) as RedisLike["set"],
    expire: (key, seconds) => redis.expire(key, seconds),
    del: (key) => redis.del(key),
    eval: async (text, numKeys, ...args) => {
      if (text === script && !done) {
        done = true;
        await before();
      }
      return redis.eval(text, numKeys, ...args);
    },
  };
};

describe("rotation is one atomic step (retro s3-F1, s3-F3)", () => {
  it("a logout between the read and the write wins: the rotation aborts and the old ID does not come back (s3-F1)", async () => {
    let logout: () => Promise<void> = async () => undefined;
    const { store, sessionKeys } = setup(interceptScript(ROTATE_SESSION_SCRIPT, () => logout()));
    const id = await store.create(sessionData());
    logout = () => store.destroy(id);

    const rotated = await store.rotateSession(id, (current) => current);

    expect(rotated).toBeNull();
    expect(await store.read(id)).toBeNull();
    expect(sessionKeys()).toEqual([]);
  });

  it("an alias chain A → B moves to C in one step: both IDs reach one owner, even when a write fails (s3-F3)", async () => {
    // The counter starts after B exists (retro sp-r2-r2-s3-F1): the second pointer write of the rotation through A fails.
    const armed = { on: false };
    const failSecondPointerWrite = (redis: ReturnType<typeof createFakeRedis>): RedisLike => {
      const set = redis.set.bind(redis) as (...args: unknown[]) => Promise<unknown>;
      let pointerWrites = 0;
      return {
        ...redis,
        get: (key) => redis.get(key),
        expire: (key, seconds) => redis.expire(key, seconds),
        del: (key) => redis.del(key),
        eval: (text, numKeys, ...args) => redis.eval(text, numKeys, ...args),
        set: (async (...args: unknown[]) => {
          // The old implementation wrote one pointer per call; its second pointer write fails here. The atomic one never calls SET.
          if (armed.on && typeof args[1] === "string" && args[1].includes("movedTo") && (pointerWrites += 1) === 2) throw new Error("ECONNRESET");
          return set(...args);
        }) as RedisLike["set"],
      };
    };
    const { fake, store, ownerCount } = setup(failSecondPointerWrite);
    const a = await store.create(sessionData());
    const b = (await store.rotateSession(a, (current) => current)) ?? "";
    armed.on = true;
    // B is the owner now and A points to B. Rotate through A: the chain is A → B.
    const c = await store.rotateSession(a, (current) => current);

    expect(c).not.toBeNull();
    expect(ownerCount()).toBe(1);
    // D-R2 (retro sp-r2-r2-s3-F2): the rotation rewrote BOTH keys of its chain to point at C, not only B.
    const movedTo = (id: string) => (JSON.parse(String(fake.data.get(sessionKey(id)))) as { movedTo?: string }).movedTo;
    expect(movedTo(a)).toBe(hashSessionId(c ?? ""));
    expect(movedTo(b)).toBe(hashSessionId(c ?? ""));
    const fromA = await store.read(a);
    const fromB = await store.read(b);
    expect(fromA?.refreshToken).toBe("refresh-1");
    expect(fromB?.refreshToken).toBe(fromA?.refreshToken);
    expect(await store.read(c ?? "")).toEqual(fromA);
  });
});

describe("replace covers the owner of an alias (retro s3-F2)", () => {
  it("a request with the NEW ID of an earlier rotation answers SESSION_REPLACED, and its session is gone", async () => {
    const { store } = setup();
    const a = await store.create(sessionData());
    const b = (await store.rotateSession(a, (current) => current)) ?? "";

    const replacement = await store.replace(a, sessionData({ accessToken: "access-new", refreshToken: "refresh-new" }));

    expect(await store.read(b)).toBeNull();
    expect(await store.read(a)).toBeNull();
    expect(await sessionEndedError(store, b)).toMatchObject({ status: 401, code: "SESSION_REPLACED" });
    expect(await sessionEndedError(store, a)).toMatchObject({ code: "SESSION_REPLACED" });
    expect((await store.read(replacement))?.refreshToken).toBe("refresh-new");
  });
});

describe("a refresh answer never reaches a caller whose session was destroyed (retro s3-F4)", () => {
  it("a logout during the API call makes withFreshTokens answer null, not the new tokens", async () => {
    const { store, tick } = setup();
    const id = await store.create(sessionData());
    let release: () => void = () => undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    const running = store.withFreshTokens(id, async () => {
      await gate;
      return tokens2;
    });
    await tick();

    await store.destroy(id);
    release();

    expect(await running).toBeNull();
  });
});

describe("the end reason follows the whole chain (retro s3-F5)", () => {
  it("A → B → C: when C ends, the ID A answers the reason of C", async () => {
    const { store } = setup();
    const a = await store.create(sessionData());
    const b = (await store.rotateSession(a, (current) => current)) ?? "";
    const c = (await store.rotateSession(b, (current) => current)) ?? "";
    const rejected = Object.assign(new Error("rejected"), { status: 401, body: { code: "SESSION_REUSE" } });

    await expect(store.withFreshTokens(c, async () => Promise.reject(rejected))).rejects.toMatchObject({ status: 401, code: "SESSION_REUSE" });

    expect(await store.endedReason(a)).toBe("SESSION_REUSE");
    expect(await store.endedReason(b)).toBe("SESSION_REUSE");
  });
});

describe("an alias keeps its remaining life (retro s3-F6)", () => {
  it("a rotation through A at second 14 does not extend A past second 15", async () => {
    const { clock, fake, store } = setup();
    const a = await store.create(sessionData());
    const b = (await store.rotateSession(a, (current) => current)) ?? "";
    clock.t += 14_000;

    const c = await store.rotateSession(a, (current) => current);

    expect(c).not.toBeNull();
    // A was an alias for 14 s: it keeps its last second. B was the active ID and became an alias now: it gets the full grace.
    expect(fake.remainingMs(sessionKey(a))).toBe(1_000);
    expect(fake.remainingMs(sessionKey(b))).toBe(15_000);
    clock.t += 1_000;
    expect(await store.read(a)).toBeNull();
    expect((await store.read(b))?.refreshToken).toBe("refresh-1");
  });
});

describe("the refresh lock has one owner per call (retro sp-r1-r1-s5-F1, s5-F2)", () => {
  it("a call that outlived its lock never removes the lock that another call took after the expiry", async () => {
    const { clock, fake, store, tick } = setup();
    const id = await store.create(sessionData());
    let releaseA: () => void = () => undefined;
    let releaseB: () => void = () => undefined;
    const gateA = new Promise<void>((resolve) => {
      releaseA = resolve;
    });
    const gateB = new Promise<void>((resolve) => {
      releaseB = resolve;
    });
    // A lost its lock: its answer write fails with 503 (the compare-and-set sees another owner), and nothing is stored.
    const callA = store
      .withFreshTokens(id, async () => {
        await gateA;
        return tokens2;
      })
      .catch((error: unknown) => error);
    await tick();
    const lockKey = () => [...fake.data.keys()].find((key) => key.startsWith(LOCK_PREFIX)) ?? "";
    const ownerA = fake.data.get(lockKey());

    // The lock of A expires while A still runs. Call B takes the lock through the store, with its own owner value.
    clock.t += 16_000;
    const callB = store.withFreshTokens(id, async () => {
      await gateB;
      return tokens2;
    });
    await tick();
    const ownerB = fake.data.get(lockKey());
    expect(ownerB).toBeDefined();
    expect(ownerB).not.toBe(ownerA);

    releaseA();
    expect(await callA).toMatchObject({ status: 503, code: "SESSION_BUSY" });

    expect(fake.data.get(lockKey())).toBe(ownerB);
    releaseB();
    await callB;
    expect(fake.data.has(lockKey())).toBe(false);
  });

  it("the release script deletes the key for the owner that holds it, and keeps it for another owner", async () => {
    const { fake } = setup();
    const key = `${LOCK_PREFIX}test`;
    await fake.set(key, "owner-a", "PX", 10_000, "NX");

    const other = await fake.eval(RELEASE_LOCK_SCRIPT, 1, key, "owner-b");
    expect(other).toBe(0);
    expect(fake.data.get(key)).toBe("owner-a");

    const own = await fake.eval(RELEASE_LOCK_SCRIPT, 1, key, "owner-a");
    expect(own).toBe(1);
    expect(fake.data.has(key)).toBe(false);
  });
});

describe("the refresh write-back is a compare-and-set (retro sp-r2-r2-s2-F1)", () => {
  it("a refresh that outlived its lock never overwrites the pointer that a rotation made", async () => {
    const { clock, fake, store, tick, ownerCount } = setup();
    const a = await store.create(sessionData());
    let release: () => void = () => undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    const running = store
      .withFreshTokens(a, async () => {
        await gate;
        return tokens2;
      })
      .catch((error: unknown) => error);
    await tick();
    // The lock expired while the refresh still runs. A rotation takes the free lock and turns A into a pointer.
    clock.t += 16_000;
    const b = await store.rotateSession(a, (current) => current);
    expect(b).not.toBeNull();

    release();
    const outcome = await running;

    expect(outcome).toMatchObject({ status: 503, code: "SESSION_BUSY" });
    expect(JSON.parse(String(fake.data.get(sessionKey(a))))).toHaveProperty("movedTo");
    expect(ownerCount()).toBe(1);
    expect((await store.read(b ?? ""))?.refreshToken).toBe("refresh-1");
  });

  it("the script writes only for the lock owner and the raw value that was read", async () => {
    const { fake } = setup();
    const key = `${SESSION_PREFIX}k`;
    const lock = `${LOCK_PREFIX}k`;
    await fake.set(key, "raw-1", "EX", 60);
    await fake.set(lock, "owner-a", "PX", 10_000, "NX");

    expect(await fake.eval(REFRESH_WRITE_SCRIPT, 2, key, lock, "raw-1", "owner-b", "raw-2", "60")).toBe(0);
    expect(await fake.eval(REFRESH_WRITE_SCRIPT, 2, key, lock, "stale", "owner-a", "raw-2", "60")).toBe(0);
    expect(fake.data.get(key)).toBe("raw-1");
    expect(await fake.eval(REFRESH_WRITE_SCRIPT, 2, key, lock, "raw-1", "owner-a", "raw-2", "60")).toBe(1);
    expect(fake.data.get(key)).toBe("raw-2");
  });
});

describe("an alias keeps its TTL by KEEPTTL, not by a PTTL read (retro sp-r2-r2-s2-F2)", () => {
  // Redis answers PTTL 0 for a key in the last millisecond. The fake cannot model that instant, so the script text is checked:
  // an alias is written with KEEPTTL and the script does not read the TTL at all.
  it("the rotation script has no PTTL branch for an alias", () => {
    expect(ROTATE_SESSION_SCRIPT).toContain("KEEPTTL");
    expect(ROTATE_SESSION_SCRIPT).not.toContain('"pttl"');
  });
});

describe("a chain over the walk limit is left as it is (retro sp-r2-r2-s2-F3)", () => {
  /** A → ... → J: nine rotations through the active ID make nine pointers, one more than the limit of eight. */
  const longChain = async (store: ReturnType<typeof setup>["store"]) => {
    const ids = [await store.create(sessionData())];
    for (let i = 0; i < 9; i += 1) ids.push((await store.rotateSession(ids[ids.length - 1] ?? "", (current) => current)) ?? "");
    return ids;
  };

  it("destroy deletes nothing, so the IDs that still reach the session keep working", async () => {
    const { store, sessionKeys } = setup();
    const ids = await longChain(store);
    expect(await store.read(ids[0] ?? "")).toBeNull();
    const before = sessionKeys().length;

    await store.destroy(ids[0] ?? "");

    expect(sessionKeys()).toHaveLength(before);
    expect(await store.read(ids[8] ?? "")).not.toBeNull();
  });

  it("replace issues no new session and deletes nothing, and answers 401 SESSION_ENDED", async () => {
    const { store, sessionKeys } = setup();
    const ids = await longChain(store);
    const before = sessionKeys().length;

    await expect(store.replace(ids[0] ?? "", sessionData({ refreshToken: "refresh-new" }))).rejects.toMatchObject({ status: 401, code: "SESSION_ENDED" });

    expect(sessionKeys()).toHaveLength(before);
    expect((await store.read(ids[8] ?? ""))?.refreshToken).toBe("refresh-1");
  });
});

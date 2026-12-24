import type { RedisLike } from "@/lib/session.server";

/** In-memory stand-in for the ioredis calls of `session.server.ts` (GET, SET EX, SET PX NX, EXPIRE, DEL, EVAL of the lock release). */
export function createFakeRedis(now: () => number = Date.now): RedisLike & {
  data: Map<string, string>;
  ttlMs: Map<string, number>;
} {
  const data = new Map<string, string>();
  const expiry = new Map<string, number>();
  const ttlMs = new Map<string, number>();
  const alive = (key: string) => {
    const at = expiry.get(key);
    if (at !== undefined && at <= now()) {
      data.delete(key);
      expiry.delete(key);
    }
    return data.has(key);
  };
  return {
    data,
    ttlMs,
    async get(key) {
      return alive(key) ? (data.get(key) ?? null) : null;
    },
    async set(key: string, value: string, mode: "EX" | "PX", ttl: number, flag?: "NX" | "XX") {
      if (flag === "NX" && alive(key)) return null;
      if (flag === "XX" && !alive(key)) return null;
      const ms = mode === "EX" ? ttl * 1000 : ttl;
      data.set(key, value);
      expiry.set(key, now() + ms);
      ttlMs.set(key, ms);
      return "OK";
    },
    async expire(key: string, seconds: number) {
      if (!alive(key)) return 0;
      expiry.set(key, now() + seconds * 1000);
      ttlMs.set(key, seconds * 1000);
      return 1;
    },
    async del(key) {
      const had = alive(key);
      data.delete(key);
      expiry.delete(key);
      return had ? 1 : 0;
    },
    /** Runs the one script of the store: delete KEYS[1] only when it holds ARGV[1]. */
    async eval(script: string, _numKeys: number, ...args: string[]) {
      if (!script.includes('redis.call("get", KEYS[1]) == ARGV[1]')) throw new Error("fake Redis: unknown script");
      const [key, value] = args;
      if (key === undefined || !alive(key) || data.get(key) !== value) return 0;
      data.delete(key);
      expiry.delete(key);
      return 1;
    },
  };
}

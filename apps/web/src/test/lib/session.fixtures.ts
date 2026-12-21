import type { RedisLike } from "@/lib/session.server";

/** In-memory stand-in for the ioredis calls of `session.server.ts` (GET, SET EX, SET PX NX, DEL). */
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
    async set(key: string, value: string, mode: "EX" | "PX", ttl: number, nx?: "NX") {
      if (nx === "NX" && alive(key)) return null;
      const ms = mode === "EX" ? ttl * 1000 : ttl;
      data.set(key, value);
      expiry.set(key, now() + ms);
      ttlMs.set(key, ms);
      return "OK";
    },
    async del(key) {
      const had = alive(key);
      data.delete(key);
      expiry.delete(key);
      return had ? 1 : 0;
    },
  };
}

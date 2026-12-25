import {
  DESTROY_SESSION_SCRIPT,
  REFRESH_WRITE_SCRIPT,
  RELEASE_LOCK_SCRIPT,
  REPLACE_SESSION_SCRIPT,
  ROTATE_SESSION_SCRIPT,
  type RedisLike,
} from "@/lib/session.server";

/**
 * In-memory stand-in for the ioredis calls of `session.server.ts` (GET, SET EX/PX with NX/XX, EXPIRE, DEL, EVAL).
 *
 * `eval` does not parse Lua. It runs one JS function per script, chosen by the EXPORTED script constant (an unknown script
 * throws). Each function mirrors the Lua line by line, and its test names the Lua branch it covers. The Lua text itself runs
 * only on a real Redis: no test of this repo does that yet (plan follow-up F8).
 */
export function createFakeRedis(now: () => number = Date.now): RedisLike & {
  data: Map<string, string>;
  ttlMs: Map<string, number>;
  /** Remaining life of a key in ms, or `undefined` for a missing key. */
  remainingMs(key: string): number | undefined;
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
  const read = (key: string): string | null => (alive(key) ? (data.get(key) ?? null) : null);
  const write = (key: string, value: string, ms: number) => {
    data.set(key, value);
    expiry.set(key, now() + ms);
    ttlMs.set(key, ms);
  };
  const remove = (key: string): number => {
    const had = alive(key);
    data.delete(key);
    expiry.delete(key);
    return had ? 1 : 0;
  };
  const remainingMs = (key: string): number | undefined => (alive(key) ? (expiry.get(key) ?? 0) - now() : undefined);
  /** `cjson.decode` of a pointer value: the `movedTo` hash, or `undefined` for a session record. */
  const movedTo = (raw: string): string | undefined => {
    try {
      const value: unknown = JSON.parse(raw);
      return typeof value === "object" && value !== null && "movedTo" in value && typeof value.movedTo === "string" ? value.movedTo : undefined;
    } catch {
      return undefined;
    }
  };

  /** `walk_ends` of the Lua `WALK_CHECK`: follows pointers without a write; false when more than `max` pointers. */
  const walkEnds = (start: string, prefix: string, max: number): boolean => {
    let key = start;
    for (let depth = 0; ; depth += 1) {
      const raw = read(key);
      if (raw === null) return true;
      const next = movedTo(raw);
      if (next === undefined) return true;
      if (depth + 1 > max) return false;
      key = `${prefix}${next}`;
    }
  };

  const scripts = new Map<string, (keys: string[], argv: string[]) => number>([
    [
      RELEASE_LOCK_SCRIPT,
      ([key], [owner]) => {
        if (key === undefined || read(key) !== owner) return 0;
        return remove(key);
      },
    ],
    [
      ROTATE_SESSION_SCRIPT,
      (keys, argv) => {
        const n = Number(argv[3]);
        for (let i = 1; i <= n; i += 1) if (read(keys[i] as string) !== argv[2 + 2 * i]) return 0;
        write(keys[0] as string, argv[0] as string, Number(argv[1]) * 1000);
        for (let i = 1; i <= n; i += 1) {
          const key = keys[i] as string;
          const pointer = argv[3 + 2 * i] as string;
          // `SET ... KEEPTTL` for an alias: the expiry stays as it is. `EX` only for the active ID that becomes an alias now.
          if (i < n) data.set(key, pointer);
          else write(key, pointer, Number(argv[2]) * 1000);
        }
        return 1;
      },
    ],
    [
      REFRESH_WRITE_SCRIPT,
      ([key, lock], [expectedRaw, owner, json, ttl]) => {
        if (read(lock as string) !== owner) return 0;
        if (read(key as string) !== expectedRaw) return 0;
        write(key as string, json as string, Number(ttl) * 1000);
        return 1;
      },
    ],
    [
      DESTROY_SESSION_SCRIPT,
      ([start], [prefix, maxHops]) => {
        if (!walkEnds(start as string, prefix as string, Number(maxHops))) return -1;
        let key = start as string;
        for (let hop = 0; hop <= Number(maxHops); hop += 1) {
          const raw = read(key);
          if (raw === null) return 0;
          remove(key);
          const next = movedTo(raw);
          if (next === undefined) return 1;
          key = `${prefix}${next}`;
        }
        return 1;
      },
    ],
    [
      REPLACE_SESSION_SCRIPT,
      ([start, created], [prefix, endedPrefix, maxHops, json, ttl, code, reasonTtl]) => {
        if (!walkEnds(start as string, prefix as string, Number(maxHops))) return -1;
        write(created as string, json as string, Number(ttl) * 1000);
        let key = start as string;
        for (let hop = 0; hop <= Number(maxHops); hop += 1) {
          write(`${endedPrefix}${key.slice((prefix as string).length)}`, code as string, Number(reasonTtl) * 1000);
          const raw = read(key);
          if (raw === null) return 1;
          remove(key);
          const next = movedTo(raw);
          if (next === undefined) return 1;
          key = `${prefix}${next}`;
        }
        return 1;
      },
    ],
  ]);

  return {
    data,
    ttlMs,
    remainingMs,
    async get(key) {
      return read(key);
    },
    async set(key: string, value: string, mode: "EX" | "PX", ttl: number, flag?: "NX" | "XX") {
      if (flag === "NX" && alive(key)) return null;
      if (flag === "XX" && !alive(key)) return null;
      write(key, value, mode === "EX" ? ttl * 1000 : ttl);
      return "OK";
    },
    async expire(key: string, seconds: number) {
      if (!alive(key)) return 0;
      expiry.set(key, now() + seconds * 1000);
      ttlMs.set(key, seconds * 1000);
      return 1;
    },
    async del(key) {
      return remove(key);
    },
    async eval(script: string, numKeys: number, ...args: string[]) {
      const run = scripts.get(script);
      if (!run) throw new Error("fake Redis: unknown script");
      return run(args.slice(0, numKeys), args.slice(numKeys));
    },
  };
}

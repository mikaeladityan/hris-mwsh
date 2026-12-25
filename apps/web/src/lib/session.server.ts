// Server-side session of the BFF (ADR 0033 §2, §3, §5, §6, §7). No framework import: the cookie I/O lives in
// `session.middleware.ts`, so this file is testable with a fake Redis.
// Session persistence (plan 2026-12-23): attemptId (SP-BR6), one refresher per session (SP-BR24), fail closed (SP-BR23).
import { createHash, randomBytes } from "node:crypto";

export const SESSION_COOKIE = "__Host-hris_session";

/** `__Host-` needs Secure, Path=/, and no Domain. Lax keeps a signed-in user signed in on a link from mail (ADR 0033 §2). */
export const SESSION_COOKIE_OPTIONS = { httpOnly: true, secure: true, path: "/", sameSite: "lax" } as const;

/** Refresh when the access token has less than this left. */
const REFRESH_WINDOW_MS = 30_000;
/**
 * The lock outlives the longest refresh: two attempts of the refresh timeout plus this margin for the Redis reads and writes
 * (retro s21-F1). A lock that expires while its owner still runs would let a second refresher in.
 */
const LOCK_TTL_MARGIN_MS = 5_000;
const LOCK_WAIT_LIMIT_MS = 10_000;
const DEFAULT_LOCK_WAIT_MS = 50;
/** One refresh call to the API gets this long; then one retry with the same token and the same attemptId (SP-BR6). */
const DEFAULT_REFRESH_TIMEOUT_MS = 5_000;
/** The reason of an ended session stays this long, so a call that waited on the lock can still answer with it (SP-BR24). */
const ENDED_REASON_TTL_SECONDS = 60;

export type SessionTokens = {
  accessToken: string;
  refreshToken: string;
  /** Epoch ms. */
  accessExpiresAt: number;
  /** Epoch ms. The key TTL ends here. */
  refreshExpiresAt: number;
  /**
   * Epoch ms of the absolute end of the session (SP-BR2). The cookie `Max-Age` of a rotation counts to it, never to the idle
   * expiry of the refresh token (SP-BR15). Absent for an API that predates session persistence (plan N1).
   */
  sessionExpiresAt?: number;
};

export type ActAsState = {
  accessToken: string;
  accessExpiresAt: number;
  targetAccountId: string;
};

export type SessionData = SessionTokens & {
  accountId: string;
  actAs?: ActAsState;
  /**
   * True while the account must change its default password (BR23, BR54). Set at sign-in from the login reply and
   * cleared by a successful password change. The BFF refuses every call off the allowlist while it is true; the API
   * stays the authority. Absent in a session saved before this field shipped, which counts as false.
   */
  mustChangePassword?: boolean;
  /**
   * The 128-bit id of the refresh attempt that runs or failed (32 hex characters). It is written BEFORE the API call and
   * cleared after the answer is stored. A retry resends it, so the API can tell the retry from a stolen token (SP-BR6).
   */
  attemptId?: string;
};

/** The ioredis calls that the store uses. */
export interface RedisLike {
  get(key: string): Promise<string | null>;
  set(key: string, value: string, mode: "EX", seconds: number): Promise<unknown>;
  /** Writes only when the key exists: a refresh answer never recreates a key that a logout destroyed (retro s21-F3). */
  set(key: string, value: string, mode: "EX", seconds: number, xx: "XX"): Promise<unknown>;
  set(key: string, value: string, mode: "PX", milliseconds: number, nx: "NX"): Promise<unknown>;
  expire(key: string, seconds: number): Promise<number>;
  del(key: string): Promise<number>;
  /** Runs a Lua script: the lock release and the atomic rotate, replace, and destroy of a session. */
  eval(script: string, numKeys: number, ...args: string[]): Promise<unknown>;
}

/** The old key of a rotation lives this long, so a request sent before the new cookie arrived still finds a session. */
const ROTATE_GRACE_SECONDS = 15;

/**
 * The reason of an old ID that a password change replaced. A 401 with this code never clears the cookie: the cookie of the
 * browser already holds the new ID.
 */
export const SESSION_REPLACED_CODE = "SESSION_REPLACED";

/** The reason code of the API for a session that a password change ended (`apps/api` → `SESSION_PASSWORD_CHANGED`). */
const SESSION_PASSWORD_CHANGED_CODE = "SESSION_PASSWORD_CHANGED";

/** The code of a session that has no known reason: the key is gone and no end marker is left (`sessionEndedError`). */
export const SESSION_ENDED_CODE = "SESSION_ENDED";

/**
 * Plan decision D-R1 (retro round 1, s2-F1, s4-F1, s6-F1): these 401 codes never clear the cookie. The ID is gone, was replaced,
 * or was ended by a password change, and the browser may already hold the cookie of the NEW session: a late 401 would delete it.
 * A dead server-side session makes the stale cookie harmless, and the next sign-in sets a new one. Only an explicit logout of the
 * current ID, and a reason that proves the session itself dead, clear the cookie.
 */
const KEEP_COOKIE_CODES: ReadonlySet<string> = new Set([SESSION_REPLACED_CODE, SESSION_PASSWORD_CHANGED_CODE, SESSION_ENDED_CODE]);

export const keepsCookieOn401 = (code: unknown): boolean => typeof code === "string" && KEEP_COOKIE_CODES.has(code);

/**
 * The Lua scripts of the store. Each one is atomic in Redis, so a logout, a refresh, and a rotation never see a half step
 * (retro s3-F1, s3-F2, s3-F3, s3-F6). They name keys that are not in KEYS (the pointer targets): the BFF talks to one Redis
 * node (ADR 0033), not a cluster. Key patterns:
 *   `hris:bff:session:<hash>`        a session, or a pointer `{"movedTo":"<hash>","actAs"?}` of a rotated ID (grace 15 s)
 *   `hris:bff:session-lock:<hash>`   the refresh lock of the session that holds the tokens
 *   `hris:bff:session-ended:<hash>`  the end reason of an ID, a minute (or 15 s for a replaced ID)
 * `MAX_POINTER_HOPS` bounds every walk along pointers. The test fake in `test/lib/session.fixtures.ts` runs the same logic in JS.
 */

/** Deletes the lock only when it still holds the value of this owner (compare-and-delete in one Redis call). */
export const RELEASE_LOCK_SCRIPT = `if redis.call("get", KEYS[1]) == ARGV[1] then return redis.call("del", KEYS[1]) else return 0 end`;

/**
 * Rotation. KEYS[1] = the new key, KEYS[2..n+1] = the keys of the chain from the asked ID to the session that holds the tokens
 * (the last one). ARGV = new JSON, new TTL (s), grace (s), n, then for each chain key: the raw value read, the pointer JSON to
 * write. Aborts with 0 when a chain key is gone or changed (a logout or a replace ran first). Otherwise it writes the new
 * session, turns the session into a pointer with a fresh grace (the active ID becomes an alias now), and turns every alias of
 * the chain into a pointer to the new ID that keeps its remaining TTL (an alias is not made younger).
 */
export const ROTATE_SESSION_SCRIPT = `
local n = tonumber(ARGV[4])
for i = 1, n do
  if redis.call("get", KEYS[i + 1]) ~= ARGV[3 + 2 * i] then return 0 end
end
redis.call("set", KEYS[1], ARGV[1], "EX", ARGV[2])
for i = 1, n do
  local pointer = ARGV[4 + 2 * i]
  if i < n then
    redis.call("set", KEYS[i + 1], pointer, "KEEPTTL")
  else
    redis.call("set", KEYS[i + 1], pointer, "EX", ARGV[3])
  end
end
return 1`;

/**
 * The walk check of destroy and replace (retro sp-r2-r2-s2-F3). It follows the pointers from `start` WITHOUT a write and
 * answers false when the chain has more than `max` pointers: `resolve` reads such an ID as ended, so a script must not delete
 * or replace a part of it. A missing key or a session record ends the walk with true.
 */
const WALK_CHECK = `
local function walk_ends(start, prefix, max)
  local key, depth = start, 0
  while true do
    local raw = redis.call("get", key)
    if not raw then return true end
    local ok, value = pcall(cjson.decode, raw)
    if not (ok and type(value) == "table" and value["movedTo"]) then return true end
    depth = depth + 1
    if depth > max then return false end
    key = prefix .. value["movedTo"]
  end
end
`;

/**
 * Refresh write-back (retro sp-r2-r2-s2-F1). KEYS[1] = the session key, KEYS[2] = the lock key. ARGV = the raw session value
 * that the caller read, the lock owner value, the new JSON, the TTL (s). Writes only when the lock still holds this owner AND
 * the session key still holds the raw value read: a rotation that ran after the lock expired turned the key into a pointer,
 * and a pointer is never overwritten. Answers 1 when written, 0 otherwise. Used for the `attemptId` write and the answer write.
 */
export const REFRESH_WRITE_SCRIPT = `
if redis.call("get", KEYS[2]) ~= ARGV[2] then return 0 end
if redis.call("get", KEYS[1]) ~= ARGV[1] then return 0 end
redis.call("set", KEYS[1], ARGV[3], "EX", ARGV[4])
return 1`;

/**
 * Logout. KEYS[1] = the key of the asked ID, ARGV = session key prefix, max hops. Deletes the key and every key it points to,
 * in one step, so no rotation can slip a new owner in between. Answers -1 and deletes nothing when the chain is longer than
 * the walk limit (the ID reads as ended already).
 */
export const DESTROY_SESSION_SCRIPT = `${WALK_CHECK}
if not walk_ends(KEYS[1], ARGV[1], tonumber(ARGV[2])) then return -1 end
local key = KEYS[1]
for hop = 0, tonumber(ARGV[2]) do
  local raw = redis.call("get", key)
  if not raw then return 0 end
  redis.call("del", key)
  local ok, value = pcall(cjson.decode, raw)
  if ok and type(value) == "table" and value["movedTo"] then
    key = ARGV[1] .. value["movedTo"]
  else
    return 1
  end
end
return 1`;

/**
 * Password change. KEYS[1] = the key of the asked ID, KEYS[2] = the key of the new session. ARGV = session key prefix, ended
 * key prefix, max hops, new JSON, new TTL (s), reason code, reason TTL (s). Writes the new session, then walks from the asked
 * ID to the session that holds the tokens: each ID on the way gets the reason and its key is deleted. So the thief with an
 * old cookie gets no session at once, and a request of the same browser with the old ID or an alias gets `SESSION_REPLACED`.
 * Answers -1 and writes nothing, not even the new session, when the chain is longer than the walk limit.
 */
export const REPLACE_SESSION_SCRIPT = `${WALK_CHECK}
if not walk_ends(KEYS[1], ARGV[1], tonumber(ARGV[3])) then return -1 end
redis.call("set", KEYS[2], ARGV[4], "EX", ARGV[5])
local key = KEYS[1]
for hop = 0, tonumber(ARGV[3]) do
  redis.call("set", ARGV[2] .. string.sub(key, string.len(ARGV[1]) + 1), ARGV[6], "EX", ARGV[7])
  local raw = redis.call("get", key)
  if not raw then return 1 end
  redis.call("del", key)
  local ok, value = pcall(cjson.decode, raw)
  if ok and type(value) == "table" and value["movedTo"] then
    key = ARGV[1] .. value["movedTo"]
  else
    return 1
  end
end
return 1`;

/**
 * 401: no session or a rejected refresh; the cookie is cleared. `code` is the reason code of the API (`SESSION_IDLE_EXPIRED`,
 * ...) or `UNAUTHORIZED` when there is none.
 * 503: the session may be alive; the cookie stays and the browser may retry. `code` is `SESSION_BUSY` (the lock stayed busy
 * or the refresh failed on the network) or `SESSION_UNAVAILABLE` (Redis is unreachable, SP-BR23).
 */
export class SessionError extends Error {
  constructor(
    public readonly status: 401 | 503,
    message = "Sesi tidak valid",
    public readonly code: string = status === 503 ? "SESSION_BUSY" : "UNAUTHORIZED",
    options?: { cause?: unknown },
  ) {
    super(message, options);
    this.name = "SessionError";
  }
}

/** 256 bits from the CSPRNG, as 64 hex characters (BR12). */
export const newSessionId = (): string => randomBytes(32).toString("hex");

/** 128 bits from the CSPRNG, as 32 hex characters (SP-BR6). */
export const newAttemptId = (): string => randomBytes(16).toString("hex");

export const hashSessionId = (id: string): string => createHash("sha256").update(id).digest("hex");

const ID_FORMAT = /^[0-9a-f]{64}$/;

/** Only the hash of the ID is a key, so a Redis dump gives no usable cookie (ADR 0033 §3). */
const SESSION_KEY_PREFIX = "hris:bff:session:";
const ENDED_KEY_PREFIX = "hris:bff:session-ended:";
const keyOfHash = (hash: string): string => `${SESSION_KEY_PREFIX}${hash}`;
export const sessionKey = (id: string): string => keyOfHash(hashSessionId(id));
const lockKeyOfHash = (hash: string): string => `hris:bff:session-lock:${hash}`;
const endedKeyOfHash = (hash: string): string => `${ENDED_KEY_PREFIX}${hash}`;

/**
 * Redis is the only home of the session. When it cannot be reached, the BFF fails closed: 503 `SESSION_UNAVAILABLE`, no API
 * call, no fallback session (SP-BR23). The cause stays in `cause` for the log; the message has no Redis detail.
 */
async function viaRedis<T>(operation: () => Promise<T>): Promise<T> {
  try {
    return await operation();
  } catch (error) {
    if (error instanceof SessionError) throw error;
    throw new SessionError(503, "Layanan sesi tidak tersedia", "SESSION_UNAVAILABLE", { cause: error });
  }
}

export type SessionStoreOptions = {
  now?: () => number;
  /** Poll interval of a call that waits for the refresh lock. */
  lockWaitMs?: number;
  /** Time of one refresh call to the API before the retry. Default 5 s (SP-BR6). */
  refreshTimeoutMs?: number;
};

/** The API call of a refresh. The `attemptId` goes into the request body; a retry sends the same value. */
export type RefreshFn = (refreshToken: string, attemptId: string) => Promise<SessionTokens>;

export type WithFreshTokensOptions = {
  /**
   * The access token that got a 401. The call refreshes when the stored token is this one, and skips the refresh when another
   * call stored a new token already (SP-BR24). Without it, the call refreshes when the token is near expiry.
   */
  staleAccessToken?: string;
};

const sleep = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

class RefreshTimeoutError extends Error {
  constructor() {
    super("Refresh call timed out");
    this.name = "RefreshTimeoutError";
  }
}

/** The call, or a timeout error. The late answer of a call that timed out is ignored: the retry uses the grace rule. */
async function withTimeout<T>(call: () => Promise<T>, timeoutMs: number): Promise<T> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    return await Promise.race([
      call(),
      new Promise<never>((_resolve, reject) => {
        timer = setTimeout(() => reject(new RefreshTimeoutError()), timeoutMs);
      }),
    ]);
  } finally {
    clearTimeout(timer);
  }
}

/** The stable `code` of an API error body, when the error has one. */
export const reasonCodeOf = (error: unknown): string | undefined => {
  if (typeof error !== "object" || error === null || !("body" in error)) return undefined;
  const body = error.body;
  return typeof body === "object" && body !== null && "code" in body && typeof body.code === "string" ? body.code : undefined;
};

/** The API refused the refresh token: the session is dead. Anything else (network, timeout, 5xx, 429) is transient. */
const isRejection = (error: unknown): boolean =>
  typeof error === "object" && error !== null && "status" in error && (error.status === 401 || error.status === 403);

/**
 * What a key holds: a session, or after a rotation a pointer to the session that took over. The pointer keeps the act-as
 * state of the old ID, so a request still in flight with the old cookie does not inherit the act-as state of the new ID.
 */
type Stored = { kind: "session"; data: SessionData } | { kind: "moved"; to: string; actAs?: ActAsState };

const parse = (raw: string | null): Stored | null => {
  if (raw === null) return null;
  try {
    const value = JSON.parse(raw) as SessionData | { movedTo: string; actAs?: ActAsState };
    if ("movedTo" in value) return { kind: "moved", to: value.movedTo, ...(value.actAs ? { actAs: value.actAs } : {}) };
    return { kind: "session", data: value };
  } catch {
    return null;
  }
};

/** One key on the way from the asked ID to the session: its hash, the raw value that was read, and its own act-as state. */
type Hop = { hash: string; raw: string; actAs: ActAsState | undefined };

/**
 * The session that holds the tokens (`hash`, `data`), and the view that the holder of the asked ID sees. `chain` lists every
 * key from the asked ID to that session (the session is last): the atomic rotation checks and rewrites exactly these.
 */
type Resolved = { hash: string; data: SessionData; view: SessionData; chain: Hop[] };

const withActAs = (data: SessionData, actAs: ActAsState | undefined): SessionData => {
  const { actAs: _drop, ...rest } = data;
  return actAs ? { ...rest, actAs } : rest;
};

/**
 * Pointers a walk follows before it gives up (retro s3-F5). Rotations in the 15 s window chain pointers (A → B → C → ...); a
 * rotation rewrites every key of its chain, so a chain stays short. A longer chain is read as an ended session: fail closed.
 */
const MAX_POINTER_HOPS = 8;

export function createSessionStore(redis: RedisLike, options: SessionStoreOptions = {}) {
  const now = options.now ?? Date.now;
  const lockWaitMs = options.lockWaitMs ?? DEFAULT_LOCK_WAIT_MS;
  const refreshTimeoutMs = options.refreshTimeoutMs ?? DEFAULT_REFRESH_TIMEOUT_MS;
  const lockTtlMs = refreshTimeoutMs * 2 + LOCK_TTL_MARGIN_MS;

  const ttlSeconds = (data: SessionData): number => Math.ceil((data.refreshExpiresAt - now()) / 1000);

  /** Writes a new session under its hash. A refresh never uses it: that write is `REFRESH_WRITE_SCRIPT` (retro sp-r2-r2-s2-F1). */
  const writeHash = async (hash: string, data: SessionData): Promise<boolean> => {
    const seconds = ttlSeconds(data);
    if (seconds <= 0) return false;
    const done = await viaRedis(() => redis.set(keyOfHash(hash), JSON.stringify(data), "EX", seconds));
    return done === "OK";
  };

  const readStored = async (hash: string): Promise<Stored | null> => parse(await viaRedis(() => redis.get(keyOfHash(hash))));

  /** Follows the pointers of rotated IDs to the session that holds the tokens. */
  const resolve = async (id: string): Promise<Resolved | null> => {
    if (!ID_FORMAT.test(id)) return null;
    let hash = hashSessionId(id);
    const chain: Hop[] = [];
    let viewActAs: { value: ActAsState | undefined } | undefined;
    for (let hop = 0; hop <= MAX_POINTER_HOPS; hop += 1) {
      const raw = await viaRedis(() => redis.get(keyOfHash(hash)));
      const stored = parse(raw);
      if (raw === null || !stored) return null;
      if (stored.kind === "session") {
        chain.push({ hash, raw, actAs: stored.data.actAs });
        return { hash, data: stored.data, view: viewActAs ? withActAs(stored.data, viewActAs.value) : stored.data, chain };
      }
      chain.push({ hash, raw, actAs: stored.actAs });
      viewActAs ??= { value: stored.actAs };
      hash = stored.to;
    }
    return null;
  };

  const read = async (id: string): Promise<SessionData | null> => (await resolve(id))?.view ?? null;

  /**
   * Logout of the asked ID: one script deletes the key and every key behind its pointers (retro s3-F1). A rotation that read
   * the key before cannot recreate it afterwards, because the rotation script aborts when a key of its chain is gone.
   */
  const destroy = async (id: string): Promise<void> => {
    if (!ID_FORMAT.test(id)) return;
    // A chain over the walk limit answers -1 and changes nothing: the ID already reads as ended (retro sp-r2-r2-s2-F3).
    await viaRedis(() => redis.eval(DESTROY_SESSION_SCRIPT, 1, sessionKey(id), SESSION_KEY_PREFIX, String(MAX_POINTER_HOPS)));
  };

  /**
   * The reason code of an ID whose session ended in the last minute (a rejected refresh, a password change). It walks the
   * pointers from the asked ID until an end marker shows or the chain ends, so an ID that points to a session that ended later
   * still gets that reason (retro s3-F5). `undefined` when none is known.
   */
  const endedReason = async (id: string): Promise<string | undefined> => {
    if (!ID_FORMAT.test(id)) return undefined;
    let hash = hashSessionId(id);
    for (let hop = 0; hop <= MAX_POINTER_HOPS; hop += 1) {
      const direct = await viaRedis(() => redis.get(endedKeyOfHash(hash)));
      if (direct !== null) return direct;
      const stored = await readStored(hash);
      if (stored?.kind !== "moved") return undefined;
      hash = stored.to;
    }
    return undefined;
  };

  /** Deletes the session and keeps the reason for a minute (the other tab of the same session reads it). */
  const endWithReason = async (hash: string, code: string | undefined): Promise<void> => {
    if (code) await viaRedis(() => redis.set(endedKeyOfHash(hash), code, "EX", ENDED_REASON_TTL_SECONDS));
    await viaRedis(() => redis.del(keyOfHash(hash)));
  };

  /** One call, and one retry of the same call after a transient failure. A rejection (401, 403) is final. */
  const callWithRetry = async (call: () => Promise<SessionTokens>): Promise<SessionTokens> => {
    try {
      return await withTimeout(call, refreshTimeoutMs);
    } catch (error) {
      if (isRejection(error)) throw error;
      return await withTimeout(call, refreshTimeoutMs);
    }
  };

  /**
   * The refresh itself. The caller holds the per-session lock. Returns `null` when the key is gone: a logout ran before or
   * during the refresh and stays final, so no token goes to the caller (retro s3-F4).
   */
  const refreshLocked = async (resolved: Resolved, lock: { key: string; owner: string }, refresh: RefreshFn): Promise<SessionData | null> => {
    const { hash, data: current } = resolved;
    /**
     * Compare-and-set of the session (retro sp-r2-r2-s2-F1): it writes only while this call still owns the lock and the key
     * still holds the raw value that was read. Answers the new raw value, or `null` when the key is gone (a logout ended the
     * session). A key that changed (a rotation turned it into a pointer after the lock expired) or a lost lock throws 503
     * `SESSION_BUSY`: the retry resolves the pointer, and the `attemptId` makes the API grace rule apply.
     */
    const commit = async (expectedRaw: string, data: SessionData): Promise<string | null> => {
      const seconds = ttlSeconds(data);
      if (seconds <= 0) return null;
      const raw = JSON.stringify(data);
      const done = await viaRedis(() => redis.eval(REFRESH_WRITE_SCRIPT, 2, keyOfHash(hash), lock.key, expectedRaw, lock.owner, raw, String(seconds)));
      if (done === 1) return raw;
      if ((await viaRedis(() => redis.get(keyOfHash(hash)))) === null) return null;
      throw new SessionError(503, "Sesi sedang disegarkan, coba lagi", "SESSION_BUSY");
    };
    let storedRaw = resolved.chain[resolved.chain.length - 1]?.raw ?? "";
    // A failed attempt keeps its attemptId: the next refresh with the same refresh token resends it (the API grace rule).
    const attemptId = current.attemptId ?? newAttemptId();
    if (current.attemptId === undefined) {
      const written = await commit(storedRaw, { ...current, attemptId });
      if (written === null) return null;
      storedRaw = written;
    }

    let tokens: SessionTokens;
    try {
      tokens = await callWithRetry(() => refresh(current.refreshToken, attemptId));
    } catch (error) {
      if (isRejection(error)) {
        const code = reasonCodeOf(error);
        await endWithReason(hash, code);
        throw new SessionError(401, "Sesi berakhir", code ?? "UNAUTHORIZED");
      }
      throw new SessionError(503, "Sesi sedang disegarkan, coba lagi", "SESSION_BUSY", { cause: error });
    }
    const { attemptId: _done, ...rest } = current;
    const next: SessionData = { ...rest, ...tokens };
    // Only while the key still exists and is unchanged (retro s21-F3, s3-F4, sp-r2-r2-s2-F1): a logout that ran during the
    // call stays final and gives the caller no token.
    return (await commit(storedRaw, next)) === null ? null : next;
  };

  /**
   * Runs `work` under the per-session lock of the session that holds the tokens of `id`. A waiter waits at most 10 s, then
   * 503 `SESSION_BUSY`. The lock key follows the pointer of a rotated ID, so the old and the new ID share one lock. Returns
   * `null` when no session exists. `work` gets the session read again under the lock.
   */
  const underLock = async <T>(id: string, work: (resolved: Resolved, lock: { key: string; owner: string }) => Promise<T>, skip?: (resolved: Resolved) => T | undefined): Promise<T | null> => {
    const deadline = now() + LOCK_WAIT_LIMIT_MS;
    // A unique owner value: only this call may release the lock it took (retro s21-F1).
    const owner = randomBytes(16).toString("hex");
    for (;;) {
      const resolved = await resolve(id);
      if (!resolved) return null;
      const skipped = skip?.(resolved);
      if (skipped !== undefined) return skipped;

      // The waiter waits at most 10 s (SP-BR24). The deadline is checked before every try, so a waiter that wakes up
      // after it never takes a free lock and starts a refresh of its own (retro s21-F5).
      if (now() >= deadline) throw new SessionError(503, "Sesi sedang disegarkan, coba lagi");
      const locked = await viaRedis(() => redis.set(lockKeyOfHash(resolved.hash), owner, "PX", lockTtlMs, "NX"));
      if (locked !== "OK") {
        await sleep(lockWaitMs);
        continue;
      }
      try {
        // Another call may have refreshed or rotated between our read and our lock.
        const current = await resolve(id);
        if (!current) return null;
        if (current.hash !== resolved.hash) continue;
        const skippedNow = skip?.(current);
        if (skippedNow !== undefined) return skippedNow;
        return await work(current, { key: lockKeyOfHash(resolved.hash), owner });
      } finally {
        // A failed release must not hide the result: the lock key has a TTL. The script deletes only our own value.
        await redis.eval(RELEASE_LOCK_SCRIPT, 1, lockKeyOfHash(resolved.hash), owner).catch(() => undefined);
      }
    }
  };

  return {
    read,
    destroy,
    endedReason,

    /**
     * Proves that Redis answers, before the sign-in calls the API (SP-BR23, SP-AC23). A sign-in that cannot store its
     * session must not create an API session. Throws 503 `SESSION_UNAVAILABLE`.
     */
    async assertAvailable(): Promise<void> {
      await viaRedis(() => redis.get(keyOfHash("availability-probe")));
    },

    /** New session with a new ID (sign-in). */
    async create(data: SessionData): Promise<string> {
      const id = newSessionId();
      await writeHash(hashSessionId(id), data);
      return id;
    },

    /**
     * New ID for a new identity (sign-in). The old key keeps its data for 15 s (EXPIRE), not DEL: a request in flight
     * with the old cookie must not get a 401 (A1). `destroy` deletes at once. Act-as start and end, the password change, and
     * the flag change use `rotateSession`, which keeps the tokens of the stored session.
     */
    async rotate(oldId: string, data: SessionData): Promise<string> {
      const id = newSessionId();
      await writeHash(hashSessionId(id), data);
      if (ID_FORMAT.test(oldId)) await viaRedis(() => redis.expire(sessionKey(oldId), ROTATE_GRACE_SECONDS));
      return id;
    },

    /**
     * New session for the same browser after a password change (SP-BR10): new tokens, new ID. One script resolves the owner
     * of the old ID, so an alias of a rotation (`A → B`) is covered too. Every key on the way is deleted at once, so a thief
     * who holds an old cookie gets no session, not even for a moment. Every ID on the way keeps the reason
     * `SESSION_REPLACED` for 15 s: a request of the same browser that left with the old cookie (or the cookie of the
     * session behind it) answers 401 with that code, and the guard keeps the cookie, so the response cannot remove the new
     * cookie (retro s19-F3, s3-F2).
     */
    async replace(oldId: string, data: SessionData): Promise<string> {
      const id = newSessionId();
      const seconds = Math.max(1, ttlSeconds(data));
      if (!ID_FORMAT.test(oldId)) {
        await writeHash(hashSessionId(id), data);
        return id;
      }
      const done = await viaRedis(() =>
        redis.eval(
          REPLACE_SESSION_SCRIPT,
          2,
          sessionKey(oldId),
          sessionKey(id),
          SESSION_KEY_PREFIX,
          ENDED_KEY_PREFIX,
          String(MAX_POINTER_HOPS),
          JSON.stringify(data),
          String(seconds),
          SESSION_REPLACED_CODE,
          String(ROTATE_GRACE_SECONDS),
        ),
      );
      // A chain over the walk limit changes nothing and issues no session: the old ID reads as ended (retro sp-r2-r2-s2-F3).
      if (done === -1) throw new SessionError(401, "Sesi berakhir", SESSION_ENDED_CODE);
      return id;
    },

    /**
     * New ID for the same session (act-as start, act-as end, flag change). Under the refresh lock it reads the stored
     * session, so the new ID takes the tokens that a parallel refresh stored, never the copy of the request start (retro
     * s19-F4). `change` builds the new data from that read. One script publishes the new session and turns the old keys into
     * pointers (the session becomes a pointer for 15 s, an alias keeps its remaining TTL). A request in flight with an old
     * cookie reaches the same tokens, the same lock, and the same `attemptId`, so two IDs never refresh one refresh token
     * (retro s21-F2). The script aborts when a key of the chain is gone or changed: a logout or a password change that ran
     * since the read is final, and the rotation never brings the old ID back (retro s3-F1, s3-F3, s3-F6). Returns the new ID,
     * or `null` when no session exists.
     */
    async rotateSession(oldId: string, change: (current: SessionData) => SessionData): Promise<string | null> {
      return underLock<string | null>(oldId, async (resolved) => {
        const next = change(resolved.view);
        const id = newSessionId();
        const newHash = hashSessionId(id);
        const seconds = ttlSeconds(next);
        if (seconds <= 0) return null;
        const pointerOf = (actAs: ActAsState | undefined) => JSON.stringify({ movedTo: newHash, ...(actAs ? { actAs } : {}) });
        const keys = [keyOfHash(newHash), ...resolved.chain.map((hop) => keyOfHash(hop.hash))];
        const perHop = resolved.chain.flatMap((hop) => [hop.raw, pointerOf(hop.actAs)]);
        const done = await viaRedis(() =>
          redis.eval(ROTATE_SESSION_SCRIPT, keys.length, ...keys, JSON.stringify(next), String(seconds), String(ROTATE_GRACE_SECONDS), String(resolved.chain.length), ...perHop),
        );
        return done === 1 ? id : null;
      });
    },

    /**
     * The session with an access token that is not near expiry. One refresh runs per session at a time, for the timed refresh
     * and for the refresh after a 401: a second call waits for the lock, reads the session again, and skips the refresh when
     * another call did it (SP-BR24). A waiter waits at most 10 s, then 503 `SESSION_BUSY`.
     */
    async withFreshTokens(id: string, refresh: RefreshFn, options: WithFreshTokensOptions = {}): Promise<SessionData | null> {
      const needsRefresh = (data: SessionData): boolean =>
        options.staleAccessToken !== undefined
          ? data.accessToken === options.staleAccessToken
          : data.accessExpiresAt - now() <= REFRESH_WINDOW_MS;

      return underLock<SessionData | null>(
        id,
        async (resolved, lock) => {
          const next = await refreshLocked(resolved, lock, refresh);
          if (next === null) return null;
          // The caller of a rotated ID keeps the act-as state of that ID.
          return resolved.view.actAs === resolved.data.actAs ? next : withActAs(next, resolved.view.actAs);
        },
        (resolved) => (needsRefresh(resolved.data) ? undefined : resolved.view),
      );
    },
  };
}

export type SessionStore = ReturnType<typeof createSessionStore>;

/** The shape of `AuthSession` in the contract that the session keeps (the user stays out of Redis). */
export type AuthSessionTokens = {
  accessToken: string;
  refreshToken: string;
  /** Seconds. */
  accessTokenExpiresIn: number;
  /** Seconds. */
  refreshTokenExpiresIn: number;
  /** Seconds to the absolute end. An API that predates session persistence does not send it (plan N1). */
  sessionExpiresIn?: number;
};

export const tokensFromAuthSession = (session: AuthSessionTokens, now: number = Date.now()): SessionTokens => ({
  accessToken: session.accessToken,
  refreshToken: session.refreshToken,
  accessExpiresAt: now + session.accessTokenExpiresIn * 1000,
  refreshExpiresAt: now + session.refreshTokenExpiresIn * 1000,
  ...(session.sessionExpiresIn === undefined ? {} : { sessionExpiresAt: now + session.sessionExpiresIn * 1000 }),
});

/**
 * The cookie `Max-Age` at sign-in: the time to the absolute end (SP-BR15). It never grows on a refresh. An API without
 * `sessionExpiresIn` gets the refresh token life (rollout order, plan N1).
 */
export const cookieMaxAgeSeconds = (session: AuthSessionTokens): number => session.sessionExpiresIn ?? session.refreshTokenExpiresIn;

/**
 * The cookie `Max-Age` of a session that rotates its ID (act-as start and end): the time left to the absolute end (SP-BR15).
 * A session that has no absolute end in its record (stored before this field) gets the refresh token life.
 */
export const cookieMaxAgeOfSession = (data: SessionTokens, now: number): number =>
  Math.max(1, Math.ceil(((data.sessionExpiresAt ?? data.refreshExpiresAt) - now) / 1000));

/**
 * The 401 of a session that no longer exists. It carries the reason when a rejected refresh ended it a moment ago.
 * Redis down: the read throws 503 `SESSION_UNAVAILABLE` and fails closed, it is never read as an invalid session (SP-BR23).
 */
export async function sessionEndedError(store: SessionStore, sessionId: string): Promise<SessionError> {
  const code = await store.endedReason(sessionId);
  // No reason is known (the key is gone): the generic ended code maps to the `expired` notice (flow.md, retro s20-F1).
  // `UNAUTHORIZED` stays for a request with no cookie, which has no session to end.
  return new SessionError(401, "Sesi berakhir", code ?? SESSION_ENDED_CODE);
}

/**
 * The first check of every server function (BR4, AC5). It throws 401 before any API call when the cookie is
 * missing or malformed, or when no session has this ID. Redis down: 503 `SESSION_UNAVAILABLE`, no API call (SP-BR23).
 */
export async function requireSession(
  store: SessionStore,
  sessionId: string | undefined,
  refresh: RefreshFn,
): Promise<SessionData> {
  if (!sessionId || !ID_FORMAT.test(sessionId)) throw new SessionError(401);
  const data = await store.withFreshTokens(sessionId, refresh);
  if (!data) throw await sessionEndedError(store, sessionId);
  return data;
}

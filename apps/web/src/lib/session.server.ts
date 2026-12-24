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
/** Deletes the lock only when it still holds the value of this owner (compare-and-delete in one Redis call). */
const RELEASE_LOCK_SCRIPT = `if redis.call("get", KEYS[1]) == ARGV[1] then return redis.call("del", KEYS[1]) else return 0 end`;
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
  set(key: string, value: string, mode: "PX", milliseconds: number, nx: "NX"): Promise<unknown>;
  expire(key: string, seconds: number): Promise<number>;
  del(key: string): Promise<number>;
  /** Runs a Lua script. The store uses it only to release its own lock. */
  eval(script: string, numKeys: number, ...args: string[]): Promise<unknown>;
}

/** The old key of a rotation lives this long, so a request sent before the new cookie arrived still finds a session. */
const ROTATE_GRACE_SECONDS = 15;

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
export const sessionKey = (id: string): string => `hris:bff:session:${hashSessionId(id)}`;
const lockKey = (id: string): string => `hris:bff:session-lock:${hashSessionId(id)}`;
const endedKey = (id: string): string => `hris:bff:session-ended:${hashSessionId(id)}`;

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

const parse = (raw: string | null): SessionData | null => {
  if (raw === null) return null;
  try {
    return JSON.parse(raw) as SessionData;
  } catch {
    return null;
  }
};

export function createSessionStore(redis: RedisLike, options: SessionStoreOptions = {}) {
  const now = options.now ?? Date.now;
  const lockWaitMs = options.lockWaitMs ?? DEFAULT_LOCK_WAIT_MS;
  const refreshTimeoutMs = options.refreshTimeoutMs ?? DEFAULT_REFRESH_TIMEOUT_MS;
  const lockTtlMs = refreshTimeoutMs * 2 + LOCK_TTL_MARGIN_MS;

  const write = async (id: string, data: SessionData): Promise<void> => {
    const seconds = Math.ceil((data.refreshExpiresAt - now()) / 1000);
    if (seconds <= 0) return;
    await viaRedis(() => redis.set(sessionKey(id), JSON.stringify(data), "EX", seconds));
  };

  const read = async (id: string): Promise<SessionData | null> => {
    if (!ID_FORMAT.test(id)) return null;
    return parse(await viaRedis(() => redis.get(sessionKey(id))));
  };

  const destroy = async (id: string): Promise<void> => {
    if (!ID_FORMAT.test(id)) return;
    await viaRedis(() => redis.del(sessionKey(id)));
  };

  /** The reason code of a session that a rejected refresh ended in the last minute. `undefined` when none is known. */
  const endedReason = async (id: string): Promise<string | undefined> => {
    if (!ID_FORMAT.test(id)) return undefined;
    return (await viaRedis(() => redis.get(endedKey(id)))) ?? undefined;
  };

  /** Deletes the session and keeps the reason for a minute (the other tab of the same session reads it). */
  const endWithReason = async (id: string, code: string | undefined): Promise<void> => {
    if (code) await viaRedis(() => redis.set(endedKey(id), code, "EX", ENDED_REASON_TTL_SECONDS));
    await destroy(id);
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

  /** The refresh itself. The caller holds the per-session lock. */
  const refreshLocked = async (id: string, current: SessionData, refresh: RefreshFn): Promise<SessionData> => {
    // A failed attempt keeps its attemptId: the next refresh with the same refresh token resends it (the API grace rule).
    const attemptId = current.attemptId ?? newAttemptId();
    if (current.attemptId === undefined) await write(id, { ...current, attemptId });

    let tokens: SessionTokens;
    try {
      tokens = await callWithRetry(() => refresh(current.refreshToken, attemptId));
    } catch (error) {
      if (isRejection(error)) {
        const code = reasonCodeOf(error);
        await endWithReason(id, code);
        throw new SessionError(401, "Sesi berakhir", code ?? "UNAUTHORIZED");
      }
      throw new SessionError(503, "Sesi sedang disegarkan, coba lagi", "SESSION_BUSY", { cause: error });
    }
    const { attemptId: _done, ...rest } = current;
    const next: SessionData = { ...rest, ...tokens };
    await write(id, next);
    return next;
  };

  return {
    read,
    destroy,
    endedReason,

    /** New session with a new ID (sign-in). */
    async create(data: SessionData): Promise<string> {
      const id = newSessionId();
      await write(id, data);
      return id;
    },

    /**
     * New ID, the same or new data (sign-in, act-as start, act-as end). The old key keeps its old data for 15 s
     * (EXPIRE), not DEL: a request in flight with the old cookie must not get a 401 (A1). `destroy` deletes at once.
     */
    async rotate(oldId: string, data: SessionData): Promise<string> {
      const id = newSessionId();
      await write(id, data);
      if (ID_FORMAT.test(oldId)) await viaRedis(() => redis.expire(sessionKey(oldId), ROTATE_GRACE_SECONDS));
      return id;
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

      const deadline = now() + LOCK_WAIT_LIMIT_MS;
      // A unique owner value: only this call may release the lock it took (retro s21-F1).
      const owner = randomBytes(16).toString("hex");
      for (;;) {
        const data = await read(id);
        if (!data) return null;
        if (!needsRefresh(data)) return data;

        // The waiter waits at most 10 s (SP-BR24). The deadline is checked before every try, so a waiter that wakes up
        // after it never takes a free lock and starts a refresh of its own (retro s21-F5).
        if (now() >= deadline) throw new SessionError(503, "Sesi sedang disegarkan, coba lagi");
        const locked = await viaRedis(() => redis.set(lockKey(id), owner, "PX", lockTtlMs, "NX"));
        if (locked !== "OK") {
          await sleep(lockWaitMs);
          continue;
        }
        try {
          // Another call may have refreshed between our read and our lock.
          const current = await read(id);
          if (!current) return null;
          if (!needsRefresh(current)) return current;
          return await refreshLocked(id, current, refresh);
        } finally {
          // A failed release must not hide the result: the lock key has a TTL. The script deletes only our own value.
          await redis.eval(RELEASE_LOCK_SCRIPT, 1, lockKey(id), owner).catch(() => undefined);
        }
      }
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
});

/**
 * The cookie `Max-Age` at sign-in: the time to the absolute end (SP-BR15). It never grows on a refresh. An API without
 * `sessionExpiresIn` gets the refresh token life (rollout order, plan N1).
 */
export const cookieMaxAgeSeconds = (session: AuthSessionTokens): number => session.sessionExpiresIn ?? session.refreshTokenExpiresIn;

/**
 * The 401 of a session that no longer exists. It carries the reason when a rejected refresh ended it a moment ago.
 * Redis down: the read throws 503 `SESSION_UNAVAILABLE` and fails closed, it is never read as an invalid session (SP-BR23).
 */
export async function sessionEndedError(store: SessionStore, sessionId: string): Promise<SessionError> {
  const code = await store.endedReason(sessionId);
  return new SessionError(401, "Sesi berakhir", code ?? "UNAUTHORIZED");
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

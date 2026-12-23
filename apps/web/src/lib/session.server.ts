// Server-side session of the BFF (ADR 0033 §2, §3, §5, §6, §7). No framework import: the cookie I/O lives in
// `session.middleware.ts`, so this file is testable with a fake Redis.
import { createHash, randomBytes } from "node:crypto";

export const SESSION_COOKIE = "__Host-hris_session";

/** `__Host-` needs Secure, Path=/, and no Domain. Lax keeps a signed-in user signed in on a link from mail (ADR 0033 §2). */
export const SESSION_COOKIE_OPTIONS = { httpOnly: true, secure: true, path: "/", sameSite: "lax" } as const;

/** Refresh when the access token has less than this left. */
const REFRESH_WINDOW_MS = 30_000;
const LOCK_TTL_MS = 10_000;
const LOCK_WAIT_LIMIT_MS = 10_000;
const DEFAULT_LOCK_WAIT_MS = 50;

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
};

/** The ioredis calls that the store uses. */
export interface RedisLike {
  get(key: string): Promise<string | null>;
  set(key: string, value: string, mode: "EX", seconds: number): Promise<unknown>;
  set(key: string, value: string, mode: "PX", milliseconds: number, nx: "NX"): Promise<unknown>;
  expire(key: string, seconds: number): Promise<number>;
  del(key: string): Promise<number>;
}

/** The old key of a rotation lives this long, so a request sent before the new cookie arrived still finds a session. */
const ROTATE_GRACE_SECONDS = 15;

/**
 * 401: no session or a rejected refresh; the cookie is cleared. 503: the session may be alive (the refresh lock stayed
 * busy); the cookie stays and the browser may retry.
 */
export class SessionError extends Error {
  constructor(
    public readonly status: 401 | 503,
    message = "Sesi tidak valid",
  ) {
    super(message);
    this.name = "SessionError";
  }
}

/** 256 bits from the CSPRNG, as 64 hex characters (BR12). */
export const newSessionId = (): string => randomBytes(32).toString("hex");

export const hashSessionId = (id: string): string => createHash("sha256").update(id).digest("hex");

const ID_FORMAT = /^[0-9a-f]{64}$/;

/** Only the hash of the ID is a key, so a Redis dump gives no usable cookie (ADR 0033 §3). */
export const sessionKey = (id: string): string => `hris:bff:session:${hashSessionId(id)}`;
const lockKey = (id: string): string => `hris:bff:session-lock:${hashSessionId(id)}`;

export type SessionStoreOptions = {
  now?: () => number;
  /** Poll interval of a call that waits for the refresh lock. */
  lockWaitMs?: number;
};

export type RefreshFn = (refreshToken: string) => Promise<SessionTokens>;

const sleep = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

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

  const write = async (id: string, data: SessionData): Promise<void> => {
    const seconds = Math.ceil((data.refreshExpiresAt - now()) / 1000);
    if (seconds <= 0) return;
    await redis.set(sessionKey(id), JSON.stringify(data), "EX", seconds);
  };

  const read = async (id: string): Promise<SessionData | null> => {
    if (!ID_FORMAT.test(id)) return null;
    return parse(await redis.get(sessionKey(id)));
  };

  const destroy = async (id: string): Promise<void> => {
    if (!ID_FORMAT.test(id)) return;
    await redis.del(sessionKey(id));
  };

  return {
    read,
    destroy,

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
      if (ID_FORMAT.test(oldId)) await redis.expire(sessionKey(oldId), ROTATE_GRACE_SECONDS);
      return id;
    },

    /**
     * The session with an access token that is not near expiry. One refresh runs per session at a time:
     * a second call waits for the lock and reads the new tokens (ASSUMPTION A1).
     */
    async withFreshTokens(id: string, refresh: RefreshFn): Promise<SessionData | null> {
      const deadline = now() + LOCK_WAIT_LIMIT_MS;
      for (;;) {
        const data = await read(id);
        if (!data) return null;
        if (data.accessExpiresAt - now() > REFRESH_WINDOW_MS) return data;

        const locked = await redis.set(lockKey(id), "1", "PX", LOCK_TTL_MS, "NX");
        if (locked !== "OK") {
          if (now() >= deadline) throw new SessionError(503, "Sesi sedang disegarkan, coba lagi");
          await sleep(lockWaitMs);
          continue;
        }
        try {
          // Another call may have refreshed between our read and our lock.
          const current = await read(id);
          if (!current) return null;
          if (current.accessExpiresAt - now() > REFRESH_WINDOW_MS) return current;

          let tokens: SessionTokens;
          try {
            tokens = await refresh(current.refreshToken);
          } catch (error) {
            if (isRejection(error)) {
              await destroy(id);
              throw new SessionError(401, "Sesi berakhir");
            }
            throw error;
          }
          const next: SessionData = { ...current, ...tokens };
          await write(id, next);
          return next;
        } finally {
          await redis.del(lockKey(id));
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
};

export const tokensFromAuthSession = (session: AuthSessionTokens, now: number = Date.now()): SessionTokens => ({
  accessToken: session.accessToken,
  refreshToken: session.refreshToken,
  accessExpiresAt: now + session.accessTokenExpiresIn * 1000,
  refreshExpiresAt: now + session.refreshTokenExpiresIn * 1000,
});

const isRejection = (error: unknown): boolean =>
  typeof error === "object" && error !== null && "status" in error && (error.status === 401 || error.status === 403);

/**
 * The first check of every server function (BR4, AC5). It throws 401 before any API call when the cookie is
 * missing or malformed, or when no session has this ID.
 */
export async function requireSession(
  store: SessionStore,
  sessionId: string | undefined,
  refresh: RefreshFn,
): Promise<SessionData> {
  if (!sessionId || !ID_FORMAT.test(sessionId)) throw new SessionError(401);
  const data = await store.withFreshTokens(sessionId, refresh);
  if (!data) throw new SessionError(401);
  return data;
}

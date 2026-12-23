// Framework wiring of the BFF session: Redis client, cookie I/O, client IP, and the `resolveSessionContext`
// that the `requireSessionMiddleware` of `session.middleware.ts` calls (ADR 0033 §5). The decisions live in `session.server.ts`, `api.server.ts`, and `csrf.ts`; they have tests.
import { deleteCookie, getCookie, getRequestHeader, getRequestIP, setCookie } from "@tanstack/react-start/server";
import { Redis } from "ioredis";
import { readServerEnv, type ServerEnv } from "@/lib/app-env";
import { createApiClient, resolveClientIp, type ApiClient, type MethodsOf, type SuccessData } from "@/lib/api.server";
import type { ApiPath } from "@/lib/api-paths";
import type { BffResult, Wire } from "@/lib/bff-result";
import {
  callAsSession,
  type RawSessionCallDeps,
  type SessionCallContext,
  type SessionCallDeps,
  type SessionCallOptions,
} from "@/lib/session-call.server";
import { warnOnEvictingRedisPolicy } from "@/lib/session-redis-policy.server";
import {
  createSessionStore,
  requireSession,
  SESSION_COOKIE,
  SESSION_COOKIE_OPTIONS,
  tokensFromAuthSession,
  type RefreshFn,
  type SessionData,
  type SessionStore,
} from "@/lib/session.server";

let cachedEnv: ServerEnv | undefined;
let cachedRedis: Redis | undefined;
let cachedStore: SessionStore | undefined;
let cachedApi: ApiClient | undefined;

/** Server env, read and checked on first use. */
export const serverEnv = (): ServerEnv => (cachedEnv ??= readServerEnv(process.env));

export const sessionStore = (): SessionStore => {
  if (!cachedStore) {
    cachedRedis = new Redis(serverEnv().redisUrl, { maxRetriesPerRequest: 2 });
    cachedStore = createSessionStore(cachedRedis);
    // One startup warning for an evicting policy (SP-BR18). It never blocks and never throws.
    void warnOnEvictingRedisPolicy(cachedRedis, (message) => console.warn(message));
  }
  return cachedStore;
};

export const apiClient = (): ApiClient => {
  if (!cachedApi) {
    const env = serverEnv();
    cachedApi = createApiClient({ apiUrl: env.apiUrl, bffSecret: env.bffSecret });
  }
  return cachedApi;
};

/** Client IP of the current request (ADR 0033 §8, BR7). */
export const currentClientIp = (): string =>
  resolveClientIp({
    socketIp: getRequestIP() ?? null,
    forwardedFor: getRequestHeader("x-forwarded-for") ?? null,
    trustedProxy: serverEnv().trustedProxy,
  });

/** The browser user agent of the current request. The API stores it for the device list (api.md OI3). */
export const currentClientUserAgent = (): string | undefined => getRequestHeader("user-agent") ?? undefined;

/**
 * The API refresh of the current request. The `attemptId` is part of the body, and a retry sends the same value (SP-BR6).
 * The refresh token and the attemptId never go to a log.
 */
export const apiRefresh = (): RefreshFn => {
  const clientIp = currentClientIp();
  const clientUserAgent = currentClientUserAgent();
  return async (refreshToken, attemptId) =>
    tokensFromAuthSession(
      await apiClient().call("/api/auth/refresh", "post", {
        clientIp,
        ...(clientUserAgent ? { clientUserAgent } : {}),
        body: { refreshToken, attemptId },
      }),
    );
};

export const readSessionCookie = (): string | undefined => getCookie(SESSION_COOKIE);

export const writeSessionCookie = (id: string, maxAgeSeconds: number): void =>
  setCookie(SESSION_COOKIE, id, { ...SESSION_COOKIE_OPTIONS, maxAge: maxAgeSeconds });

export const clearSessionCookie = (): void => deleteCookie(SESSION_COOKIE, SESSION_COOKIE_OPTIONS);

export const sessionCallDeps = (): SessionCallDeps => ({
  api: apiClient(),
  store: sessionStore(),
  cookies: { write: writeSessionCookie, clear: clearSessionCookie },
  refresh: apiRefresh(),
});

/** The deps of `callRawAsSession` (the CSV downloads of the employee import). */
export const rawSessionCallDeps = (): RawSessionCallDeps => ({
  api: apiClient(),
  store: sessionStore(),
  cookies: { write: writeSessionCookie, clear: clearSessionCookie },
  refresh: apiRefresh(),
});

/**
 * One API call in the name of the session of a server function (`context` comes from `requireSessionMiddleware`).
 * The result is typed from the contract: the success data of the operation `paths[P][M]`. The response is not parsed
 * at runtime (Zod stays for forms), so the type is the contract of the locked OpenAPI file.
 */
export const bffCall = <P extends ApiPath, M extends MethodsOf<P>>(
  context: SessionCallContext,
  path: P,
  method: M,
  options?: SessionCallOptions<P, M> & { tokenKind?: "own" | "effective"; keepSessionOn401?: boolean },
): Promise<BffResult<Wire<SuccessData<P, M>>>> =>
  // reason: `Wire` only widens the contract `unknown` fields to `Json` for the serializable server-function type (FT01).
  callAsSession(sessionCallDeps(), context, path, method, options) as unknown as Promise<BffResult<Wire<SuccessData<P, M>>>>;

/**
 * The session of the current request, for a server function and for a server route (BR4). It throws `SessionError`
 * when the cookie is missing or malformed or no session has this ID, before any API call.
 */
export async function resolveSessionContext(): Promise<SessionCallContext> {
  const sessionId = readSessionCookie();
  const clientIp = currentClientIp();
  const clientUserAgent = currentClientUserAgent();
  const session: SessionData = await requireSession(sessionStore(), sessionId, apiRefresh());
  return { sessionId: sessionId as string, session, clientIp, ...(clientUserAgent ? { clientUserAgent } : {}) };
}

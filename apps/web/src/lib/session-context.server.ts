// Framework wiring of the BFF session: Redis client, cookie I/O, client IP, and the `resolveSessionContext`
// that the `requireSessionMiddleware` of `session.middleware.ts` calls (ADR 0033 §5). The decisions live in `session.server.ts`, `api.server.ts`, and `csrf.ts`; they have tests.
import { deleteCookie, getCookie, getRequestHeader, getRequestIP, setCookie } from "@tanstack/react-start/server";
import { Redis } from "ioredis";
import { readServerEnv, type ServerEnv } from "@/lib/app-env";
import { createApiClient, resolveClientIp, type ApiClient, type MethodsOf } from "@/lib/api.server";
import type { ApiPath } from "@/lib/api-paths";
import type { BffResult, Json } from "@/lib/bff-result";
import { callAsSession, type SessionCallContext, type SessionCallDeps, type SessionCallOptions } from "@/lib/session-call.server";
import {
  createSessionStore,
  requireSession,
  SESSION_COOKIE,
  SESSION_COOKIE_OPTIONS,
  tokensFromAuthSession,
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

export const readSessionCookie = (): string | undefined => getCookie(SESSION_COOKIE);

export const writeSessionCookie = (id: string, maxAgeSeconds: number): void =>
  setCookie(SESSION_COOKIE, id, { ...SESSION_COOKIE_OPTIONS, maxAge: maxAgeSeconds });

export const clearSessionCookie = (): void => deleteCookie(SESSION_COOKIE, SESSION_COOKIE_OPTIONS);

export const sessionCallDeps = (): SessionCallDeps => ({
  api: apiClient(),
  store: sessionStore(),
  cookies: { write: writeSessionCookie, clear: clearSessionCookie },
});

/**
 * One API call in the name of the session of a server function (`context` comes from `requireSessionMiddleware`).
 * The data is typed as JSON on the wire: the service parses it with its shared schema, so the contract types stay
 * on the server side and the transport type stays serializable.
 */
export const bffCall = <P extends ApiPath, M extends MethodsOf<P>>(
  context: SessionCallContext,
  path: P,
  method: M,
  options?: SessionCallOptions<P, M> & { tokenKind?: "own" | "effective"; keepSessionOn401?: boolean },
): Promise<BffResult<Json>> =>
  callAsSession(sessionCallDeps(), context, path, method, options) as Promise<BffResult<Json>>;

/**
 * The session of the current request, for a server function and for a server route (BR4). It throws `SessionError`
 * when the cookie is missing or malformed or no session has this ID, before any API call.
 */
export async function resolveSessionContext(): Promise<SessionCallContext> {
  const sessionId = readSessionCookie();
  const clientIp = currentClientIp();
  const session: SessionData = await requireSession(sessionStore(), sessionId, async (refreshToken) => {
    const fresh = await apiClient().call("/api/auth/refresh", "post", { clientIp, body: { refreshToken } });
    return tokensFromAuthSession(fresh);
  });
  return { sessionId: sessionId as string, session, clientIp };
}

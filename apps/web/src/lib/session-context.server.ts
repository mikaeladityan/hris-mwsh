// Framework wiring of the BFF session: Redis client, cookie I/O, client IP, and the `requireSession` function
// middleware (ADR 0033 §5). The decisions live in `session.server.ts`, `api.server.ts`, and `csrf.ts`; they have tests.
import { createMiddleware } from "@tanstack/react-start";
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
  SessionError,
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
  options?: SessionCallOptions<P, M> & { tokenKind?: "own" | "effective" },
): Promise<BffResult<Json>> =>
  callAsSession(sessionCallDeps(), context, path, method, options) as Promise<BffResult<Json>>;

const unauthorized = (message: string): Response =>
  new Response(JSON.stringify({ success: false, error: "UnauthorizedError", code: "UNAUTHORIZED", message }), {
    status: 401,
    headers: { "Content-Type": "application/json", "Cache-Control": "private, no-store" },
  });

/**
 * Runs first in every server function that needs a user (BR4, AC5). No cookie, a malformed cookie, or an unknown ID
 * answers 401 before any API call. It refreshes the access token under a lock when it is near expiry (A1).
 * The context holds the session and the client IP; the handler picks the API path from the contract.
 */
export const requireSessionMiddleware = createMiddleware({ type: "function" }).server(async ({ next }) => {
  const sessionId = readSessionCookie();
  const clientIp = currentClientIp();
  let session: SessionData;
  try {
    session = await requireSession(sessionStore(), sessionId, async (refreshToken) => {
      const fresh = await apiClient().call("/api/auth/refresh", "post", { clientIp, body: { refreshToken } });
      return tokensFromAuthSession(fresh);
    });
  } catch (error) {
    if (error instanceof SessionError) {
      clearSessionCookie();
      throw unauthorized(error.message);
    }
    throw error;
  }
  return next({ context: { sessionId: sessionId as string, session, clientIp } });
});

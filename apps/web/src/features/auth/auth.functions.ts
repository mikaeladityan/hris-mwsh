// Server functions of the auth feature (ADR 0033 §1, §5, §7). The browser calls these; only the BFF calls the API.
// A state-changing function uses POST, so the CSRF middleware of `start.ts` checks it (§4).
import { createMiddleware, createServerFn } from "@tanstack/react-start";
import { setResponseHeader } from "@tanstack/react-start/server";
import {
  apiClient,
  bffCall,
  clearSessionCookie,
  currentClientIp,
  readSessionCookie,
  sessionStore,
  writeSessionCookie,
} from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";
import { USER_DATA_CACHE_CONTROL } from "./auth.cache";
import { loadShellSession, signIn, signOut, type AuthSessionDeps } from "./auth-session.server";
import { RequestLoginSchema } from "./auth.schema";

const noStore = createMiddleware({ type: "function" }).server(async ({ next }) => {
  setResponseHeader("Cache-Control", USER_DATA_CACHE_CONTROL);
  return next();
});

const authSessionDeps = (): AuthSessionDeps => ({
  store: sessionStore(),
  api: apiClient(),
  cookies: { read: readSessionCookie, write: writeSessionCookie, clear: clearSessionCookie },
  clientIp: currentClientIp(),
  warn: (message, meta) => console.warn(message, meta),
});

/** Public: it needs no session. A refused login is a value, so the browser keeps the status for the form. */
export const loginFn = createServerFn({ method: "POST" })
  .middleware([noStore])
  .validator(RequestLoginSchema)
  .handler(({ data }) => signIn(authSessionDeps(), data));

export const logoutFn = createServerFn({ method: "POST" })
  .middleware([noStore])
  .handler(async () => {
    await signOut(authSessionDeps());
    return { ok: true as const };
  });

/** The shell guard and the `/me` bootstrap. It reads the session by itself: a route guard is UX only (BR4). */
export const shellSessionFn = createServerFn({ method: "GET" })
  .middleware([noStore])
  .handler(() => loadShellSession(authSessionDeps()));

/**
 * `/api/auth/me` of the act-as target: the call carries the act-as token of the session (ADR 0033 §3). The shell
 * function above always answers for the own account.
 */
export const actAsMeFn = createServerFn({ method: "GET" })
  .middleware([noStore, requireSessionMiddleware])
  .handler(({ context }) => bffCall(context, "/api/auth/me", "get"));

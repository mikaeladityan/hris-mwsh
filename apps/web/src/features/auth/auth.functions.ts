// Server functions of the auth feature (ADR 0033 §1, §5, §7). The browser calls these; only the BFF calls the API.
// A state-changing function uses POST, so the CSRF middleware of `start.ts` checks it (§4).
import { createMiddleware, createServerFn } from "@tanstack/react-start";
import { setResponseHeader } from "@tanstack/react-start/server";
import {
  apiClient,
  bffCall,
  clearSessionCookie,
  currentClientIp,
  currentClientUserAgent,
  readSessionCookie,
  sessionStore,
  writeSessionCookie,
} from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";
import { USER_DATA_CACHE_CONTROL } from "./auth.cache";
import { loadShellSession, signIn, signOut, type AuthSessionDeps } from "./auth-session.server";
import { redeemAccountLink } from "./auth-link.server";
import { RequestLoginSchema } from "./auth.schema";
import type { RequestAuthLinkRedeemDTO } from "@/lib/contract-types";

const noStore = createMiddleware({ type: "function" }).server(async ({ next }) => {
  setResponseHeader("Cache-Control", USER_DATA_CACHE_CONTROL);
  return next();
});

const authSessionDeps = (): AuthSessionDeps => ({
  store: sessionStore(),
  api: apiClient(),
  cookies: { read: readSessionCookie, write: writeSessionCookie, clear: clearSessionCookie },
  clientIp: currentClientIp(),
  clientUserAgent: currentClientUserAgent(),
  warn: (message, meta) => console.warn(message, meta),
});

/** Public: it needs no session. A refused login is a value, so the browser keeps the status for the form. */
export const loginFn = createServerFn({ method: "POST" })
  .middleware([noStore])
  .validator(RequestLoginSchema)
  .handler(({ data }) => signIn(authSessionDeps(), data));

/** Keeps only `token` and `password`, so the browser adds no other field. The API checks the values (AA-BR6). */
const linkRedeemInput = (data: unknown): RequestAuthLinkRedeemDTO => {
  const value = typeof data === "object" && data !== null ? data : {};
  const token = "token" in value ? value.token : undefined;
  const password = "password" in value ? value.password : undefined;
  if (typeof token !== "string" || typeof password !== "string") throw new Error("Invalid link redeem input");
  return { token, password };
};

/**
 * Public: it needs no session and sets no cookie (AA-BR8). `noStore` keeps the answer out of every cache (AA-BR9).
 * The token is in the body, never in a URL. The route has no loader, so the server render holds no token.
 */
export const linkRedeemFn = createServerFn({ method: "POST" })
  .middleware([noStore])
  .validator(linkRedeemInput)
  .handler(({ data }) => redeemAccountLink({ api: apiClient(), clientIp: currentClientIp() }, data));

/** `push_endpoint_hash` is optional. A value of another type is dropped here; `signOut` checks the shape of a string. */
const logoutInput = (data: unknown): { push_endpoint_hash?: string } => {
  const hash = typeof data === "object" && data !== null && "push_endpoint_hash" in data ? data.push_endpoint_hash : undefined;
  return typeof hash === "string" ? { push_endpoint_hash: hash } : {};
};

export const logoutFn = createServerFn({ method: "POST" })
  .middleware([noStore])
  .validator(logoutInput)
  .handler(async ({ data }) => {
    await signOut(authSessionDeps(), { pushEndpointHash: data.push_endpoint_hash });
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

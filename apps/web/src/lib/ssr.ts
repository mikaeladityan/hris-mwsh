/**
 * SSR transport helpers shared by `lib/api` (`/api/app/*`) and the auth service
 * (`/api/auth/*`). Two server-only concerns the browser handles automatically:
 *
 * 1. Base URL — the Vite dev proxy only rewrites browser requests, so a server
 *    fetch with an empty `VITE_API_URL` would resolve to a relative URL with no
 *    origin. On the server we need an absolute backend URL.
 * 2. Cookies — `credentials: "include"` attaches the httpOnly REFRESH-TOKEN in
 *    the browser, but the server has no cookie jar. We forward the incoming
 *    request's `Cookie` header instead (per-request safe via AsyncLocalStorage).
 */
import { createIsomorphicFn } from "@tanstack/react-start";
import { getRequestHeader } from "@tanstack/react-start/server";

export const isServer = typeof window === "undefined";

/** Backend origin. Server: absolute (proxy is browser-only). Client: VITE_API_URL ("" → same-origin proxy). */
export function backendOrigin(): string {
  if (isServer) {
    return globalThis.process?.env?.API_URL ?? "http://localhost:3000";
  }
  return import.meta.env.VITE_API_URL ?? "http://localhost:3000";
}

/**
 * Incoming request's Cookie header so the httpOnly refresh cookie reaches the API
 * during SSR. Null in the browser (cookies attach automatically there). The
 * server-only `getRequestHeader` import is stripped from the client bundle by the
 * isomorphic split.
 */
export const forwardedCookieHeader = createIsomorphicFn()
  .client((): string | null => null)
  .server((): string | null => {
    try {
      return getRequestHeader("cookie") ?? null;
    } catch {
      return null;
    }
  });

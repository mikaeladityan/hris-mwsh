import { createMiddleware } from "@tanstack/react-start";
import { setResponseHeader } from "@tanstack/react-start/server";
import { USER_DATA_CACHE_CONTROL } from "@/features/auth/auth.cache";
import { guardSession } from "./session-guard.server";
import { clearSessionCookie, resolveSessionContext } from "./session-context.server";

// This file is not named `*.server.*` on purpose: server functions list the middleware in a module the client bundle
// reads. The compiler removes the `.server()` body and its imports from the client bundle, so the server modules stay out.

/**
 * Runs first in every server function that needs a user (BR4, AC5). No cookie, a malformed cookie, or an unknown ID
 * answers 401 before any API call. It refreshes the access token under a lock when it is near expiry (A1).
 * A busy lock answers 503 and keeps the cookie. Every answer, success included, is `private, no-store` (AC19).
 * The context holds the session and the client IP; the handler picks the API path from the contract.
 */
export const requireSessionMiddleware = createMiddleware({ type: "function" }).server(async ({ next }) => {
  const context = await guardSession({
    resolve: resolveSessionContext,
    clearCookie: clearSessionCookie,
    setNoStore: () => setResponseHeader("Cache-Control", USER_DATA_CACHE_CONTROL),
  });
  return next({ context });
});

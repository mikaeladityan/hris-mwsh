import { createMiddleware } from "@tanstack/react-start";
import { SessionError } from "./session.server";
import { clearSessionCookie, resolveSessionContext } from "./session-context.server";

// This file is not named `*.server.*` on purpose: server functions list the middleware in a module the client bundle
// reads. The compiler removes the `.server()` body and its imports from the client bundle, so the server modules stay out.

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
  try {
    return next({ context: await resolveSessionContext() });
  } catch (error) {
    if (error instanceof SessionError) {
      clearSessionCookie();
      throw unauthorized(error.message);
    }
    throw error;
  }
});

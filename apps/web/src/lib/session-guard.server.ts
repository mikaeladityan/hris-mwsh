// The decision of `requireSessionMiddleware` without a framework import, so every branch has a test (BR4, AC5, AC19).
import { noticeForSessionCode } from "./session-notice";
import { keepsCookieOn401, SessionError } from "./session.server";

export type SessionGuardDeps<T> = {
  /** Reads the session of the request. It throws `SessionError` for no session, a rejected refresh, or a busy lock. */
  resolve: () => Promise<T>;
  clearCookie: () => void;
  /** Sets `Cache-Control: private, no-store` on the answer. */
  setNoStore: () => void;
};

const NO_STORE = "private, no-store";

/**
 * The body carries the stable `code` (`SESSION_BUSY`, `SESSION_UNAVAILABLE`, `UNAUTHORIZED`, or the API reason code) and, for a
 * reason that has one, the fixed `notice` enum for the login page (SP-BR17). It never carries free text for the URL.
 */
function sessionErrorResponse(error: SessionError): Response {
  const notice = error.status === 401 ? noticeForSessionCode(error.code) : undefined;
  return new Response(
    JSON.stringify({
      success: false,
      error: error.status === 503 ? "ServiceUnavailableError" : "UnauthorizedError",
      code: error.code,
      ...(notice ? { notice } : {}),
      message: error.message,
    }),
    { status: error.status, headers: { "Content-Type": "application/json", "Cache-Control": NO_STORE } },
  );
}

/**
 * Sets `private, no-store` first, so every answer carries it, success included (AC19). Then it resolves the session.
 * 401 for a session that the reason proves dead (idle, absolute, reuse, ...) clears the cookie, and so does a malformed or
 * missing one (`UNAUTHORIZED`). A 401 for a gone, replaced, or password-changed ID keeps it (`keepsCookieOn401`).
 * 503 (refresh lock stayed busy) keeps it too: the session may be alive.
 */
export async function guardSession<T>(deps: SessionGuardDeps<T>): Promise<T> {
  deps.setNoStore();
  try {
    return await deps.resolve();
  } catch (error) {
    if (error instanceof SessionError) {
      // Plan decision D-R1: a 401 for an ID that is gone, replaced, ended by a password change, or ended for an unknown reason
      // keeps the cookie. The browser may already hold the cookie of a new session, and a late 401 would delete it.
      if (error.status === 401 && !keepsCookieOn401(error.code)) deps.clearCookie();
      throw sessionErrorResponse(error);
    }
    throw error;
  }
}

// The decision of `requireSessionMiddleware` without a framework import, so every branch has a test (BR4, AC5, AC19).
import { noticeForSessionCode } from "./session-notice";
import { SESSION_REPLACED_CODE, SessionError } from "./session.server";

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
 * 401 (no session, rejected refresh) clears the cookie. 503 (refresh lock stayed busy) keeps it: the session may be alive.
 */
export async function guardSession<T>(deps: SessionGuardDeps<T>): Promise<T> {
  deps.setNoStore();
  try {
    return await deps.resolve();
  } catch (error) {
    if (error instanceof SessionError) {
      // A request that left with the ID which a password change replaced: the cookie already holds the new ID (retro s19-F3).
      if (error.status === 401 && error.code !== SESSION_REPLACED_CODE) deps.clearCookie();
      throw sessionErrorResponse(error);
    }
    throw error;
  }
}

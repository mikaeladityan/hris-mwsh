// The decision of `requireSessionMiddleware` without a framework import, so every branch has a test (BR4, AC5, AC19).
import { SessionError } from "./session.server";

export type SessionGuardDeps<T> = {
  /** Reads the session of the request. It throws `SessionError` for no session, a rejected refresh, or a busy lock. */
  resolve: () => Promise<T>;
  clearCookie: () => void;
  /** Sets `Cache-Control: private, no-store` on the answer. */
  setNoStore: () => void;
};

const NO_STORE = "private, no-store";

function sessionErrorResponse(error: SessionError): Response {
  const code = error.status === 503 ? "SESSION_BUSY" : "UNAUTHORIZED";
  return new Response(
    JSON.stringify({
      success: false,
      error: error.status === 503 ? "ServiceUnavailableError" : "UnauthorizedError",
      code,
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
      if (error.status === 401) deps.clearCookie();
      throw sessionErrorResponse(error);
    }
    throw error;
  }
}

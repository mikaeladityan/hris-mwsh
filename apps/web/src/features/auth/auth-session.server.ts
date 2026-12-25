// Server-side auth flows of ADR 0033 §2, §7, §9. No framework import: `auth.functions.ts` builds the deps (Redis, cookie,
// API client, client IP), so every step here is testable with fakes.
import type { ApiClient } from "@/lib/api.server";
import { ApiClientError } from "@/lib/api-error";
import { settleWithin } from "@/lib/settle-within";
import {
  cookieMaxAgeSeconds,
  reasonCodeOf,
  requireSession,
  sessionEndedError as sessionEndedFor,
  SessionError,
  tokensFromAuthSession,
  type SessionData,
  type SessionStore,
} from "@/lib/session.server";
import { noticeForSessionCode, type SessionNotice } from "@/lib/session-notice";
import type { AuthUser, RequestLoginDTO, ResponseAuthMeDTO } from "./auth.schema";

export type SessionCookies = {
  read(): string | undefined;
  write(id: string, maxAgeSeconds: number): void;
  clear(): void;
};

export type AuthSessionDeps = {
  store: SessionStore;
  api: Pick<ApiClient, "call">;
  cookies: SessionCookies;
  clientIp: string;
  /** The browser user agent. The API makes the device label from it (api.md OI3). */
  clientUserAgent?: string;
  now?: () => number;
  /** A warning with the account ID. It never carries a token. */
  warn?: (message: string, meta: { accountId: string }) => void;
};

/** `code` is set for a failure of the BFF itself: `SESSION_UNAVAILABLE` when Redis cannot store the session (SP-BR23). */
export type SignInResult = { ok: true; user: AuthUser } | { ok: false; status: number; message: string; code?: string };

/** The request identity of an API call. The user agent key exists only when the browser sent one. */
const identityOf = (deps: AuthSessionDeps) => ({
  clientIp: deps.clientIp,
  ...(deps.clientUserAgent ? { clientUserAgent: deps.clientUserAgent } : {}),
});

/**
 * Sign-in. The API answer holds the tokens; they go to Redis under a new session ID, and only the user goes back to
 * the browser. The cookie holds the ID (BR2, BR12). An existing session ID rotates: its key is deleted (AC14).
 * The cookie `Max-Age` is the time to the absolute end (SP-BR15). When Redis cannot store the session, the answer is
 * 503 `SESSION_UNAVAILABLE` and no cookie is set (SP-BR23): the API session row stays and ends by its own limits.
 */
export async function signIn(deps: AuthSessionDeps, input: RequestLoginDTO): Promise<SignInResult> {
  const now = deps.now?.() ?? Date.now();
  // SP-AC23: with Redis down the answer is 503 and the API gets no call, for a right and for a wrong password alike.
  try {
    await deps.store.assertAvailable();
  } catch (error) {
    if (error instanceof SessionError) return { ok: false, status: error.status, message: error.message, code: error.code };
    throw error;
  }
  let session;
  try {
    session = await deps.api.call("/api/auth/login", "post", { ...identityOf(deps), body: input });
  } catch (error) {
    if (error instanceof ApiClientError) return { ok: false, status: error.status, message: error.message };
    throw error;
  }

  const tokens = tokensFromAuthSession(session, now);
  // The flag locks the session to the change-password step in the BFF too (BR54 item 6).
  const data = { accountId: session.user.id, ...tokens, mustChangePassword: session.user.must_change_password === true };
  try {
    const previous = deps.cookies.read();
    const id = previous ? await deps.store.rotate(previous, data) : await deps.store.create(data);
    // A sign-in is a change of identity: the former session gets no grace time.
    if (previous) await deps.store.destroy(previous);
    deps.cookies.write(id, cookieMaxAgeSeconds(session));
  } catch (error) {
    if (error instanceof SessionError) {
      // The API session exists, but no BFF session holds its token. End it now (best effort), so no live session stays that
      // the person cannot see or use. Its own limits end it anyway if this call fails.
      await deps.api
        .call("/api/auth/logout", "post", { ...identityOf(deps), body: { refreshToken: session.refreshToken } })
        .catch(() => undefined);
      return { ok: false, status: error.status, message: error.message, code: error.code };
    }
    throw error;
  }
  return { ok: true, user: session.user };
}

/** The push removal call gets 2 seconds. A slow push route never holds the logout (BR40, AC76). */
export const PUSH_REMOVE_TIMEOUT_MS = 2_000;

const ENDPOINT_HASH_FORMAT = /^[0-9a-f]{64}$/;
const PUSH_SUBSCRIPTION_PATH = "/api/app/me/push/subscriptions/{endpoint_hash}";

/** The refresh of the access token (ADR 0033 §2): the API answer becomes the token pair of the session. */
const refreshWith =
  (deps: AuthSessionDeps) =>
  async (refreshToken: string, attemptId: string) =>
    tokensFromAuthSession(
      await deps.api.call("/api/auth/refresh", "post", { ...identityOf(deps), body: { refreshToken, attemptId } }),
      deps.now?.() ?? Date.now(),
    );

/**
 * Removes the push subscription of this browser with the OWN token (BR40). An expired or near-expiry token is
 * refreshed first, under the store lock. A 401 from the push route refreshes once and retries once. Every failure is
 * ignored. The result is the refresh token that the API logout must use next: a refresh rotates it.
 */
async function removePushSubscription(
  deps: AuthSessionDeps,
  sessionId: string,
  session: SessionData,
  endpointHash: string,
): Promise<string> {
  const refresh = refreshWith(deps);
  let refreshToken = session.refreshToken;
  const remove = (accessToken: string) =>
    deps.api.call(PUSH_SUBSCRIPTION_PATH, "delete", {
      ...identityOf(deps),
      accessToken,
      params: { endpoint_hash: endpointHash },
    });
  try {
    // `session.accessToken` is the own token; the act-as token lives apart in `session.actAs` and is never used here.
    const fresh = await deps.store.withFreshTokens(sessionId, refresh);
    if (!fresh) return refreshToken;
    refreshToken = fresh.refreshToken;
    try {
      await remove(fresh.accessToken);
    } catch (error) {
      if (!(error instanceof ApiClientError) || error.status !== 401) return refreshToken;
      // The refresh after a 401 takes the same per-session lock as every refresh (SP-BR24).
      const again = await deps.store.withFreshTokens(sessionId, refresh, { staleAccessToken: fresh.accessToken });
      if (!again) return refreshToken;
      refreshToken = again.refreshToken;
      await remove(again.accessToken);
    }
  } catch {
    // A failed refresh or push call changes nothing: the logout goes on (AC61, AC76).
  }
  return refreshToken;
}

export type SignOutInput = {
  /** Lower-case hex SHA-256 of the push endpoint of this browser (api.md → Logout). A bad shape is ignored. */
  pushEndpointHash?: string;
};

/**
 * Logout in the order of ADR 0033 §7: the API revokes the refresh family, then the BFF deletes the Redis key, then it
 * clears the cookie. Steps 2 and 3 run also when step 1 fails; then a warning names the account and no token.
 * Before step 1, a valid `pushEndpointHash` removes the push subscription of this browser with the OWN token (BR40).
 * That call ends at 2 seconds and any failure is ignored (AC61, AC76).
 */
export async function signOut(deps: AuthSessionDeps, input: SignOutInput = {}): Promise<void> {
  const id = deps.cookies.read();
  const session = id ? await deps.store.read(id) : null;
  try {
    if (session) {
      // A logout during act-as ends the act-as session first (best effort). The BFF holds its token, so the end call
      // needs no help from the browser. A failure changes nothing: the API session key expires by itself (ADR 0007).
      if (session.actAs) {
        await deps.api
          .call("/api/app/me/act-as/session", "delete", { ...identityOf(deps), accessToken: session.actAs.accessToken })
          .catch(() => undefined);
      }
      const hash = input.pushEndpointHash;
      let refreshToken = session.refreshToken;
      if (id && hash !== undefined && ENDPOINT_HASH_FORMAT.test(hash)) {
        // The whole step, refresh included, shares one budget. A timeout keeps the token known so far.
        await settleWithin(
          removePushSubscription(deps, id, session, hash).then((next) => {
            refreshToken = next;
          }),
          PUSH_REMOVE_TIMEOUT_MS,
        );
      }
      try {
        await deps.api.call("/api/auth/logout", "post", { ...identityOf(deps), body: { refreshToken } });
      } catch {
        deps.warn?.("API logout failed; the refresh family ends at its expiry", { accountId: session.accountId });
      }
    }
  } finally {
    if (id) await deps.store.destroy(id);
    deps.cookies.clear();
  }
}

/** `notice` is the fixed login notice of the reason that ended the session (SP-BR17). It is absent when there is no reason. */
export type ShellSession =
  | { status: "user"; me: ResponseAuthMeDTO }
  | { status: "anonymous"; notice?: SessionNotice }
  | { status: "inactive" };

const INACTIVE_401_MESSAGE = "Invalid credentials";

const anonymousFor = (code: string | undefined): ShellSession => {
  const notice = noticeForSessionCode(code);
  return notice ? { status: "anonymous", notice } : { status: "anonymous" };
};

/**
 * What the shell guard asks (BR4, BR16): the account of the session, or why there is none. No cookie means no API call
 * (AC5, AC18). An account that is no longer active ends the session on the server. A 401 of `/auth/me` for a live
 * session (a role change, SP-BR12) refreshes once under the lock and asks again.
 */
export async function loadShellSession(deps: AuthSessionDeps): Promise<ShellSession> {
  const id = deps.cookies.read();
  const refresh = refreshWith(deps);
  let session;
  try {
    session = await requireSession(deps.store, id, refresh);
  } catch (error) {
    // 503: the refresh lock stayed busy, the API is unreachable, or Redis is down. The session may be alive: keep the cookie.
    if (error instanceof SessionError && error.status === 401) {
      deps.cookies.clear();
      return anonymousFor(error.code);
    }
    throw error;
  }

  // The shell guard always answers for the own account; the act-as target is read by `actAsMeFn` (ADR 0033 §3).
  const askMe = (accessToken: string) => deps.api.call("/api/auth/me", "get", { ...identityOf(deps), accessToken });
  try {
    try {
      return { status: "user", me: (await askMe(session.accessToken)) as ResponseAuthMeDTO };
    } catch (error) {
      const refreshable = error instanceof ApiClientError && error.status === 401 && error.message !== INACTIVE_401_MESSAGE && id;
      if (!refreshable) throw error;
      const fresh = await deps.store.withFreshTokens(id, refresh, { staleAccessToken: session.accessToken });
      if (!fresh) throw await sessionEndedFor(deps.store, id);
      return { status: "user", me: (await askMe(fresh.accessToken)) as ResponseAuthMeDTO };
    }
  } catch (error) {
    if (error instanceof SessionError && error.status === 401) {
      deps.cookies.clear();
      return anonymousFor(error.code);
    }
    if (error instanceof ApiClientError && (error.status === 401 || error.status === 403)) {
      if (id) await deps.store.destroy(id);
      deps.cookies.clear();
      const inactive =
        (error.status === 401 && error.message === INACTIVE_401_MESSAGE) ||
        (error.status === 403 && error.message === "Account is not active");
      return inactive ? { status: "inactive" } : anonymousFor(reasonCodeOf(error));
    }
    throw error;
  }
}

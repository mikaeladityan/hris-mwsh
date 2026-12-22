// Server-side auth flows of ADR 0033 §2, §7, §9. No framework import: `auth.functions.ts` builds the deps (Redis, cookie,
// API client, client IP), so every step here is testable with fakes.
import type { ApiClient } from "@/lib/api.server";
import { ApiClientError } from "@/lib/api-error";
import {
  requireSession,
  SessionError,
  tokensFromAuthSession,
  type SessionStore,
} from "@/lib/session.server";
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
  now?: () => number;
  /** A warning with the account ID. It never carries a token. */
  warn?: (message: string, meta: { accountId: string }) => void;
};

export type SignInResult = { ok: true; user: AuthUser } | { ok: false; status: number; message: string };

/**
 * Sign-in. The API answer holds the tokens; they go to Redis under a new session ID, and only the user goes back to
 * the browser. The cookie holds the ID (BR2, BR12). An existing session ID rotates: its key is deleted (AC14).
 */
export async function signIn(deps: AuthSessionDeps, input: RequestLoginDTO): Promise<SignInResult> {
  const now = deps.now?.() ?? Date.now();
  let session;
  try {
    session = await deps.api.call("/api/auth/login", "post", { clientIp: deps.clientIp, body: input });
  } catch (error) {
    if (error instanceof ApiClientError) return { ok: false, status: error.status, message: error.message };
    throw error;
  }

  const tokens = tokensFromAuthSession(session, now);
  const data = { accountId: session.user.id, ...tokens };
  const previous = deps.cookies.read();
  const id = previous ? await deps.store.rotate(previous, data) : await deps.store.create(data);
  // A sign-in is a change of identity: the former session gets no grace time.
  if (previous) await deps.store.destroy(previous);
  deps.cookies.write(id, session.refreshTokenExpiresIn);
  return { ok: true, user: session.user };
}

/** The push removal call gets 2 seconds. A slow push route never holds the logout (BR40, AC76). */
export const PUSH_REMOVE_TIMEOUT_MS = 2_000;

const ENDPOINT_HASH_FORMAT = /^[0-9a-f]{64}$/;

/** Resolves when the work settles or the budget ends, whichever is first. It never rejects and leaves no timer. */
async function settleWithin(work: Promise<unknown>, ms: number): Promise<void> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const budget = new Promise<void>((resolve) => {
    timer = setTimeout(resolve, ms);
  });
  try {
    await Promise.race([work.then(() => undefined, () => undefined), budget]);
  } finally {
    clearTimeout(timer);
  }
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
          .call("/api/app/me/act-as/session", "delete", { clientIp: deps.clientIp, accessToken: session.actAs.accessToken })
          .catch(() => undefined);
      }
      const hash = input.pushEndpointHash;
      if (hash !== undefined && ENDPOINT_HASH_FORMAT.test(hash)) {
        // `session.accessToken` is the own token; the act-as token lives apart in `session.actAs`.
        const removal = deps.api.call("/api/app/me/push/subscriptions/{endpoint_hash}", "delete", {
          clientIp: deps.clientIp,
          accessToken: session.accessToken,
          params: { endpoint_hash: hash },
        });
        await settleWithin(removal, PUSH_REMOVE_TIMEOUT_MS);
      }
      try {
        await deps.api.call("/api/auth/logout", "post", { clientIp: deps.clientIp, body: { refreshToken: session.refreshToken } });
      } catch {
        deps.warn?.("API logout failed; the refresh family ends at its expiry", { accountId: session.accountId });
      }
    }
  } finally {
    if (id) await deps.store.destroy(id);
    deps.cookies.clear();
  }
}

export type ShellSession =
  | { status: "user"; me: ResponseAuthMeDTO }
  | { status: "anonymous" }
  | { status: "inactive" };

/**
 * What the shell guard asks (BR4, BR16): the account of the session, or why there is none. No cookie means no API call
 * (AC5, AC18). An account that is no longer active ends the session on the server.
 */
export async function loadShellSession(deps: AuthSessionDeps): Promise<ShellSession> {
  const id = deps.cookies.read();
  const refresh = async (refreshToken: string) => {
    const fresh = await deps.api.call("/api/auth/refresh", "post", { clientIp: deps.clientIp, body: { refreshToken } });
    return tokensFromAuthSession(fresh, deps.now?.() ?? Date.now());
  };

  let session;
  try {
    session = await requireSession(deps.store, id, refresh);
  } catch (error) {
    // 503: the refresh lock stayed busy and the session may be alive. Keep the cookie and let the caller retry.
    if (error instanceof SessionError && error.status === 401) {
      deps.cookies.clear();
      return { status: "anonymous" };
    }
    throw error;
  }

  try {
    // The shell guard always answers for the own account; the act-as target is read by `actAsMeFn` (ADR 0033 §3).
    const me = await deps.api.call("/api/auth/me", "get", { clientIp: deps.clientIp, accessToken: session.accessToken });
    return { status: "user", me: me as ResponseAuthMeDTO };
  } catch (error) {
    if (error instanceof ApiClientError && (error.status === 401 || error.status === 403)) {
      if (id) await deps.store.destroy(id);
      deps.cookies.clear();
      const inactive =
        (error.status === 401 && error.message === "Invalid credentials") ||
        (error.status === 403 && error.message === "Account is not active");
      return { status: inactive ? "inactive" : "anonymous" };
    }
    throw error;
  }
}

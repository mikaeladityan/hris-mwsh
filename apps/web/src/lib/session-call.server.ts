// The call of a server function to the API in the name of the session (ADR 0033 §1, §3, §7, §8). No framework import:
// `session-context.server.ts` builds the deps (Redis store, API client, cookie I/O), so every rule here has a test.
import { ACCOUNT_INACTIVE_MESSAGE, ApiClientError } from "@/lib/api-error";
import type { ApiClient, CallOptions, MethodsOf, RawCallOptions, SuccessData } from "@/lib/api.server";
import type { ApiPath } from "@/lib/api-paths";
import { ACT_AS_ENDED_CODE, type BffFailure, type BffResult, type Json } from "@/lib/bff-result";
import type { RequestMePasswordDTO } from "@/lib/contract-types";
import {
  cookieMaxAgeOfSession,
  cookieMaxAgeSeconds,
  keepsCookieOn401,
  reasonCodeOf,
  sessionEndedError,
  SessionError,
  tokensFromAuthSession,
  type RefreshFn,
  type SessionData,
  type SessionStore,
} from "@/lib/session.server";

export type SessionCallDeps = {
  api: Pick<ApiClient, "call" | "callRaw">;
  store: SessionStore;
  cookies: { write(id: string, maxAgeSeconds: number): void; clear(): void };
  now?: () => number;
  /**
   * The API refresh of this request. With it, a 401 of the own token refreshes the session once and retries the call once
   * (SP-BR12). Without it, a 401 ends the session as before.
   */
  refresh?: RefreshFn;
};

/** The deps that the session state needs (the store and the cookie), without the API client. */
type SessionStateDeps = Omit<SessionCallDeps, "api">;

/** What `requireSessionMiddleware` puts in the context of a server function. */
export type SessionCallContext = {
  sessionId: string;
  session: SessionData;
  clientIp: string;
  /** The browser user agent. The API stores it for the device list (api.md OI3). */
  clientUserAgent?: string;
};

/** The request identity that every API call carries. The user agent key exists only when the browser sent one. */
const identityOf = (ctx: SessionCallContext) => ({
  clientIp: ctx.clientIp,
  ...(ctx.clientUserAgent ? { clientUserAgent: ctx.clientUserAgent } : {}),
});

export type SessionCallOptions<P extends ApiPath, M extends MethodsOf<P>> = Omit<CallOptions<P, M>, "accessToken" | "clientIp">;

const ACT_AS_ENDED_MESSAGE = "Sesi act-as berakhir";

/**
 * The calls that a session with `must_change_password` may make (BR23, BR54 item 3; `employee/api.md` → Allowlist).
 * Refresh and logout run outside `callAsSession` and need no entry. Keep this list equal to the API list.
 */
const FLAGGED_SESSION_ALLOWLIST: ReadonlyArray<readonly [string, string]> = [
  ["/api/app/me/password", "patch"],
  ["/api/app/me", "get"],
  ["/api/auth/me", "get"],
];

export const PASSWORD_CHANGE_REQUIRED_CODE = "PASSWORD_CHANGE_REQUIRED";
const PASSWORD_CHANGE_REQUIRED_MESSAGE = "Ganti kata sandi dahulu sebelum memakai fitur lain.";

const passwordChangeRequired = (): BffFailure => ({
  ok: false,
  status: 403,
  message: PASSWORD_CHANGE_REQUIRED_MESSAGE,
  body: { code: PASSWORD_CHANGE_REQUIRED_CODE },
});

/** A refusal for a call that a flagged session may not make, or null. The call never reaches the API (AC114). */
const refuseFlagged = (session: SessionData, path: string, method: string): BffFailure | null =>
  session.mustChangePassword === true && !FLAGGED_SESSION_ALLOWLIST.some(([allowedPath, allowedMethod]) => allowedPath === path && allowedMethod === method)
    ? passwordChangeRequired()
    : null;

/** The token of a call: the act-as token while an act-as session is open, else the own token (ADR 0007). */
export const effectiveToken = (session: SessionData): string => session.actAs?.accessToken ?? session.accessToken;

const failure = (error: ApiClientError): BffFailure => ({
  ok: false,
  status: error.status,
  message: error.message,
  ...(error.body === undefined || error.body === null ? {} : { body: error.body as Json }),
});

/**
 * Moves the session to a new ID and sets the cookie of the new ID (ADR 0033 §7). `change` builds the new data from the
 * session that Redis holds now, not from the copy of the request start: a parallel refresh may have stored new tokens
 * (retro s19-F4). The cookie `Max-Age` is the time to the absolute end, never the idle expiry of the refresh token (SP-BR15).
 */
async function rotate(deps: SessionStateDeps, ctx: SessionCallContext, change: (current: SessionData) => SessionData): Promise<void> {
  let next: SessionData | undefined;
  const id = await deps.store.rotateSession(ctx.sessionId, (current) => (next = change(current)));
  if (id === null || next === undefined) throw await sessionEndedError(deps.store, ctx.sessionId);
  // The clock is read after the rotation: a rotation that waited for the lock must not count the wait into the cookie
  // `Max-Age` (retro s2-F3, SP-BR15).
  deps.cookies.write(id, cookieMaxAgeOfSession(next, deps.now?.() ?? Date.now()));
}

/** The failure value of a session error (ended, busy, Redis down), with the status and the code of its origin. */
const sessionFailure = (error: SessionError): BffFailure => ({ ok: false, status: error.status, message: error.message, body: { code: error.code } });

/**
 * `rotate` for a call whose API step already succeeded (act-as start and end). A session that ended in between (a password
 * change replaced it) answers as a failure value with the code of the cause, never as a thrown error (retro s2-F2).
 */
async function rotateAfterApiSuccess(deps: SessionStateDeps, ctx: SessionCallContext, change: (current: SessionData) => SessionData): Promise<BffFailure | null> {
  try {
    await rotate(deps, ctx, change);
    return null;
  } catch (error) {
    if (error instanceof SessionError) return sessionFailure(error);
    throw error;
  }
}

async function endSessionOnServer(deps: SessionStateDeps, ctx: SessionCallContext): Promise<void> {
  try {
    await deps.store.destroy(ctx.sessionId);
  } finally {
    deps.cookies.clear();
  }
}

/**
 * One call with the access token, and after a 401 of the own token: one refresh under the per-session lock, then one retry
 * (SP-BR12, SP-BR24). The refresh is skipped when another call stored a new token already. A refresh that fails ends as
 * an `ApiClientError`, so `settleFailure` treats it like any API answer: 401 with the reason code ends the session, 503
 * keeps it. A 401 of the retry goes to the caller. An act-as session and a refused business action never refresh.
 */
async function withRefreshOnce<T>(
  deps: SessionStateDeps,
  ctx: SessionCallContext,
  accessToken: string,
  canRefresh: boolean,
  perform: (accessToken: string) => Promise<T>,
): Promise<T> {
  try {
    return await perform(accessToken);
  } catch (error) {
    const refresh = deps.refresh;
    if (!(error instanceof ApiClientError) || error.status !== 401 || !canRefresh || !refresh || ctx.session.actAs) throw error;
    let fresh: SessionData | null;
    try {
      fresh = await deps.store.withFreshTokens(ctx.sessionId, refresh, { staleAccessToken: accessToken });
      // The reason read is a Redis call too: it joins the conversion, so a Redis failure answers 503 and keeps the cookie
      // (retro s19-F6, SP-BR23).
      if (!fresh) throw await sessionEndedError(deps.store, ctx.sessionId);
    } catch (refreshError) {
      if (refreshError instanceof SessionError) {
        throw new ApiClientError(refreshError.status, refreshError.message, { code: refreshError.code });
      }
      throw refreshError;
    }
    return await perform(fresh.accessToken);
  }
}

const withoutActAs = (session: SessionData): SessionData => {
  const { actAs: _actAs, ...rest } = session;
  return rest;
};

/** Turns an API failure into a value, and ends the session state that the failure proves dead. Other errors rethrow. */
async function settleFailure(
  deps: SessionStateDeps,
  ctx: SessionCallContext,
  error: unknown,
  keepSessionOn401 = false,
): Promise<BffFailure> {
  if (!(error instanceof ApiClientError)) throw error;
  if (error.status === 401 && keepSessionOn401) {
    // The API answers 401 for a refused business action (wrong current password). The session stays.
    return { ...failure(error), sessionKept: true };
  }
  if (error.status === 401 && keepsCookieOn401(reasonCodeOf(error))) {
    // Plan decision D-R1: the ID was replaced, ended by a password change, or is gone for an unknown reason. The browser may
    // already hold the cookie of the new session: nothing ends and no cookie clears here (retro s19-F3, s2-F1, s4-F1).
    return failure(error);
  }
  if (error.status === 401) {
    if (ctx.session.actAs) {
      // Only the act-as token is dead: the own session stays, under a new ID (ADR 0033 §7).
      await rotate(deps, ctx, withoutActAs);
      return { ok: false, status: 401, message: ACT_AS_ENDED_MESSAGE, body: { code: ACT_AS_ENDED_CODE } };
    }
    await endSessionOnServer(deps, ctx);
  } else if (error.status === 403 && error.message === ACCOUNT_INACTIVE_MESSAGE) {
    await endSessionOnServer(deps, ctx);
  }
  return failure(error);
}

/**
 * One API call in the name of the session. A non-2xx answer is a value (`BffResult`), so the browser keeps the status
 * and the body. Pass `tokenKind: "own"` for a call that the API refuses with an act-as token (A1).
 * Pass `keepSessionOn401: true` for a call whose 401 is a refused business action: the session and the cookie stay.
 */
export async function callAsSession<P extends ApiPath, M extends MethodsOf<P>>(
  deps: SessionCallDeps,
  ctx: SessionCallContext,
  path: P,
  method: M,
  options: SessionCallOptions<P, M> & { tokenKind?: "own" | "effective"; keepSessionOn401?: boolean } = {} as SessionCallOptions<P, M>,
): Promise<BffResult<SuccessData<P, M>>> {
  const { tokenKind = "effective", keepSessionOn401 = false, ...callOptions } = options;
  const refused = refuseFlagged(ctx.session, path, String(method));
  if (refused) return refused;
  const accessToken = tokenKind === "own" ? ctx.session.accessToken : effectiveToken(ctx.session);
  try {
    const data = await withRefreshOnce(deps, ctx, accessToken, !keepSessionOn401, (token) =>
      deps.api.call(path, method, {
        ...(callOptions as SessionCallOptions<P, M>),
        accessToken: token,
        ...identityOf(ctx),
      } as CallOptions<P, M>),
    );
    // The password change clears the flag on the server; the session follows (BR54 item 5).
    if (ctx.session.mustChangePassword === true && path === "/api/app/me/password") {
      await rotate(deps, ctx, (current) => ({ ...current, mustChangePassword: false }));
    }
    return { ok: true, data };
  } catch (error) {
    return settleFailure(deps, ctx, error, keepSessionOn401);
  }
}

// ── Raw response (the CSV template and the import downloads) ──
export type RawSessionCallDeps = SessionStateDeps & { api: Pick<ApiClient, "callRaw"> };
export type RawSessionCallOptions<P extends ApiPath, M extends MethodsOf<P>> = Omit<RawCallOptions<P, M>, "accessToken" | "clientIp">;
export type RawBffResult = { ok: true; response: Response } | BffFailure;

/**
 * One API call that returns the `Response` with its body unread. The session rules are those of `callAsSession`:
 * the effective token, the client IP, and the end of a session that a 401 proves dead. A failure is a value.
 */
export async function callRawAsSession<P extends ApiPath, M extends MethodsOf<P>>(
  deps: RawSessionCallDeps,
  ctx: SessionCallContext,
  path: P,
  method: M,
  options: RawSessionCallOptions<P, M> & { tokenKind?: "own" | "effective" } = {} as RawSessionCallOptions<P, M>,
): Promise<RawBffResult> {
  const { tokenKind = "effective", ...callOptions } = options;
  // A download is never on the allowlist (BR54).
  const refused = refuseFlagged(ctx.session, "", "");
  if (refused) return refused;
  const accessToken = tokenKind === "own" ? ctx.session.accessToken : effectiveToken(ctx.session);
  try {
    const response = await withRefreshOnce(deps, ctx, accessToken, true, (token) =>
      deps.api.callRaw(path, method, {
        ...(callOptions as RawSessionCallOptions<P, M>),
        accessToken: token,
        ...identityOf(ctx),
      } as RawCallOptions<P, M>),
    );
    return { ok: true, response };
  } catch (error) {
    return settleFailure(deps, ctx, error);
  }
}

export type ActAsOpenResult = BffResult<{
  target: { id: string; email: string; name: string };
  started_at: string;
  expires_at: string;
}>;

/**
 * Start or resume an act-as session (ADR 0033 §3, §7, AC14). The API answers with an act-as token. It goes to the
 * Redis session, the session ID rotates, and the browser gets the target and the dates and no token (BR2).
 */
export async function openActAs(
  deps: SessionCallDeps,
  ctx: SessionCallContext,
  input: { kind: "start"; targetAccountId: string } | { kind: "resume" },
): Promise<ActAsOpenResult> {
  // An act-as start is another feature: a flagged session may not make it (BR54).
  const refused = refuseFlagged(ctx.session, "", "");
  if (refused) return refused;
  let answer;
  try {
    // The own token may be stale after a Role change (SP-BR12): a 401 refreshes once and retries, like any other call (retro s19-F1).
    answer = await withRefreshOnce(deps, ctx, ctx.session.accessToken, true, (accessToken) =>
      input.kind === "start"
        ? deps.api.call("/api/app/me/act-as/session", "post", {
            ...identityOf(ctx),
            accessToken,
            body: { target_account_id: input.targetAccountId },
          })
        : deps.api.call("/api/app/me/act-as/session/resume", "post", { ...identityOf(ctx), accessToken }),
    );
  } catch (error) {
    return settleFailure(deps, ctx, error);
  }
  const now = deps.now?.() ?? Date.now();
  const rotationFailure = await rotateAfterApiSuccess(deps, ctx, (current) => ({
    ...current,
    actAs: {
      accessToken: answer.tokens.accessToken,
      accessExpiresAt: now + answer.tokens.accessTokenExpiresIn * 1000,
      targetAccountId: answer.target.id,
    },
  }));
  if (rotationFailure) return rotationFailure;
  return { ok: true, data: { target: answer.target, started_at: answer.started_at, expires_at: answer.expires_at } };
}

/**
 * End the act-as session (ADR 0033 §7, AC14). The API ends the session of the act-as token (best effort), and the own
 * session continues under a new ID. A session without act-as state calls the API with the own token and keeps its ID.
 */
export async function closeActAs(deps: SessionCallDeps, ctx: SessionCallContext): Promise<BffResult<{ ended: boolean }>> {
  const actAs = ctx.session.actAs;
  if (!actAs) {
    return callAsSession(deps, ctx, "/api/app/me/act-as/session", "delete", { tokenKind: "own" });
  }
  let ended = true;
  try {
    const answer = await deps.api.call("/api/app/me/act-as/session", "delete", {
      ...identityOf(ctx),
      accessToken: actAs.accessToken,
    });
    ended = answer.ended;
  } catch {
    // The API session key expires by itself (ADR 0007); the own session continues.
  }
  const rotationFailure = await rotateAfterApiSuccess(deps, ctx, withoutActAs);
  if (rotationFailure) return rotationFailure;
  return { ok: true, data: { ended } };
}

/**
 * Change of the password (SP-BR10). The API ends every session of the account, this device's too, and answers the NEW session
 * of this device. The BFF stores it under a new session ID, deletes the old key at once (its family is dead, so no grace),
 * and writes the cookie with the new absolute end. The browser gets no token and no user. A 401 is a wrong current
 * password: the old session stays. The call uses the own token and never refreshes: a 401 here is a refused business action.
 */
export async function changePasswordAsSession(
  deps: SessionCallDeps,
  ctx: SessionCallContext,
  body: RequestMePasswordDTO | undefined,
): Promise<BffResult<{ changed: true }>> {
  let answer;
  try {
    answer = await deps.api.call("/api/app/me/password", "patch", {
      ...identityOf(ctx),
      accessToken: ctx.session.accessToken,
      body,
    });
  } catch (error) {
    return settleFailure(deps, ctx, error, true);
  }
  const now = deps.now?.() ?? Date.now();
  try {
    const id = await deps.store.replace(ctx.sessionId, { accountId: ctx.session.accountId, ...tokensFromAuthSession(answer, now) });
    deps.cookies.write(id, cookieMaxAgeSeconds(answer));
  } catch (error) {
    if (!(error instanceof SessionError)) throw error;
    // The password changed and the API made a new session, but Redis cannot hold it (SP-BR23). End that session (best
    // effort). The old key is dead on the API; the person signs in with the new password.
    await deps.api
      .call("/api/auth/logout", "post", { ...identityOf(ctx), body: { refreshToken: answer.refreshToken } })
      .catch(() => undefined);
    return sessionFailure(error);
  }
  return { ok: true, data: { changed: true } };
}

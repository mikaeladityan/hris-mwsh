// The call of a server function to the API in the name of the session (ADR 0033 §1, §3, §7, §8). No framework import:
// `session-context.server.ts` builds the deps (Redis store, API client, cookie I/O), so every rule here has a test.
import { ACCOUNT_INACTIVE_MESSAGE, ApiClientError } from "@/lib/api-error";
import type { ApiClient, CallOptions, MethodsOf, SuccessData } from "@/lib/api.server";
import type { ApiPath } from "@/lib/api-paths";
import { ACT_AS_ENDED_CODE, type BffFailure, type BffResult, type Json } from "@/lib/bff-result";
import type { RequestMePasswordDTO } from "@/lib/contract-types";
import {
  cookieMaxAgeSeconds,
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

/** The token of a call: the act-as token while an act-as session is open, else the own token (ADR 0007). */
export const effectiveToken = (session: SessionData): string => session.actAs?.accessToken ?? session.accessToken;

const failure = (error: ApiClientError): BffFailure => ({
  ok: false,
  status: error.status,
  message: error.message,
  ...(error.body === undefined || error.body === null ? {} : { body: error.body as Json }),
});

/** Saves `data` under a new session ID, deletes the old key, and sets the cookie of the new ID (ADR 0033 §7). */
async function rotate(deps: SessionCallDeps, ctx: SessionCallContext, data: SessionData): Promise<void> {
  const now = deps.now?.() ?? Date.now();
  const id = await deps.store.rotate(ctx.sessionId, data);
  deps.cookies.write(id, Math.max(1, Math.ceil((data.refreshExpiresAt - now) / 1000)));
}

async function endSessionOnServer(deps: SessionCallDeps, ctx: SessionCallContext): Promise<void> {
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
  deps: SessionCallDeps,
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
    } catch (refreshError) {
      if (refreshError instanceof SessionError) {
        throw new ApiClientError(refreshError.status, refreshError.message, { code: refreshError.code });
      }
      throw refreshError;
    }
    if (!fresh) {
      const ended = await sessionEndedError(deps.store, ctx.sessionId);
      throw new ApiClientError(ended.status, ended.message, { code: ended.code });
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
  deps: SessionCallDeps,
  ctx: SessionCallContext,
  error: unknown,
  keepSessionOn401 = false,
): Promise<BffFailure> {
  if (!(error instanceof ApiClientError)) throw error;
  if (error.status === 401 && keepSessionOn401) {
    // The API answers 401 for a refused business action (wrong current password). The session stays.
    return { ...failure(error), sessionKept: true };
  }
  if (error.status === 401) {
    if (ctx.session.actAs) {
      // Only the act-as token is dead: the own session stays, under a new ID (ADR 0033 §7).
      await rotate(deps, ctx, withoutActAs(ctx.session));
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
  const accessToken = tokenKind === "own" ? ctx.session.accessToken : effectiveToken(ctx.session);
  try {
    const data = await withRefreshOnce(deps, ctx, accessToken, !keepSessionOn401, (token) =>
      deps.api.call(path, method, {
        ...(callOptions as SessionCallOptions<P, M>),
        accessToken: token,
        ...identityOf(ctx),
      } as CallOptions<P, M>),
    );
    return { ok: true, data };
  } catch (error) {
    return settleFailure(deps, ctx, error, keepSessionOn401);
  }
}

/**
 * Like `callAsSession`, for an operation that answers with a file (a CSV template). A success returns the response with
 * its body unread. A failure is a `BffFailure` value, and the same session rules apply to it.
 */
export async function callRawAsSession<P extends ApiPath, M extends MethodsOf<P>>(
  deps: SessionCallDeps,
  ctx: SessionCallContext,
  path: P,
  method: M,
  options: SessionCallOptions<P, M> = {} as SessionCallOptions<P, M>,
): Promise<{ ok: true; response: Response } | BffFailure> {
  try {
    const response = await withRefreshOnce(deps, ctx, effectiveToken(ctx.session), true, (token) =>
      deps.api.callRaw(path, method, {
        ...options,
        accessToken: token,
        ...identityOf(ctx),
      } as CallOptions<P, M>),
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
  const base = { ...identityOf(ctx), accessToken: ctx.session.accessToken };
  let answer;
  try {
    answer =
      input.kind === "start"
        ? await deps.api.call("/api/app/me/act-as/session", "post", { ...base, body: { target_account_id: input.targetAccountId } })
        : await deps.api.call("/api/app/me/act-as/session/resume", "post", base);
  } catch (error) {
    return settleFailure(deps, ctx, error);
  }
  const now = deps.now?.() ?? Date.now();
  await rotate(deps, ctx, {
    ...ctx.session,
    actAs: {
      accessToken: answer.tokens.accessToken,
      accessExpiresAt: now + answer.tokens.accessTokenExpiresIn * 1000,
      targetAccountId: answer.target.id,
    },
  });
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
  await rotate(deps, ctx, withoutActAs(ctx.session));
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
    const id = await deps.store.create({ accountId: ctx.session.accountId, ...tokensFromAuthSession(answer, now) });
    await deps.store.destroy(ctx.sessionId);
    deps.cookies.write(id, cookieMaxAgeSeconds(answer));
  } catch (error) {
    if (!(error instanceof SessionError)) throw error;
    // The password changed and the API made a new session, but Redis cannot hold it (SP-BR23). End that session (best
    // effort). The old key is dead on the API; the person signs in with the new password.
    await deps.api
      .call("/api/auth/logout", "post", { ...identityOf(ctx), body: { refreshToken: answer.refreshToken } })
      .catch(() => undefined);
    return { ok: false, status: error.status, message: error.message, body: { code: error.code } };
  }
  return { ok: true, data: { changed: true } };
}

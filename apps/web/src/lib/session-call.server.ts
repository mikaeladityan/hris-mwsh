// The call of a server function to the API in the name of the session (ADR 0033 §1, §3, §7, §8). No framework import:
// `session-context.server.ts` builds the deps (Redis store, API client, cookie I/O), so every rule here has a test.
import { ACCOUNT_INACTIVE_MESSAGE, ApiClientError } from "@/lib/api-error";
import type { ApiClient, CallOptions, MethodsOf, RawCallOptions, SuccessData } from "@/lib/api.server";
import type { ApiPath } from "@/lib/api-paths";
import { ACT_AS_ENDED_CODE, type BffFailure, type BffResult, type Json } from "@/lib/bff-result";
import type { SessionData, SessionStore } from "@/lib/session.server";

export type SessionCallDeps = {
  api: Pick<ApiClient, "call" | "callRaw">;
  store: SessionStore;
  cookies: { write(id: string, maxAgeSeconds: number): void; clear(): void };
  now?: () => number;
};

/** The deps that the session state needs (the store and the cookie), without the API client. */
type SessionStateDeps = Omit<SessionCallDeps, "api">;

/** What `requireSessionMiddleware` puts in the context of a server function. */
export type SessionCallContext = { sessionId: string; session: SessionData; clientIp: string };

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

/** Saves `data` under a new session ID, deletes the old key, and sets the cookie of the new ID (ADR 0033 §7). */
async function rotate(deps: SessionStateDeps, ctx: SessionCallContext, data: SessionData): Promise<void> {
  const now = deps.now?.() ?? Date.now();
  const id = await deps.store.rotate(ctx.sessionId, data);
  deps.cookies.write(id, Math.max(1, Math.ceil((data.refreshExpiresAt - now) / 1000)));
}

async function endSessionOnServer(deps: SessionStateDeps, ctx: SessionCallContext): Promise<void> {
  await deps.store.destroy(ctx.sessionId);
  deps.cookies.clear();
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
  const refused = refuseFlagged(ctx.session, path, String(method));
  if (refused) return refused;
  const accessToken = tokenKind === "own" ? ctx.session.accessToken : effectiveToken(ctx.session);
  try {
    const data = await deps.api.call(path, method, {
      ...(callOptions as SessionCallOptions<P, M>),
      accessToken,
      clientIp: ctx.clientIp,
    } as CallOptions<P, M>);
    // The password change clears the flag on the server; the session follows (BR54 item 5).
    if (ctx.session.mustChangePassword === true && path === "/api/app/me/password") {
      await rotate(deps, ctx, { ...ctx.session, mustChangePassword: false });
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
    const response = await deps.api.callRaw(path, method, {
      ...(callOptions as RawSessionCallOptions<P, M>),
      accessToken,
      clientIp: ctx.clientIp,
    } as RawCallOptions<P, M>);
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
  const base = { clientIp: ctx.clientIp, accessToken: ctx.session.accessToken };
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
      clientIp: ctx.clientIp,
      accessToken: actAs.accessToken,
    });
    ended = answer.ended;
  } catch {
    // The API session key expires by itself (ADR 0007); the own session continues.
  }
  await rotate(deps, ctx, withoutActAs(ctx.session));
  return { ok: true, data: { ended } };
}

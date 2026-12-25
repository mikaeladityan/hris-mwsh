import type { QueryClient } from "@tanstack/react-query";
import { ApiClientError } from "@/lib/api-error";
import type { SessionNotice } from "@/lib/session-notice";
import type { jotaiStore } from "@/lib/store";
import { isSessionNotice } from "./login-notice";
import { authQueries } from "./auth.queries";
import { ACCOUNT_CHANGE_PASSWORD_PATH, CHANGE_PASSWORD_PATH, changePasswordPathFor, EMPLOYEE_LANDING_PATH, landingPathFor } from "./auth.landing";
import type { ResponseAuthMeDTO } from "./auth.schema";
import * as authService from "./auth.service";
import { actAsSessionAtom, applyMeAnswerAtom, applyMeUnauthorizedAtom, currentUserAtom, startMeRequestAtom } from "./auth.store";

export { USER_DATA_CACHE_CONTROL, userDataHeaders } from "./auth.cache";
// The change-password page of the employee shell (BR23, BR26). The path of an account without an `employee_id` is in `auth.landing`.
export { CHANGE_PASSWORD_PATH } from "./auth.landing";

type Store = typeof jotaiStore;

/**
 * What the protected shell must do after its guard.
 * - `change-password`: the employee shell page (account with an `employee_id`).
 * - `account-change-password`: the backoffice page (account without one) (BR26, AC59).
 * - `employee-landing`: an employee-only account on `/` goes to the employee shell (BR26, AC50).
 */
export type ShellOutcome =
  | "ready"
  | "login"
  | "inactive"
  | "change-password"
  | "account-change-password"
  | "employee-landing"
  | SessionEndedOutcome;

/** The session ended for a known reason: login with a fixed notice (SP-BR17). The reason is one of the five enum values. */
export type SessionEndedOutcome = `session-ended:${SessionNotice}`;

const SESSION_ENDED_PREFIX = "session-ended:";

/** The notice that the server put in the body of the 401. Only the five fixed values count (FS04). */
function sessionNoticeOf(err: ApiClientError): SessionNotice | undefined {
  const body = err.body;
  const notice = typeof body === "object" && body !== null && "notice" in body ? body.notice : undefined;
  return isSessionNotice(notice) ? notice : undefined;
}

/**
 * Account jadi non-ACTIVE/terhapus saat sesi berjalan → BE `/api/auth/me` lempar 401 "Invalid credentials",
 * `/api/app/*` (requireActive) lempar 403 "Account is not active". Keduanya = sesi tak lagi valid.
 */
export function isInactiveSessionError(err: unknown): boolean {
  return (
    err instanceof ApiClientError &&
    ((err.status === 401 && err.message === "Invalid credentials") ||
      (err.status === 403 && err.message === "Account is not active"))
  );
}

/**
 * The guard of the protected shell. It runs on the server for a page load (BR16, AC18) and in the browser for a
 * navigation. It asks the server function for the account of the session cookie; the server function checks the
 * session by itself (BR4), so this guard is UX only. The answer is cached as static: a navigation does not call
 * the server again, and a logout or a login removes the entry (`removeQueries` of `AUTH_ME_KEY`).
 *
 * A 401 is "no session" (login) or "inactive account". Another error is not a session answer: it is rethrown, so
 * the route error page shows instead of a silent logout.
 *
 * A session with `must_change_password` gets `change-password` (account with an `employee_id`) or `account-change-password`
 * (account without one) on every path except its own change-password page (BR23, BR26, AC59). The flag of the own account
 * only counts: an act-as target with the flag does not trap the administrator. This is UX; the API answers 403
 * `PASSWORD_CHANGE_REQUIRED` for every other route and stays the authority. `pathname` is only compared with the fixed
 * paths, never used as a redirect target.
 *
 * An own session on `/` with an `employee_id` and no backoffice destination gets `employee-landing` (BR26, AC50).
 */
export async function resolveShell(store: Store, queryClient: QueryClient, pathname?: string): Promise<ShellOutcome> {
  // The request gets its number when it starts (N6), so a later refetch can order the answers.
  const ticket = store.set(startMeRequestAtom);
  // During an act-as session the shell reads the target's `/me` (the BFF sends the act-as token it holds).
  const actAsTargetId = store.get(actAsSessionAtom)?.target.id ?? null;
  try {
    const me = await queryClient.query({ ...authQueries.me(actAsTargetId), staleTime: "static" });
    // Hydrate the store: `currentUserAtom` is otherwise set only at sign-in, so on a reload it stays null and every
    // permission-gated surface would be hidden from authorized users. The store of a server request is per request.
    store.set(applyMeAnswerAtom, { ticket, account: me.account, replaceUser: true });
    const own = actAsTargetId === null;
    if (own && me.account.must_change_password === true) {
      // The page depends on the kind of account (BR26): the employee shell with an `employee_id`, else the backoffice layout.
      const path = changePasswordPathFor(me.account);
      if (pathname === path) return "ready";
      return path === CHANGE_PASSWORD_PATH ? "change-password" : "account-change-password";
    }
    // The landing rule (BR26) applies to `/` only, so a deep link and the sign-in route (no path) keep their target.
    if (own && pathname === "/" && landingPathFor(me.account) === EMPLOYEE_LANDING_PATH) return "employee-landing";
    return "ready";
  } catch (err) {
    if (!(err instanceof ApiClientError) || err.status !== 401) throw err;
    // Only the request that is still current ends the session: a late 401 must not clear a newer sign-in (N6).
    // A late 401 of an older session must not redirect a newer sign-in to the login page with its notice (retro s16-F2).
    if (!store.set(applyMeUnauthorizedAtom, { ticket })) return "ready";
    if (isInactiveSessionError(err)) return "inactive";
    const notice = sessionNoticeOf(err);
    return notice ? `${SESSION_ENDED_PREFIX}${notice}` : "login";
  }
}

/** Target of the redirect for an outcome that stops the shell. `next` holds only a relative href (FS04). */
export function shellRedirect(outcome: Exclude<ShellOutcome, "ready">, href: string) {
  if (outcome === "change-password") return { to: CHANGE_PASSWORD_PATH } as const;
  if (outcome === "account-change-password") return { to: ACCOUNT_CHANGE_PASSWORD_PATH } as const;
  if (outcome === "employee-landing") return { to: EMPLOYEE_LANDING_PATH } as const;
  if (outcome.startsWith(SESSION_ENDED_PREFIX)) {
    const notice = outcome.slice(SESSION_ENDED_PREFIX.length) as SessionNotice;
    return { to: "/login", search: { notice, next: href } } as const;
  }
  return outcome === "inactive"
    ? ({ to: "/login", search: { notice: "inactive" as const } } as const)
    : ({ to: "/login", search: { next: href } } as const);
}

/**
 * The password change succeeded (`PATCH /me/password` clears the flag on the API). Clears the flag in the store and in
 * the cached `/me` answer, so the next guard run does not send the user back. The cache holds the answer as static.
 */
export function markPasswordChanged(store: Store, queryClient: QueryClient): void {
  const user = store.get(currentUserAtom);
  if (user) store.set(currentUserAtom, { ...user, must_change_password: false });
  queryClient.setQueryData(authQueries.me(null).queryKey, (cached: ResponseAuthMeDTO | undefined) =>
    cached ? { ...cached, account: { ...cached.account, must_change_password: false } } : cached,
  );
}

/**
 * Reads `/api/auth/me` again and applies its `features` to the current user (BR5, N6): after a settings save, after an
 * act-as end, and after an authoritative false. The request bypasses the query cache on purpose: two refetches must never
 * share one answer, because the later one may have started after the mode changed. Each request is numbered when it starts;
 * an answer applies only in the order of N6 and only for the session that asked. A dropped answer is not an error. A failed
 * request rejects, so the caller can offer "Muat Ulang"; the flag stays as it was.
 */
export async function refreshMeFeatures(store: Store, queryClient: QueryClient): Promise<void> {
  const actAsTargetId = store.get(actAsSessionAtom)?.target.id ?? null;
  const ticket = store.set(startMeRequestAtom);
  const me = actAsTargetId ? await authService.meOfActAs() : await authService.me();
  if (!store.set(applyMeAnswerAtom, { ticket, account: me.account, replaceUser: false })) return;
  // The bootstrap of the next navigation reads this cache entry (staleTime static): it must hold the answer just applied.
  queryClient.setQueryData(authQueries.me(actAsTargetId).queryKey, me);
}

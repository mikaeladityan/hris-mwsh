import type { QueryClient } from "@tanstack/react-query";
import { ApiClientError } from "@/lib/api-error";
import type { jotaiStore } from "@/lib/store";
import { authQueries } from "./auth.queries";
import type { ResponseAuthMeDTO } from "./auth.schema";
import * as authService from "./auth.service";
import { actAsSessionAtom, applyMeAnswerAtom, applyMeUnauthorizedAtom, currentUserAtom, startMeRequestAtom } from "./auth.store";

export { USER_DATA_CACHE_CONTROL, userDataHeaders } from "./auth.cache";

type Store = typeof jotaiStore;

/** What the protected shell must do after its guard. */
export type ShellOutcome = "ready" | "login" | "inactive" | "change-password";

/** The only route a session with `must_change_password` may use (BR23). A fixed path: the guard never copies a request path. */
export const CHANGE_PASSWORD_PATH = "/me/change-password";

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
 * A session with `must_change_password` gets `change-password` on every path except `/me/change-password` (BR23). The
 * flag of the own account only counts: an act-as target with the flag does not trap the administrator. This is UX; the API
 * answers 403 `PASSWORD_CHANGE_REQUIRED` for every other route and stays the authority. `pathname` is only compared
 * with the fixed path, never used as a redirect target.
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
    const mustChange = actAsTargetId === null && me.account.must_change_password === true;
    return mustChange && pathname !== CHANGE_PASSWORD_PATH ? "change-password" : "ready";
  } catch (err) {
    if (!(err instanceof ApiClientError) || err.status !== 401) throw err;
    // Only the request that is still current ends the session: a late 401 must not clear a newer sign-in (N6).
    store.set(applyMeUnauthorizedAtom, { ticket });
    return isInactiveSessionError(err) ? "inactive" : "login";
  }
}

/** Target of the redirect for an outcome that stops the shell. `next` holds only a relative href (FS04). */
export function shellRedirect(outcome: Exclude<ShellOutcome, "ready">, href: string) {
  if (outcome === "change-password") return { to: CHANGE_PASSWORD_PATH } as const;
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

import type { QueryClient } from "@tanstack/react-query";
import { ApiClientError } from "@/lib/api";
import type { jotaiStore } from "@/lib/store";
import { authQueries } from "./auth.queries";
import { resolveAuthToken } from "./auth.guard";
import { enqueueCookieRequest, hasAccountChanged, type RefreshSession } from "./auth.refresh-lock";
import { currentRefreshSession } from "./auth.refresh-session";
import * as authService from "./auth.service";
import {
  applyMeAnswerAtom,
  clearSessionAtom,
  effectiveTokenAtom,
  startMeRequestAtom,
} from "./auth.store";

type Store = typeof jotaiStore;

/** What the protected shell must do after its bootstrap. */
export type ShellOutcome = "ready" | "login" | "inactive" | "rate_limited" | "account_changed";

/**
 * Account jadi non-ACTIVE/terhapus saat sesi berjalan → BE `/api/auth/me`
 * (auth.service.me) lempar 401 "Invalid credentials", `/api/app/*` (requireActive)
 * lempar 403 "Account is not active". Keduanya = sesi tak lagi valid.
 */
export function isInactiveSessionError(err: unknown): boolean {
  return (
    err instanceof ApiClientError &&
    ((err.status === 401 && err.message === "Invalid credentials") ||
      (err.status === 403 && err.message === "Account is not active"))
  );
}

/**
 * Bootstrap of the protected shell: a token (from memory or the refresh cookie), then `/me` to hydrate the store. The
 * `/me` answer, a success or a failure, belongs to the session that asked: when that session has been replaced (a
 * sign-out, a new login, an act-as start or end) meanwhile, the answer neither overwrites nor clears the newer session.
 * An automatic logout (an inactive account) joins the cookie queue and is bound to the signed-out session, so it never
 * revokes the cookie of a login that came after it.
 */
export async function bootstrapShell(store: Store, queryClient: QueryClient): Promise<ShellOutcome> {
  return (await decideShell(store, queryClient)).settle();
}

/** The outcome of the bootstrap and the last check before it is acted on. */
export type ShellDecision = {
  outcome: ShellOutcome;
  /**
   * Re-evaluates the outcome against the session that is live now, synchronously. A decision to send the user to the login
   * page (no token, an inactive account, a rate limit) was made for the session that existed when it was taken. If a login
   * installed another session since, that decision is stale: redirecting would block a valid session, so the live session
   * continues instead. Call it in the same step as the redirect.
   */
  settle: () => ShellOutcome;
};

/** Bootstrap of the shell that leaves the final check to the caller (`settle`), right before it redirects. */
export async function decideShell(store: Store, queryClient: QueryClient): Promise<ShellDecision> {
  const { outcome, decided } = await runBootstrap(store, queryClient);
  if (outcome === "ready") return { outcome, settle: () => outcome };
  // `decided` was captured where the outcome was produced (right after a clear for `inactive`), not here: a login that
  // installs between that moment and this line must not be taken for the session the decision was made for.
  return {
    outcome,
    settle: () => {
      if (decided.isCurrent()) return outcome;
      return store.get(effectiveTokenAtom) ? "ready" : "login";
    },
  };
}

/** What the bootstrap decided and the session it decided for, captured in the step that produced the outcome. */
type Bootstrapped = { outcome: ShellOutcome; decided: RefreshSession };

async function runBootstrap(store: Store, queryClient: QueryClient): Promise<Bootstrapped> {
  const decide = (outcome: ShellOutcome): Bootstrapped => ({ outcome, decided: currentRefreshSession(store) });
  let token: string | null;
  try {
    token = await resolveAuthToken(store);
  } catch (err) {
    // Rate-limited refresh (429) is not an invalid session: show a clear notice, not a mysterious logout.
    if (err instanceof ApiClientError && err.status === 429) return decide("rate_limited");
    throw err;
  }
  // The guard ended the session because the cookie answered for another account (FS02): the tab must stop at the login
  // notice, never sign in again as the other account.
  if (!token) return decide(hasAccountChanged(store) ? "account_changed" : "login");

  // The token and the session identity are read in one synchronous step and must belong together. The guard may have
  // resolved token A while the session was replaced by B before this code resumed: then A's answer would be checked
  // against B, so the bootstrap does not serve A at all.
  const session = currentRefreshSession(store);
  // A session replaced meanwhile decides for itself: the live session stays, and without one the user signs in again.
  const replaced = (): Bootstrapped => decide(store.get(effectiveTokenAtom) ? "ready" : "login");
  if (store.get(effectiveTokenAtom) !== token) return replaced();
  try {
    // The request gets its number when it starts (N6), so a later refetch or a 409 can order the answers.
    const ticket = store.set(startMeRequestAtom);
    const me = await queryClient.query({ ...authQueries.me(token), staleTime: "static" });
    if (!session.isCurrent()) return replaced();
    // Hydrate the store: currentUserAtom is otherwise only set at login, so on a reload it stays null and every
    // permission-gated surface would be hidden from authorized users. The feature flags come with it, unless a newer
    // answer or an authoritative false has already decided it (applyMeAnswerAtom drops this one).
    store.set(applyMeAnswerAtom, { ticket, account: me.account, replaceUser: true });
    return decide("ready");
  } catch (err) {
    if (!session.isCurrent()) return replaced();
    store.set(clearSessionAtom);
    // The session after the clear, captured in the same step: this is the signed-out session the decision belongs to.
    const signedOut = decide(isInactiveSessionError(err) ? "inactive" : "login");
    if (signedOut.outcome === "inactive") {
      // Revoke the refresh cookie server-side — BE `refresh` doesn't check status, so without this the still-valid cookie
      // re-auths and bounces back here. Bound to the signed-out session: a login made since then is not touched.
      void enqueueCookieRequest(() => authService.logout(), signedOut.decided).catch(() => undefined);
    }
    return signedOut;
  }
}

/**
 * Reads `/api/auth/me` again and applies its `features` to the current user (BR5, N6): after a settings save, after an
 * act-as end, and after an authoritative false. The request bypasses the query cache on purpose: two refetches must never
 * share one answer, because the later one may have started after the mode changed. Each request is numbered when it starts;
 * an answer applies only in the order of N6 and only for the session that asked. A dropped answer is not an error. A failed
 * request rejects, so the caller can offer "Muat Ulang"; the flag stays as it was.
 */
export async function refreshMeFeatures(store: Store, queryClient: QueryClient): Promise<void> {
  const token = store.get(effectiveTokenAtom);
  if (!token) return;
  const ticket = store.set(startMeRequestAtom);
  const me = await authService.me(token);
  if (!store.set(applyMeAnswerAtom, { ticket, account: me.account, replaceUser: false })) return;
  // The bootstrap of the next navigation reads this cache entry (staleTime static): it must hold the answer just applied.
  queryClient.setQueryData(authQueries.me(token).queryKey, me);
}

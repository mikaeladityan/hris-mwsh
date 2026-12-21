import { ApiClientError } from "@/lib/api";
import { isServer } from "@/lib/ssr";
import type { jotaiStore } from "@/lib/store";
import * as authService from "./auth.service";
import { assertRefreshForOwnAccount, refreshForCurrentSession, StaleRefreshSessionError } from "./auth.refresh-lock";
import { currentRefreshSession } from "./auth.refresh-session";
import { effectiveTokenAtom, setTokensAtom } from "./auth.store";

type Store = typeof jotaiStore;

/**
 * Resolve the current access token for a route `beforeLoad`. Reads the in-memory
 * token first; if absent (fresh SSR render or reload) it bootstraps once from the
 * httpOnly refresh cookie. Returns null when unauthenticated.
 *
 * Shared by the protected shell guard (require auth) and the public `(auth)` guard
 * (redirect away when already authenticated) so both behave identically on the
 * server, where the in-memory token is always null and only the cookie is present.
 *
 * SECURITY — server: `jotaiStore` is a per-process singleton shared across
 * concurrent SSR requests. We must NOT persist the bootstrapped token into it on
 * the server, or one request's token would leak into another's. The token is
 * returned for the current request to use locally (e.g. `me(token)`); the client
 * re-bootstraps into its own per-tab store on hydration. Only the client persists.
 *
 * Throws `ApiClientError` (status 429) instead of collapsing to `null` when the
 * refresh endpoint is rate-limited — a 429 means "try again shortly", not "no
 * session". Callers must handle it separately from the null (unauthenticated) case,
 * or a rate-limit blip reads to the user as an unexplained logout.
 */
export async function resolveAuthToken(store: Store): Promise<string | null> {
  if (!isServer) {
    // During act-as this is the act-as token, so the shell reads /me of the target.
    const existing = store.get(effectiveTokenAtom);
    if (existing) return existing;
  }

  try {
    // Bound to the session of the tab now. When that session ends meanwhile, the refresh starts over once for the new one,
    // so the token this guard applies and returns always belongs to the session that is current when it arrives.
    // The tokens are applied in the same step as the last check of their session.
    const tokens = await refreshForCurrentSession(
      () => authService.refresh(),
      () => currentRefreshSession(store),
      isServer
        ? undefined
        : (fresh) => {
            // Another tab may have signed in as another account: refuse the answer (throws, so no token is applied).
            assertRefreshForOwnAccount(store, fresh);
            store.set(setTokensAtom, fresh);
          },
    );
    // Browser: the answer is whatever the live session holds now (the act-as token during act-as), or null. There is no
    // fallback to the refreshed token: it belongs to the session that asked for it, which may be gone.
    return isServer ? tokens.accessToken : store.get(effectiveTokenAtom);
  } catch (err) {
    if (err instanceof ApiClientError && err.status === 429) throw err;
    // The session kept changing while the refresh waited: no tokens of an older session are exposed. Whatever the live
    // session holds is the answer, or null when it holds nothing.
    if (err instanceof StaleRefreshSessionError && !isServer) return store.get(effectiveTokenAtom);
    return null;
  }
}

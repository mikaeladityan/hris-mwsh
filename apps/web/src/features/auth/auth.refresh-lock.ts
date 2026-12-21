// app/src/features/auth/auth.refresh-lock.ts
import { StaleSessionError } from "@/lib/api";
import { isServer } from "@/lib/ssr";
import type { jotaiStore } from "@/lib/store";
import type { ResponseRefreshDTO } from "./auth.schema";
import { clearSessionAtom, ownAccountIdAtom } from "./auth.store";

/**
 * The session that asks for a refresh. `key` names it (so callers of one session can share a request) and `isCurrent`
 * tells whether it still is the live session of the tab. A refresh is only ever applied or exposed to a caller whose
 * session is still current when the tokens arrive.
 */
export type RefreshSession = { key: string; isCurrent: () => boolean };

/** The session of the caller ended (sign-out, act-as start or end) before its refresh could run or finish. */
export class StaleRefreshSessionError extends StaleSessionError {
  constructor() {
    super();
    this.name = "StaleRefreshSessionError";
  }
}

type Slot = { session: RefreshSession; promise: Promise<ResponseRefreshDTO> };

// Client-only per-tab state. NOT used on the server: the module instance is shared across concurrent SSR requests, so
// sharing the in-flight promise would leak one user's rotated tokens to another. dedupRefresh bypasses it on server.
let inFlight: Slot | null = null;
// Tail of the browser refresh queue. Refresh requests never run in parallel, also across sessions.
let tail: Promise<unknown> = Promise.resolve();

/**
 * Ensures N concurrent 401s in one browser tab trigger only ONE /api/auth/refresh per session, and that two sessions
 * never refresh at the same time. On the server each request must refresh independently, so the queue is skipped.
 *
 * Every browser caller names its session (the bootstrap guard too):
 * - Callers of the same session as the newest request join it.
 * - A caller of another session waits for the running request, and then checks again that its own session is current
 *   before it sends its request. A stale caller never sends one.
 * - The tokens go to a caller only while its session is still current; otherwise it gets a StaleRefreshSessionError and
 *   the tokens are neither applied nor exposed.
 */
export const dedupRefresh = async (run: () => Promise<ResponseRefreshDTO>, session: RefreshSession): Promise<ResponseRefreshDTO> => {
  if (isServer) return run();
  if (!session.isCurrent()) throw new StaleRefreshSessionError();

  let slot = inFlight;
  if (!slot || slot.session.key !== session.key) {
    const created: Slot = {
      session,
      promise: tail
        .then(() => {
          // Recheck before the request: the session may have ended while this caller waited its turn.
          if (!session.isCurrent()) throw new StaleRefreshSessionError();
          return run();
        })
        .finally(() => {
          // Clear only our own slot: a newer session may already own it.
          if (inFlight === created) inFlight = null;
        }),
    };
    tail = created.promise.then(
      () => undefined,
      () => undefined,
    );
    inFlight = created;
    slot = created;
  }

  let tokens: ResponseRefreshDTO;
  try {
    tokens = await slot.promise;
  } catch (error) {
    // A failure (an invalid refresh cookie, a 401, a rate limit) of a refresh that this caller no longer owns is not news
    // about the live session. It becomes a stale error before any caller can clear or log out the session that replaced it.
    if (!session.isCurrent()) throw new StaleRefreshSessionError();
    throw error;
  }
  if (!session.isCurrent()) throw new StaleRefreshSessionError();
  return tokens;
};

/**
 * Runs one request that changes the refresh cookie (login, logout) in the order of the tab: after every cookie-changing
 * request that was queued before it, and before every one queued after it, so the cookie always ends in the state of the
 * last request the user made. It shares the queue with `dedupRefresh`. On the server each request runs on its own.
 * A failure reaches only its own caller; it never blocks the queue.
 */
export const enqueueCookieRequest = <T>(run: () => Promise<T>, session?: RefreshSession): Promise<T> => {
  if (isServer) return run();
  // With a session, the request only runs if that session is still the live one when its turn comes (an automatic
  // logout of a session that has been replaced must not revoke the cookie of the new one).
  const promise = tail.then(() => {
    if (session && !session.isCurrent()) throw new StaleRefreshSessionError();
    return run();
  });
  tail = promise.then(
    () => undefined,
    () => undefined,
  );
  return promise;
};

/**
 * Refreshes for the session that is current now. When that session ends while it waits, the call starts over once for the
 * new current session, so the caller (bootstrap, the refresh action) never gets, or applies, the tokens of an older one.
 * `apply` receives the tokens in the same synchronous step as the last check that the session is still current, so there
 * is no gap in which the session can change between the check and the use.
 */
export const refreshForCurrentSession = async (
  run: () => Promise<ResponseRefreshDTO>,
  currentSession: () => RefreshSession,
  apply?: (tokens: ResponseRefreshDTO) => void,
): Promise<ResponseRefreshDTO> => {
  const attempt = async (): Promise<ResponseRefreshDTO> => {
    const session = currentSession();
    const tokens = await dedupRefresh(run, session);
    if (!isServer && !session.isCurrent()) throw new StaleRefreshSessionError();
    apply?.(tokens);
    return tokens;
  };
  try {
    return await attempt();
  } catch (error) {
    if (!(error instanceof StaleRefreshSessionError)) throw error;
    return attempt();
  }
};

/** The refresh cookie belongs to another account than the one this tab is signed in as (another tab signed in). */
export class ForeignAccountRefreshError extends Error {
  constructor() {
    super("The refresh answer belongs to another account");
    this.name = "ForeignAccountRefreshError";
  }
}

/**
 * Guards every browser path that applies refreshed tokens (FS01, FS02). The cookie is shared by all tabs, so a refresh can
 * answer for the account of another tab. When this tab is signed in and the account differs, no token is applied: the
 * session ends and the tab loads the login page with the account_changed notice, which also drops every in-memory cache of the old account. A tab without a
 * signed-in account (first bootstrap after a reload) accepts the answer. Throws `ForeignAccountRefreshError` on a mismatch.
 */
export const ACCOUNT_CHANGED_PATH = "/login?notice=account_changed";

// Stores that saw a mismatch. The hard page load below resets the module, so a flag never outlives the old page. It lets
// the shell guard and the login route in the same page agree on the outcome before that load finishes.
const accountChangedStores = new WeakSet<object>();

/** True when this tab ended its session because the refresh cookie answered for another account. */
export const hasAccountChanged = (store: object): boolean => accountChangedStores.has(store);

type SessionStore = Pick<typeof jotaiStore, "get" | "set">;

/** Ends the session of this tab because another account is signed in, and loads the login page with the notice. */
export const endSessionForAccountChange = (store: SessionStore): void => {
  store.set(clearSessionAtom);
  accountChangedStores.add(store);
  if (typeof window !== "undefined") window.location.assign(ACCOUNT_CHANGED_PATH);
};

export const assertRefreshForOwnAccount = (store: SessionStore, tokens: ResponseRefreshDTO): void => {
  const own = store.get(ownAccountIdAtom);
  if (own === null || own === tokens.accountId) return;
  endSessionForAccountChange(store);
  throw new ForeignAccountRefreshError();
};

import type { jotaiStore } from "@/lib/store";
import type { RefreshSession } from "./auth.refresh-lock";
import { actAsGenerationAtom } from "./auth.store";

type Store = Pick<typeof jotaiStore, "get">;

/**
 * The identity of the session of the tab: its generation. Every sign-out, every new login, and the start and the end of an
 * act-as session move it, so it changes exactly when the session changes. It is a plain number: it holds no token, so it can
 * be kept in a mutation variable or a log without keeping a bearer credential.
 */
const keyOf = (store: Store): string => String(store.get(actAsGenerationAtom));

/**
 * The session of the tab now. Every browser refresh caller (the request bridge, the bootstrap guard and the refresh action)
 * uses this one definition, so they agree on who is the same session and who is stale.
 */
export function currentRefreshSession(store: Store): RefreshSession {
  return refreshSessionOf(store, keyOf(store));
}

/** A session rebuilt from its key (kept by a caller that must not hold anything secret): live while the tab still has it. */
export function refreshSessionOf(store: Store, key: string): RefreshSession {
  return { key, isCurrent: () => keyOf(store) === key };
}

/** The nonsecret key of the session of the tab now. */
export const currentRefreshSessionKey = (store: Store): string => keyOf(store);

// A tab ends its session when another tab signs in as another account (FS01, FS02, #387). The session cookie is
// shared by all tabs, so one sign-in changes the account of every tab. The sign-in tab posts a signal
// (`auth.cross-tab.ts`); the other tabs end their session and load the login page with a notice.
import type { jotaiStore } from "@/lib/store";
import { clearSessionAtom } from "./auth.store";

export const ACCOUNT_CHANGED_PATH = "/login?notice=account_changed";

// Stores that saw a change. The hard page load below resets the module, so a flag never outlives the old page. It lets
// the shell guard and the login route in the same page agree on the outcome before that load finishes.
const accountChangedStores = new WeakSet<object>();

/** True when this tab ended its session because another account signed in. */
export const hasAccountChanged = (store: object): boolean => accountChangedStores.has(store);

type SessionStore = Pick<typeof jotaiStore, "get" | "set">;

/** Ends the session of this tab because another account is signed in, and loads the login page with the notice. */
export const endSessionForAccountChange = (store: SessionStore): void => {
  store.set(clearSessionAtom);
  accountChangedStores.add(store);
  if (typeof window !== "undefined") window.location.assign(ACCOUNT_CHANGED_PATH);
};

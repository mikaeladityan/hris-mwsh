// app/src/features/auth/auth.cross-tab.ts
// Cross-tab signal (FS02, FS04, #387). The session cookie is shared by all tabs, so a logout or a login in one tab
// changes the account of every tab. The tab that did it posts a small message; the other tabs end their session.
// A message holds a type and, for a login, the opaque account id. Never a token, an email, or other personal data.
import type { QueryClient } from "@tanstack/react-query";
import { ACT_AS_KEY } from "@/features/me/act-as/act-as.queries";
import { NOTIFICATION_KEY } from "@/features/me/notification/notification.queries";
import { ACT_AS_GRANT_KEY } from "@/features/user/act-as-grant/act-as-grant.queries";
import { isServer } from "@/lib/ssr";
import type { jotaiStore } from "@/lib/store";
import { endSessionForAccountChange } from "./auth.account-changed";
import { clearSessionAtom, isAuthenticatedAtom, ownAccountIdAtom } from "./auth.store";
import { AUTH_ME_KEY } from "./auth.queries";
import { ME_KEY } from "@/features/me/me.queries";
import { ME_ADDRESS_KEY } from "@/features/me/address/address.queries";

export type AuthSignal = { type: "logout" } | { type: "login"; accountId: string };

type SessionStore = Pick<typeof jotaiStore, "get" | "set">;

const CHANNEL_NAME = "erp-auth";
const LOGIN_PATH = "/login";

// One channel per store (one store per browser page). A channel never receives its own messages.
const channels = new WeakMap<object, BroadcastChannel>();

/** Drops the caches that belong to one person. The login and logout flows and the receiving tab use it. */
export const removePersonalCaches = (qc: QueryClient): void => {
  qc.removeQueries({ queryKey: [ME_KEY] });
  qc.removeQueries({ queryKey: [ME_ADDRESS_KEY] });
  // BR32: the bell count and list belong to one account.
  qc.removeQueries({ queryKey: [NOTIFICATION_KEY] });
  qc.removeQueries({ queryKey: [ACT_AS_KEY] });
  qc.removeQueries({ queryKey: [ACT_AS_GRANT_KEY] });
};

/** Returns the signal when the data has the exact shape of one, else null. */
const parseAuthSignal = (data: unknown): AuthSignal | null => {
  if (typeof data !== "object" || data === null) return null;
  const record = data as Record<string, unknown>;
  if (record.type === "logout") return { type: "logout" };
  if (record.type === "login" && typeof record.accountId === "string" && record.accountId !== "") {
    return { type: "login", accountId: record.accountId };
  }
  return null;
};

/** Posts a signal to the other tabs. Does nothing when this page has no channel. Never throws. */
export const postAuthSignal = (store: object, signal: AuthSignal): void => {
  try {
    channels.get(store)?.postMessage(signal);
  } catch {
    // A closed channel only means no signal; the local flow is complete.
  }
};

const handleSignal = (store: SessionStore, qc: QueryClient, signal: AuthSignal): void => {
  const ownAccountId = store.get(ownAccountIdAtom);
  if (!store.get(isAuthenticatedAtom) || ownAccountId === null) return;
  if (signal.type === "login" && signal.accountId === ownAccountId) return;
  // The sender already revoked the cookie, so this tab calls no logout on the server and posts nothing.
  qc.removeQueries({ queryKey: [AUTH_ME_KEY] });
  removePersonalCaches(qc);
  if (signal.type === "logout") {
    store.set(clearSessionAtom);
    window.location.assign(LOGIN_PATH);
    return;
  }
  endSessionForAccountChange(store);
};

/**
 * Listens for the signals of other tabs. Browser only, once per store; without `BroadcastChannel` nothing is registered
 * and every auth flow still works. Returns nothing: the channel lives as long as the page.
 */
export const registerAuthCrossTab = (store: SessionStore, qc: QueryClient): void => {
  if (isServer || typeof window === "undefined" || typeof BroadcastChannel === "undefined") return;
  if (channels.has(store)) return;
  try {
    const channel = new BroadcastChannel(CHANNEL_NAME);
    channel.addEventListener("message", (event: MessageEvent) => {
      const signal = parseAuthSignal(event.data);
      if (signal) handleSignal(store, qc, signal);
    });
    channels.set(store, channel);
  } catch {
    // No channel: the tabs stay independent, as before.
  }
};

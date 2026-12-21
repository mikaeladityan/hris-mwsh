// app/src/features/auth/auth.bridge.ts
import { ACT_AS_BLOCKED_MESSAGE, setAuthBridge } from "@/lib/api";
import { jotaiStore } from "@/lib/store";
import { errorAtom } from "@/shared/store";
import * as authService from "./auth.service";
import { assertRefreshForOwnAccount, dedupRefresh, StaleRefreshSessionError } from "./auth.refresh-lock";
import { currentRefreshSession } from "./auth.refresh-session";
import { actAsTokenAtom, clearSessionAtom, effectiveTokenAtom, endActAsAtom, isActAsAtom, setTokensAtom } from "./auth.store";

let registered = false;
/**
 * Wires the auth store + service into the dependency-free API client.
 * Call once at startup (router.tsx getRouter). Idempotent.
 */
export function registerAuthBridge(): void {
  if (registered) return;
  registered = true;
  setAuthBridge({
    getToken: () => jotaiStore.get(effectiveTokenAtom),
    isActAs: () => jotaiStore.get(isActAsAtom),
    // End only the session whose token got the 401; a newer session stays.
    // The server session ends too. The DELETE carries the act-as token that got the 401, so the server ends
    // only that session (another tab's newer session stays). Best effort, errors ignored, never retried.
    // A late 401 of an older token than this tab's current one ends nothing and sends nothing.
    onActAsEnded: (token) => {
      if (!token || jotaiStore.get(actAsTokenAtom) !== token) return;
      jotaiStore.set(endActAsAtom);
      // Through the auth service (FA02), not the act-as service (FS1).
      void authService.endActAsSession(token).catch(() => undefined);
    },
    onActAsBlocked: () => jotaiStore.set(errorAtom, { message: ACT_AS_BLOCKED_MESSAGE }),
    refresh: async () => {
      // The refresh belongs to the session that asked. The queue never runs two sessions' refreshes at once, never sends one
      // for a session that already ended, and never hands tokens to a stale caller (a sign-out, an act-as end or another
      // act-as session meanwhile). A stale caller applies nothing, and its request fails with a 401 without replaying or
      // ending the active session (`StaleSessionError`, handled by `apiFetch`).
      const session = currentRefreshSession(jotaiStore);
      const tokens = await dedupRefresh(() => authService.refresh(), session);
      // The last check sits right before the write, so no session change can slip in between.
      if (!session.isCurrent()) throw new StaleRefreshSessionError();
      // A refresh answer of another account (another tab signed in) is refused: no token applied, no replay.
      assertRefreshForOwnAccount(jotaiStore, tokens);
      jotaiStore.set(setTokensAtom, tokens);
    },
    // Every bearer request is checked against the session that sent it (see `AuthBridge.captureSession`).
    captureSession: () => currentRefreshSession(jotaiStore).isCurrent,
    onAuthFail: () => jotaiStore.set(clearSessionAtom),
    onAccountInactive: () => {
      jotaiStore.set(clearSessionAtom);
      // Hard redirect (bridge runs outside React, no router handle). Notice param
      // is parsed by the login route + shown as a banner.
      if (typeof window !== "undefined") {
        window.location.assign("/login?notice=inactive");
      }
    },
  });
}

// app/src/features/auth/auth.handlers.ts
import { ACT_AS_BLOCKED_MESSAGE } from "@/lib/api-error";
import { setBffHandlers } from "@/lib/bff-result";
import { jotaiStore } from "@/lib/store";
import { errorAtom } from "@/shared/store";
import { clearSessionAtom, endActAsAtom } from "./auth.store";

let registered = false;

/**
 * Tells `unwrapBff` what the tab does when an answer shows that the session changed on the server (ADR 0033 §7).
 * The tab holds no token, so each handler only moves the state of the tab. Call once at startup (router.tsx). Idempotent.
 */
export function registerAuthHandlers(): void {
  if (registered) return;
  registered = true;
  setBffHandlers({
    onSessionEnded: () => jotaiStore.set(clearSessionAtom),
    onAccountInactive: () => {
      jotaiStore.set(clearSessionAtom);
      // Hard redirect (the handler runs outside React, with no router handle). The login route reads the notice param.
      if (typeof window !== "undefined") window.location.assign("/login?notice=inactive");
    },
    onActAsBlocked: () => jotaiStore.set(errorAtom, { message: ACT_AS_BLOCKED_MESSAGE }),
    // The BFF ended the act-as state after a 401 for its token. The shell lifecycle clears the caches and tells the user.
    onActAsEnded: () => jotaiStore.set(endActAsAtom),
  });
}

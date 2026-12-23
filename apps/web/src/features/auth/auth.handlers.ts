// app/src/features/auth/auth.handlers.ts
import { ACT_AS_BLOCKED_MESSAGE } from "@/lib/api-error";
import { setBffHandlers } from "@/lib/bff-result";
import { loginPathForSessionCode } from "@/lib/session-notice";
import { jotaiStore } from "@/lib/store";
import { errorAtom } from "@/shared/store";
import { changePasswordPathFor } from "./auth.landing";
import { clearSessionAtom, currentUserAtom, endActAsAtom, markPasswordChangeRequiredAtom } from "./auth.store";

let registered = false;

/**
 * Tells `unwrapBff` what the tab does when an answer shows that the session changed on the server (ADR 0033 §7).
 * The tab holds no token, so each handler only moves the state of the tab. Call once at startup (router.tsx). Idempotent.
 */
export function registerAuthHandlers(): void {
  if (registered) return;
  registered = true;
  setBffHandlers({
    onSessionEnded: (code) => {
      jotaiStore.set(clearSessionAtom);
      // A refresh 401 with a reason loads the login page with a fixed notice (SP-BR17). No reason: the route guard decides.
      const path = loginPathForSessionCode(code);
      if (path && typeof window !== "undefined") window.location.assign(path);
    },
    onAccountInactive: () => {
      jotaiStore.set(clearSessionAtom);
      // Hard redirect (the handler runs outside React, with no router handle). The login route reads the notice param.
      if (typeof window !== "undefined") window.location.assign("/login?notice=inactive");
    },
    onActAsBlocked: () => jotaiStore.set(errorAtom, { message: ACT_AS_BLOCKED_MESSAGE }),
    // The BFF ended the act-as state after a 401 for its token. The shell lifecycle clears the caches and tells the user.
    onActAsEnded: () => jotaiStore.set(endActAsAtom),
    // The API refuses every route but the password change while the flag is set (BR23). The session stays alive.
    onPasswordChangeRequired: () => {
      jotaiStore.set(markPasswordChangeRequiredAtom);
      // A fixed target by the kind of account (BR26, AC59), and no reload when the tab is there already.
      const target = changePasswordPathFor(jotaiStore.get(currentUserAtom));
      if (typeof window !== "undefined" && window.location.pathname !== target) {
        window.location.assign(target);
      }
    },
  });
}

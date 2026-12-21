import { redirect } from "@tanstack/react-router";
import type { jotaiStore } from "@/lib/store";
import type { PermissionKey } from "@/shared/permissions";
import { currentUserAtom, isSuperAdminAtom } from "./auth.store";

type Store = typeof jotaiStore;

interface RequirePermissionOptions {
    /** Where to send a user who lacks the permission. Defaults to the dashboard. */
    redirectTo?: string;
}

/**
 * Route `beforeLoad` guard asserting the current user holds at least one of
 * `keys`. Layer this AFTER the shell's auth guard (which guarantees a session).
 *
 * Best-effort by design:
 * - Server: runs like in the browser. The shell renders on the server (ADR 0033 §9)
 *   and the per-request store holds the user, so a user without the key gets the
 *   redirect before the page HTML.
 * - No user loaded yet (e.g. mid-reload before `/me` resolves): skipped, to avoid
 *   a false redirect during the bootstrap race. Component-level `<Can>` gates and
 *   the backend's own 403 responses remain the hard enforcement layer.
 *
 * Only an authenticated, non-super-admin user who is definitively missing every
 * key is redirected.
 */
export function requirePermission(
    store: Store,
    keys: PermissionKey | PermissionKey[],
    options: RequirePermissionOptions = {},
): void {
    const user = store.get(currentUserAtom);
    if (!user) return;

    const perms = user.permissions ?? [];
    // Single derivation source — same atom drives <Can>, sidebar, and this guard.
    if (store.get(isSuperAdminAtom)) return;

    const required = Array.isArray(keys) ? keys : [keys];
    if (required.some((k) => perms.includes(k))) return;

    throw redirect({ to: options.redirectTo ?? "/" });
}

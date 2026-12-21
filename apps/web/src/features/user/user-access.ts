import type { QueryClient } from "@tanstack/react-query";
import { redirect } from "@tanstack/react-router";
import { actAsQueries } from "@/features/me/act-as/act-as.queries";
import {
    actAsCanStartAtom,
    currentUserAtom,
    isActAsAtom,
    isSuperAdminAtom,
} from "@/features/auth/auth.store";
import { startQuery } from "@/lib/loader-prefetch";
import { isServer } from "@/lib/ssr";
import type { jotaiStore } from "@/lib/store";
import { PERMISSIONS } from "@/shared/permissions";
import { userQueries } from "./user.queries";
import type { QueryUserDTO } from "./user.schema";

interface UserAccessContext {
    store: typeof jotaiStore;
    queryClient: QueryClient;
}

const DEFAULT_TARGET_TAKE = 20;

/** `/user` shows the full list to a caller with `user:read`, else the target list (BR13). */
function holdsUserRead(store: UserAccessContext["store"]): boolean {
    const user = store.get(currentUserAtom);
    if (!user) return true;
    return store.get(isSuperAdminAtom) || (user.permissions ?? []).includes(PERMISSIONS.user.read);
}

async function readCanStart(context: UserAccessContext): Promise<boolean> {
    const known = context.store.get(actAsCanStartAtom);
    if (known !== null) return known;
    const status = await context.queryClient.query({ ...actAsQueries.status(), staleTime: "static" });
    return status.can_start;
}

/**
 * Route `beforeLoad` guard of `/user`: `user:read` or the act-as capability (UX only; the API guards
 * decide). During act-as the user is the target and the capability does not count: a start with an
 * act-as token is refused.
 */
export async function requireUserManagementAccess(context: UserAccessContext): Promise<void> {
    if (isServer) return;
    if (!context.store.get(currentUserAtom)) return; // bootstrap race, as requirePermission
    if (holdsUserRead(context.store)) return;
    if (!context.store.get(isActAsAtom) && (await readCanStart(context))) return;
    throw redirect({ to: "/" });
}

/**
 * Route loader of `/user`: starts the full list with `user:read`, else the target list. It does not
 * wait for the request: the table shows the loading and error state (BR1, BR3).
 */
export function prefetchUserManagement(context: UserAccessContext, search: QueryUserDTO): void {
    if (holdsUserRead(context.store)) {
        startQuery(context.queryClient, userQueries.list(search));
        return;
    }
    startQuery(
        context.queryClient,
        actAsQueries.targets({ search: search.search, page: search.page ?? 1, take: search.take ?? DEFAULT_TARGET_TAKE }),
    );
}

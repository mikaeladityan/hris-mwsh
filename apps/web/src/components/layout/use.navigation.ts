import { useMemo } from "react";
import { useAtomValue } from "jotai";
import { hasEmployeeId } from "@/features/auth/auth.landing";
import { actAsCanStartAtom, currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import type { PermissionKey } from "@/shared/permissions";
import { accountMenuFor } from "./account-menu.config";
import { filterSidebarGroups, filterSidebarItems, SIDEBAR_GROUPS } from "./sidebar.config";

/** Keep shell navigation on the same permission snapshot. */
export function useNavigation() {
    const { hasAny } = usePermissions();
    const canStartActAs = useAtomValue(actAsCanStartAtom) === true;
    const hasEmployee = hasEmployeeId(useAtomValue(currentUserAtom));

    return useMemo(() => {
        const can = (perm: PermissionKey | PermissionKey[]) =>
            hasAny(Array.isArray(perm) ? perm : [perm]);
        return {
            sidebarGroups: filterSidebarGroups(SIDEBAR_GROUPS, can, { canStartActAs }),
            accountItems: filterSidebarItems(accountMenuFor(hasEmployee), can),
        };
    }, [hasAny, canStartActAs, hasEmployee]);
}

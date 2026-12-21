import type { ReactNode } from "react";
import { usePermissions } from "@/features/auth/use.permissions";
import type { PermissionKey } from "@/shared/permissions";

interface CanProps {
    /** Require this single permission. */
    perm?: PermissionKey;
    /** Require at least one of these permissions. */
    anyOf?: PermissionKey[];
    /** Require all of these permissions. */
    allOf?: PermissionKey[];
    /** Rendered when the user is NOT permitted. Defaults to nothing. */
    fallback?: ReactNode;
    children: ReactNode;
}

/**
 * Declarative permission gate. Renders `children` only when the current user
 * satisfies every supplied constraint; otherwise renders `fallback`. Super-admins
 * always pass (see `usePermissions`).
 *
 *   <Can perm="system:division:manage"><CreateButton /></Can>
 *   <Can anyOf={["inventory:create", "inventory:update"]}>…</Can>
 */
export function Can({ perm, anyOf, allOf, fallback = null, children }: CanProps) {
    const { has, hasAny, hasAll } = usePermissions();

    const allowed =
        (perm ? has(perm) : true) &&
        (anyOf ? hasAny(anyOf) : true) &&
        (allOf ? hasAll(allOf) : true);

    return <>{allowed ? children : fallback}</>;
}

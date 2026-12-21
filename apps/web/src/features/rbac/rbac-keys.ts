import type { QueryClient } from "@tanstack/react-query";

/** Query roots of the RBAC sub-features. Every RBAC query key starts with one of them. */
export const RBAC_KEYS = {
    division: ["rbac.division"],
    position: ["rbac.position"],
    role: ["rbac.role"],
    account: ["rbac.account"],
} as const;

/** Query roots owned by the user module that also show Role data (`user.queries.ts` uses these keys). */
export const USER_ROLE_OPTIONS_KEY = ["user.role-options"] as const;
export const USER_LIST_KEY = ["user.list"] as const;

export function invalidateKeys(qc: QueryClient, keys: readonly (readonly string[])[]): void {
    for (const queryKey of keys) void qc.invalidateQueries({ queryKey, type: "all" });
}

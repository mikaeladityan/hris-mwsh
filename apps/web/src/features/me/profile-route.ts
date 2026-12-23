import { redirect } from "@tanstack/react-router";
import { hasEmployeeId } from "@/features/auth/auth.landing";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { jotaiStore } from "@/lib/store";

type Store = typeof jotaiStore;

/** The profile pages of the backoffice layout, for an account without an `employee_id` (BR30). */
export type AccountProfilePath = "/account" | "/account/address" | "/account/change-password";
/** The profile pages of the employee shell, for an account with an `employee_id` (BR30). */
export type EmployeeProfilePath = "/me" | "/me/address" | "/me/change-password";

/**
 * Guard of a `/me/*` page: an account without an `employee_id` goes to the matching `/account/*` page (BR30, AC58).
 * Before `/me` has loaded the store has no user, and the guard lets the request through (same race rule as `requirePermission`).
 * UX only: every `me` endpoint scopes its rows to the token (S01).
 */
export function redirectAccountWithoutEmployee(store: Store, to: AccountProfilePath): void {
    const user = store.get(currentUserAtom);
    if (user && !hasEmployeeId(user)) throw redirect({ to });
}

/** Guard of an `/account/*` page: an account with an `employee_id` goes to the matching `/me/*` page (BR30, AC58). */
export function redirectAccountWithEmployee(store: Store, to: EmployeeProfilePath): void {
    const user = store.get(currentUserAtom);
    if (user && hasEmployeeId(user)) throw redirect({ to });
}

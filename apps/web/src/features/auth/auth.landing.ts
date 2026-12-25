import { filterSidebarGroups, SIDEBAR_GROUPS, type SidebarItemConfig } from "@/components/layout/sidebar.config";
import type { PermissionKey } from "@/shared/permissions";
import type { AuthUser } from "./auth.schema";
import { isSuperAdminUser } from "./auth.store";

// The shell rule (schedule BR26, ADR 0039 §4 and §5). `employee_id` (data) and the backoffice sidebar destinations of the
// account pick the landing shell. No permission key selects a shell. The rule is UX only; the API `RequirePerm` is the authority (FS01).
//
// The targets of the employee shell and of the account pages are plain `string` on purpose: a literal would be a typed link
// to a route that its own task creates later (`/me/schedule` in the Jadwal Saya task, `/account/*` in the profile task, L400).

/** The change-password page of the employee shell. */
export const CHANGE_PASSWORD_PATH = "/me/change-password";
/** The change-password page of the backoffice layout, for an account without an `employee_id` (BR30). */
export const ACCOUNT_CHANGE_PASSWORD_PATH: string = "/account/change-password";
/** The landing page of the employee shell: Beranda (BR26, BR64). */
export const EMPLOYEE_LANDING_PATH: string = "/me/home";

/** True for a non-empty `employee_id`. Null, a missing field, and an empty string mean no employee. */
export function hasEmployeeId(user: Pick<AuthUser, "employee_id"> | null): boolean {
  return typeof user?.employee_id === "string" && user.employee_id !== "";
}

/** A sidebar item that a permission, or an act-as start, opens. The Dashboard has no gate: every account sees it. */
function isGated(item: SidebarItemConfig): boolean {
  return item.perm !== undefined || item.allOf !== undefined || item.orActAsStart === true || (item.items?.some(isGated) ?? false);
}

const GATED_GROUPS = SIDEBAR_GROUPS.map((group) => ({ ...group, items: group.items.filter(isGated) }));

export interface LandingOptions {
  /** `can_start` of the act-as status. It opens Manajemen User without a key, but it is unknown at sign-in (BR13). */
  canStartActAs?: boolean;
}

/** True when the account has at least one backoffice sidebar destination (BR26). The same keys filter the sidebar. */
export function hasBackofficeDestination(user: AuthUser, options: LandingOptions = {}): boolean {
  const bypass = isSuperAdminUser(user);
  const held = new Set(user.permissions);
  const can = (perm: PermissionKey | PermissionKey[]) => bypass || (Array.isArray(perm) ? perm : [perm]).some((key) => held.has(key));
  return filterSidebarGroups(GATED_GROUPS, can, { canStartActAs: options.canStartActAs === true }).length > 0;
}

/**
 * The landing path after sign-in (BR26): an account with a backoffice destination goes to `/`; another account with an
 * `employee_id` goes to the employee shell; an account with neither goes to `/` as today.
 */
export function landingPathFor(user: AuthUser, options: LandingOptions = {}): string {
  return hasEmployeeId(user) && !hasBackofficeDestination(user, options) ? EMPLOYEE_LANDING_PATH : "/";
}

/**
 * The only page a session with `must_change_password` may use (BR26, AC59): the employee shell for an account with an
 * `employee_id`, the backoffice layout for an account without one. An unknown account (no `/me` answer yet) keeps the employee path.
 */
export function changePasswordPathFor(user: AuthUser | null): string {
  return user === null || hasEmployeeId(user) ? CHANGE_PASSWORD_PATH : ACCOUNT_CHANGE_PASSWORD_PATH;
}

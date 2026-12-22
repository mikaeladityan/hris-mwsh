import { notFound, redirect } from "@tanstack/react-router";
import { currentUserAtom, isSuperAdminAtom } from "@/features/auth/auth.store";
import type { jotaiStore } from "@/lib/store";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";

type Store = typeof jotaiStore;

/** Opens the Settings shell: any tab read key (`ui.md` → Screens). UX only; the API `RequirePerm` decides. */
export const SETTINGS_ENTRY_PERMS: PermissionKey[] = [PERMISSIONS.settings.read, PERMISSIONS.masterData.manage];

export type SettingsTabKey = "parameters" | "approvals" | "workflows" | "templates" | "master-data";

export interface SettingsTab {
    key: SettingsTabKey;
    title: string;
    /** The route a tab opens. */
    to: string;
    perm: PermissionKey;
}

/** Tab order of the shell. The index redirect opens the first tab that the account may see. */
export const SETTINGS_TABS: readonly SettingsTab[] = [
    { key: "parameters", title: "Parameter", to: "/system-settings/parameters", perm: PERMISSIONS.settings.read },
    { key: "approvals", title: "Persetujuan", to: "/system-settings/approvals", perm: PERMISSIONS.settings.read },
    { key: "workflows", title: "Workflow", to: "/system-settings/workflows", perm: PERMISSIONS.settings.read },
    { key: "templates", title: "Template", to: "/system-settings/templates", perm: PERMISSIONS.settings.read },
    { key: "master-data", title: "Data Master", to: "/system-settings/master-data/companies", perm: PERMISSIONS.masterData.manage },
];

/** The `$list` values of `/system-settings/master-data/$list`. */
export const MASTER_DATA_LISTS = [
    "companies",
    "locations",
    "location-types",
    "employee-types",
    "work-arrangements",
    "assignment-types",
    "status-change-reasons",
    "day-types",
    "privacy-change-categories",
] as const;
export type MasterDataList = (typeof MASTER_DATA_LISTS)[number];
/** The lists that are reference list kinds (BR30): they share one view, one panel, and one form. */
export type ReferenceMasterDataList = Exclude<MasterDataList, "companies" | "locations">;

export function isMasterDataList(value: string): value is MasterDataList {
    return (MASTER_DATA_LISTS as readonly string[]).includes(value);
}

/** Throws not found for a `$list` that is not one of `MASTER_DATA_LISTS`. */
export function requireMasterDataList(list: string): MasterDataList {
    if (!isMasterDataList(list)) throw notFound();
    return list;
}

function holds(store: Store, key: PermissionKey): boolean {
    if (store.get(isSuperAdminAtom)) return true;
    return (store.get(currentUserAtom)?.permissions ?? []).includes(key);
}

/** The route of the first tab the account may see; `null` while no user is loaded or when none fits. */
export function firstAllowedSettingsTab(store: Store): string | null {
    if (!store.get(currentUserAtom)) return null;
    return SETTINGS_TABS.find((tab) => holds(store, tab.perm))?.to ?? null;
}

/**
 * `beforeLoad` of the index route. It skips while no user is loaded (bootstrap race, as `requirePermission`)
 * and sends an account without any tab to the dashboard.
 */
export function redirectToFirstSettingsTab(store: Store): void {
    if (!store.get(currentUserAtom)) return;
    throw redirect({ to: firstAllowedSettingsTab(store) ?? "/" });
}

export type ApprovalTab = "mine" | "submitted" | "pending" | "decided";

/** Permission of each approvals tab (`ui.md` → Worklist). */
export const APPROVAL_TAB_PERMS: Record<ApprovalTab, PermissionKey> = {
    mine: PERMISSIONS.settings.approve,
    submitted: PERMISSIONS.settings.manage,
    pending: PERMISSIONS.settings.read,
    decided: PERMISSIONS.settings.read,
};

/** The default approvals tab: the first tab in the order of `ui.md` that the account may see. */
export function firstApprovalTab(store: Store): ApprovalTab {
    const order: ApprovalTab[] = ["mine", "submitted", "pending", "decided"];
    return order.find((tab) => holds(store, APPROVAL_TAB_PERMS[tab])) ?? "pending";
}

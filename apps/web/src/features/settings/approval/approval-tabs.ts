// Pure helpers of the approvals screens: the worklist tabs and the display of a change value.
import type { QuerySettingsChangeDTO } from "@/lib/contract-types";
import type { PermissionKey } from "@/shared/permissions";
import { APPROVAL_TAB_PERMS, type ApprovalTab } from "../settings-access";
import type { SettingsFeedFilters } from "../settings-feed";
import { formatParameterValue } from "../parameter/parameter-value";

export interface ApprovalTabDef {
    key: ApprovalTab;
    title: string;
    perm: PermissionKey;
    /** The empty-state headline of the tab (`ui.md` → States). */
    empty: string;
    /** Only the first three tabs show a count. */
    counted: boolean;
}

/** Tab order of `ui.md` → Worklist. */
export const APPROVAL_TABS: readonly ApprovalTabDef[] = [
    { key: "mine", title: "Menunggu Saya", perm: APPROVAL_TAB_PERMS.mine, empty: "Tidak ada perubahan yang menunggu Anda", counted: true },
    { key: "submitted", title: "Diajukan Saya", perm: APPROVAL_TAB_PERMS.submitted, empty: "Belum ada perubahan", counted: true },
    { key: "pending", title: "Semua Menunggu", perm: APPROVAL_TAB_PERMS.pending, empty: "Belum ada perubahan", counted: true },
    { key: "decided", title: "Selesai", perm: APPROVAL_TAB_PERMS.decided, empty: "Belum ada perubahan", counted: false },
];

/** The tabs that the account may see. Each tab shows only with its permission. */
export function visibleApprovalTabs(has: (key: PermissionKey) => boolean): ApprovalTabDef[] {
    return APPROVAL_TABS.filter((tab) => has(tab.perm));
}

/** The URL tab when it is visible, else the first visible tab; `null` when the account sees no tab. */
export function resolveApprovalTab(requested: ApprovalTab | undefined, visible: readonly ApprovalTabDef[]): ApprovalTab | null {
    if (requested && visible.some((tab) => tab.key === requested)) return requested;
    return visible[0]?.key ?? null;
}

const TAB_FILTERS: Record<ApprovalTab, SettingsFeedFilters<QuerySettingsChangeDTO>> = {
    mine: { status: "pending", assigned_to_me: true },
    submitted: { made_by_me: true },
    pending: { status: "pending" },
    decided: { status: "decided" },
};

/** The query of the list endpoint for one tab, without `page` and `take`. */
export function approvalTabFilters(tab: ApprovalTab): SettingsFeedFilters<QuerySettingsChangeDTO> {
    return TAB_FILTERS[tab];
}

/** A value of a change as plain text: a scalar like a parameter value, a list or an object as indented JSON (AB10). */
export function formatChangeValue(value: unknown): string {
    if (typeof value === "object" && value !== null) return JSON.stringify(value, null, 2);
    return formatParameterValue(value, null);
}

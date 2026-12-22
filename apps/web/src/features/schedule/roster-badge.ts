import { atom } from "jotai";
import type { SidebarGroupConfig } from "@/components/layout/sidebar.config";

/** What the badge counts: rows that wait for approval (approve key), rows ready to lock (lock key), or both added together (BR55). */
export interface RosterBadge {
    count: number;
    /** The status that the link opens on, so the list shows the counted rows. `undefined` when both keys add up. */
    status?: "SUBMITTED" | "APPROVED";
}

export const rosterBadgeAtom = atom<RosterBadge>({ count: 0 });

/** The status of the link and the number: the approve key wins when an account holds both, and then the count is the sum. */
export function rosterBadgeOf(totals: { approve: number | null; lock: number | null }): RosterBadge {
    const approve = totals.approve ?? 0;
    const lock = totals.lock ?? 0;
    const count = approve + lock;
    if (totals.approve !== null && totals.lock !== null) return { count, status: undefined };
    if (totals.approve !== null) return { count, status: "SUBMITTED" };
    if (totals.lock !== null) return { count, status: "APPROVED" };
    return { count: 0 };
}

const ROSTER_URL = "/schedule/rosters/entry";

/** The sidebar with the badge on the item "Jadwal Mingguan". A zero count leaves the item as it was. */
export function withRosterBadge(groups: SidebarGroupConfig[], badge: RosterBadge): SidebarGroupConfig[] {
    if (badge.count <= 0) return groups;
    return groups.map((group) => ({
        ...group,
        items: group.items.map((item) =>
            item.url === ROSTER_URL ? { ...item, badge: badge.count, badgeSearch: { status: badge.status ?? "ALL" } } : item,
        ),
    }));
}

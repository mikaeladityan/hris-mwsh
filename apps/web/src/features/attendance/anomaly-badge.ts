import { atom } from "jotai";
import type { SidebarGroupConfig } from "@/components/layout/sidebar.config";

/** The open anomalies that the reader may see: the `total` of a one-row read of the queue. */
export const anomalyBadgeAtom = atom(0);

export const ANOMALY_URL = "/attendance/anomalies";

/** The sidebar with the count on the item "Antrean Anomali". A count of zero leaves the groups as they were. */
export function withAnomalyBadge(groups: SidebarGroupConfig[], count: number): SidebarGroupConfig[] {
  if (count <= 0) return groups;
  return groups.map((group) => ({
    ...group,
    items: group.items.map((item) => (item.url === ANOMALY_URL ? { ...item, badge: count } : item)),
  }));
}

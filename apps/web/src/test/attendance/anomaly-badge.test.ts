import { describe, expect, it } from "vitest";
import type { SidebarGroupConfig } from "@/components/layout/sidebar.config";
import { SIDEBAR_GROUPS } from "@/components/layout/sidebar.config";
import { ANOMALY_URL, withAnomalyBadge } from "@/features/attendance/anomaly-badge";

const groups = (): SidebarGroupConfig[] => [
  { items: [{ title: "Dashboard", url: "/" }] },
  { label: "Absensi", items: [{ title: "Riwayat Absensi", url: "/attendance/records" }, { title: "Antrean Anomali", url: ANOMALY_URL }] },
];

describe("the open anomaly count on the sidebar item (ui.md → Antrean Anomali, AC23)", () => {
  it("is the route of the sidebar item", () => {
    const item = SIDEBAR_GROUPS.flatMap((group) => group.items).find((candidate) => candidate.title === "Antrean Anomali");
    expect(item?.url).toBe(ANOMALY_URL);
  });

  it("adds the count to the item Antrean Anomali only", () => {
    const result = withAnomalyBadge(groups(), 7);
    const items = result.flatMap((group) => group.items);
    expect(items.find((item) => item.url === ANOMALY_URL)?.badge).toBe(7);
    expect(items.filter((item) => item.badge !== undefined)).toHaveLength(1);
  });

  it("keeps the groups as they were for a count of zero or less", () => {
    const original = groups();
    expect(withAnomalyBadge(original, 0)).toBe(original);
    expect(withAnomalyBadge(original, -1)).toBe(original);
  });

  it("does not change the input", () => {
    const original = groups();
    withAnomalyBadge(original, 3);
    expect(original[1]?.items[1]?.badge).toBeUndefined();
  });
});

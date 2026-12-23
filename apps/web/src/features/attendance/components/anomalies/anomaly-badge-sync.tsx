import { useEffect } from "react";
import { useAtomValue, useSetAtom } from "jotai";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import { PERMISSIONS } from "@/shared/permissions";
import { anomalyBadgeAtom } from "@/features/attendance/anomaly-badge";
import { useAttendanceAnomalyCount } from "@/features/attendance/use.attendance";

/**
 * Keeps the count of the sidebar item "Antrean Anomali" (ui.md → Antrean Anomali, AC23). It renders nothing and reads the
 * queue with one row, so only `total` matters. UX only: the API scopes the rows, and a failed read leaves the count at zero.
 */
export function AnomalyBadgeSync() {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const setBadge = useSetAtom(anomalyBadgeAtom);
  const count = useAttendanceAnomalyCount();
  const total = user !== null && has(PERMISSIONS.attendance.read) ? count.data?.total : undefined;

  useEffect(() => {
    setBadge(total ?? 0);
  }, [setBadge, total]);
  return null;
}

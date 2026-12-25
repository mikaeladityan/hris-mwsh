import { Badge } from "@/components/ui/badge";
import { cn } from "@/lib/utils";
import type { AttendanceDailyStatusDTO } from "@/lib/contract-types";
import { DAILY_STATUS_LABELS } from "@/features/attendance/attendance.labels";

/**
 * The status chip of a day. An excused day (an approved time off covers it) is information, not a problem, so it takes the
 * information color (DS-C08). Every other status keeps the neutral chip.
 */
export function DailyStatusChip({ status }: { status: AttendanceDailyStatusDTO }) {
  return (
    <Badge variant="secondary" className={cn(status === "EXCUSED" && "border-info/25 bg-info/10 text-info")}>
      {DAILY_STATUS_LABELS[status]}
    </Badge>
  );
}

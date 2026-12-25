import { cn } from "@/lib/utils";
import { shiftBar, type ShiftBarPeriod } from "@/features/attendance/shift-bar.logic";

type ShiftBarProps = {
  period: ShiftBarPeriod;
  late: boolean;
  /** The punch of this period was stored just now: its mark or fill comes in once (DESIGN.md → Motion). */
  fresh?: boolean;
  className?: string;
};

/** The planned and the recorded hours of one period on one line. Decoration: the times beside it are the content. */
export function ShiftBar({ period, late, fresh = false, className }: ShiftBarProps) {
  const bar = shiftBar(period);
  if (!bar) return null;
  const tone = late ? "bg-warning" : "bg-primary";
  return (
    <div aria-hidden="true" data-testid="shift-bar" className={cn("relative h-2 w-full rounded-full bg-muted", className)}>
      <span className="absolute inset-y-0 rounded-full bg-ring/50" style={{ left: `${bar.planned.left}%`, width: `${bar.planned.width}%` }} />
      {bar.recorded && (
        <span data-fresh={fresh || undefined} className={cn("shift-bar-fill absolute inset-y-0 rounded-full", tone)} style={{ left: `${bar.recorded.left}%`, width: `${bar.recorded.width}%` }} />
      )}
      {bar.clockIn !== null && (
        <span
          data-fresh={fresh || undefined}
          className={cn("shift-bar-mark absolute top-1/2 size-4 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-card", tone)}
          style={{ left: `${bar.clockIn}%` }}
        />
      )}
    </div>
  );
}

import { Button } from "@/components/ui/button";
import type { AttendanceMyHistoryDayDTO } from "@/lib/contract-types";
import { cn } from "@/lib/utils";
import { dayBadge, dayHeading, dayLines, employeeAnomalyNames, type LineTone } from "@/features/attendance/history.logic";
import { ShiftBar } from "../shift-bar";

const TONE: Record<LineTone, string> = {
  neutral: "text-muted-foreground",
  active: "text-primary",
  warning: "text-warning",
  negative: "text-destructive",
};

type HistoryRowProps = { day: AttendanceMyHistoryDayDTO; onOpen: () => void };

/** One date of the month: the date, then the times, the status, and the shift bar of each period (DESIGN.md → History). */
export function HistoryRow({ day, onOpen }: HistoryRowProps) {
  const date = dayBadge(day.work_date);
  const lines = dayLines(day);
  const statuses = new Set(lines.map((line) => line.status));
  // A status line that already says "Lupa Absen Pulang" needs no second line with the same words.
  const notes = [...new Set(day.periods.flatMap(employeeAnomalyNames))].filter((name) => !statuses.has(name));
  return (
    <Button
      type="button"
      variant="ghost"
      data-testid="history-row"
      onClick={onOpen}
      className="h-auto min-h-14 w-full items-start justify-start gap-3 rounded-none p-4 text-left text-sm font-normal whitespace-normal focus-visible:ring-2 focus-visible:ring-inset"
    >
      <span className="sr-only">{dayHeading(day.work_date)}</span>
      <span aria-hidden="true" className="flex w-9 shrink-0 flex-col items-center">
        <span className="text-xl leading-6 font-semibold tabular-nums">{date.day}</span>
        <span className="text-xs text-muted-foreground">{date.weekday}</span>
      </span>
      <span className="flex min-w-0 flex-1 flex-col gap-3">
        {day.periods.map((period, index) => {
          const line = lines[index];
          if (!line) return null;
          return (
            <span key={period.occurrence_no} className="flex flex-col gap-2">
              <span data-testid="history-line" className="flex flex-wrap items-baseline justify-between gap-x-3">
                {line.times && (
                  <span className="font-semibold tabular-nums">
                    {line.prefix && <span className="mr-1.5 font-normal text-muted-foreground">{line.prefix}</span>}
                    {line.times} <span className="text-xs font-normal text-muted-foreground">{line.zone}</span>
                  </span>
                )}
                {!line.times && line.prefix && <span className="text-muted-foreground">{line.prefix}</span>}
                <span className={cn("text-xs font-medium", TONE[line.tone])}>{line.status}</span>
              </span>
              <ShiftBar period={period} late={period.late_minutes > 0} className="h-1.5" />
            </span>
          );
        })}
        {notes.length > 0 && <span className="text-xs font-medium text-warning">{notes.join(", ")}</span>}
      </span>
    </Button>
  );
}

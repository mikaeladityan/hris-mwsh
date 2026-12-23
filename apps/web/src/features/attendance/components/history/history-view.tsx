import { useState } from "react";
import { AlertTriangle, ChevronLeft, ChevronRight } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import type { AttendanceMyHistoryDayDTO, ResponseAttendanceMyHistoryDTO } from "@/lib/contract-types";
import { dayHeading, dayLines, employeeAnomalyNames, monthLabel, monthSummary, shiftMonth } from "@/features/attendance/history.logic";
import { HistoryDaySheet } from "./history-day-sheet";

type HistoryViewProps = {
  month: string;
  /** The latest month that the arrows reach: the current month. */
  maxMonth: string;
  data: ResponseAttendanceMyHistoryDTO | undefined;
  isLoading: boolean;
  isError: boolean;
  onRetry: () => void;
  onMonthChange: (month: string) => void;
};

/** `/me/attendance/history` (ui.md → Month history): a Fiori list report in phone form. A month select and a simple list. */
export function HistoryView({ month, maxMonth, data, isLoading, isError, onRetry, onMonthChange }: HistoryViewProps) {
  const [selected, setSelected] = useState<AttendanceMyHistoryDayDTO | null>(null);
  const summary = data ? monthSummary(data.days) : null;

  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center justify-between gap-2">
        <Button type="button" variant="outline" size="icon" aria-label="Bulan sebelumnya" onClick={() => onMonthChange(shiftMonth(month, -1))}>
          <ChevronLeft className="size-4" aria-hidden="true" />
        </Button>
        <h2 className="text-sm font-semibold" data-testid="month-label">
          {monthLabel(month)}
        </h2>
        <Button
          type="button"
          variant="outline"
          size="icon"
          aria-label="Bulan berikutnya"
          disabled={month >= maxMonth}
          onClick={() => onMonthChange(shiftMonth(month, 1))}
        >
          <ChevronRight className="size-4" aria-hidden="true" />
        </Button>
      </div>

      {isLoading && (
        <div data-testid="history-skeleton" className="flex flex-col gap-2">
          {[0, 1, 2, 3].map((index) => (
            <Skeleton key={index} className="h-14 w-full" />
          ))}
        </div>
      )}

      {!isLoading && (isError || !data) && (
        <div className="flex flex-col items-center gap-3 py-10 text-center">
          <AlertTriangle className="size-6 text-destructive" aria-hidden="true" />
          <p className="text-sm font-semibold">Riwayat absensi gagal dimuat.</p>
          <Button variant="outline" size="sm" onClick={onRetry}>
            Muat Ulang
          </Button>
        </div>
      )}

      {!isLoading && !isError && data && data.days.length === 0 && (
        <p className="py-10 text-center text-sm text-muted-foreground">Belum ada absensi bulan ini.</p>
      )}

      {!isLoading && !isError && data && data.days.length > 0 && (
        <>
          {summary && (
            <p className="text-xs text-muted-foreground" data-testid="month-summary">
              {summary}
            </p>
          )}
          <ul className="flex flex-col gap-2">
            {data.days.map((day) => {
              const notes = [...new Set(day.periods.flatMap(employeeAnomalyNames))];
              return (
                <li key={day.work_date}>
                  <Button
                    type="button"
                    variant="outline"
                    data-testid="history-row"
                    onClick={() => setSelected(day)}
                    className="h-auto w-full flex-col items-start justify-start gap-1 px-3 py-2 text-left text-sm font-normal whitespace-normal"
                  >
                    <span className="font-medium text-foreground">{dayHeading(day.work_date)}</span>
                    {dayLines(day).map((line) => (
                      <span key={line.prefix ?? "single"} data-testid="history-line" className="tabular-nums text-muted-foreground">
                        {line.prefix && <span className="mr-1.5">{line.prefix}</span>}
                        {line.status} | {line.times} {line.zone}
                      </span>
                    ))}
                    {notes.length > 0 && <span className="text-xs text-muted-foreground">{notes.join(", ")}</span>}
                  </Button>
                </li>
              );
            })}
          </ul>
        </>
      )}

      <HistoryDaySheet day={selected} onClose={() => setSelected(null)} />
    </div>
  );
}

import { useState } from "react";
import { AlertTriangle, ChevronLeft, ChevronRight } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import type { AttendanceMyHistoryDayDTO, ResponseAttendanceMyHistoryDTO } from "@/lib/contract-types";
import { monthCounts, monthLabel, monthSummary, shiftMonth } from "@/features/attendance/history.logic";
import { HistoryDaySheet } from "./history-day-sheet";
import { HistoryRow } from "./history-row";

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

function CountCell({ label, value }: { label: string; value: number }) {
  return (
    <div className="flex min-w-0 flex-col-reverse">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="text-xl font-semibold tabular-nums">{value}</dd>
    </div>
  );
}

/** `/me/attendance/history` (ui.md → Month history): a Fiori list report in phone form. A month select and a simple list. */
export function HistoryView({ month, maxMonth, data, isLoading, isError, onRetry, onMonthChange }: HistoryViewProps) {
  const [selected, setSelected] = useState<AttendanceMyHistoryDayDTO | null>(null);
  const summary = data ? monthSummary(data.days) : null;
  const counts = monthCounts(data?.days ?? []);

  return (
    <div className="attendance-surface flex flex-col gap-4">
      <div className="flex items-center justify-between gap-2">
        <Button type="button" variant="outline" size="icon" className="size-[44px] shrink-0 rounded-md" aria-label="Bulan sebelumnya" onClick={() => onMonthChange(shiftMonth(month, -1))}>
          <ChevronLeft className="size-4" aria-hidden="true" />
        </Button>
        <h2 className="min-w-0 text-center text-base font-semibold" data-testid="month-label">
          {monthLabel(month)}
        </h2>
        <Button
          type="button"
          variant="outline"
          size="icon"
          className="size-[44px] shrink-0 rounded-md"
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
            <Skeleton key={index} className="h-16 w-full rounded-md" />
          ))}
        </div>
      )}

      {!isLoading && (isError || !data) && (
        <div className="flex flex-col items-center gap-3 py-10 text-center">
          <AlertTriangle className="size-6 text-destructive" aria-hidden="true" />
          <p className="text-sm font-semibold">Riwayat absensi gagal dimuat.</p>
          <Button variant="outline" className="h-11 rounded-md" onClick={onRetry}>
            Muat Ulang
          </Button>
        </div>
      )}

      {!isLoading && !isError && data && data.days.length === 0 && (
        <p className="py-10 text-center text-sm text-muted-foreground">Belum ada absensi bulan ini.</p>
      )}

      {!isLoading && !isError && data && data.days.length > 0 && (
        <>
          <div className="flex flex-col gap-2">
            <dl className="grid grid-cols-[repeat(auto-fit,minmax(4.5rem,1fr))] gap-4 rounded-md bg-card p-4 shadow-card" data-testid="month-counts">
              <CountCell label="Lengkap" value={counts.complete} />
              <CountCell label="Terlambat" value={counts.late} />
              <CountCell label="Lupa Pulang" value={counts.missingClockOut} />
            </dl>
            {summary && (
              <p className="px-1 text-xs text-muted-foreground" data-testid="month-summary">
                {summary}
              </p>
            )}
          </div>
          <ul className="flex flex-col divide-y divide-border overflow-hidden rounded-md bg-card shadow-card">
            {data.days.map((day) => (
              <li key={day.work_date}>
                <HistoryRow day={day} onOpen={() => setSelected(day)} />
              </li>
            ))}
          </ul>
        </>
      )}

      <HistoryDaySheet day={selected} onClose={() => setSelected(null)} />
    </div>
  );
}

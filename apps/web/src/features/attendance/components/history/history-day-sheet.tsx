import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import type { AttendanceMyHistoryDayDTO } from "@/lib/contract-types";
import { useLastValue } from "@/hooks/use-last-value";
import { dayHeading, employeeAnomalyNames, statusText } from "@/features/attendance/history.logic";
import { formatClockWithZone } from "@/features/attendance/today.logic";
import { PunchEvidence } from "./punch-evidence";

type HistoryDaySheetProps = {
  /** The open day; null closes the sheet. */
  day: AttendanceMyHistoryDayDTO | null;
  onClose: () => void;
};

/**
 * The bottom Sheet "Rincian Hari" (ui.md → Day detail): one block for each period. The note shows as plain text (AC69). The
 * times show in the zone that the API names for the day, with its label (never the zone of the browser).
 */
export function HistoryDaySheet({ day: selected, onClose }: HistoryDaySheetProps) {
  const day = useLastValue(selected);
  const zone = day?.time_zone;
  return (
    <Sheet open={selected !== null} onOpenChange={(open) => !open && onClose()}>
      <SheetContent side="bottom" className="attendance-surface mx-auto max-h-dvh max-w-md gap-0 overflow-auto rounded-t-md pb-[env(safe-area-inset-bottom)]" aria-describedby={undefined}>
        <SheetHeader>
          <SheetTitle>Rincian Hari</SheetTitle>
          <SheetDescription>{day ? dayHeading(day.work_date) : ""}</SheetDescription>
        </SheetHeader>
        <div className="flex flex-col gap-4 p-4">
          {day?.periods.map((period) => {
            const names = employeeAnomalyNames(period);
            return (
              <section key={period.occurrence_no} data-testid="day-period" className="flex flex-col gap-3 rounded-md bg-card p-4 shadow-card">
                <div className="flex items-center justify-between gap-2">
                  <h3 className="text-sm font-semibold">Periode {period.occurrence_no}</h3>
                  <Badge variant="secondary">{statusText(period)}</Badge>
                </div>
                <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-sm tabular-nums">
                  <dt className="text-muted-foreground">Masuk asli</dt>
                  <dd>{formatClockWithZone(period.original_in_at, zone)}</dd>
                  <dt className="text-muted-foreground">Masuk efektif</dt>
                  <dd>{formatClockWithZone(period.effective_in_at, zone)}</dd>
                  <dt className="text-muted-foreground">Pulang asli</dt>
                  <dd>{formatClockWithZone(period.original_out_at, zone)}</dd>
                  <dt className="text-muted-foreground">Pulang efektif</dt>
                  <dd>{formatClockWithZone(period.effective_out_at, zone)}</dd>
                  <dt className="text-muted-foreground">Istirahat</dt>
                  <dd>{period.break_minutes} menit</dd>
                </dl>
                {names.length > 0 && <p className="text-sm text-muted-foreground">{names.join(", ")}</p>}
                {period.note && (
                  <p className="text-sm text-foreground" data-testid="day-note">
                    Catatan: {period.note}
                  </p>
                )}
                <div className="flex flex-wrap gap-2">
                  {period.clock_in_punch_id && <PunchEvidence punchId={period.clock_in_punch_id} label="Lihat Foto Masuk" />}
                  {period.clock_out_punch_id && <PunchEvidence punchId={period.clock_out_punch_id} label="Lihat Foto Pulang" />}
                </div>
              </section>
            );
          })}
          {/* Permohonan owns the request. The link stays off until it ships (plan N9). */}
          <Button type="button" variant="outline" className="h-11 rounded-md" disabled aria-disabled="true">
            Ajukan Koreksi (Segera hadir)
          </Button>
        </div>
      </SheetContent>
    </Sheet>
  );
}

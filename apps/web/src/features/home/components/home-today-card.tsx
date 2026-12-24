import { Link } from "@tanstack/react-router";
import { AlertTriangle, Fingerprint, LogOut, MapPin } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { ShiftBar } from "@/features/attendance/components/shift-bar";
import { shiftBar } from "@/features/attendance/shift-bar.logic";
import { actionBarState, formatClock, formatDateHeading, headerLines, scheduleSummary } from "@/features/attendance/today.logic";
import { useAttendanceToday } from "@/features/attendance/use.attendance";
import type { AttendancePeriodDTO, ResponseAttendanceTodayDTO } from "@/lib/contract-types";
import { homePeriod, punchLinkLabel } from "../home.logic";

/** The shift bar with the planned start and end under the two ends of the plan. */
function PeriodBar({ period, timeZone, split }: { period: AttendancePeriodDTO; timeZone: string | null | undefined; split: boolean }) {
  const bar = shiftBar(period);
  if (!bar) return null;
  return (
    <div className="flex flex-col gap-2">
      {split && <span className="text-xs text-muted-foreground">Periode {period.occurrence_no}</span>}
      <ShiftBar period={period} late={period.late_minutes > 0} />
      <div
        data-testid="home-bar-times"
        className="flex justify-between gap-2 text-xs tabular-nums text-muted-foreground"
        style={{ paddingLeft: `${bar.planned.left}%`, paddingRight: `${100 - bar.planned.left - bar.planned.width}%` }}
      >
        <span>{formatClock(period.planned_start_at, timeZone)}</span>
        <span>{formatClock(period.planned_end_at, timeZone)}</span>
      </div>
    </div>
  );
}

function TodayContent({ today }: { today: ResponseAttendanceTodayDTO }) {
  const zone = today.time_zone;
  const { mode, place } = headerLines(today);
  const summary = scheduleSummary(today, zone);
  const period = homePeriod(today);
  const label = punchLinkLabel(today);
  const { reason } = actionBarState(today, zone);
  const Icon = today.next_action.kind === "CLOCK_OUT" ? LogOut : Fingerprint;
  return (
    <>
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 flex-col gap-1">
          <p className="text-sm text-muted-foreground">{formatDateHeading(today.work_date)}</p>
          {summary && (
            <p data-testid="home-hours" className="text-2xl font-semibold tracking-tight tabular-nums">
              <span className="sr-only">Jadwal </span>
              {summary.range}
            </p>
          )}
          {summary && summary.periods > 1 && <p className="text-sm text-muted-foreground">{summary.periods} periode</p>}
        </div>
        {mode && (
          <Badge variant="outline" className="shrink-0">
            {mode}
          </Badge>
        )}
      </div>
      {period && <PeriodBar period={period} timeZone={zone} split={today.periods.length > 1} />}
      {place && (
        <p className="flex items-start gap-1.5 text-sm text-muted-foreground">
          <MapPin className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
          <span className="min-w-0 break-words">{place}</span>
        </p>
      )}
      {label !== null && (
        // The link only opens Absensi. One screen owns the attempt and its key (BR64, attendance BR4).
        <Button asChild className="h-auto min-h-12 w-full rounded-md text-base">
          <Link to="/me/attendance">
            <Icon className="size-5" aria-hidden="true" />
            {label}
          </Link>
        </Button>
      )}
      {label === null && reason !== null && <p className="text-sm text-muted-foreground">{reason}</p>}
    </>
  );
}

/** The card "Jadwal Hari Ini" of Beranda (schedule ui.md → Beranda). It loads and fails alone (AC159). */
export function HomeTodayCard() {
  const { data: today, isLoading, isError, refetch } = useAttendanceToday();
  return (
    <section aria-label="Jadwal Hari Ini" className="flex flex-col gap-4 rounded-md bg-card p-4 shadow-card">
      {isError ? (
        <div className="flex flex-col items-center gap-3 py-4 text-center">
          <AlertTriangle className="size-6 text-destructive" aria-hidden="true" />
          <p className="text-sm font-semibold">Absensi gagal dimuat.</p>
          <Button type="button" variant="outline" className="min-h-11" onClick={() => void refetch()}>
            Muat Ulang
          </Button>
        </div>
      ) : isLoading || !today ? (
        <div data-testid="home-today-skeleton" className="flex flex-col gap-4">
          <Skeleton className="h-12 w-3/4 rounded-md" />
          <Skeleton className="h-6 w-full rounded-md" />
          <Skeleton className="h-12 w-full rounded-md" />
        </div>
      ) : (
        <TodayContent today={today} />
      )}
    </section>
  );
}

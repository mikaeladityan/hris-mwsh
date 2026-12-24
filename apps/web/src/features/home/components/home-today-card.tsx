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

interface PeriodBarProps {
  period: AttendancePeriodDTO;
  timeZone: string | null | undefined;
  /** A split day names the period. */
  split: boolean;
}

/** Room for two times. A short plan or large text moves the row to the left, so no time leaves the card. */
const TIMES_WIDTH = "6.5rem";

/** The shift bar with the planned start and end under the two ends of the plan. */
function PeriodBar({ period, timeZone, split }: PeriodBarProps) {
  const bar = shiftBar(period);
  if (!bar) return null;
  return (
    <div className="flex flex-col gap-2">
      {split && <span className="text-xs text-muted-foreground">Periode {period.occurrence_no}</span>}
      <ShiftBar period={period} late={period.late_minutes > 0} />
      <div
        data-testid="home-bar-times"
        className="flex justify-between gap-2 text-xs tabular-nums text-muted-foreground"
        style={{ marginLeft: `min(${bar.planned.left}%, calc(100% - ${TIMES_WIDTH}))`, width: `${bar.planned.width}%`, minWidth: TIMES_WIDTH }}
      >
        <span>{formatClock(period.planned_start_at, timeZone)}</span>
        <span>{formatClock(period.planned_end_at, timeZone)}</span>
      </div>
    </div>
  );
}

interface TodayContentProps {
  today: ResponseAttendanceTodayDTO;
}

function TodayContent({ today }: TodayContentProps) {
  const zone = today.time_zone;
  const { mode, place } = headerLines(today);
  const summary = scheduleSummary(today, zone);
  const period = homePeriod(today);
  const label = punchLinkLabel(today);
  const { reason } = actionBarState(today, zone);
  const Icon = today.next_action.kind === "CLOCK_OUT" ? LogOut : Fingerprint;
  return (
    <>
      <div className="flex flex-col gap-1">
        <div className="flex items-center justify-between gap-2">
          <p className="min-w-0 text-sm text-muted-foreground">{formatDateHeading(today.work_date)}</p>
          {mode && (
            <Badge variant="outline" className="shrink-0">
              {mode}
            </Badge>
          )}
        </div>
        {summary && (
          <p data-testid="home-hours" className="text-2xl font-semibold tracking-tight tabular-nums">
            <span className="sr-only">Jadwal </span>
            {summary.range}
          </p>
        )}
        {summary && summary.periods > 1 && <p className="text-sm text-muted-foreground">{summary.periods} periode</p>}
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

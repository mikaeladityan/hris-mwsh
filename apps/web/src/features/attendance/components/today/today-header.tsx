import { CircleCheck, Info, MapPin } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import type { AttendancePeriodStateDTO, ResponseAttendanceTodayDTO } from "@/lib/contract-types";
import { cn } from "@/lib/utils";
import { formatDateHeading, headerLines, periodLine, scheduleSummary } from "@/features/attendance/today.logic";
import { ShiftBar } from "../shift-bar";

type TodayHeaderProps = { today: ResponseAttendanceTodayDTO };

const STATE_TONE: Record<AttendancePeriodStateDTO, string> = {
  DONE: "bg-muted text-muted-foreground",
  IN_PROGRESS: "bg-primary text-primary-foreground",
  NEXT: "bg-primary/10 text-primary",
  NOT_OPEN: "bg-muted text-muted-foreground",
  MISSING_CLOCK_OUT: "bg-destructive/10 text-destructive",
  ABSENT: "bg-destructive/10 text-destructive",
};

/** Broken circles, as a fingerprint. Each arc: radius, visible part in percent, rotation. */
const ARCS = [
  [40, 62, 150],
  [76, 78, 105],
  [112, 54, 190],
  [148, 84, 130],
  [184, 66, 165],
] as const;

function FingerprintArcs() {
  return (
    <svg viewBox="0 0 400 400" fill="none" aria-hidden="true" className="pointer-events-none absolute -top-12 -right-20 size-64 text-ring opacity-20">
      {ARCS.map(([radius, visible, rotation]) => (
        <circle
          key={radius}
          cx="200"
          cy="200"
          r={radius}
          pathLength="100"
          stroke="currentColor"
          strokeWidth="13"
          strokeLinecap="round"
          strokeDasharray={`${visible} 100`}
          transform={`rotate(${rotation} 200 200)`}
        />
      ))}
    </svg>
  );
}

/** The hero panel and the section "Jadwal Hari Ini" (ui.md → Status header, Split shifts; DESIGN.md → Hero panel). Display only. */
export function TodayHeader({ today }: TodayHeaderProps) {
  const zone = today.time_zone;
  const { mode, place, zone: zoneText, zoneOk } = headerLines(today);
  const summary = scheduleSummary(today, zone);
  const ZoneIcon = zoneOk ? CircleCheck : Info;
  return (
    <section aria-label="Status hari ini" className="flex flex-col gap-5">
      <div className="relative overflow-hidden rounded-md bg-hero p-5 text-hero-foreground">
        <FingerprintArcs />
        <div className="relative flex flex-col gap-2">
          <div className="flex min-h-6 items-center justify-between gap-2">
            <h2 className="text-sm text-hero-muted">{formatDateHeading(today.work_date)}</h2>
            {mode && (
              <Badge variant="outline" data-testid="work-mode" className="border-hero-muted/40 bg-hero text-hero-foreground">
                {mode}
              </Badge>
            )}
          </div>
          {summary && (
            <p className="text-3xl font-semibold tracking-tight tabular-nums" data-testid="schedule-summary">
              <span className="sr-only">Jadwal </span>
              {summary.range}
              {summary.periods > 1 && <span className="block text-sm font-normal tracking-normal text-hero-muted">{summary.periods} periode</span>}
            </p>
          )}
          {place && (
            <p className="flex items-start gap-1.5 text-sm text-hero-muted" data-testid="work-place">
              <MapPin className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
              <span className="min-w-0 break-words">{place}</span>
            </p>
          )}
          {zoneText && (
            <p className={cn("flex items-center gap-1.5 text-sm font-medium", zoneOk ? "text-hero-success" : "text-hero-muted")} data-testid="zone-state">
              <ZoneIcon className="size-4 shrink-0" aria-hidden="true" />
              {zoneText}
            </p>
          )}
        </div>
      </div>

      {today.periods.length > 0 && (
        <div className="flex flex-col gap-2.5">
          <h3 className="text-base font-semibold">Jadwal Hari Ini</h3>
          <ul className="flex flex-col divide-y divide-border rounded-md bg-card shadow-card" data-testid="period-list">
            {today.periods.map((period) => {
              const line = periodLine(period, zone);
              return (
                <li key={period.occurrence_no} data-testid="period-line" data-state={period.state} className="flex flex-col gap-3 p-4">
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex min-w-0 flex-col">
                      <span className="text-sm font-semibold">{line.label}</span>
                      <span className="text-sm tabular-nums text-muted-foreground">{line.times}</span>
                    </div>
                    <Badge className={cn("px-2.5 py-1", STATE_TONE[period.state])}>{line.state}</Badge>
                  </div>
                  <ShiftBar period={period} late={period.late_minutes > 0} />
                </li>
              );
            })}
          </ul>
        </div>
      )}
    </section>
  );
}

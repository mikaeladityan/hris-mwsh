import { Badge } from "@/components/ui/badge";
import type { ResponseAttendanceTodayDTO } from "@/lib/contract-types";
import { formatDateHeading, headerLines, periodLine, scheduleSummary } from "@/features/attendance/today.logic";

type TodayHeaderProps = { today: ResponseAttendanceTodayDTO };

/** The status header and the section "Jadwal Hari Ini" (ui.md → Status header, Split shifts). Display only. */
export function TodayHeader({ today }: TodayHeaderProps) {
  const zone = today.time_zone;
  const { mode, place, zone: zoneText } = headerLines(today);
  const summary = scheduleSummary(today, zone);
  return (
    <section aria-label="Status hari ini" className="flex flex-col gap-3">
      <div className="flex flex-col gap-1.5 rounded-md border border-border bg-background px-3 py-3">
        <h2 className="text-sm font-semibold text-foreground">{formatDateHeading(today.work_date)}</h2>
        {(mode || place) && (
          <p className="flex flex-wrap items-center gap-2 text-sm text-foreground" data-testid="work-place">
            {mode && <Badge variant="outline">{mode}</Badge>}
            {place && <span className="text-muted-foreground">{place}</span>}
          </p>
        )}
        {zoneText && (
          <p className="text-sm text-muted-foreground" data-testid="zone-state">
            {zoneText}
          </p>
        )}
        {summary && <p className="text-sm text-foreground">{summary}</p>}
      </div>

      {today.periods.length > 0 && (
        <div className="flex flex-col gap-1.5">
          <h3 className="text-xs font-semibold uppercase text-muted-foreground">Jadwal Hari Ini</h3>
          <ul className="flex flex-col gap-1.5" data-testid="period-list">
            {today.periods.map((period) => {
              const line = periodLine(period, zone);
              return (
                <li
                  key={period.occurrence_no}
                  data-testid="period-line"
                  data-state={period.state}
                  className="flex items-center justify-between gap-2 rounded-md border border-border px-3 py-2 text-sm"
                >
                  <span className="text-foreground">
                    {line.label} <span className="tabular-nums text-muted-foreground">{line.times}</span>
                  </span>
                  <Badge variant={period.state === "NEXT" || period.state === "IN_PROGRESS" ? "default" : "secondary"}>{line.state}</Badge>
                </li>
              );
            })}
          </ul>
        </div>
      )}
    </section>
  );
}

import { AlertTriangle, CalendarX } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { FingerprintArcs } from "@/features/attendance/components/fingerprint-arcs";
import type { ResponseMeScheduleDayDTO, SchedulePlannedWorkDTO } from "@/lib/contract-types";
import { cn } from "@/lib/utils";
import { breakLabel, calendarBadges, dayHeading, daySummary, periodHours, stripLabel } from "../my-schedule.format";
import { PLAN_STATUS_LABELS } from "../schedule.labels";
import { useMySchedule } from "../use.schedule";

/** The strip of the mockup holds one week. The other days follow in the list. */
const STRIP_DAYS = 7;
const cardId = (workDate: string): string => `jadwal-${workDate}`;

/** Moves the view and the focus to the card of one day. */
function showDay(workDate: string) {
    const card = document.getElementById(cardId(workDate));
    if (!card) return;
    const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    card.focus({ preventScroll: true });
    card.scrollIntoView({ block: "center", behavior: still ? "auto" : "smooth" });
}

function DateStrip({ days }: { days: ResponseMeScheduleDayDTO[] }) {
    return (
        // Seven equal columns. Large text makes them wider than the page, and then only the strip scrolls.
        <div role="group" aria-label="Pilih tanggal" className="-m-1 grid grid-cols-[repeat(7,minmax(max-content,1fr))] overflow-x-auto p-1">
            {days.slice(0, STRIP_DAYS).map(({ planned }, index) => {
                const isToday = index === 0;
                const works = planned.status === "PLANNED";
                const { weekday, day } = stripLabel(planned.work_date);
                return (
                    <Button
                        key={planned.work_date}
                        type="button"
                        variant={isToday ? "default" : "ghost"}
                        aria-label={`${dayHeading(planned.work_date, isToday)}, ${PLAN_STATUS_LABELS[planned.status]}`}
                        aria-current={isToday ? "date" : undefined}
                        onClick={() => showDay(planned.work_date)}
                        className="h-auto min-w-11 flex-col gap-1 rounded-md px-0.5 py-2.5"
                    >
                        <span className={cn("text-xs font-normal", !isToday && "text-muted-foreground")}>{weekday}</span>
                        <span className={cn("text-base leading-none tabular-nums", !isToday && !works && "font-normal text-muted-foreground")}>{day}</span>
                        <span className={cn("size-1.5 rounded-full", works && (isToday ? "bg-primary-foreground" : "bg-primary"))} />
                    </Button>
                );
            })}
        </div>
    );
}

interface DayCardProps {
    day: ResponseMeScheduleDayDTO;
    isToday: boolean;
}

/** Break and area of one period: `Istirahat 60 menit, Area Contoh`. */
const periodNote = (period: SchedulePlannedWorkDTO): string =>
    [breakLabel(period), period.wfa_area?.name].filter(Boolean).join(", ");

// The card shows the planned work only. The API sends no roster that is DRAFT or SUBMITTED (BR22), and the card never
// reads `roster_status`, so a draft never reaches the screen.
function DayCard({ day, isToday }: DayCardProps) {
    const { planned } = day;
    const { periods, range, zone } = daySummary(day);
    const works = periods.length > 0;
    const split = periods.length > 1;
    const modes = [...new Set(periods.map((period) => period.work_mode).filter((mode) => mode != null))];
    const muted = isToday ? "text-hero-muted" : "text-muted-foreground";
    const status = PLAN_STATUS_LABELS[planned.status];
    return (
        <li
            id={cardId(planned.work_date)}
            tabIndex={-1}
            data-testid="schedule-day-card"
            data-status={planned.status}
            className={cn(
                "relative rounded-md outline-none focus-visible:ring-2 focus-visible:ring-ring",
                isToday ? "overflow-hidden bg-hero p-5 text-hero-foreground" : works ? "bg-card p-4 shadow-card" : "bg-muted p-4",
            )}
        >
            {isToday && <FingerprintArcs />}
            <div className="relative flex flex-col gap-1">
                <div className="flex min-h-6 flex-wrap items-center justify-between gap-2">
                    <h2 className={cn("text-sm", isToday ? "text-hero-muted" : "font-medium")}>{dayHeading(planned.work_date, isToday)}</h2>
                    {works && <span className="sr-only">{status}</span>}
                    {modes.length > 0 && (
                        <span className="flex gap-1" data-testid="work-place">
                            {modes.map((mode) => (
                                <Badge key={mode} variant="outline" className={cn("bg-card", isToday && "border-hero-muted/40 bg-hero text-hero-foreground")}>
                                    {mode}
                                </Badge>
                            ))}
                        </span>
                    )}
                    {!works && !isToday && <Badge variant="secondary">{status}</Badge>}
                </div>
                {!works && isToday && <p className="text-xl font-semibold">{status}</p>}
                {range !== null && (
                    <p
                        data-testid="work-hours"
                        className={cn("font-semibold tabular-nums", isToday ? "text-3xl tracking-tight" : "text-lg leading-snug")}
                    >
                        {range}
                        {zone !== null && <span className={cn("text-sm font-normal tracking-normal", muted)}> {zone}</span>}
                    </p>
                )}
                {!split && works && periodNote(periods[0]!) !== "" && <p className={cn("text-sm break-words", muted)}>{periodNote(periods[0]!)}</p>}
                {split && (
                    <>
                        <p className={cn("text-sm", muted)}>{periods.length} periode</p>
                        <ul className={cn("mt-2 flex flex-col gap-2 border-t pt-3 text-sm", isToday ? "border-hero-muted/40" : "border-border")}>
                            {periods.map((period, index) => (
                                <li key={period.occurrence_no ?? index} data-testid="schedule-period" className="flex flex-col">
                                    <span className="flex flex-wrap justify-between gap-x-3">
                                        <span className={muted}>Periode {index + 1}</span>
                                        <span className="font-medium tabular-nums">{periodHours(period)}</span>
                                    </span>
                                    {periodNote(period) !== "" && <span className={cn("break-words", muted)}>{periodNote(period)}</span>}
                                </li>
                            ))}
                        </ul>
                    </>
                )}
                {calendarBadges(day).map((label) => (
                    <p key={label} className={cn("text-sm break-words", muted)}>
                        {label}
                    </p>
                ))}
            </div>
        </li>
    );
}

/**
 * `/me/schedule` of the employee shell (schedule ui.md → Jadwal Saya, BR22, AC39, AC40, AC165): the own 14 days from today, read-only,
 * no paging. The look follows `docs/modules/attendance/DESIGN.md`. An account without an employee gets an empty list and a message.
 */
export function MySchedulePage() {
    usePageTitle("Jadwal Saya");
    const { data, isLoading, isError, refetch } = useMySchedule();

    if (isLoading) {
        return (
            <div data-testid="my-schedule-skeleton" className="attendance-surface flex flex-col gap-3">
                <Skeleton className="h-18 w-full" />
                {[0, 1, 2].map((index) => (
                    <Skeleton key={index} className="h-24 w-full" />
                ))}
            </div>
        );
    }

    if (isError || !data) {
        return (
            <div className="flex flex-col items-center gap-3 py-10 text-center">
                <AlertTriangle className="size-6 text-destructive" aria-hidden="true" />
                <p className="text-sm font-semibold">Jadwal gagal dimuat.</p>
                <Button variant="outline" size="sm" onClick={() => void refetch()}>
                    Coba lagi
                </Button>
            </div>
        );
    }

    if (data.days.length === 0) {
        return (
            <div className="flex flex-col items-center gap-2 py-10 text-center">
                <CalendarX className="size-6 text-muted-foreground" aria-hidden="true" />
                <p className="text-sm text-muted-foreground">Akun ini belum terhubung dengan data karyawan.</p>
            </div>
        );
    }

    return (
        <div className="attendance-surface flex flex-col gap-4">
            <DateStrip days={data.days} />
            <ul className="flex flex-col gap-3">
                {data.days.map((day, index) => (
                    <DayCard key={day.planned.work_date} day={day} isToday={index === 0} />
                ))}
            </ul>
        </div>
    );
}

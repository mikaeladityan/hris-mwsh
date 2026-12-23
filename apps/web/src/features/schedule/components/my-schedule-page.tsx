import { AlertTriangle, CalendarX } from "lucide-react";
import { EmployeeCardSlot } from "@/components/employee-shell/card-slot";
import { InstallCard } from "@/components/employee-shell/install-card";
import { usePageTitle } from "@/components/providers/page-title";
import { RequiredCard } from "@/features/me/announcement/components/required-card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import type { ResponseMeScheduleDayDTO } from "@/lib/contract-types";
import { cn } from "@/lib/utils";
import { breakLabel, calendarBadges, dayHeading, workTimeLabel } from "../my-schedule.format";
import { PLAN_STATUS_LABELS } from "../schedule.labels";
import { useMySchedule } from "../use.schedule";

interface DayCardProps {
    day: ResponseMeScheduleDayDTO;
    isToday: boolean;
}

// The card shows the planned work only. The API sends no roster that is DRAFT or SUBMITTED (BR22), and the card never
// reads `roster_status`, so a draft never reaches the screen.
function DayCard({ day, isToday }: DayCardProps) {
    const { planned } = day;
    const isPlanned = planned.status === "PLANNED";
    const time = workTimeLabel(day);
    const rest = breakLabel(day);
    const badges = calendarBadges(day);
    return (
        <li
            data-testid="schedule-day-card"
            data-status={planned.status}
            className="flex flex-col gap-1.5 rounded-md border border-border bg-background px-3 py-3"
        >
            <div className="flex items-start justify-between gap-2">
                <span className={cn("text-sm", isToday ? "font-semibold text-foreground" : "font-medium text-foreground")}>
                    {dayHeading(planned.work_date, isToday)}
                </span>
                <Badge variant={isPlanned ? "default" : "secondary"}>{PLAN_STATUS_LABELS[planned.status]}</Badge>
            </div>
            {isPlanned && time !== null && (
                <p className="text-sm text-foreground">
                    {time}
                    {rest !== null && <span className="text-muted-foreground"> | {rest}</span>}
                </p>
            )}
            {isPlanned && planned.work_mode && (
                <p className="flex flex-wrap items-center gap-2 text-sm text-foreground" data-testid="work-place">
                    <Badge variant="outline">{planned.work_mode}</Badge>
                    {planned.wfa_area && <span className="text-muted-foreground">{planned.wfa_area.name}</span>}
                </p>
            )}
            {badges.length > 0 && (
                <div className="flex flex-wrap gap-1">
                    {badges.map((badge) => (
                        <Badge key={badge} variant="outline">
                            {badge}
                        </Badge>
                    ))}
                </div>
            )}
        </li>
    );
}

/**
 * `/me/schedule` of the employee shell (schedule ui.md → Jadwal Saya, BR22, AC39, AC40): the own 14 days from today, read-only,
 * no paging. A card slot sits above the day cards. An account without an employee gets an empty list and a message.
 */
export function MySchedulePage() {
    usePageTitle("Jadwal Saya");
    const { data, isLoading, isError, refetch } = useMySchedule();

    if (isLoading) {
        return (
            <div data-testid="my-schedule-skeleton" className="flex flex-col gap-3">
                {[0, 1, 2, 3].map((index) => (
                    <Skeleton key={index} className="h-20 w-full" />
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
        <div className="flex flex-col gap-3">
            <InstallCard />
            <EmployeeCardSlot>
                <RequiredCard />
            </EmployeeCardSlot>
            <ul className="flex flex-col gap-3">
                {data.days.map((day, index) => (
                    <DayCard key={day.planned.work_date} day={day} isToday={index === 0} />
                ))}
            </ul>
        </div>
    );
}

import { useRef, useState, type TouchEvent } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { ScheduleBoardEmployeeDTO, ScheduleShiftDTO } from "@/lib/contract-types";
import { cn } from "@/lib/utils";
import { cellKey, cellLabels, countsByDay, type Cell, type Cells } from "../roster-board.cells";
import { RosterDaySheet } from "./roster-day-sheet";

const WEEKDAYS = ["Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"] as const;
const SWIPE_MIN_PX = 48;

const label = (date: string) => {
    const day = new Date(`${date}T00:00:00Z`);
    return { weekday: WEEKDAYS[day.getUTCDay()] ?? "", dayMonth: `${String(day.getUTCDate()).padStart(2, "0")}/${String(day.getUTCMonth() + 1).padStart(2, "0")}` };
};

interface Props {
    employees: readonly Pick<ScheduleBoardEmployeeDTO, "id" | "name" | "employee_number" | "pattern_type">[];
    dates: readonly string[];
    cells: Cells;
    shifts: readonly ScheduleShiftDTO[];
    areas: readonly { id: string; name: string }[];
    readOnly: boolean;
    /** The approved time off of each cell as display lines (`timeOffLinesByCell`), in the order the grid shows them. */
    timeOff?: ReadonlyMap<string, readonly string[]>;
    onSetCell: (key: string, periods: Cell) => void;
}

/**
 * The phone view (UX-Q12): one day at a time. A day strip, previous and next buttons, and a swipe change the day; a row opens a bottom
 * `Sheet` with the values; the footer counts the day. The grid is for a wide viewport.
 */
export function RosterDayView({ employees, dates, cells, shifts, areas, readOnly, timeOff, onSetCell }: Props) {
    const [index, setIndex] = useState(0);
    const [editing, setEditing] = useState<string | null>(null);
    const touchX = useRef<number | null>(null);
    const date = dates[Math.min(index, dates.length - 1)] ?? "";
    const areaName = (id: string | null) => areas.find((area) => area.id === id)?.name ?? null;
    const counts = countsByDay(cells, employees.map((employee) => employee.id), [date]).get(date);
    const go = (next: number) => setIndex(Math.max(0, Math.min(dates.length - 1, next)));
    const editedEmployee = employees.find((employee) => employee.id === editing);
    const editedKey = editing ? cellKey(editing, date) : "";
    const choose = (periods: Cell) => {
        onSetCell(editedKey, periods);
        setEditing(null);
    };
    const onTouchEnd = (event: TouchEvent) => {
        const start = touchX.current;
        touchX.current = null;
        const end = event.changedTouches[0]?.clientX;
        if (start === null || end === undefined || Math.abs(end - start) < SWIPE_MIN_PX) return;
        go(end < start ? index + 1 : index - 1);
    };

    return (
        <div
            data-testid="roster-day-view"
            className="space-y-3"
            onTouchStart={(event) => {
                touchX.current = event.touches[0]?.clientX ?? null;
            }}
            onTouchEnd={onTouchEnd}
        >
            <div className="flex items-center gap-2">
                <Button type="button" variant="outline" size="icon" aria-label="Hari sebelumnya" disabled={index === 0} onClick={() => go(index - 1)}>
                    <ChevronLeft aria-hidden className="size-4" />
                </Button>
                <div className="flex flex-1 gap-1 overflow-x-auto" role="tablist" aria-label="Hari">
                    {dates.map((value, position) => {
                        const text = label(value);
                        return (
                            <Button
                                key={value}
                                type="button"
                                variant="outline"
                                role="tab"
                                aria-selected={position === index}
                                aria-label={`${text.weekday} ${text.dayMonth}`}
                                onClick={() => go(position)}
                                className={cn("flex min-w-12 flex-col items-center rounded-md border border-border px-2 py-1 text-xs", position === index && "border-primary bg-primary text-primary-foreground")}
                            >
                                <span>{text.weekday}</span>
                                <span className="tabular-nums">{text.dayMonth}</span>
                            </Button>
                        );
                    })}
                </div>
                <Button type="button" variant="outline" size="icon" aria-label="Hari berikutnya" disabled={index >= dates.length - 1} onClick={() => go(index + 1)}>
                    <ChevronRight aria-hidden className="size-4" />
                </Button>
            </div>
            <ul className="divide-y divide-border rounded-md border border-border">
                {employees.map((employee) => {
                    const periods = cells.get(cellKey(employee.id, date)) ?? [];
                    const leave = timeOff?.get(cellKey(employee.id, date)) ?? [];
                    return (
                        <li key={employee.id}>
                            <Button
                                type="button"
                                variant="ghost"
                                data-testid={`day-row-${employee.id}`}
                                disabled={readOnly}
                                onClick={() => setEditing(employee.id)}
                                className="flex w-full items-center justify-between gap-2 px-3 py-3 text-left text-sm"
                            >
                                <span className="font-medium">{employee.name}</span>
                                <span className="flex flex-col items-end text-muted-foreground">
                                    <span>{periods.length === 0 ? "Ikut Pola Kerja" : cellLabels(periods, areaName).join(" · ")}</span>
                                    {leave.length > 0 && <span className="text-xs">{`Cuti: ${leave.join(", ")}`}</span>}
                                </span>
                            </Button>
                        </li>
                    );
                })}
            </ul>
            <p className="text-xs tabular-nums text-muted-foreground" data-testid="day-footer">{`WFO ${counts?.wfo ?? 0} · WFA ${counts?.wfa ?? 0}`}</p>
            <RosterDaySheet
                employee={editedEmployee ?? null}
                dayText={`${label(date).weekday} ${label(date).dayMonth}`}
                periods={cells.get(editedKey) ?? []}
                shifts={shifts}
                areaName={areaName}
                onChoose={choose}
                onClose={() => setEditing(null)}
            />
        </div>
    );
}

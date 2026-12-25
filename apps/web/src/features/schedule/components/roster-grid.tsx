import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { TriangleAlert } from "lucide-react";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import type { ScheduleBoardEmployeeDTO, ScheduleCalendarDayDTO, ScheduleFindingDTO, ScheduleShiftDTO } from "@/lib/contract-types";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import {
    cellKey,
    cellLabels,
    countsByDay,
    countsOfEmployee,
    keysBetween,
    MAX_CELL_PERIODS,
    type Cell,
    type Cells,
    type PaletteValue,
} from "../roster-board.cells";

const WEEKDAYS = ["Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"] as const;
const shortDate = (date: string) => {
    const day = new Date(`${date}T00:00:00Z`);
    return `${WEEKDAYS[day.getUTCDay()]} ${String(day.getUTCDate()).padStart(2, "0")}/${String(day.getUTCMonth() + 1).padStart(2, "0")}`;
};

interface Props {
    employees: readonly Pick<ScheduleBoardEmployeeDTO, "id" | "name" | "employee_number" | "pattern_type">[];
    dates: readonly string[];
    cells: Cells;
    shifts: readonly ScheduleShiftDTO[];
    areas: readonly { id: string; name: string }[];
    calendarDays: readonly ScheduleCalendarDayDTO[];
    findings: readonly ScheduleFindingDTO[];
    /** The approved time off of each cell as display lines (`timeOffLinesByCell`). Never a roster entry. */
    timeOff?: ReadonlyMap<string, readonly string[]>;
    /** Cells that the last save refused because the date has attendance (BR34, AC69). */
    attendanceKeys?: ReadonlySet<string>;
    /** The chip that paints. `null` is select mode. */
    palette: PaletteValue | null;
    readOnly: boolean;
    onPaint: (keys: string[], value: PaletteValue) => void;
    onSetCell: (key: string, periods: Cell) => void;
    onClearPalette: () => void;
}

/**
 * The grid of employees by days (ui.md → Jadwal Mingguan). Paint: a click, or a drag over a run or a block, sets the chip value.
 * Keyboard path: arrow keys move between cells, `Enter` opens the cell menu with the same values, `Esc` clears the chip.
 */
export function RosterGrid({ employees, dates, cells, shifts, areas, calendarDays, findings, timeOff, attendanceKeys, palette, readOnly, onPaint, onSetCell, onClearPalette }: Props) {
    const [drag, setDrag] = useState<{ from: { row: number; col: number }; to: { row: number; col: number } } | null>(null);
    const [menuKey, setMenuKey] = useState<string | null>(null);
    const refs = useRef(new Map<string, HTMLButtonElement>());
    const rowIds = useMemo(() => employees.map((employee) => employee.id), [employees]);
    const holidays = useMemo(() => new Map(calendarDays.filter((day) => day.effect === "OFF").map((day) => [day.work_date, day.day_type_name])), [calendarDays]);
    const marks = useMemo(() => {
        const map = new Map<string, string[]>();
        findings.forEach((finding) => {
            if (!finding.employee_id || !finding.work_date) return;
            const key = cellKey(finding.employee_id, finding.work_date);
            map.set(key, [...(map.get(key) ?? []), finding.message]);
        });
        return map;
    }, [findings]);
    const dayCounts = useMemo(() => countsByDay(cells, rowIds, dates), [cells, rowIds, dates]);
    const dragKeys = useMemo(() => (drag ? new Set(keysBetween(rowIds, dates, drag.from, drag.to)) : new Set<string>()), [drag, rowIds, dates]);
    const areaName = (id: string | null) => areas.find((area) => area.id === id)?.name ?? null;

    useEffect(() => {
        if (!drag) return;
        const finish = () => {
            if (palette) onPaint(keysBetween(rowIds, dates, drag.from, drag.to), palette);
            setDrag(null);
        };
        window.addEventListener("pointerup", finish);
        return () => window.removeEventListener("pointerup", finish);
    }, [drag, palette, onPaint, rowIds, dates]);

    const focusCell = (row: number, col: number) => {
        const employeeId = rowIds[row];
        const date = dates[col];
        if (employeeId !== undefined && date !== undefined) refs.current.get(cellKey(employeeId, date))?.focus();
    };
    const onKeyDown = (event: KeyboardEvent, row: number, col: number, key: string) => {
        const moves: Record<string, [number, number]> = { ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1] };
        const move = moves[event.key];
        if (move) {
            event.preventDefault();
            focusCell(row + move[0], col + move[1]);
        } else if (event.key === "Enter" && !readOnly) {
            event.preventDefault();
            setMenuKey(key);
        } else if (event.key === "Escape") {
            onClearPalette();
        }
    };

    return (
        <div className="overflow-auto rounded-md border border-border" data-testid="roster-grid">
            <Table className="min-w-full">
                <TableHeader>
                    <TableRow>
                        <TableHead className="sticky left-0 bg-muted">Karyawan</TableHead>
                        {dates.map((date) => (
                            <TableHead key={date} className="text-center">
                                <div>{shortDate(date)}</div>
                                {holidays.has(date) && <div className="text-[10px] font-normal text-muted-foreground">{holidays.get(date)}</div>}
                            </TableHead>
                        ))}
                        <TableHead className="text-center">Total</TableHead>
                    </TableRow>
                </TableHeader>
                <TableBody>
                    {employees.map((employee, row) => {
                        const total = countsOfEmployee(cells, employee.id, dates);
                        return (
                            <TableRow key={employee.id} data-testid={`roster-row-${employee.id}`}>
                                <TableCell className="sticky left-0 bg-background font-medium">
                                    {employee.name}
                                    <span className="block text-xs font-normal text-muted-foreground">{employee.employee_number}</span>
                                </TableCell>
                                {dates.map((date, col) => {
                                    const key = cellKey(employee.id, date);
                                    const periods = cells.get(key) ?? [];
                                    const labels = cellLabels(periods, areaName);
                                    const locked = attendanceKeys?.has(key) === true;
                                    const problems = [...(marks.get(key) ?? []), ...(locked ? ["Tanggal ini sudah punya absensi."] : [])];
                                    const empty = periods.length === 0;
                                    const leave = timeOff?.get(key) ?? [];
                                    const button = (
                                        <Button
                                            type="button"
                                            variant="ghost"
                                            data-testid={`cell-${employee.id}-${date}`}
                                            ref={(node) => {
                                                if (node) refs.current.set(key, node);
                                                else refs.current.delete(key);
                                            }}
                                            aria-label={`${employee.name}, ${shortDate(date)}: ${empty ? "Ikut Pola Kerja" : labels.join(", ")}${leave.length ? `. Cuti: ${leave.join(", ")}` : ""}${problems.length ? `. Ada masalah: ${problems.join(" ")}` : ""}`}
                                            className={cn(
                                                "flex min-h-10 w-full min-w-16 items-center justify-center gap-1 rounded-sm border border-transparent px-1 text-xs focus-visible:ring-2 focus-visible:ring-ring",
                                                !empty && "bg-primary/10 font-medium text-foreground",
                                                empty && holidays.has(date) && "bg-muted text-muted-foreground",
                                                dragKeys.has(key) && "border-primary bg-primary/20",
                                                problems.length > 0 && "border-warning",
                                                locked && "border-destructive",
                                            )}
                                            onPointerDown={(event) => {
                                                if (event.button !== 0 || readOnly || !palette) return;
                                                setDrag({ from: { row, col }, to: { row, col } });
                                            }}
                                            onPointerEnter={() => setDrag((current) => (current ? { ...current, to: { row, col } } : current))}
                                            // A click without a pointer (keyboard Space, `detail` 0) paints one cell. A pointer click paints through the drag.
                                            onClick={(event) => {
                                                if (event.detail === 0 && !readOnly && palette) onPaint([key], palette);
                                            }}
                                            onKeyDown={(event) => onKeyDown(event, row, col, key)}
                                        >
                                            {empty ? (holidays.has(date) ? "Libur" : "") : labels.join(" · ")}
                                            {problems.length > 0 && <TriangleAlert aria-hidden className="size-3 text-warning" />}
                                        </Button>
                                    );
                                    return (
                                        <TableCell key={date} className="p-1 text-center">
                                            {leave.length > 0 && (
                                                <ul data-testid={`time-off-${employee.id}-${date}`} aria-label="Cuti" className="mb-1 flex flex-col gap-0.5">
                                                    {leave.map((line) => (
                                                        <li key={line} className="rounded-sm border border-info/25 bg-info/10 px-1 text-[10px] font-medium text-info">
                                                            {line}
                                                        </li>
                                                    ))}
                                                </ul>
                                            )}
                                            {menuKey === key ? (
                                                <CellMenu
                                                    open
                                                    onOpenChange={(open) => setMenuKey(open ? key : null)}
                                                    trigger={button}
                                                    shifts={shifts}
                                                    areas={areas}
                                                    periods={periods}
                                                    employeeType={employee.pattern_type}
                                                    onSet={(next) => onSetCell(key, next)}
                                                />
                                            ) : (
                                                button
                                            )}
                                        </TableCell>
                                    );
                                })}
                                <TableCell className="whitespace-nowrap text-center text-xs tabular-nums">
                                    {`${total.wfo} WFO · ${total.wfa} WFA · Libur ${total.off}`}
                                </TableCell>
                            </TableRow>
                        );
                    })}
                    <TableRow data-testid="roster-footer" className="bg-muted/50">
                        <TableCell className="sticky left-0 bg-muted text-xs font-bold">Rekap per hari</TableCell>
                        {dates.map((date) => (
                            <TableCell key={date} className="text-center text-xs tabular-nums text-muted-foreground">
                                {`WFO ${dayCounts.get(date)?.wfo ?? 0} · WFA ${dayCounts.get(date)?.wfa ?? 0}`}
                            </TableCell>
                        ))}
                        <TableCell />
                    </TableRow>
                </TableBody>
            </Table>
        </div>
    );
}

interface MenuProps {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    trigger: React.ReactNode;
    shifts: readonly ScheduleShiftDTO[];
    areas: readonly { id: string; name: string }[];
    periods: Cell;
    employeeType: ScheduleBoardEmployeeDTO["pattern_type"] | undefined;
    onSet: (periods: Cell) => void;
}

/** The cell menu: the same values as the palette, and the periods of a split day (BR62). A mode skips a SHIFT row (A-U11). */
function CellMenu({ open, onOpenChange, trigger, shifts, areas, periods, employeeType, onSet }: MenuProps) {
    const modes = employeeType !== "SHIFT";
    return (
        <DropdownMenu open={open} onOpenChange={onOpenChange}>
            <DropdownMenuTrigger asChild>{trigger}</DropdownMenuTrigger>
            <DropdownMenuContent align="start">
                <DropdownMenuLabel>Isi sel</DropdownMenuLabel>
                {shifts.map((shift) => (
                    <DropdownMenuItem key={shift.code} onSelect={() => onSet([{ kind: "SHIFT", code: shift.code }])}>
                        {`${shift.code}: ${shift.name}`}
                    </DropdownMenuItem>
                ))}
                {modes && <DropdownMenuItem onSelect={() => onSet([{ kind: "MODE", mode: "WFO", areaId: null }])}>WFO</DropdownMenuItem>}
                {modes && <DropdownMenuItem onSelect={() => onSet([{ kind: "MODE", mode: "WFA", areaId: null }])}>WFA</DropdownMenuItem>}
                {modes &&
                    areas.map((area) => (
                        <DropdownMenuItem key={area.id} onSelect={() => onSet([{ kind: "MODE", mode: "WFA", areaId: area.id }])}>
                            {`WFA · ${area.name}`}
                        </DropdownMenuItem>
                    ))}
                <DropdownMenuItem onSelect={() => onSet([{ kind: "OFF" }])}>Libur</DropdownMenuItem>
                <DropdownMenuItem onSelect={() => onSet([])}>Ikut Pola Kerja</DropdownMenuItem>
                {shifts.length > 0 && periods.length > 0 && periods.length < MAX_CELL_PERIODS && periods.every((period) => period.kind === "SHIFT") && (
                    <>
                        <DropdownMenuSeparator />
                        <DropdownMenuLabel>Tambah Periode</DropdownMenuLabel>
                        {shifts.map((shift) => (
                            <DropdownMenuItem key={`add-${shift.code}`} onSelect={() => onSet([...periods, { kind: "SHIFT", code: shift.code }])}>
                                {`Tambah ${shift.code}`}
                            </DropdownMenuItem>
                        ))}
                    </>
                )}
                {periods.length > 1 && <DropdownMenuItem onSelect={() => onSet(periods.slice(0, -1))}>Hapus Periode</DropdownMenuItem>}
            </DropdownMenuContent>
        </DropdownMenu>
    );
}

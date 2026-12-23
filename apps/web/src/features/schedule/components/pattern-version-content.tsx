import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import type { ScheduleDayDTO, SchedulePatternTypeDTO, ScheduleVersionDTO } from "@/lib/contract-types";
import { timeLabel } from "../my-schedule.format";
import { WEEKDAY_NAMES } from "../pattern-form.values";

const EMPTY = "—";
const head = (label: string) => (
    <TableHead key={label} className="text-[9px] font-black uppercase">
        {label}
    </TableHead>
);
const time = (value: string | null) => (value === null ? EMPTY : timeLabel(value));
const range = (from: string | null, until: string | null) => (from === null || until === null ? EMPTY : `${timeLabel(from)} - ${timeLabel(until)}`);
const breakText = (minutes: number, paid: boolean) => (minutes <= 0 ? EMPTY : `${minutes} menit${paid ? ", berbayar" : ""}`);

function DayRows({ days, type }: { days: readonly ScheduleDayDTO[]; type: SchedulePatternTypeDTO }) {
    const sorted = [...days].sort((a, b) => a.weekday - b.weekday);
    return (
        <Table>
            <TableHeader>
                <TableRow>{(type === "FIXED" ? ["Hari", "Jam Kerja", "Istirahat"] : ["Hari", "Mulai", "Jam Inti", "Kerja Minimum", "Istirahat"]).map(head)}</TableRow>
            </TableHeader>
            <TableBody>
                {sorted.map((day) => (
                    <TableRow key={day.weekday} data-testid={`version-day-${day.weekday}`}>
                        <TableCell className="font-medium">{WEEKDAY_NAMES[day.weekday - 1] ?? `Hari ${day.weekday}`}</TableCell>
                        {day.is_day_off ? (
                            <TableCell colSpan={type === "FIXED" ? 2 : 4} className="text-muted-foreground">
                                Libur
                            </TableCell>
                        ) : type === "FIXED" ? (
                            <>
                                <TableCell className="tabular-nums">{range(day.start_time, day.end_time)}</TableCell>
                                <TableCell>{breakText(day.break_minutes, day.break_paid)}</TableCell>
                            </>
                        ) : (
                            <>
                                <TableCell className="tabular-nums">{range(day.earliest_start, day.latest_start)}</TableCell>
                                <TableCell className="tabular-nums">{range(day.core_start, day.core_end)}</TableCell>
                                <TableCell className="tabular-nums">{day.min_work_minutes === null ? EMPTY : `${day.min_work_minutes} menit`}</TableCell>
                                <TableCell>{breakText(day.break_minutes, day.break_paid)}</TableCell>
                            </>
                        )}
                    </TableRow>
                ))}
            </TableBody>
        </Table>
    );
}

function ShiftRows({ shifts }: { shifts: ScheduleVersionDTO["shifts"] }) {
    return (
        <Table>
            <TableHeader>
                <TableRow>{["Kode", "Nama", "Jam Kerja", "Istirahat"].map(head)}</TableRow>
            </TableHeader>
            <TableBody>
                {shifts.map((shift) => (
                    <TableRow key={shift.id} data-testid={`version-shift-${shift.code}`}>
                        <TableCell className="font-bold">{shift.code}</TableCell>
                        <TableCell>{shift.name}</TableCell>
                        <TableCell className="tabular-nums">
                            {range(shift.start_time, shift.end_time)}
                            {shift.ends_next_day ? " (hari berikutnya)" : ""}
                        </TableCell>
                        <TableCell>{breakText(shift.break_minutes, shift.break_paid)}</TableCell>
                    </TableRow>
                ))}
            </TableBody>
        </Table>
    );
}

/** The days (Tetap, Fleksibel) or the shifts (Shift) of the selected version, in the local times as saved (AC1, AC3). */
export function PatternVersionContent({ version, type }: { version: ScheduleVersionDTO; type: SchedulePatternTypeDTO }) {
    const hasSubstitute = version.substitute_start !== null && version.substitute_end !== null;
    return (
        <div className="space-y-2">
            {type === "SHIFT" ? <ShiftRows shifts={version.shifts} /> : <DayRows days={version.days} type={type} />}
            {hasSubstitute && (
                <p className="text-xs text-muted-foreground">
                    Hari pengganti: {time(version.substitute_start)} - {time(version.substitute_end)}
                </p>
            )}
        </div>
    );
}

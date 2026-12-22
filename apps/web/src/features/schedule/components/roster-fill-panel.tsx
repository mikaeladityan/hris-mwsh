import { useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { DatePickerField } from "@/components/ui/form/date-picker";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import type { ResponseScheduleBoardDTO, ResponseScheduleBulkFillDTO } from "@/lib/contract-types";
import type { Cell, PaletteValue } from "../roster-board.cells";
import { bulkFillPreview, cycleFillCells, toBulkFillRequest, WEEKDAY_PRESETS } from "../roster-fill.logic";
import { useScheduleCycle, useScheduleCycles } from "../use.schedule";
import { useActionScheduleRosterFill } from "../use.schedule-roster-fill";
import { WEEKDAY_CHIPS } from "../work-hours.values";

export type FillMode = "BULK" | "CYCLE";

const RANGE_WEEK = "week";
const RANGE_UNTIL = "until";

/** The value choices of the bulk fill: the shifts of the roster, WFO, WFA, Libur, and "Ikut Pola Kerja". */
const valueOptions = (shifts: ResponseScheduleBoardDTO["shifts"]): { id: string; label: string; value: PaletteValue }[] => [
    ...shifts.map((shift) => ({ id: `shift:${shift.code}`, label: shift.code, value: { kind: "SHIFT", code: shift.code } as PaletteValue })),
    { id: "WFO", label: "WFO", value: { kind: "MODE", mode: "WFO", areaId: null } },
    { id: "WFA", label: "WFA", value: { kind: "MODE", mode: "WFA", areaId: null } },
    { id: "OFF", label: "Libur", value: { kind: "OFF" } },
    { id: "FOLLOW", label: "Ikut Pola Kerja", value: { kind: "FOLLOW" } },
];

interface Props {
    mode: FillMode | null;
    board: ResponseScheduleBoardDTO;
    locationId: string;
    /** The rows in view: the checkboxes of the bulk fill and the scope of a Siklus fill (BR60). */
    employees: readonly { id: string; name: string; pattern_type: ResponseScheduleBoardDTO["employees"][number]["pattern_type"] }[];
    dates: readonly string[];
    /** Edits that are not saved: a server fill would drop them, so it waits (ui.md). */
    dirty: boolean;
    onClose: () => void;
    /** "Minggu ini saja" of a Siklus fills the screen cells as one local edit. */
    onLocalFill: (cells: Map<string, Cell>) => void;
    onDone: () => void;
}

/**
 * The side panel of `Isi Sekaligus` and `Isi dari Siklus` (ui.md → Jadwal Mingguan; DS-F04). A server fill shows a preview first (a dry run)
 * and sends the version pairs of that preview back with the real call (BR60). "Minggu ini saja" of a Siklus is a local edit.
 */
export function RosterFillPanel({ mode, board, locationId, employees, dates, dirty, onClose, onLocalFill, onDone }: Props) {
    const { preview, fill } = useActionScheduleRosterFill();
    const [selected, setSelected] = useState<string[]>([]);
    const [weekdays, setWeekdays] = useState<number[]>([...WEEKDAY_PRESETS.workdays]);
    const [valueId, setValueId] = useState("");
    const [cycleId, setCycleId] = useState("");
    const [range, setRange] = useState(RANGE_WEEK);
    const [until, setUntil] = useState("");
    const [result, setResult] = useState<ResponseScheduleBulkFillDTO | null>(null);
    // The preview and the real call have different bodies, so each has its own key. A resend of the real call keeps its key.
    const key = useRef({ preview: crypto.randomUUID(), fill: crypto.randomUUID() });
    const cycles = useScheduleCycles({ location_id: locationId, active: true }, mode === "CYCLE");
    const cycle = useScheduleCycle(mode === "CYCLE" && cycleId !== "" ? cycleId : undefined);
    const options = valueOptions(board.shifts);
    const value = options.find((option) => option.id === valueId)?.value;
    const localOnly = mode === "CYCLE" && range === RANGE_WEEK;
    const untilDate = range === RANGE_UNTIL ? until : null;

    const reset = () => {
        setResult(null);
        key.current = { preview: crypto.randomUUID(), fill: crypto.randomUUID() };
    };
    const request = (dryRun: boolean) => {
        if (mode === "CYCLE") {
            return toBulkFillRequest({ key: dryRun ? key.current.preview : key.current.fill, board: { period_start: board.period_start, location_id: locationId }, untilDate, periodEnd: board.period_end, source: { kind: "CYCLE", cycleId, scopeEmployeeIds: employees.length < board.employees.length ? employees.map((employee) => employee.id) : undefined }, dryRun, scopeVersions: result?.scope_versions });
        }
        if (!value) return null;
        return toBulkFillRequest({ key: dryRun ? key.current.preview : key.current.fill, board: { period_start: board.period_start, location_id: locationId }, untilDate, periodEnd: board.period_end, source: { kind: "VALUE", employeeIds: selected, weekdays, value }, dryRun, scopeVersions: result?.scope_versions });
    };

    const ready = mode === "CYCLE" ? cycleId !== "" : selected.length > 0 && weekdays.length > 0 && value !== undefined;
    const rangeOk = range === RANGE_WEEK || until !== "";
    const waitsForSave = dirty && !localOnly;

    const runPreview = async () => {
        const body = request(true);
        if (!body) return;
        setResult(await preview.mutateAsync(body).catch(() => null));
    };
    const runFill = async () => {
        if (localOnly) {
            if (!cycle.data) return;
            const holidays = new Set(board.calendar_days.filter((day) => day.effect === "OFF").map((day) => day.work_date));
            const types = new Map(board.employees.map((employee) => [employee.id, { pattern_type: employee.pattern_type }]));
            onLocalFill(cycleFillCells(cycle.data, dates, types, holidays).cells);
            onClose();
            return;
        }
        const body = request(false);
        if (!body) return;
        const saved = await fill.mutateAsync(body).catch(() => null);
        if (saved) {
            reset();
            onDone();
            onClose();
        }
    };

    return (
        <Sheet open={mode !== null} onOpenChange={(open) => !open && onClose()}>
            <SheetContent side="right" className="flex w-full flex-col gap-0 sm:max-w-md">
                <SheetHeader className="border-b border-border p-4 pr-12">
                    <SheetTitle>{mode === "CYCLE" ? "Isi dari Siklus" : "Isi Sekaligus"}</SheetTitle>
                    <SheetDescription>{mode === "CYCLE" ? "Isi jadwal dari sel Siklus milik anggotanya." : "Isi satu nilai untuk beberapa karyawan dan hari."}</SheetDescription>
                </SheetHeader>
                <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-4">
                    {mode === "CYCLE" ? (
                        <div className="space-y-1.5">
                            <span className="block text-xs font-bold text-muted-foreground">Siklus</span>
                            <Select value={cycleId} onValueChange={(next) => { setCycleId(next); reset(); }}>
                                <SelectTrigger aria-label="Siklus">
                                    <SelectValue placeholder="Pilih siklus" />
                                </SelectTrigger>
                                <SelectContent>
                                    {(cycles.data?.items ?? []).map((item) => (
                                        <SelectItem key={item.id} value={item.id}>
                                            {item.name}
                                        </SelectItem>
                                    ))}
                                </SelectContent>
                            </Select>
                        </div>
                    ) : (
                        <>
                            <fieldset className="space-y-2" aria-label="Karyawan">
                                <div className="flex items-center justify-between">
                                    <span className="text-xs font-bold text-muted-foreground">Karyawan</span>
                                    <Button type="button" variant="ghost" size="sm" onClick={() => { setSelected(selected.length === employees.length ? [] : employees.map((employee) => employee.id)); reset(); }}>
                                        Pilih semua
                                    </Button>
                                </div>
                                <ul className="max-h-40 space-y-1 overflow-auto">
                                    {employees.map((employee) => (
                                        <li key={employee.id} className="flex items-center gap-2 text-sm">
                                            <Checkbox
                                                id={`fill-${employee.id}`}
                                                aria-label={employee.name}
                                                checked={selected.includes(employee.id)}
                                                onCheckedChange={(checked) => { setSelected(checked === true ? [...selected, employee.id] : selected.filter((id) => id !== employee.id)); reset(); }}
                                            />
                                            <label htmlFor={`fill-${employee.id}`}>{employee.name}</label>
                                        </li>
                                    ))}
                                </ul>
                            </fieldset>
                            <div className="space-y-2">
                                <div className="flex items-center justify-between">
                                    <span className="text-xs font-bold text-muted-foreground">Hari</span>
                                    <span className="flex gap-1">
                                        <Button type="button" variant="ghost" size="sm" onClick={() => { setWeekdays([...WEEKDAY_PRESETS.all]); reset(); }}>
                                            Semua
                                        </Button>
                                        <Button type="button" variant="ghost" size="sm" onClick={() => { setWeekdays([...WEEKDAY_PRESETS.workdays]); reset(); }}>
                                            Sen–Jum
                                        </Button>
                                    </span>
                                </div>
                                <ToggleGroup type="multiple" variant="outline" size="sm" aria-label="Hari" className="flex-wrap" value={weekdays.map(String)} onValueChange={(next) => { setWeekdays(next.map(Number).sort((a, b) => a - b)); reset(); }}>
                                    {WEEKDAY_CHIPS.map((name, index) => (
                                        <ToggleGroupItem key={name} value={String(index + 1)} aria-label={name} className="min-w-10 flex-none">
                                            {name}
                                        </ToggleGroupItem>
                                    ))}
                                </ToggleGroup>
                            </div>
                            <div className="space-y-1.5">
                                <span className="block text-xs font-bold text-muted-foreground">Nilai</span>
                                <Select value={valueId} onValueChange={(next) => { setValueId(next); reset(); }}>
                                    <SelectTrigger aria-label="Nilai">
                                        <SelectValue placeholder="Pilih nilai" />
                                    </SelectTrigger>
                                    <SelectContent>
                                        {options.map((option) => (
                                            <SelectItem key={option.id} value={option.id}>
                                                {option.label}
                                            </SelectItem>
                                        ))}
                                    </SelectContent>
                                </Select>
                            </div>
                        </>
                    )}
                    <div className="space-y-2">
                        <span className="block text-xs font-bold text-muted-foreground">Rentang</span>
                        <ToggleGroup type="single" variant="outline" size="sm" aria-label="Rentang" value={range} onValueChange={(next) => { if (next) { setRange(next); reset(); } }}>
                            <ToggleGroupItem value={RANGE_WEEK} className="flex-none px-3">
                                Minggu ini saja
                            </ToggleGroupItem>
                            <ToggleGroupItem value={RANGE_UNTIL} className="flex-none px-3">
                                Sampai tanggal
                            </ToggleGroupItem>
                        </ToggleGroup>
                        {range === RANGE_UNTIL && <DatePickerField aria-label="Sampai tanggal" value={until} onChange={(next) => { setUntil(next); reset(); }} isDateDisabled={(date) => date.toISOString().slice(0, 10) <= board.period_end} />}
                    </div>
                    {waitsForSave && <p className="text-xs text-muted-foreground">Simpan perubahan dulu.</p>}
                    {result && (
                        <p role="status" className="text-sm text-foreground">
                            {bulkFillPreview(result)}
                        </p>
                    )}
                </div>
                <SheetFooter className="flex-row justify-end gap-2 border-t border-border p-4">
                    <Button type="button" variant="outline" onClick={onClose}>
                        Batal
                    </Button>
                    {!localOnly && (
                        <Button type="button" variant={result ? "outline" : "default"} disabled={!ready || !rangeOk || waitsForSave || preview.isPending} onClick={() => void runPreview()}>
                            {preview.isPending ? "Memeriksa..." : "Lihat Pratinjau"}
                        </Button>
                    )}
                    <Button type="button" disabled={!ready || !rangeOk || waitsForSave || fill.isPending || (!localOnly && result === null) || (localOnly && !cycle.data)} onClick={() => void runFill()}>
                        {fill.isPending ? "Mengisi..." : "Isi Jadwal"}
                    </Button>
                </SheetFooter>
            </SheetContent>
        </Sheet>
    );
}

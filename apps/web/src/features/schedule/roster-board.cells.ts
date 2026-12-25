import type { ScheduleBoardEmployeeDTO, ScheduleEntryDTO, ScheduleTimeOffClaimDTO, RequestScheduleEntriesSaveDTO } from "@/lib/contract-types";

// The local state of the weekly grid (ui.md → Jadwal Mingguan): the cells, the paint, and the undo stack. Pure: the page
// keeps the state in a reducer, and the server sees nothing until `Simpan Konsep` (BR54).

/** One period of a day: a shift, a day off, or a Tempat Kerja (BR46). */
export type CellPeriod = { kind: "SHIFT"; code: string } | { kind: "OFF" } | { kind: "MODE"; mode: "WFO" | "WFA"; areaId: string | null };
/** The periods of a cell, in time order, at most three (BR62). An empty cell follows the Pola Kerja (BR37). */
export type Cell = CellPeriod[];
/** A palette chip: a period value, or the eraser `Ikut Pola Kerja`. */
export type PaletteValue = CellPeriod | { kind: "FOLLOW" };

export const MAX_CELL_PERIODS = 3;

export type Cells = ReadonlyMap<string, Cell>;

export const cellKey = (employeeId: string, date: string): string => `${employeeId}|${date}`;

/** The dates of a period, first to last (`YYYY-MM-DD`, UTC arithmetic: a date has no zone). */
export function datesOf(start: string, end: string): string[] {
    const dates: string[] = [];
    for (let time = Date.parse(`${start}T00:00:00Z`); time <= Date.parse(`${end}T00:00:00Z`); time += 86_400_000) dates.push(new Date(time).toISOString().slice(0, 10));
    return dates;
}

const periodOf = (entry: ScheduleEntryDTO): CellPeriod => {
    if (entry.is_day_off) return { kind: "OFF" };
    if (entry.work_mode) return { kind: "MODE", mode: entry.work_mode, areaId: entry.wfa_area_id ?? null };
    return { kind: "SHIFT", code: entry.shift_code ?? "" };
};

/** The saved cells of a board. An entry without a cell is "Ikut Pola Kerja". */
export function cellsFromEntries(entries: readonly ScheduleEntryDTO[]): Map<string, Cell> {
    const cells = new Map<string, Cell>();
    [...entries]
        .sort((a, b) => (a.period_no ?? 1) - (b.period_no ?? 1))
        .forEach((entry) => {
            const key = cellKey(entry.employee_id, entry.work_date);
            cells.set(key, [...(cells.get(key) ?? []), periodOf(entry)]);
        });
    return cells;
}

/** A mode chip skips the rows with a SHIFT pattern: a store shift row has no WFO or WFA (A-U11, AC136). */
export const acceptsValue = (employee: Pick<ScheduleBoardEmployeeDTO, "pattern_type"> | undefined, value: PaletteValue): boolean =>
    !(value.kind === "MODE" && employee?.pattern_type === "SHIFT");

export interface BoardState {
    cells: Cells;
    /** The cells before each local edit, newest last. `Urungkan` pops one. Cleared at save (ui.md → Urungkan). */
    history: readonly Cells[];
}

export const initialBoardState = (cells: Cells): BoardState => ({ cells, history: [] });

export type BoardAction =
    | { type: "paint"; keys: readonly string[]; value: PaletteValue; employees: ReadonlyMap<string, Pick<ScheduleBoardEmployeeDTO, "pattern_type">> }
    | { type: "setCell"; key: string; periods: Cell }
    /** Several cells at once as one edit: the fill from a Siklus (`Isi dari Siklus`, one `Urungkan` step). */
    | { type: "fill"; cells: ReadonlyMap<string, Cell> }
    | { type: "undo" }
    | { type: "reset"; cells: Cells };

const employeeOfKey = (key: string): string => key.split("|")[0] ?? "";

const withCell = (cells: Cells, key: string, periods: Cell): Map<string, Cell> => {
    const next = new Map(cells);
    if (periods.length === 0) next.delete(key);
    else next.set(key, periods);
    return next;
};

/** The paint of one value: it replaces the periods of each cell, except a mode chip on a SHIFT row. */
export function boardReducer(state: BoardState, action: BoardAction): BoardState {
    switch (action.type) {
        case "reset":
            return initialBoardState(action.cells);
        case "undo": {
            const previous = state.history[state.history.length - 1];
            return previous ? { cells: previous, history: state.history.slice(0, -1) } : state;
        }
        case "setCell":
            return { cells: withCell(state.cells, action.key, action.periods), history: [...state.history, state.cells] };
        case "fill": {
            if (action.cells.size === 0) return state;
            let next = new Map(state.cells);
            for (const [key, periods] of action.cells) next = withCell(next, key, periods);
            return { cells: next, history: [...state.history, state.cells] };
        }
        case "paint": {
            let next = new Map(state.cells);
            let changed = false;
            for (const key of action.keys) {
                if (!acceptsValue(action.employees.get(employeeOfKey(key)), action.value)) continue;
                const periods: Cell = action.value.kind === "FOLLOW" ? [] : [action.value];
                const same = JSON.stringify(next.get(key) ?? []) === JSON.stringify(periods);
                if (same) continue;
                next = withCell(next, key, periods);
                changed = true;
            }
            return changed ? { cells: next, history: [...state.history, state.cells] } : state;
        }
    }
}

/** The number of rows that a mode chip skips: the page shows "N baris dilewati" (AC136). */
export function skippedRows(keys: readonly string[], value: PaletteValue, employees: ReadonlyMap<string, Pick<ScheduleBoardEmployeeDTO, "pattern_type">>): number {
    return new Set(keys.map(employeeOfKey).filter((id) => !acceptsValue(employees.get(id), value))).size;
}

/** The keys of a run in one row, or of a block over several rows (drag, ui.md → Paint). */
export function keysBetween(rows: readonly string[], dates: readonly string[], from: { row: number; col: number }, to: { row: number; col: number }): string[] {
    const keys: string[] = [];
    for (let row = Math.min(from.row, to.row); row <= Math.max(from.row, to.row); row += 1) {
        for (let col = Math.min(from.col, to.col); col <= Math.max(from.col, to.col); col += 1) {
            const employeeId = rows[row];
            const date = dates[col];
            if (employeeId !== undefined && date !== undefined) keys.push(cellKey(employeeId, date));
        }
    }
    return keys;
}

/** The entries of the save. With a filter, only the employees in view (BR60). Periods are numbered from 1 in time order (BR62). */
export function toEntryInputs(cells: Cells, scopeEmployeeIds?: ReadonlySet<string>): RequestScheduleEntriesSaveDTO["entries"] {
    const entries: RequestScheduleEntriesSaveDTO["entries"] = [];
    for (const [key, periods] of cells) {
        const [employeeId = "", workDate = ""] = key.split("|");
        if (scopeEmployeeIds && !scopeEmployeeIds.has(employeeId)) continue;
        periods.forEach((period, index) => {
            const base = { employee_id: employeeId, work_date: workDate, ...(index > 0 ? { period_no: index + 1 } : {}) };
            if (period.kind === "SHIFT") entries.push({ ...base, shift_code: period.code });
            else if (period.kind === "OFF") entries.push({ ...base, shift_code: null });
            else entries.push({ ...base, shift_code: null, work_mode: period.mode, wfa_area_id: period.mode === "WFA" ? period.areaId : null });
        });
    }
    return entries;
}

export interface DayCount {
    wfo: number;
    wfa: number;
}

/** WFO and WFA of each date (footer, display only: BR51). A cell counts once for each mode it holds. */
export function countsByDay(cells: Cells, employeeIds: readonly string[], dates: readonly string[]): Map<string, DayCount> {
    const counts = new Map<string, DayCount>(dates.map((date) => [date, { wfo: 0, wfa: 0 }]));
    for (const employeeId of employeeIds) {
        for (const date of dates) {
            const modes = new Set((cells.get(cellKey(employeeId, date)) ?? []).flatMap((period) => (period.kind === "MODE" ? [period.mode] : [])));
            const count = counts.get(date);
            if (count && modes.has("WFO")) count.wfo += 1;
            if (count && modes.has("WFA")) count.wfa += 1;
        }
    }
    return counts;
}

export interface EmployeeCount extends DayCount {
    off: number;
}

/** WFO, WFA, and Libur days of one employee (the row total). */
export function countsOfEmployee(cells: Cells, employeeId: string, dates: readonly string[]): EmployeeCount {
    const total: EmployeeCount = { wfo: 0, wfa: 0, off: 0 };
    for (const date of dates) {
        const periods = cells.get(cellKey(employeeId, date)) ?? [];
        if (periods.some((period) => period.kind === "MODE" && period.mode === "WFO")) total.wfo += 1;
        if (periods.some((period) => period.kind === "MODE" && period.mode === "WFA")) total.wfa += 1;
        if (periods.some((period) => period.kind === "OFF")) total.off += 1;
    }
    return total;
}

/** The text of a cell: "07:00–11:00 · 17:00–21:00" needs the shift list, so the caller gives the label of a shift code. */
export function cellLabels(periods: Cell, areaName: (id: string | null) => string | null): string[] {
    return periods.map((period) => {
        if (period.kind === "SHIFT") return period.code;
        if (period.kind === "OFF") return "Libur";
        const area = period.mode === "WFA" ? areaName(period.areaId) : null;
        return area ? `WFA · ${area}` : period.mode;
    });
}

const TIME_OFF_SLOT_ORDER: Record<ScheduleTimeOffClaimDTO["slot"], number> = { FULL: 0, FIRST_HALF: 1, SECOND_HALF: 2 };
const TIME_OFF_SLOT_SUFFIX: Record<ScheduleTimeOffClaimDTO["slot"], string> = { FULL: "", FIRST_HALF: " (pagi)", SECOND_HALF: " (siang)" };

/**
 * The approved time off of each cell as display lines, in slot order (first half, then second half). A full day shows the type
 * name alone; a half day adds "(pagi)" or "(siang)". Two claims are two lines: the grid never merges two types. A claim is
 * never a roster entry, so these lines stay out of the cell state (schedule delta-time-off §3).
 */
export function timeOffLinesByCell(claims: readonly ScheduleTimeOffClaimDTO[]): Map<string, string[]> {
    const lines = new Map<string, string[]>();
    [...claims]
        .sort((a, b) => TIME_OFF_SLOT_ORDER[a.slot] - TIME_OFF_SLOT_ORDER[b.slot])
        .forEach((claim) => {
            const key = cellKey(claim.employee_id, claim.work_date);
            lines.set(key, [...(lines.get(key) ?? []), `${claim.type_name}${TIME_OFF_SLOT_SUFFIX[claim.slot]}`]);
        });
    return lines;
}

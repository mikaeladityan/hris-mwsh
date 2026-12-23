import { ScheduleCycleFormSchema, toRequestScheduleCycleCreate, toRequestScheduleCycleReplace } from "@hris/shared/schedule/cycle.schema";
import type { RequestScheduleCycleCreateDTO, RequestScheduleCycleReplaceDTO, ResponseScheduleCycleCellDTO } from "@/lib/contract-types";
import { cellKey, countsOfEmployee, datesOf, type Cell, type CellPeriod, type Cells, type EmployeeCount } from "./roster-board.cells";

// The Siklus form (BR52, ui.md → Siklus). A Siklus cell is "member + day number (+ period)". The grid of the form is the weekly grid
// of the board, so the cells live under the real dates `anchor + day_no - 1`: the same reducer, palette, paint, and counts work.

const DAY_MS = 86_400_000;
const addDays = (date: string, days: number): string => new Date(Date.parse(`${date}T00:00:00Z`) + days * DAY_MS).toISOString().slice(0, 10);

/** All dates of a Siklus: 7 for each week, from the Monday of week 1. Empty while the anchor is empty. */
export const cycleDates = (anchor: string, weeks: number): string[] => (anchor === "" || weeks < 1 ? [] : datesOf(anchor, addDays(anchor, 7 * weeks - 1)));

/** The dates of one week (1-based) of the Siklus. */
export const weekDates = (dates: readonly string[], week: number): string[] => dates.slice((week - 1) * 7, week * 7);

/** The day number (1 to 7 x weeks) of a date. */
export const dayNoOf = (anchor: string, date: string): number => Math.round((Date.parse(`${date}T00:00:00Z`) - Date.parse(`${anchor}T00:00:00Z`)) / DAY_MS) + 1;

const periodOf = (cell: ResponseScheduleCycleCellDTO): CellPeriod => {
    if (cell.is_day_off) return { kind: "OFF" };
    if (cell.work_mode) return { kind: "MODE", mode: cell.work_mode, areaId: cell.wfa_area_id ?? null };
    return { kind: "SHIFT", code: cell.shift_code ?? "" };
};

/** The saved cells of a Siklus as grid cells. */
export function cellsFromCycle(cells: readonly ResponseScheduleCycleCellDTO[], anchor: string): Map<string, Cell> {
    const grid = new Map<string, Cell>();
    [...cells]
        .sort((a, b) => (a.period_no ?? 1) - (b.period_no ?? 1))
        .forEach((cell) => {
            const key = cellKey(cell.employee_id, addDays(anchor, cell.day_no - 1));
            grid.set(key, [...(grid.get(key) ?? []), periodOf(cell)]);
        });
    return grid;
}

/** The grid cells of the members as Siklus cells. A cell of a date outside the Siklus or of a removed member is dropped. */
export function cyclesCellsOf(cells: Cells, anchor: string, weeks: number, members: ReadonlySet<string>) {
    const result: { employee_id: string; day_no: number; period_no?: number; shift_code: string | null; is_day_off: boolean; work_mode?: "WFO" | "WFA"; wfa_area_id?: string | null }[] = [];
    for (const [key, periods] of cells) {
        const [employeeId = "", date = ""] = key.split("|");
        const dayNo = dayNoOf(anchor, date);
        if (!members.has(employeeId) || dayNo < 1 || dayNo > 7 * weeks) continue;
        periods.forEach((period, index) => {
            const base = { employee_id: employeeId, day_no: dayNo, ...(index > 0 ? { period_no: index + 1 } : {}) };
            if (period.kind === "SHIFT") result.push({ ...base, shift_code: period.code, is_day_off: false });
            else if (period.kind === "OFF") result.push({ ...base, shift_code: null, is_day_off: true });
            else result.push({ ...base, shift_code: null, is_day_off: false, work_mode: period.mode, wfa_area_id: period.mode === "WFA" ? period.areaId : null });
        });
    }
    return result.sort((a, b) => a.employee_id.localeCompare(b.employee_id) || a.day_no - b.day_no || (a.period_no ?? 1) - (b.period_no ?? 1));
}

export interface CycleHeader {
    name: string;
    location_id: string;
    weeks: number;
    anchor_date: string;
    members: string[];
}

/** The messages of the shared schema by field name. An empty map means that the form is valid. */
export function cycleProblems(header: CycleHeader, cells: Cells): Map<string, string> {
    const result = ScheduleCycleFormSchema.safeParse({ ...header, cells: cyclesCellsOf(cells, header.anchor_date, header.weeks, new Set(header.members)) });
    const problems = new Map<string, string>();
    if (result.success) return problems;
    for (const issue of result.error.issues) {
        const field = String(issue.path[0] ?? "form");
        if (!problems.has(field)) problems.set(field, issue.message);
    }
    return problems;
}

export const toCycleCreateRequest = (header: CycleHeader, cells: Cells, key: string): RequestScheduleCycleCreateDTO =>
    toRequestScheduleCycleCreate({
        idempotency_key: key,
        location_id: header.location_id,
        name: header.name,
        weeks: header.weeks,
        anchor_date: header.anchor_date,
        members: header.members,
        cells: cyclesCellsOf(cells, header.anchor_date, header.weeks, new Set(header.members)),
    });

export const toCycleReplaceRequest = (header: CycleHeader, cells: Cells, rowVersion: number): RequestScheduleCycleReplaceDTO =>
    toRequestScheduleCycleReplace({
        row_version: rowVersion,
        name: header.name,
        weeks: header.weeks,
        anchor_date: header.anchor_date,
        members: header.members,
        cells: cyclesCellsOf(cells, header.anchor_date, header.weeks, new Set(header.members)),
    });

export interface RecapRow extends EmployeeCount {
    employee_id: string;
}

/** The recap of the whole Siklus: WFO, WFA, and Libur days for each member (the recap IV of FRM-IT-07). */
export const cycleRecap = (cells: Cells, members: readonly string[], dates: readonly string[]): RecapRow[] =>
    members.map((employeeId) => ({ employee_id: employeeId, ...countsOfEmployee(cells, employeeId, dates) }));

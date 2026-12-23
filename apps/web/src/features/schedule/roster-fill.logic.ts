import type {
    RequestScheduleBulkFillDTO,
    ResponseScheduleBoardDTO,
    ResponseScheduleBulkFillDTO,
    ResponseScheduleCycleDTO,
    ScheduleBoardEmployeeDTO,
    ScheduleCellValueDTO,
} from "@/lib/contract-types";
import { cellsFromCycle, dayNoOf } from "./cycle-form.values";
import { acceptsValue, cellKey, type Cell, type PaletteValue } from "./roster-board.cells";

// The pure part of the three fill actions of the grid (ui.md → Isi Sekaligus, Isi dari Siklus, Salin dari Minggu Lain).

const DAY_MS = 86_400_000;
export const addDays = (date: string, days: number): string => new Date(Date.parse(`${date}T00:00:00Z`) + days * DAY_MS).toISOString().slice(0, 10);

/** The weekday of a date, Monday = 1 (the `weekdays` of the bulk fill). */
export const isoWeekday = (date: string): number => {
    const day = new Date(`${date}T00:00:00Z`).getUTCDay();
    return day === 0 ? 7 : day;
};

/** The chip choices of the weekday row: "Semua" and "Sen–Jum" (ui.md). */
export const WEEKDAY_PRESETS = { all: [1, 2, 3, 4, 5, 6, 7], workdays: [1, 2, 3, 4, 5] } as const;

/** The palette value as the wire value of a bulk fill (BR53): a shift code, a day off, a Tempat Kerja, or "Ikut pola". */
export function toCellValue(value: PaletteValue): ScheduleCellValueDTO {
    if (value.kind === "SHIFT") return { kind: "SHIFT", shift_code: value.code };
    if (value.kind === "OFF") return { kind: "DAY_OFF", shift_code: null };
    if (value.kind === "FOLLOW") return { kind: "FOLLOW_PATTERN", shift_code: null };
    return { kind: "WORK_MODE", shift_code: null, work_mode: value.mode, ...(value.mode === "WFA" && value.areaId ? { wfa_area_id: value.areaId } : {}) };
}

export interface BulkFillInput {
    key: string;
    board: Pick<ResponseScheduleBoardDTO, "period_start"> & { location_id: string };
    /** `null` means "Minggu ini saja": the end is the last day of the period. */
    untilDate: string | null;
    periodEnd: string;
    source: { kind: "VALUE"; employeeIds: readonly string[]; weekdays: readonly number[]; value: PaletteValue } | { kind: "CYCLE"; cycleId: string; scopeEmployeeIds?: readonly string[] };
    dryRun: boolean;
    scopeVersions?: ResponseScheduleBulkFillDTO["scope_versions"];
}

/** The bulk fill request (BR36, BR53, BR60). The two sources exclude each other; a real request carries the version pairs of the dry run. */
export function toBulkFillRequest(input: BulkFillInput): RequestScheduleBulkFillDTO {
    const base = {
        idempotency_key: input.key,
        location_id: input.board.location_id,
        from_period_start: input.board.period_start,
        until_date: input.untilDate ?? input.periodEnd,
        dry_run: input.dryRun,
        ...(!input.dryRun && input.scopeVersions ? { scope_versions: [...input.scopeVersions] } : {}),
    };
    if (input.source.kind === "CYCLE") {
        return { ...base, cycle_id: input.source.cycleId, ...(input.source.scopeEmployeeIds?.length ? { scope_employee_ids: [...input.source.scopeEmployeeIds] } : {}) };
    }
    return { ...base, employee_ids: [...input.source.employeeIds], weekdays: [...input.source.weekdays], value: toCellValue(input.source.value) };
}

/** The preview sentence of a dry run (ui.md → Isi Sekaligus; DS-W03). Zero skips are left out. */
export function bulkFillPreview(
    result: Pick<ResponseScheduleBulkFillDTO, "cells_to_change" | "rosters_to_create" | "skipped_attendance" | "skipped_missing_shift" | "skipped_cells"> & Partial<Pick<ResponseScheduleBulkFillDTO, "skipped_periods">>,
): string {
    const reason = (code: string) => (result.skipped_cells ?? []).filter((cell) => cell.reason === code).length;
    const skips = [
        [result.skipped_attendance, "sudah ada absensi"],
        [reason("PERIOD_NOT_DRAFT"), "bukan Konsep"],
        [result.skipped_missing_shift + reason("SHIFT_NOT_IN_VERSION"), "shift tidak ada"],
        [reason("CALENDAR_OFF"), "hari libur kalender"],
        [reason("NOT_ON_BOARD"), "karyawan tidak ada di jadwal"],
    ].filter(([count]) => Number(count) > 0);
    const base = `Akan diubah: ${result.cells_to_change} sel, ${result.rosters_to_create} jadwal baru.`;
    const cells = skips.length === 0 ? base : `${base} Dilewati: ${skips.map(([count, label]) => `${count} ${label}`).join(", ")}.`;
    const periods = result.skipped_periods ?? [];
    if (periods.length === 0) return cells;
    // A period that is not a Konsep stays as it was (BR36): each one is named with its state, so the user sees why (AC84).
    const listed = periods.map((period) => `${dayMonthYear(period.period_start)} (${periodState(period.status, period.open_revision === true)})`);
    return `${cells} Periode dilewati: ${listed.join(", ")}.`;
}

const dayMonthYear = (date: string): string => `${date.slice(8, 10)}/${date.slice(5, 7)}/${date.slice(0, 4)}`;

const PERIOD_STATE: Record<NonNullable<ResponseScheduleBulkFillDTO["skipped_periods"][number]["status"]>, string> = {
    DRAFT: "Konsep",
    SUBMITTED: "Diajukan",
    APPROVED: "Disetujui",
    LOCKED: "Terkunci",
};

function periodState(status: keyof typeof PERIOD_STATE | null, openRevision: boolean): string {
    const label = status === null ? "Belum ada jadwal" : PERIOD_STATE[status];
    return openRevision ? `${label}, ada revisi terbuka` : label;
}

export interface CycleFillResult {
    cells: Map<string, Cell>;
    skippedHoliday: number;
    skippedRows: number;
}

/**
 * "Minggu ini saja" of `Isi dari Siklus` (UX2-Q1): the browser fills the screen cells from the Siklus cells. The Siklus repeats
 * every `7 x weeks` days from its anchor. A calendar OFF date stays empty (the rotation goes on in the next week), and a mode cell
 * skips a SHIFT row (A-U11). A day with no Siklus cell becomes "Ikut Pola Kerja". Only the members of the Siklus on the board change.
 */
export function cycleFillCells(
    cycle: Pick<ResponseScheduleCycleDTO, "anchor_date" | "weeks" | "members" | "cells">,
    dates: readonly string[],
    employees: ReadonlyMap<string, Pick<ScheduleBoardEmployeeDTO, "pattern_type">>,
    holidays: ReadonlySet<string>,
): CycleFillResult {
    const length = 7 * cycle.weeks;
    const source = cellsFromCycle(cycle.cells, cycle.anchor_date);
    const cells = new Map<string, Cell>();
    let skippedHoliday = 0;
    const skippedEmployees = new Set<string>();
    for (const member of cycle.members) {
        const employee = employees.get(member.id);
        if (!employee) continue;
        for (const date of dates) {
            if (holidays.has(date)) {
                skippedHoliday += 1;
                continue;
            }
            const dayNo = ((((dayNoOf(cycle.anchor_date, date) - 1) % length) + length) % length) + 1;
            const sourceKey = cellKey(member.id, addDays(cycle.anchor_date, dayNo - 1));
            const periods = (source.get(sourceKey) ?? []).filter((period) => acceptsValue(employee, period));
            if (periods.length < (source.get(sourceKey) ?? []).length) skippedEmployees.add(member.id);
            cells.set(cellKey(member.id, date), periods);
        }
    }
    return { cells, skippedHoliday, skippedRows: skippedEmployees.size };
}

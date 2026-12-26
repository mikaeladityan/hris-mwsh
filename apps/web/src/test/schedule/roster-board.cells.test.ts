import { describe, expect, it } from "vitest";
import {
    boardReducer,
    cellKey,
    cellsFromEntries,
    countsByDay,
    countsOfEmployee,
    datesOf,
    initialBoardState,
    keysBetween,
    skippedRows,
    timeOffLinesByCell,
    toEntryInputs,
    type Cells,
    type PaletteValue,
} from "@/features/schedule/roster-board.cells";
import type { ScheduleEntryDTO } from "@/lib/contract-types";

const ANA = "11111111-1111-4111-8111-111111111111";
const BUDI = "22222222-2222-4222-8222-222222222222";
const DATES = datesOf("2026-12-21", "2026-12-27");
const EMPLOYEES = new Map([
    [ANA, { pattern_type: "FIXED" as const }],
    [BUDI, { pattern_type: "SHIFT" as const }],
]);
const WFO: PaletteValue = { kind: "MODE", mode: "WFO", areaId: null };
const WFA: PaletteValue = { kind: "MODE", mode: "WFA", areaId: "area-1" };

const entry = (over: Partial<ScheduleEntryDTO>): ScheduleEntryDTO => ({
    employee_id: ANA,
    work_date: "2026-12-21",
    shift_id: null,
    shift_code: null,
    is_day_off: false,
    ...over,
});

describe("cells from the saved entries", () => {
    it("builds a shift, a day off, a mode, and the periods of a split day in time order", () => {
        const cells = cellsFromEntries([
            entry({ work_date: "2026-12-21", shift_code: "S", period_no: 2 }),
            entry({ work_date: "2026-12-21", shift_code: "P", period_no: 1 }),
            entry({ work_date: "2026-12-22", is_day_off: true }),
            entry({ work_date: "2026-12-23", work_mode: "WFA", wfa_area_id: "area-1" }),
        ]);

        expect(cells.get(cellKey(ANA, "2026-12-21"))).toEqual([{ kind: "SHIFT", code: "P" }, { kind: "SHIFT", code: "S" }]);
        expect(cells.get(cellKey(ANA, "2026-12-22"))).toEqual([{ kind: "OFF" }]);
        expect(cells.get(cellKey(ANA, "2026-12-23"))).toEqual([{ kind: "MODE", mode: "WFA", areaId: "area-1" }]);
    });

    it("lists the seven dates of a week", () => {
        expect(DATES).toHaveLength(7);
        expect(DATES[0]).toBe("2026-12-21");
        expect(DATES[6]).toBe("2026-12-27");
    });
});

describe("AC130: paint and undo", () => {
    const keys = ["21", "22", "23"].map((day) => cellKey(ANA, `2026-12-${day}`));

    it("paints a run of cells and Urungkan reverts the last edit", () => {
        let state = initialBoardState(new Map());

        state = boardReducer(state, { type: "paint", keys, value: WFO, employees: EMPLOYEES });
        expect(keys.map((key) => state.cells.get(key))).toEqual(keys.map(() => [WFO]));

        state = boardReducer(state, { type: "paint", keys: [keys[0]!], value: { kind: "OFF" }, employees: EMPLOYEES });
        expect(state.cells.get(keys[0]!)).toEqual([{ kind: "OFF" }]);

        state = boardReducer(state, { type: "undo" });
        expect(state.cells.get(keys[0]!)).toEqual([WFO]);
        state = boardReducer(state, { type: "undo" });
        expect(state.cells.size).toBe(0);
        expect(boardReducer(state, { type: "undo" })).toBe(state);
    });

    it("the eraser Ikut Pola Kerja removes the cell", () => {
        const start = initialBoardState(new Map([[keys[0]!, [{ kind: "OFF" }]]]));

        const next = boardReducer(start, { type: "paint", keys, value: { kind: "FOLLOW" }, employees: EMPLOYEES });

        expect(next.cells.size).toBe(0);
    });

    it("painting the same value again changes nothing and adds no undo step", () => {
        const once = boardReducer(initialBoardState(new Map()), { type: "paint", keys, value: WFO, employees: EMPLOYEES });

        expect(boardReducer(once, { type: "paint", keys, value: WFO, employees: EMPLOYEES })).toBe(once);
    });

    it("a block over several rows covers each row and day (drag)", () => {
        const block = keysBetween([ANA, BUDI], DATES, { row: 0, col: 1 }, { row: 1, col: 2 });

        expect(block).toEqual([cellKey(ANA, DATES[1]!), cellKey(ANA, DATES[2]!), cellKey(BUDI, DATES[1]!), cellKey(BUDI, DATES[2]!)]);
    });
});

describe("AC136: a mode chip skips SHIFT rows", () => {
    it("paints WFO on the fixed row only and counts the skipped row", () => {
        const keys = [cellKey(ANA, "2026-12-21"), cellKey(BUDI, "2026-12-21")];

        const state = boardReducer(initialBoardState(new Map()), { type: "paint", keys, value: WFO, employees: EMPLOYEES });

        expect(state.cells.get(keys[0]!)).toEqual([WFO]);
        expect(state.cells.has(keys[1]!)).toBe(false);
        expect(skippedRows(keys, WFO, EMPLOYEES)).toBe(1);
        expect(skippedRows(keys, { kind: "SHIFT", code: "P" }, EMPLOYEES)).toBe(0);
    });
});

describe("AC132: counts", () => {
    const cells: Cells = new Map([
        [cellKey(ANA, "2026-12-21"), [WFO]],
        [cellKey(ANA, "2026-12-22"), [WFA]],
        [cellKey(ANA, "2026-12-23"), [{ kind: "OFF" }]],
        [cellKey(BUDI, "2026-12-21"), [WFO]],
    ]);

    it("counts WFO and WFA of each day", () => {
        const counts = countsByDay(cells, [ANA, BUDI], DATES);

        expect(counts.get("2026-12-21")).toEqual({ wfo: 2, wfa: 0 });
        expect(counts.get("2026-12-22")).toEqual({ wfo: 0, wfa: 1 });
        expect(counts.get("2026-12-24")).toEqual({ wfo: 0, wfa: 0 });
    });

    it("counts WFO, WFA, and Libur of one employee", () => {
        expect(countsOfEmployee(cells, ANA, DATES)).toEqual({ wfo: 1, wfa: 1, off: 1 });
    });
});

describe("the entries of the save", () => {
    it("numbers the periods, keeps a day off as one entry, and sends the area only with WFA", () => {
        const cells: Cells = new Map([
            [cellKey(ANA, "2026-12-21"), [{ kind: "SHIFT", code: "P" }, { kind: "SHIFT", code: "S" }]],
            [cellKey(ANA, "2026-12-22"), [{ kind: "OFF" }]],
            [cellKey(ANA, "2026-12-23"), [WFA as never]],
            [cellKey(ANA, "2026-12-24"), [WFO as never]],
        ]);

        expect(toEntryInputs(cells)).toEqual([
            { employee_id: ANA, work_date: "2026-12-21", shift_code: "P" },
            { employee_id: ANA, work_date: "2026-12-21", period_no: 2, shift_code: "S" },
            { employee_id: ANA, work_date: "2026-12-22", shift_code: null },
            { employee_id: ANA, work_date: "2026-12-23", shift_code: null, work_mode: "WFA", wfa_area_id: "area-1" },
            { employee_id: ANA, work_date: "2026-12-24", shift_code: null, work_mode: "WFO", wfa_area_id: null },
        ]);
    });

    it("sends only the employees in view when a filter is on (BR60)", () => {
        const cells: Cells = new Map([
            [cellKey(ANA, "2026-12-21"), [{ kind: "OFF" }]],
            [cellKey(BUDI, "2026-12-21"), [{ kind: "OFF" }]],
        ]);

        expect(toEntryInputs(cells, new Set([BUDI])).map((item) => item.employee_id)).toEqual([BUDI]);
    });
});

describe("timeOffLinesByCell", () => {
    const claim = (slot: "FULL" | "FIRST_HALF" | "SECOND_HALF", type_name: string, employee_id = ANA, work_date = "2026-12-22") => ({ employee_id, work_date, type_name, slot });

    it("labels a full day by its type and a half day with pagi or siang, in slot order", () => {
        const lines = timeOffLinesByCell([claim("SECOND_HALF", "Izin"), claim("FIRST_HALF", "Cuti Tahunan"), claim("FULL", "Cuti Besar", BUDI)]);
        expect(lines.get(cellKey(ANA, "2026-12-22"))).toEqual(["Cuti Tahunan (pagi)", "Izin (siang)"]);
        expect(lines.get(cellKey(BUDI, "2026-12-22"))).toEqual(["Cuti Besar"]);
    });

    it("gives nothing for a cell without a claim and for an empty list", () => {
        expect(timeOffLinesByCell([]).size).toBe(0);
        expect(timeOffLinesByCell([claim("FULL", "Cuti Tahunan")]).get(cellKey(ANA, "2026-12-23"))).toBeUndefined();
    });
});

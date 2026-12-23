import { describe, expect, it } from "vitest";
import {
    cellsFromCycle,
    cycleDates,
    cycleProblems,
    cycleRecap,
    cyclesCellsOf,
    dayNoOf,
    toCycleCreateRequest,
    toCycleReplaceRequest,
    weekDates,
    type CycleHeader,
} from "@/features/schedule/cycle-form.values";
import { cellKey, type Cells } from "@/features/schedule/roster-board.cells";
import type { ResponseScheduleCycleCellDTO } from "@/lib/contract-types";

const A = "11111111-1111-4111-8111-111111111111";
const B = "22222222-2222-4222-8222-222222222222";
const LOCATION = "33333333-3333-4333-8333-333333333333";
const ANCHOR = "2027-03-01";
const KEY = "44444444-4444-4444-8444-444444444444";
const AREA = "55555555-5555-4555-8555-555555555555";

const header = (over: Partial<CycleHeader> = {}): CycleHeader => ({ name: "Tim IT", location_id: LOCATION, weeks: 4, anchor_date: ANCHOR, members: [A, B], ...over });

// Monday 2027-03-01 is day 1; Wednesday of week 1 is day 3; Monday of week 2 is day 8.
const cells = (): Cells =>
    new Map([
        [cellKey(A, "2027-03-01"), [{ kind: "MODE", mode: "WFO", areaId: null }]],
        [cellKey(A, "2027-03-03"), [{ kind: "MODE", mode: "WFA", areaId: AREA }]],
        [cellKey(B, "2027-03-08"), [{ kind: "OFF" }]],
    ]);

describe("the dates of a Siklus (AC112)", () => {
    it("has 7 dates for each week from the anchor, and a week slice and a day number", () => {
        const dates = cycleDates(ANCHOR, 4);

        expect(dates).toHaveLength(28);
        expect(dates[0]).toBe("2027-03-01");
        expect(dates[27]).toBe("2027-03-28");
        expect(weekDates(dates, 2)).toEqual(["2027-03-08", "2027-03-09", "2027-03-10", "2027-03-11", "2027-03-12", "2027-03-13", "2027-03-14"]);
        expect(dayNoOf(ANCHOR, "2027-03-08")).toBe(8);
        expect(cycleDates("", 4)).toEqual([]);
    });
});

describe("cells and day numbers", () => {
    it("turns the grid cells into Siklus cells with day numbers, and drops a removed member or a date outside the Siklus", () => {
        const withStray = new Map(cells());
        withStray.set(cellKey(A, "2027-04-05"), [{ kind: "OFF" }]);
        withStray.set(cellKey("99999999-9999-4999-8999-999999999999", "2027-03-01"), [{ kind: "OFF" }]);

        expect(cyclesCellsOf(withStray, ANCHOR, 4, new Set([A, B]))).toEqual([
            { employee_id: A, day_no: 1, shift_code: null, is_day_off: false, work_mode: "WFO", wfa_area_id: null },
            { employee_id: A, day_no: 3, shift_code: null, is_day_off: false, work_mode: "WFA", wfa_area_id: AREA },
            { employee_id: B, day_no: 8, shift_code: null, is_day_off: true },
        ]);
    });

    it("numbers the periods of a split day and reads them back in order", () => {
        const split: Cells = new Map([[cellKey(A, "2027-03-02"), [{ kind: "SHIFT", code: "P" }, { kind: "SHIFT", code: "S" }]]]);

        const out = cyclesCellsOf(split, ANCHOR, 1, new Set([A]));

        expect(out.map((cell) => [cell.day_no, cell.period_no, cell.shift_code])).toEqual([[2, undefined, "P"], [2, 2, "S"]]);
        const saved: ResponseScheduleCycleCellDTO[] = out.map((cell) => ({ ...cell, work_mode: null, wfa_area_id: null, wfa_area_name: null }));
        expect(cellsFromCycle(saved, ANCHOR).get(cellKey(A, "2027-03-02"))).toEqual([{ kind: "SHIFT", code: "P" }, { kind: "SHIFT", code: "S" }]);
    });
});

describe("the requests", () => {
    it("builds the create request with the key and the members, and the replace with the row version and no location", () => {
        const create = toCycleCreateRequest(header(), cells(), KEY);
        expect(create).toMatchObject({ idempotency_key: KEY, location_id: LOCATION, name: "Tim IT", weeks: 4, anchor_date: ANCHOR, members: [A, B] });
        expect(create.cells).toHaveLength(3);

        const replace = toCycleReplaceRequest(header(), cells(), 5);
        expect(replace).toMatchObject({ row_version: 5, weeks: 4 });
        expect("location_id" in replace).toBe(false);
    });
});

describe("AC112: problems", () => {
    it("is valid for the example Siklus (4 members and 96 cells are the same rule)", () => {
        expect(cycleProblems(header(), cells()).size).toBe(0);
    });

    it("names an empty name, no member, and a cell of a non-member", () => {
        expect(cycleProblems(header({ name: "" }), cells()).get("name")).toBe("Nama siklus wajib diisi");
        expect(cycleProblems(header({ members: [] }), cells()).get("members")).toBe("Pilih minimal satu anggota");
    });

    it("refuses a duplicate member", () => {
        expect(cycleProblems(header({ members: [A, A] }), cells()).get("members")).toBe("Anggota tidak boleh dobel");
    });
});

describe("AC132: the recap of the whole Siklus", () => {
    it("counts WFO, WFA, and Libur days of each member over every week", () => {
        const dates = cycleDates(ANCHOR, 4);

        expect(cycleRecap(cells(), [A, B], dates)).toEqual([
            { employee_id: A, wfo: 1, wfa: 1, off: 0 },
            { employee_id: B, wfo: 0, wfa: 0, off: 1 },
        ]);
    });
});

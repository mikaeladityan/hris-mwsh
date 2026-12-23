import { describe, expect, it, vi } from "vitest";
import type { BffResult } from "@/lib/bff-result";
import type { RequestScheduleAssignmentCreateDTO, RequestSchedulePatternCreateDTO } from "@/lib/contract-types";
import { retryRequest } from "@/features/schedule/work-hours.result";
import { deriveKey, runWorkHours, type WorkHoursCalls } from "@/features/schedule/work-hours.run";
import { validatePatternNewSearch } from "@/features/schedule/pattern-new.search";
import { fixedDays, patternOf, shiftOf, versionOf } from "./pattern.fixtures";
import {
    canDuplicate,
    patternToGroup,
    copyWeek,
    hasFilledOtherWeek,
    mondayOnOrAfter,
    setCycleWeeks,
    emptyHoursRow,
    freeWeekdays,
    toggleWeekday,
    toWorkHoursRequest,
    workHoursDefaults,
    workHoursResolver,
    type WorkHoursValues,
} from "@/features/schedule/work-hours.values";

const COMPANY = "11111111-1111-4111-8111-111111111111";
const LOCATION_A = "22222222-2222-4222-8222-222222222222";
const FORM_KEY = "33333333-3333-4333-8333-333333333333";
const BREAK_60 = { minutes: 60, paid: false };

const office = (): WorkHoursValues["groups"][number] => ({
    name: "Kantor",
    pattern_type: "FIXED",
    cycle_weeks: 1,
    cycle_anchor: "",
    rows: [{ week_no: 1, weekdays: [1, 2, 3, 4, 5], periods: [{ start_time: "09:00", end_time: "17:30", break_minutes: 45, break_paid: true }] }],
    shifts: [],
    target_level: "COMPANY",
    target_ids: [],
    valid_from: "2027-03-12",
});
const store = (): WorkHoursValues["groups"][number] => ({
    name: "Toko A",
    pattern_type: "FIXED",
    cycle_weeks: 1,
    cycle_anchor: "",
    rows: [{ week_no: 1, weekdays: [1, 2, 3, 4, 5, 6, 7], periods: [{ start_time: "10:00", end_time: "19:00", break_minutes: 60, break_paid: false }] }],
    shifts: [],
    target_level: "LOCATION",
    target_ids: [LOCATION_A],
    valid_from: "2027-03-12",
});
const twoGroups = (): WorkHoursValues => ({ company_id: COMPANY, groups: [office(), store()] });

const ok = <T,>(data: T): BffResult<T> => ({ ok: true, data });
const refused = (status: number, code: string, message: string): BffResult<never> => ({ ok: false, status, message, body: { success: false, code, message } });

function fakeCalls(overrides: Partial<WorkHoursCalls> = {}) {
    let n = 0;
    const createPattern = vi.fn(async (_body: RequestSchedulePatternCreateDTO) => ok({ id: `pattern-${++n}` }));
    const createAssignment = vi.fn(async (_body: RequestScheduleAssignmentCreateDTO) => ok({ id: `assignment-${++n}` }));
    return { createPattern, createAssignment, calls: { createPattern, createAssignment, ...overrides } as WorkHoursCalls };
}

describe("AC123: the quick form sends two pattern creates and two assignment creates", () => {
    it("builds one pattern body and one assignment body per target, in group order", () => {
        const request = toWorkHoursRequest(twoGroups(), FORM_KEY);

        expect(request.groups.map((group) => [group.pattern.name, group.assignments.length])).toEqual([["Kantor", 1], ["Toko A", 1]]);
        const monday = request.groups[0]?.pattern.days?.find((day) => day.weekday === 1);
        expect(monday).toMatchObject({ start_time: "09:00", end_time: "17:30", break_minutes: 45, break_paid: true });
        expect(request.groups[0]?.pattern.days?.find((day) => day.weekday === 6)).toMatchObject({ is_day_off: true });
        const sunday = request.groups[1]?.pattern.days?.find((day) => day.weekday === 7);
        expect(sunday).toMatchObject({ is_day_off: false, start_time: "10:00", end_time: "19:00", break_minutes: 60, break_paid: false });
        expect(request.groups[0]?.assignments[0]).toMatchObject({ target_id: null, body: { target_level: "COMPANY", valid_from: "2027-03-12" } });
        expect(request.groups[1]?.assignments[0]).toMatchObject({ target_id: LOCATION_A, body: { target_level: "LOCATION", target_id: LOCATION_A } });
    });

    it("calls the pattern create, then the assignment create of each group, with the pattern id of the answer", async () => {
        const { calls, createPattern, createAssignment } = fakeCalls();

        const result = await runWorkHours(calls, toWorkHoursRequest(twoGroups(), FORM_KEY));

        expect(createPattern).toHaveBeenCalledTimes(2);
        expect(createAssignment).toHaveBeenCalledTimes(2);
        expect(createAssignment.mock.calls.map(([body]) => body.pattern_id)).toEqual(["pattern-1", "pattern-3"]);
        expect(result.groups.every((group) => group.pattern.ok && group.targets.every((target) => target.ok))).toBe(true);
    });

    it("a Saturday row with other hours keeps its own hours in the same pattern", () => {
        const values = twoGroups();
        const group = values.groups[0]!;
        group.rows = [
            { week_no: 1, weekdays: [1, 2, 3, 4, 5], periods: [{ start_time: "09:00", end_time: "17:30", break_minutes: 45, break_paid: true }] },
            { week_no: 1, weekdays: [6], periods: [{ start_time: "09:00", end_time: "15:30", break_minutes: 30, break_paid: false }] },
        ];

        const days = toWorkHoursRequest(values, FORM_KEY).groups[0]?.pattern.days;

        expect(days?.find((day) => day.weekday === 6)).toMatchObject({ is_day_off: false, end_time: "15:30", break_minutes: 30 });
    });
});

describe("AC124: the retry sends the same keys and creates the pattern once", () => {
    it("derives the same key for the same body and another key for a changed body", () => {
        expect(deriveKey(FORM_KEY, "0", "pattern", "{}")).toBe(deriveKey(FORM_KEY, "0", "pattern", "{}"));
        expect(deriveKey(FORM_KEY, "0", "pattern", "{}")).not.toBe(deriveKey(FORM_KEY, "0", "pattern", "{\"a\":1}"));
        expect(deriveKey(FORM_KEY, "0", "pattern", "{}")).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
    });

    it("a failed assignment leaves group 1 created and group 2 with a pattern but no assignment", async () => {
        const { calls } = fakeCalls({
            createAssignment: vi
                .fn()
                .mockResolvedValueOnce(ok({ id: "assignment-1" }))
                .mockResolvedValueOnce(refused(409, "ASSIGNMENT_OVERLAP", "Periode bertabrakan")),
        });

        const result = await runWorkHours(calls, toWorkHoursRequest(twoGroups(), FORM_KEY));

        expect(result.groups[0]).toMatchObject({ pattern: { ok: true }, targets: [{ ok: true }] });
        expect(result.groups[1]).toMatchObject({ pattern: { ok: true }, targets: [{ ok: false, status: 409, code: "ASSIGNMENT_OVERLAP" }] });
    });

    it("the retry skips the finished group, skips the pattern of the other group, and sends the failed target once", async () => {
        const first = fakeCalls({
            createAssignment: vi
                .fn()
                .mockResolvedValueOnce(ok({ id: "assignment-1" }))
                .mockResolvedValueOnce(refused(409, "ASSIGNMENT_OVERLAP", "Periode bertabrakan")),
        });
        const request = toWorkHoursRequest(twoGroups(), FORM_KEY);
        const previous = await runWorkHours(first.calls, request);

        const fixed = twoGroups();
        fixed.groups[1]!.valid_from = "2027-03-15";
        const second = fakeCalls();
        await runWorkHours(second.calls, retryRequest(toWorkHoursRequest(fixed, FORM_KEY), previous));

        expect(second.createPattern).not.toHaveBeenCalled();
        expect(second.createAssignment).toHaveBeenCalledTimes(1);
        expect(second.createAssignment.mock.calls[0]?.[0]).toMatchObject({ target_id: LOCATION_A, valid_from: "2027-03-15" });
    });

    it("the same retry body sends the same keys as the first try", async () => {
        const first = fakeCalls();
        const request = toWorkHoursRequest(twoGroups(), FORM_KEY);
        await runWorkHours(first.calls, request);
        const second = fakeCalls();
        await runWorkHours(second.calls, request);

        expect(second.createPattern.mock.calls.map(([body]) => body.idempotency_key)).toEqual(first.createPattern.mock.calls.map(([body]) => body.idempotency_key));
    });

    it("a failed pattern create gives every target of the group the same cause", async () => {
        const { calls, createAssignment } = fakeCalls({ createPattern: vi.fn().mockResolvedValue(refused(422, "VALIDATION_FAILED", "Nama sudah dipakai")) });

        const result = await runWorkHours(calls, toWorkHoursRequest({ company_id: COMPANY, groups: [store()] }, FORM_KEY));

        expect(createAssignment).not.toHaveBeenCalled();
        expect(result.groups[0]).toMatchObject({ pattern: { ok: false, status: 422 }, targets: [{ ok: false, message: "Nama sudah dipakai" }] });
    });
});

describe("AC125: defaults", () => {
    it("a new group shows the default break from the Settings value", () => {
        const values = workHoursDefaults(COMPANY, BREAK_60, "2027-03-12");

        expect(values.groups[0]?.rows[0]).toMatchObject({ weekdays: [1, 2, 3, 4, 5], periods: [{ break_minutes: 60, break_paid: false }] });
        expect(values.groups[0]?.valid_from).toBe("2027-03-12");
    });

    it("holds no business value of its own while the default is unknown", () => {
        expect(emptyHoursRow([1], undefined).periods[0]).toMatchObject({ break_minutes: 0, break_paid: false });
    });
});

describe("weekday chips and the resolver", () => {
    it("a weekday belongs to one row only", () => {
        const rows = [emptyHoursRow([1, 2, 3, 4, 5], BREAK_60), emptyHoursRow([], BREAK_60)];

        const next = toggleWeekday(rows, 1, 5);

        expect(next.map((row) => row.weekdays)).toEqual([[1, 2, 3, 4], [5]]);
        expect(freeWeekdays(next)).toEqual([6, 7]);
    });

    it("shows an issue of a work day on the row that holds the day", async () => {
        const values = twoGroups();
        values.groups[0]!.rows[0]!.periods[0]!.end_time = "";

        const result = await workHoursResolver(FORM_KEY)(values, undefined, { fields: {}, shouldUseNativeValidation: false });

        expect(result.errors).toMatchObject({ groups: [{ rows: [{ periods: [{ start_time: { message: "Jam mulai dan jam selesai wajib diisi" } }] }] }] });
    });

    it("refuses a missing target for a level that needs one", async () => {
        const values = twoGroups();
        values.groups[1]!.target_ids = [];

        const result = await workHoursResolver(FORM_KEY)(values, undefined, { fields: {}, shouldUseNativeValidation: false });

        expect(result.errors).toMatchObject({ groups: [undefined, { target_ids: { message: "Pilih minimal satu target" } }] });
    });
});

describe("BR61: alternating weeks", () => {
    const alternating = (): WorkHoursValues => {
        const values = twoGroups();
        const group = values.groups[0]!;
        group.cycle_weeks = 2;
        group.cycle_anchor = "2027-03-15";
        group.rows = setCycleWeeks(group.rows, 2);
        group.rows[1]!.weekdays = [1, 2, 3];
        return values;
    };

    it("a new week starts as a copy of week 1 and a dropped week leaves no rows", () => {
        const rows = setCycleWeeks(office().rows, 3);

        expect(rows.map((row) => [row.week_no, row.weekdays.length])).toEqual([[1, 5], [2, 5], [3, 5]]);
        expect(setCycleWeeks(rows, 1).map((row) => row.week_no)).toEqual([1]);
    });

    it("sends the cycle weeks, the anchor, and 7 days for each week with its week number", () => {
        const pattern = toWorkHoursRequest(alternating(), FORM_KEY).groups[0]?.pattern;

        expect(pattern).toMatchObject({ cycle_weeks: 2, cycle_anchor: "2027-03-15" });
        expect(pattern?.days).toHaveLength(14);
        expect(pattern?.days?.filter((day) => day.week_no === 2 && !day.is_day_off).map((day) => day.weekday)).toEqual([1, 2, 3]);
        expect(pattern?.days?.filter((day) => day.week_no === 1 && !day.is_day_off).map((day) => day.weekday)).toEqual([1, 2, 3, 4, 5]);
    });

    it("a pattern of one week sends no anchor", () => {
        expect(toWorkHoursRequest(twoGroups(), FORM_KEY).groups[0]?.pattern).toMatchObject({ cycle_weeks: 1, cycle_anchor: null });
    });

    it("copies week 1 into another week", () => {
        const values = alternating();

        const rows = copyWeek(values.groups[0]!.rows, 1, 2);

        expect(rows.filter((row) => row.week_no === 2).map((row) => row.weekdays)).toEqual([[1, 2, 3, 4, 5]]);
    });

    it("a weekday is free in one week and taken in another", () => {
        const rows = alternating().groups[0]!.rows;

        expect(freeWeekdays(rows, 1)).toEqual([6, 7]);
        expect(freeWeekdays(rows, 2)).toEqual([4, 5, 6, 7]);
        expect(toggleWeekday(rows, 1, 1).find((row) => row.week_no === 1)?.weekdays).toEqual([1, 2, 3, 4, 5]);
    });

    it("finds the Monday on or after a date and asks before it drops a filled week", () => {
        expect([mondayOnOrAfter("2027-03-12"), mondayOnOrAfter("2027-03-15"), mondayOnOrAfter("2027-03-14")]).toEqual(["2027-03-15", "2027-03-15", "2027-03-15"]);
        const rows = alternating().groups[0]!.rows;
        expect(hasFilledOtherWeek(rows)).toBe(true);
        expect(hasFilledOtherWeek(setCycleWeeks(office().rows, 2))).toBe(false);
    });

    it("refuses an anchor that is not a Monday and shows it on the anchor field", async () => {
        const values = alternating();
        values.groups[0]!.cycle_anchor = "2027-03-16";

        const result = await workHoursResolver(FORM_KEY)(values, undefined, { fields: {}, shouldUseNativeValidation: false });

        expect(result.errors).toMatchObject({ groups: [{ cycle_anchor: { message: "Tanggal minggu ke-1 harus hari Senin" } }] });
    });
});

describe("Duplikat: a pattern becomes the first group", () => {
    it("groups the days that share their hours and adds Salinan to the name", () => {
        const group = patternToGroup(patternOf({ versions: [versionOf()] }), BREAK_60, "2027-03-12");

        expect(group.name).toBe("Pola Kerja (Salinan)");
        expect(group.valid_from).toBe("2027-03-12");
        expect(group.rows.map((row) => [row.weekdays, row.periods.map((period) => period.end_time)])).toEqual([
            [[1], ["17:30"]],
            [[2, 3, 4, 5], ["17:00"]],
        ]);
    });

    it("copies the weeks, the anchor, and the periods of an alternating split-shift pattern", () => {
        const days = (week: number, periods: [string, string][]) =>
            [1, 2, 3, 4, 5, 6, 7].flatMap((weekday) =>
                weekday > 5
                    ? [{ ...fixedDays()[5]!, weekday, week_no: week, period_no: 1 }]
                    : periods.map(([start, end], index) => ({ ...fixedDays()[0]!, weekday, week_no: week, period_no: index + 1, start_time: start, end_time: end, break_minutes: 0, break_paid: false })),
            );
        const version = versionOf({ cycle_weeks: 2, cycle_anchor: "2027-03-15", days: [...days(1, [["07:00", "11:00"], ["17:00", "21:00"]]), ...days(2, [["09:00", "17:00"]])] });

        const group = patternToGroup(patternOf({ versions: [version] }), BREAK_60, "");

        expect(group).toMatchObject({ cycle_weeks: 2, cycle_anchor: "2027-03-15" });
        expect(group.rows.map((row) => [row.week_no, row.weekdays, row.periods.length])).toEqual([[1, [1, 2, 3, 4, 5], 2], [2, [1, 2, 3, 4, 5], 1]]);
    });

    it("copies the shifts of a shift pattern and skips a cancelled version", () => {
        const shift = shiftOf();
        const cancelled = versionOf({ version_no: 2, status: "CANCELLED" });
        const group = patternToGroup(patternOf({ pattern_type: "SHIFT", versions: [versionOf({ days: [], shifts: [shift] }), cancelled] }), undefined, "");

        expect(group.pattern_type).toBe("SHIFT");
        expect(group.shifts.map((entry) => [entry.code, entry.start_time, entry.break_minutes])).toEqual([["III", "13:00", 60]]);
    });

    it("offers Duplikat for Tetap and Shift only", () => {
        expect([canDuplicate("FIXED"), canDuplicate("SHIFT"), canDuplicate("FLEXIBLE")]).toEqual([true, true, false]);
    });

    it("keeps a valid link value and drops a bad one", () => {
        const id = "11111111-1111-4111-8111-111111111111";

        expect(validatePatternNewSearch({ salin: id })).toEqual({ salin: id });
        expect(validatePatternNewSearch({ salin: "x", form: "lanjutan" })).toEqual({ form: "lanjutan" });
    });
});

describe("BR62: periods of one day", () => {
    const split = (): WorkHoursValues => {
        const values = twoGroups();
        values.groups[0]!.rows[0]!.periods = [
            { start_time: "07:00", end_time: "11:00", break_minutes: 0, break_paid: false },
            { start_time: "17:00", end_time: "21:00", break_minutes: 0, break_paid: false },
        ];
        return values;
    };

    it("sends one day row for each period with its period number", () => {
        const days = toWorkHoursRequest(split(), FORM_KEY).groups[0]?.pattern.days ?? [];
        const monday = days.filter((day) => day.weekday === 1);

        expect(monday.map((day) => [day.period_no, day.start_time, day.end_time])).toEqual([[1, "07:00", "11:00"], [2, "17:00", "21:00"]]);
        expect(days.filter((day) => day.weekday === 6)).toHaveLength(1);
    });

    it("shows an overlap on the later period", async () => {
        const values = split();
        values.groups[0]!.rows[0]!.periods[1]!.start_time = "10:00";

        const result = await workHoursResolver(FORM_KEY)(values, undefined, { fields: {}, shouldUseNativeValidation: false });

        expect(result.errors).toMatchObject({
            groups: [{ rows: [{ periods: [undefined, { start_time: { message: "Periode harus mulai setelah periode sebelumnya selesai" } }] }] }],
        });
    });
});

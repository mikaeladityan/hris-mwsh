import { describe, expect, it } from "vitest";
import {
    emptyDay,
    KEY_PLACEHOLDER,
    patternFormDefaults,
    PatternFormSchema,
    shiftsForType,
    toPatternCreateCommand,
    type PatternFormValues,
} from "@/features/schedule/pattern-form.values";

const COMPANY = "11111111-1111-4111-8111-111111111111";

const base = (over: Partial<PatternFormValues>): PatternFormValues => ({
    ...patternFormDefaults(),
    name: "Pola Kerja",
    company_id: COMPANY,
    valid_from: "2027-01-04",
    ...over,
});

const weekdays = (fill: (weekday: number) => Partial<ReturnType<typeof emptyDay>>) =>
    [1, 2, 3, 4, 5, 6, 7].map((weekday) => ({ ...emptyDay(weekday), ...fill(weekday) }));

describe("patternFormDefaults", () => {
    it("starts as a fixed pattern with seven days, Saturday and Sunday off, and no shift rows", () => {
        const defaults = patternFormDefaults();
        expect(defaults.pattern_type).toBe("FIXED");
        expect(defaults.days?.map((day) => [day.weekday, day.is_day_off])).toEqual([[1, false], [2, false], [3, false], [4, false], [5, false], [6, true], [7, true]]);
        expect(defaults.shifts).toEqual([]);
        expect(defaults.idempotency_key).toBe(KEY_PLACEHOLDER);
    });
});

describe("shiftsForType", () => {
    it("gives type Shift one empty row and any other type none", () => {
        expect(shiftsForType("SHIFT", [])).toHaveLength(1);
        expect(shiftsForType("SHIFT", undefined)).toHaveLength(1);
        expect(shiftsForType("FIXED", [{ code: "I" } as never])).toEqual([]);
        expect(shiftsForType("FLEXIBLE", undefined)).toEqual([]);
    });

    it("keeps the rows that the user already filled when the type stays Shift", () => {
        const rows = [{ ...shiftsForType("SHIFT", [])[0]!, code: "III" }];
        expect(shiftsForType("SHIFT", rows)).toBe(rows);
    });
});

describe("toPatternCreateCommand (AC1)", () => {
    it("sends Monday 09:00 to 17:30 with a paid break of 45 minutes as entered, and drops the key", () => {
        const values = base({
            days: weekdays((weekday) => (weekday === 1 ? { start_time: "09:00", end_time: "17:30", break_minutes: 45, break_paid: true } : weekday <= 5 ? { start_time: "09:00", end_time: "17:00" } : {})),
        });
        const command = toPatternCreateCommand(values);
        expect(command).not.toHaveProperty("idempotency_key");
        expect(command).toMatchObject({ name: "Pola Kerja", company_id: COMPANY, pattern_type: "FIXED", valid_from: "2027-01-04" });
        expect(command.days?.[0]).toMatchObject({ weekday: 1, is_day_off: false, start_time: "09:00", end_time: "17:30", break_minutes: 45, break_paid: true });
        expect(command.days?.[5]).toMatchObject({ weekday: 6, is_day_off: true, start_time: null, end_time: null });
        expect(command).not.toHaveProperty("shifts");
    });
});

describe("PatternFormSchema (AC2, AC3)", () => {
    it("AC2: refuses a flexible latest start before the earliest start at that field", () => {
        const values = base({
            pattern_type: "FLEXIBLE",
            days: weekdays((weekday) =>
                weekday === 1
                    ? { earliest_start: "09:00", latest_start: "08:00", core_start: "10:00", core_end: "15:00", min_work_minutes: 480 }
                    : { is_day_off: true },
            ),
        });
        const result = PatternFormSchema.safeParse(values);
        expect(result.success).toBe(false);
        expect(result.error?.issues.map((issue) => issue.path.join("."))).toContain("days.0.latest_start");
    });

    it("AC3: accepts shift III 13:00 to 22:00 and shift N 22:00 to 06:00 that ends the next day", () => {
        const values = base({
            pattern_type: "SHIFT",
            shifts: [
                { code: "III", name: "Shift III", start_time: "13:00", end_time: "22:00", ends_next_day: false, break_minutes: 60, break_paid: false },
                { code: "N", name: "Shift Malam", start_time: "22:00", end_time: "06:00", ends_next_day: true, break_minutes: 60, break_paid: false },
            ],
        });
        const command = toPatternCreateCommand(values);
        expect(command.shifts?.map((shift) => [shift.code, shift.start_time, shift.end_time, shift.ends_next_day])).toEqual([
            ["III", "13:00", "22:00", false],
            ["N", "22:00", "06:00", true],
        ]);
        expect(command).not.toHaveProperty("days");
    });

    it("AC3: refuses a shift that ends before it starts without the next-day flag, at the end field", () => {
        const values = base({
            pattern_type: "SHIFT",
            shifts: [{ code: "N", name: "Shift Malam", start_time: "22:00", end_time: "06:00", ends_next_day: false, break_minutes: 60, break_paid: false }],
        });
        const result = PatternFormSchema.safeParse(values);
        expect(result.success).toBe(false);
        expect(result.error?.issues.map((issue) => issue.path.join("."))).toContain("shifts.0.end_time");
    });

    it("refuses a shift pattern without a shift", () => {
        const result = PatternFormSchema.safeParse(base({ pattern_type: "SHIFT", shifts: [] }));
        expect(result.success).toBe(false);
        expect(result.error?.issues.map((issue) => issue.path.join("."))).toContain("shifts");
    });
});

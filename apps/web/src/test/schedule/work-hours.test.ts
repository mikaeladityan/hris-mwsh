import { describe, expect, it, vi } from "vitest";
import type { BffResult } from "@/lib/bff-result";
import type { RequestScheduleAssignmentCreateDTO, RequestSchedulePatternCreateDTO } from "@/lib/contract-types";
import { retryRequest } from "@/features/schedule/work-hours.result";
import { deriveKey, runWorkHours, type WorkHoursCalls } from "@/features/schedule/work-hours.run";
import {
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
    rows: [{ weekdays: [1, 2, 3, 4, 5], start_time: "09:00", end_time: "17:30", break_minutes: 45, break_paid: true }],
    shifts: [],
    target_level: "COMPANY",
    target_ids: [],
    valid_from: "2027-03-12",
});
const store = (): WorkHoursValues["groups"][number] => ({
    name: "Toko A",
    pattern_type: "FIXED",
    rows: [{ weekdays: [1, 2, 3, 4, 5, 6, 7], start_time: "10:00", end_time: "19:00", break_minutes: 60, break_paid: false }],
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
            { weekdays: [1, 2, 3, 4, 5], start_time: "09:00", end_time: "17:30", break_minutes: 45, break_paid: true },
            { weekdays: [6], start_time: "09:00", end_time: "15:30", break_minutes: 30, break_paid: false },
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

        expect(values.groups[0]?.rows[0]).toMatchObject({ weekdays: [1, 2, 3, 4, 5], break_minutes: 60, break_paid: false });
        expect(values.groups[0]?.valid_from).toBe("2027-03-12");
    });

    it("holds no business value of its own while the default is unknown", () => {
        expect(emptyHoursRow([1], undefined)).toMatchObject({ break_minutes: 0, break_paid: false });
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
        values.groups[0]!.rows[0]!.end_time = "";

        const result = await workHoursResolver(FORM_KEY)(values, undefined, { fields: {}, shouldUseNativeValidation: false });

        expect(result.errors).toMatchObject({ groups: [{ rows: [{ start_time: { message: "Jam mulai dan jam selesai wajib diisi" } }] }] });
    });

    it("refuses a missing target for a level that needs one", async () => {
        const values = twoGroups();
        values.groups[1]!.target_ids = [];

        const result = await workHoursResolver(FORM_KEY)(values, undefined, { fields: {}, shouldUseNativeValidation: false });

        expect(result.errors).toMatchObject({ groups: [undefined, { target_ids: { message: "Pilih minimal satu target" } }] });
    });
});

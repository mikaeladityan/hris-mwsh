import { describe, expect, it } from "vitest";
import { newAttemptKey } from "@/features/schedule/attempt-key";
import { parseWorkHoursInput, WORK_HOURS_MAX_GROUPS, WORK_HOURS_MAX_TARGETS } from "@/features/schedule/work-hours.input";

// T72: the findings of the frontend security review of the UX delta, each with its test (FS10, FS12, FS01 amplification).

describe("FS10, FS12: the key of a write attempt follows the payload", () => {
    it("the same payload keeps its key, so a resend after a lost answer reuses it", () => {
        const attempt = newAttemptKey();

        expect(attempt.keyFor({ id: "a", reason: "x" })).toBe(attempt.keyFor({ id: "a", reason: "x" }));
    });

    it("a changed payload gets a new key, so one key never carries two bodies", () => {
        const attempt = newAttemptKey();

        expect(attempt.keyFor({ reason: "x" })).not.toBe(attempt.keyFor({ reason: "y" }));
    });

    it("a reset after a success starts the next attempt with a new key, also for the same payload", () => {
        const attempt = newAttemptKey();
        const first = attempt.keyFor({ id: "a" });

        attempt.reset();

        expect(attempt.keyFor({ id: "a" })).not.toBe(first);
        expect(attempt.keyFor({ id: "a" })).toMatch(/^[0-9a-f-]{36}$/);
    });

    it("two attempts never share a key", () => {
        expect(newAttemptKey().keyFor({})).not.toBe(newAttemptKey().keyFor({}));
    });
});

describe("the validator of the quick form server function", () => {
    const group = (index: number, targets = 1) => ({ group_index: index, pattern_id: null, pattern: {}, assignments: Array.from({ length: targets }, (_, n) => ({ target_id: `t${n}`, body: {} })) });
    const request = (groups: unknown[], formKey: unknown = "11111111-1111-4111-8111-111111111111") => ({ form_key: formKey, groups });

    it("accepts a body within the limits", () => {
        const body = request([group(0), group(1, WORK_HOURS_MAX_TARGETS)]);

        expect(parseWorkHoursInput(body).groups).toHaveLength(2);
    });

    it("refuses more groups than the form allows, so the server never loops over a huge body", () => {
        const groups = Array.from({ length: WORK_HOURS_MAX_GROUPS + 1 }, (_, index) => group(index % WORK_HOURS_MAX_GROUPS));

        expect(() => parseWorkHoursInput(request(groups))).toThrow(/groups/);
    });

    it("refuses too many targets in one group", () => {
        expect(() => parseWorkHoursInput(request([group(0, WORK_HOURS_MAX_TARGETS + 1)]))).toThrow(/assignments/);
    });

    it.each([
        ["no body", undefined],
        ["a string", "x"],
        ["no groups", request([])],
        ["groups that are not a list", { form_key: "k", groups: "x" }],
        ["a missing form key", request([group(0)], "")],
        ["a form key that is not text", request([group(0)], 5)],
        ["a group index that is not a whole number", request([{ ...group(0), group_index: 1.5 }])],
        ["a negative group index", request([{ ...group(0), group_index: -1 }])],
        ["a group that is not an object", request(["x"])],
    ])("refuses %s", (_name, body) => {
        expect(() => parseWorkHoursInput(body)).toThrow();
    });
});

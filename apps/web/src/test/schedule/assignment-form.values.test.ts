import { describe, expect, it } from "vitest";
import {
    assignmentFormDefaults,
    AssignmentFormSchema,
    toAssignmentCreateCommand,
    type AssignmentFormValues,
} from "@/features/schedule/assignment-form.values";

const PATTERN = "22222222-2222-4222-8222-222222222222";
const LOCATION = "33333333-3333-4333-8333-333333333333";

const base = (over: Partial<AssignmentFormValues> = {}): AssignmentFormValues => ({
    ...assignmentFormDefaults(),
    pattern_id: PATTERN,
    target_level: "LOCATION",
    target_id: LOCATION,
    valid_from: "2027-02-01",
    ...over,
});

const pathsOf = (values: AssignmentFormValues) => AssignmentFormSchema.safeParse(values).error?.issues.map((issue) => issue.path.join(".")) ?? [];

describe("assignmentFormDefaults", () => {
    it("starts at level Lokasi with no pattern, target, or dates", () => {
        expect(assignmentFormDefaults()).toMatchObject({ pattern_id: "", target_level: "LOCATION", target_id: "", valid_from: "", valid_until: "" });
    });
});

describe("AssignmentFormSchema (BR3)", () => {
    it("accepts a location assignment with an open end", () => {
        expect(AssignmentFormSchema.safeParse(base()).success).toBe(true);
    });

    it("needs a target for every level except Perusahaan", () => {
        expect(pathsOf(base({ target_id: "" }))).toEqual(["target_id"]);
    });

    it("refuses a target for level Perusahaan", () => {
        expect(pathsOf(base({ target_level: "COMPANY", target_id: LOCATION }))).toEqual(["target_id"]);
        expect(AssignmentFormSchema.safeParse(base({ target_level: "COMPANY", target_id: "" })).success).toBe(true);
    });

    it("needs a start date", () => {
        expect(pathsOf(base({ valid_from: "" }))).toContain("valid_from");
    });

    it("refuses an end date that is not after the start date", () => {
        expect(pathsOf(base({ valid_until: "2027-02-01" }))).toEqual(["valid_until"]);
        expect(pathsOf(base({ valid_until: "2027-01-31" }))).toEqual(["valid_until"]);
        expect(AssignmentFormSchema.safeParse(base({ valid_until: "2027-02-02" })).success).toBe(true);
    });
});

describe("toAssignmentCreateCommand (AC4)", () => {
    it("sends the pattern, level, target, and dates as entered, and drops the key", () => {
        const command = toAssignmentCreateCommand(base({ valid_until: "2027-06-01" }));
        expect(command).toEqual({ pattern_id: PATTERN, target_level: "LOCATION", target_id: LOCATION, valid_from: "2027-02-01", valid_until: "2027-06-01" });
        expect(command).not.toHaveProperty("idempotency_key");
    });

    it("sends null for an empty target and an empty end date", () => {
        expect(toAssignmentCreateCommand(base({ target_level: "COMPANY", target_id: "", valid_until: "" }))).toMatchObject({
            target_level: "COMPANY",
            target_id: null,
            valid_until: null,
        });
    });
});

// The verification form (overtime ui.md → Forms; BR8, AC26): the reason is required when the value differs from the proposal and
// for every correction of an earlier verification. The wire body carries the revision that the page loaded.
import { describe, expect, it } from "vitest";
import { toVerifyBody, verifyFormDefaults, verifyFormSchema } from "@/features/overtime/overtime-verify.values";

const REASON = "Istirahat tidak tercatat di mesin";

describe("verifyFormDefaults", () => {
    it("starts at the proposal for the first verification and at the current value for a correction", () => {
        expect(verifyFormDefaults({ proposed_minutes: 90, verified_minutes: null })).toEqual({ verified_minutes: "90", reason: "" });
        expect(verifyFormDefaults({ proposed_minutes: 90, verified_minutes: 60 })).toEqual({ verified_minutes: "60", reason: "" });
    });

    it("keeps a verified value of 0 minutes as the start of a correction, not the proposal (BR8, tofe-r1-s43-F1)", () => {
        expect(verifyFormDefaults({ proposed_minutes: 90, verified_minutes: 0 })).toEqual({ verified_minutes: "0", reason: "" });
    });
});

describe("verifyFormSchema", () => {
    it("VerifyFormRevision_AC26: a first verification at the proposal needs no reason", () => {
        expect(verifyFormSchema(90, 0).safeParse({ verified_minutes: "90", reason: "" }).success).toBe(true);
    });

    it("VerifyFormRevision_AC26: a value below the proposal needs a reason of 10 characters", () => {
        const schema = verifyFormSchema(90, 0);
        const missing = schema.safeParse({ verified_minutes: "60", reason: "" });
        expect(missing.success).toBe(false);
        expect(missing.error?.issues[0]?.path).toEqual(["reason"]);
        expect(schema.safeParse({ verified_minutes: "60", reason: "pendek" }).success).toBe(false);
        expect(schema.safeParse({ verified_minutes: "60", reason: REASON }).success).toBe(true);
    });

    it("VerifyFormRevision_AC26: a correction needs a reason, also when the value goes back up to the proposal", () => {
        const schema = verifyFormSchema(90, 2);
        expect(schema.safeParse({ verified_minutes: "90", reason: "" }).success).toBe(false);
        expect(schema.safeParse({ verified_minutes: "90", reason: REASON }).success).toBe(true);
    });

    it("refuses a value above the proposal, a fraction, a negative, and an empty value", () => {
        const schema = verifyFormSchema(90, 0);
        for (const value of ["91", "1.5", "-1", "", "abc"]) {
            const result = schema.safeParse({ verified_minutes: value, reason: REASON });
            expect(result.success, value).toBe(false);
            expect(result.error?.issues[0]?.path, value).toEqual(["verified_minutes"]);
        }
        expect(schema.safeParse({ verified_minutes: "0", reason: REASON }).success).toBe(true);
    });
});

describe("toVerifyBody", () => {
    it("sends the minutes as a number and the loaded revision; no reason when the text is empty", () => {
        expect(toVerifyBody({ verified_minutes: "90", reason: "  " }, 0)).toEqual({ verified_minutes: 90, expected_revision: 0 });
        expect(toVerifyBody({ verified_minutes: "60", reason: ` ${REASON} ` }, 3)).toEqual({ verified_minutes: 60, reason: REASON, expected_revision: 3 });
    });
});

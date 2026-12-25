import { describe, expect, it } from "vitest";
import { DeclineFormSchema, toDeclineBody } from "@/features/overtime/overtime-decline.values";

describe("DeclineFormSchema", () => {
    it("accepts an empty note and a note of 1 to 500 characters", () => {
        expect(DeclineFormSchema.safeParse({ note: "" }).success).toBe(true);
        expect(DeclineFormSchema.safeParse({ note: "   " }).success).toBe(true);
        expect(DeclineFormSchema.safeParse({ note: "Ada acara keluarga" }).success).toBe(true);
    });

    it("refuses a note over 500 characters with an Indonesian message", () => {
        const result = DeclineFormSchema.safeParse({ note: "x".repeat(501) });
        expect(result.success).toBe(false);
        expect(result.success ? "" : result.error.issues[0]?.message).toBe("Catatan maksimal 500 karakter");
    });
});

describe("toDeclineBody", () => {
    it("sends the loaded version, and the note only when one is typed", () => {
        expect(toDeclineBody({ note: "" }, 4)).toEqual({ expected_version: 4 });
        expect(toDeclineBody({ note: "  " }, 4)).toEqual({ expected_version: 4 });
        expect(toDeclineBody({ note: " Ada acara " }, 4)).toEqual({ expected_version: 4, note: "Ada acara" });
    });
});

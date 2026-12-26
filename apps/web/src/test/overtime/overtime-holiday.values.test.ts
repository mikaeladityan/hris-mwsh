// The holiday work decision (overtime ui.md → Forms; BR11): `REFUSE` needs a note of 10 to 500 characters, `APPROVE` takes an
// optional note. The body carries the `proposal_revision` that the row showed.
import { describe, expect, it } from "vitest";
import { formatHolidayUnits } from "@/features/overtime/overtime.format";
import { holidayDecisionSchema, toHolidayDecisionBody } from "@/features/overtime/overtime-holiday.values";

describe("holidayDecisionSchema", () => {
    it("REFUSE needs a note of at least 10 characters", () => {
        const schema = holidayDecisionSchema("REFUSE");
        expect(schema.safeParse({ note: "" }).success).toBe(false);
        expect(schema.safeParse({ note: "terlalu" }).success).toBe(false);
        expect(schema.safeParse({ note: "Tidak ada bukti kerja" }).success).toBe(true);
        expect(schema.safeParse({ note: "a".repeat(501) }).success).toBe(false);
    });

    it("APPROVE takes an empty note or a note of 1 to 500 characters", () => {
        const schema = holidayDecisionSchema("APPROVE");
        expect(schema.safeParse({ note: "" }).success).toBe(true);
        expect(schema.safeParse({ note: "ok" }).success).toBe(true);
        expect(schema.safeParse({ note: "a".repeat(501) }).success).toBe(false);
    });
});

describe("toHolidayDecisionBody", () => {
    it("sends the decision and the revision; an empty note is left out", () => {
        expect(toHolidayDecisionBody("APPROVE", { note: " " }, 4)).toEqual({ decision: "APPROVE", expected_proposal_revision: 4 });
        expect(toHolidayDecisionBody("REFUSE", { note: " Tidak ada bukti kerja " }, 2)).toEqual({
            decision: "REFUSE",
            expected_proposal_revision: 2,
            note: "Tidak ada bukti kerja",
        });
    });
});

describe("formatHolidayUnits", () => {
    it("shows half days as days: 1 hari, 0,5 hari, 0 hari", () => {
        expect(formatHolidayUnits(2)).toBe("1 hari");
        expect(formatHolidayUnits(1)).toBe("0,5 hari");
        expect(formatHolidayUnits(0)).toBe("0 hari");
    });
});

import { describe, expect, it } from "vitest";
import { formatCalendarDate } from "@/lib/utils";

describe("formatCalendarDate", () => {
    it("shows a UTC calendar day as dd/MM/yyyy without a time zone shift", () => {
        expect(formatCalendarDate(new Date("2027-03-31T00:00:00.000Z"))).toBe("31/03/2027");
        expect(formatCalendarDate(new Date("2027-01-01T00:00:00.000Z"))).toBe("01/01/2027");
    });

    it("shows a dash for an invalid date", () => {
        expect(formatCalendarDate(new Date("nope"))).toBe("—");
    });
});

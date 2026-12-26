import { describe, expect, it } from "vitest";
import { balanceHint, formatDateRange, formatInstant, formatInstantInZone, formatLongRange, formatUnits } from "@/features/permohonan/permohonan.format";

describe("formatDateRange", () => {
    it("shows one date for a single day and for a missing end", () => {
        expect(formatDateRange("2027-01-05", "2027-01-05")).toBe("5 Jan 2027");
        expect(formatDateRange("2027-01-05", null)).toBe("5 Jan 2027");
    });

    it("joins days of one month", () => {
        expect(formatDateRange("2027-01-11", "2027-01-15")).toBe("11-15 Jan 2027");
    });

    it("keeps both months and years when they differ", () => {
        expect(formatDateRange("2027-01-30", "2027-02-02")).toBe("30 Jan 2027 - 2 Feb 2027");
        expect(formatDateRange("2026-12-30", "2027-01-02")).toBe("30 Des 2026 - 2 Jan 2027");
    });

    it("shows a dash for no date", () => {
        expect(formatDateRange(null, null)).toBe("-");
    });
});

describe("formatLongRange (the dates of a sentence)", () => {
    it("joins days of one month and keeps both months otherwise", () => {
        expect(formatLongRange("2027-01-11", "2027-01-15")).toBe("11 sampai 15 Januari 2027");
        expect(formatLongRange("2027-01-30", "2027-02-02")).toBe("30 Januari 2027 sampai 2 Februari 2027");
        expect(formatLongRange("2027-01-05", null)).toBe("5 Januari 2027");
    });
});

describe("formatUnits (half days, display only)", () => {
    it("divides the server units by two", () => {
        expect(formatUnits(6)).toBe("3 hari");
        expect(formatUnits(1)).toBe("0,5 hari");
    });
});

describe("balanceHint (BR16, the server counts)", () => {
    it("names the available balance and the days of the request", () => {
        expect(balanceHint({ units: 6, available_units: 36, hold_ok: true, attachment_required: false, attachment_allowed: false })).toBe(
            "Sisa saldo 18 hari. Pengajuan ini memakai 3 hari.",
        );
    });

    it("shows the days only for a request that holds no balance", () => {
        expect(balanceHint({ units: 2, available_units: null, hold_ok: true, attachment_required: false, attachment_allowed: false })).toBe(
            "Pengajuan ini memakai 1 hari.",
        );
    });

    it("warns when the hold would exceed the balance", () => {
        expect(balanceHint({ units: 8, available_units: 4, hold_ok: false, attachment_required: false, attachment_allowed: false })).toBe(
            "Sisa saldo 2 hari. Pengajuan ini memakai 4 hari dan melebihi saldo.",
        );
    });
});

describe("formatInstantInZone", () => {
    it("shows the moment in the zone of the record, with the zone label, never the browser zone", () => {
        // One instant, two zones: the browser zone equals at most one of them, so the other proves the zone argument.
        expect(formatInstantInZone("2027-01-05T02:30:00Z", "Asia/Jayapura")).toBe("5 Jan 2027, 11.30 WIT");
        expect(formatInstantInZone("2027-01-05T02:30:00Z", "Asia/Jakarta")).toBe("5 Jan 2027, 09.30 WIB");
    });

    it("rolls the date over in a zone that is a day ahead of UTC", () => {
        expect(formatInstantInZone("2027-01-05T20:00:00Z", "Asia/Makassar")).toBe("6 Jan 2027, 04.00 WITA");
    });

    it("answers a dash for an instant that does not parse", () => {
        expect(formatInstantInZone("not-a-date", "Asia/Jakarta")).toBe("-");
    });
});

describe("formatInstant", () => {
    it("formats a UTC instant as a date and the time of the browser zone (tofe-r1-s59-F3)", () => {
        const zone = process.env.TZ;
        try {
            process.env.TZ = "Asia/Jakarta";
            expect(formatInstant("2027-01-05T02:30:00Z")).toBe("5 Jan 2027, 09.30");
            process.env.TZ = "Asia/Jayapura";
            expect(formatInstant("2027-01-05T02:30:00Z")).toBe("5 Jan 2027, 11.30");
        } finally {
            if (zone === undefined) delete process.env.TZ;
            else process.env.TZ = zone;
        }
    });
});

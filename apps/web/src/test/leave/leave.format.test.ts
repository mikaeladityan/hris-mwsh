// T111, AC4, AC7, AC24: the display helpers of the employee balance tab (leave ui.md → Balance wording, Lapse line).
import { describe, expect, it } from "vitest";
import { ENTRY_KIND_LABELS, BUCKET_LABELS } from "@/features/leave/leave.labels";
import { entryDisplayUnits, expiryLine, formatDays, formatHistoryDate, formatSignedDays } from "@/features/leave/leave.format";
import type { LeaveLedgerEntryDTO } from "@/lib/contract-types";

const entry = (over: Partial<LeaveLedgerEntryDTO>): LeaveLedgerEntryDTO => ({
    id: "5f0c2a4e-3b1d-4c8e-9a47-0d6e1f2b3c4d",
    occurred_on: "2027-01-11",
    kind: "HOLD",
    bucket: "ANNUAL",
    balance_units: 0,
    held_units: 6,
    reference_type: "REQUEST",
    reference_label: "PMH-0001",
    reference_date: "2027-01-20",
    reason: null,
    ...over,
});

describe("formatDays: half-day units to days (BR2)", () => {
    it("divides by 2 and keeps one decimal at most", () => {
        expect(formatDays(36)).toBe("18 hari");
        expect(formatDays(1)).toBe("0,5 hari");
        expect(formatDays(0)).toBe("0 hari");
        expect(formatDays(25)).toBe("12,5 hari");
    });
});

describe("formatSignedDays", () => {
    it("shows an explicit plus for a gain and a minus for a loss", () => {
        expect(formatSignedDays(24)).toBe("+12 hari");
        expect(formatSignedDays(-6)).toBe("-3 hari");
        expect(formatSignedDays(1)).toBe("+0,5 hari");
    });
});

// The amount of a history row. `-6` of a USE is the amount that the entry used; the usable balance of a USE that converts a hold stays the same.
describe("entryDisplayUnits: the amount shown on a history row", () => {
    it("uses the balance change when it is not 0", () => {
        expect(entryDisplayUnits(entry({ kind: "GRANT", balance_units: 24, held_units: 0 }))).toBe(24);
        expect(entryDisplayUnits(entry({ kind: "USE", balance_units: -6, held_units: 0 }))).toBe(-6);
        expect(entryDisplayUnits(entry({ kind: "EXPIRE", balance_units: -10, held_units: 0 }))).toBe(-10);
    });

    it("shows a USE that converts a HOLD as no change: the hold already lowered the usable days (tofe-r1-s9-F1)", () => {
        const hold = entry({ kind: "HOLD", balance_units: 0, held_units: 2 });
        const use = entry({ kind: "USE", balance_units: -2, held_units: -2 });
        expect(formatSignedDays(entryDisplayUnits(hold))).toBe("-1 hari");
        expect(entryDisplayUnits(use)).toBe(0);
        expect(formatSignedDays(entryDisplayUnits(use))).toBe("0 hari");
    });

    it("shows a hold as a loss and a release as a gain", () => {
        expect(entryDisplayUnits(entry({ kind: "HOLD", balance_units: 0, held_units: 6 }))).toBe(-6);
        expect(entryDisplayUnits(entry({ kind: "RELEASE", balance_units: 0, held_units: -6 }))).toBe(6);
    });
});

describe("expiryLine (AC4)", () => {
    it("names the days and the long date of the earliest lapse", () => {
        expect(expiryLine({ bucket: "ANNUAL", expires_on: "2027-09-10", units: 12 })).toBe("6 hari hangus pada 10 September 2027");
    });

    it("returns null when nothing lapses", () => {
        expect(expiryLine(null)).toBeNull();
    });
});

describe("formatHistoryDate", () => {
    it("shows day, short month, and year without a time zone shift", () => {
        expect(formatHistoryDate("2026-03-10")).toBe("10 Mar 2026");
        expect(formatHistoryDate("2027-01-01")).toBe("1 Jan 2027");
    });
});

describe("labels", () => {
    it("names every entry kind and bucket in Indonesian (ui.md → Names)", () => {
        expect(ENTRY_KIND_LABELS.GRANT).toBe("Pemberian");
        expect(ENTRY_KIND_LABELS.HOLD).toBe("Ditahan");
        expect(ENTRY_KIND_LABELS.EXPIRE).toBe("Hangus");
        expect(ENTRY_KIND_LABELS.COMP_CREDIT).toBe("Kredit Cuti Pengganti");
        expect(BUCKET_LABELS.ANNUAL).toBe("Cuti Tahunan");
        expect(BUCKET_LABELS.COMPENSATORY).toBe("Cuti Pengganti");
    });
});

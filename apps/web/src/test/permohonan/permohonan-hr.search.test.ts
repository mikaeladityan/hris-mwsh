// URL state and wire query of the HR list `/permohonan` (permohonan ui.md → HR list, List state in the URL). A value that does
// not fit is dropped: the route never throws on a bad URL (FD04).
import { describe, expect, it } from "vitest";
import { HR_LIST_TAKE, countHrFilters, toHrListQuery, validateHrListSearch } from "@/features/permohonan/permohonan-hr.search";

const GUID = "11111111-1111-4111-8111-111111111111";

describe("validateHrListSearch", () => {
    it("falls back to page 1 for an empty or bad page", () => {
        expect(validateHrListSearch({})).toEqual({ page: 1 });
        expect(validateHrListSearch({ page: "0" })).toEqual({ page: 1 });
        expect(validateHrListSearch({ page: "x" })).toEqual({ page: 1 });
        expect(validateHrListSearch({ page: 4 })).toEqual({ page: 4 });
    });

    it("never reads an array or an object as a page (tofe-r1-s28-F2)", () => {
        expect(validateHrListSearch({ page: [2] })).toEqual({ page: 1 });
        expect(validateHrListSearch({ page: { toString: 0 } })).toEqual({ page: 1 });
    });

    it("keeps a valid take and drops the default and a bad one (tofe-r1-s28-F1)", () => {
        expect(validateHrListSearch({ page: 2, take: "10" })).toEqual({ page: 2, take: 10 });
        expect(validateHrListSearch({ take: 25 })).toEqual({ page: 1 });
        expect(validateHrListSearch({ take: 501 })).toEqual({ page: 1 });
        expect(validateHrListSearch({ take: "x" })).toEqual({ page: 1 });
    });

    it("keeps a known status and kind, and drops an unknown one", () => {
        expect(validateHrListSearch({ status: "APPROVED", kind: "ATTENDANCE" })).toEqual({ page: 1, status: "APPROVED", kind: "ATTENDANCE" });
        expect(validateHrListSearch({ status: "DONE", kind: "OVERTIME_ORDER" })).toEqual({ page: 1 });
    });

    it("keeps a guid employee and drops a bad one", () => {
        expect(validateHrListSearch({ employee_id: GUID })).toEqual({ page: 1, employee_id: GUID });
        expect(validateHrListSearch({ employee_id: "budi" })).toEqual({ page: 1 });
    });

    it("keeps a valid period", () => {
        expect(validateHrListSearch({ from: "2027-01-01", to: "2027-01-31" })).toEqual({ page: 1, from: "2027-01-01", to: "2027-01-31" });
    });

    it("drops a period that is not a date, is reversed, or is longer than 366 days", () => {
        expect(validateHrListSearch({ from: "2027-13-01", to: "2027-01-31" })).toEqual({ page: 1, to: "2027-01-31" });
        expect(validateHrListSearch({ from: "2027-02-01", to: "2027-01-31" })).toEqual({ page: 1 });
        expect(validateHrListSearch({ from: "2026-01-01", to: "2027-06-01" })).toEqual({ page: 1 });
    });

    it("keeps a period of exactly 366 days", () => {
        expect(validateHrListSearch({ from: "2027-01-01", to: "2028-01-01" })).toEqual({ page: 1, from: "2027-01-01", to: "2028-01-01" });
    });
});

describe("toHrListQuery", () => {
    it("sends the page and the fixed take", () => {
        expect(toHrListQuery({ page: 3 })).toEqual({ page: 3, take: HR_LIST_TAKE });
        expect(HR_LIST_TAKE).toBe(25);
    });

    it("sends the take of the URL (tofe-r1-s28-F1)", () => {
        expect(toHrListQuery({ page: 2, take: 10 })).toEqual({ page: 2, take: 10 });
    });

    it("sends each filter that is set", () => {
        expect(toHrListQuery({ page: 1, status: "PENDING", kind: "TIME_OFF", employee_id: GUID, from: "2027-01-01", to: "2027-01-31" })).toEqual({
            page: 1,
            take: 25,
            status: "PENDING",
            kind: "TIME_OFF",
            employee_id: GUID,
            from: "2027-01-01",
            to: "2027-01-31",
        });
    });
});

describe("countHrFilters", () => {
    it("counts the status, kind, employee, and period (the period counts once)", () => {
        expect(countHrFilters({ page: 1 })).toBe(0);
        expect(countHrFilters({ page: 2, status: "PENDING", kind: "TIME_OFF", employee_id: GUID, from: "2027-01-01", to: "2027-01-02" })).toBe(4);
        expect(countHrFilters({ page: 1, to: "2027-01-02" })).toBe(1);
    });
});

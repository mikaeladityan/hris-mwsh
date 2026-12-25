// URL state and wire query of the overtime lists (overtime ui.md → URL state). A value that does not fit is dropped: the route
// never throws on a bad URL (FD04).
import { describe, expect, it } from "vitest";
import { validateMeOrderSearch } from "@/features/overtime/overtime-me.search";
import { ORDER_LIST_TAKE, countOrderFilters, normalizeSearchText, toOrderListQuery, validateOrderListSearch } from "@/features/overtime/overtime-orders.search";

const GUID = "11111111-1111-4111-8111-111111111111";

describe("validateMeOrderSearch", () => {
    it("keeps a known chip and drops the default and an unknown one", () => {
        expect(validateMeOrderSearch({ chip: "to_accept" })).toEqual({ chip: "to_accept" });
        expect(validateMeOrderSearch({ chip: "active" })).toEqual({ chip: "active" });
        expect(validateMeOrderSearch({ chip: "done" })).toEqual({ chip: "done" });
        expect(validateMeOrderSearch({ chip: "all" })).toEqual({});
        expect(validateMeOrderSearch({ chip: "waiting" })).toEqual({});
        expect(validateMeOrderSearch({})).toEqual({});
    });
});

describe("validateOrderListSearch", () => {
    it("falls back to page 1 for an empty or bad page", () => {
        expect(validateOrderListSearch({})).toEqual({ page: 1 });
        expect(validateOrderListSearch({ page: "0" })).toEqual({ page: 1 });
        expect(validateOrderListSearch({ page: "x" })).toEqual({ page: 1 });
        expect(validateOrderListSearch({ page: 3 })).toEqual({ page: 3 });
    });

    it("keeps a known status and day type and drops an unknown one", () => {
        expect(validateOrderListSearch({ status: "APPROVED", day_type: "WEEKLY_REST" })).toEqual({ page: 1, status: "APPROVED", day_type: "WEEKLY_REST" });
        expect(validateOrderListSearch({ status: "DONE", day_type: "HOLIDAY" })).toEqual({ page: 1 });
    });

    it("keeps a guid employee and drops a bad one", () => {
        expect(validateOrderListSearch({ employee_id: GUID })).toEqual({ page: 1, employee_id: GUID });
        expect(validateOrderListSearch({ employee_id: "budi" })).toEqual({ page: 1 });
    });

    it("never keeps the search text in the URL state (FS11, tofe-r1-s16-F1)", () => {
        expect(validateOrderListSearch({ search: "budi" })).toEqual({ page: 1 });
    });

    it("never throws for a page that is an object or an array (tofe-r1-s18-F1)", () => {
        expect(validateOrderListSearch({ page: { toString: 0 } })).toEqual({ page: 1 });
        expect(validateOrderListSearch({ page: [2] })).toEqual({ page: 1 });
    });

    it("normalizes the search field: 2 to 100 characters, trimmed", () => {
        expect(normalizeSearchText("  budi ")).toBe("budi");
        expect(normalizeSearchText("b")).toBeNull();
        expect(normalizeSearchText("x".repeat(101))).toBeNull();
    });

    it("keeps a valid period and drops a reversed or too long one", () => {
        expect(validateOrderListSearch({ from: "2027-01-01", to: "2027-01-31" })).toEqual({ page: 1, from: "2027-01-01", to: "2027-01-31" });
        expect(validateOrderListSearch({ from: "2027-02-01", to: "2027-01-01" })).toEqual({ page: 1 });
        expect(validateOrderListSearch({ from: "2027-01-01", to: "2028-06-01" })).toEqual({ page: 1 });
        expect(validateOrderListSearch({ from: "2027-02-30" })).toEqual({ page: 1 });
        expect(validateOrderListSearch({ to: "2027-03-01" })).toEqual({ page: 1, to: "2027-03-01" });
    });
});

describe("toOrderListQuery", () => {
    it("sends page and take 25, and only the filters that are set", () => {
        expect(toOrderListQuery({ page: 2 })).toEqual({ page: 2, take: ORDER_LIST_TAKE });
        expect(ORDER_LIST_TAKE).toBe(25);
        expect(toOrderListQuery({ page: 1, status: "PENDING", employee_id: GUID, from: "2027-01-01", to: "2027-01-31", day_type: "WORKDAY" }, "budi")).toEqual({
            page: 1,
            take: 25,
            search: "budi",
            status: "PENDING",
            employee_id: GUID,
            from: "2027-01-01",
            to: "2027-01-31",
            day_type: "WORKDAY",
        });
    });
});

describe("countOrderFilters", () => {
    it("counts the dialog filters, the period once, and not the search", () => {
        expect(countOrderFilters({ page: 1 })).toBe(0);
        expect(countOrderFilters({ page: 1, status: "ACTIVE", day_type: "WORKDAY", employee_id: GUID, from: "2027-01-01", to: "2027-01-02" })).toBe(4);
    });
});

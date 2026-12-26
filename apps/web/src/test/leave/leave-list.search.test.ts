// URL state of the backoffice leave lists (leave ui.md → URL state). A value that does not fit is dropped, never thrown.
import { describe, expect, it } from "vitest";
import {
    LEAVE_ADMIN_TAKE,
    toBalanceListQuery,
    toLedgerQuery,
    toRunListQuery,
    validateBalanceListSearch,
    validatePagedSearch,
} from "@/features/leave/leave-list.search";

const GUID = "11111111-1111-4111-8111-111111111111";

describe("validateBalanceListSearch", () => {
    it("falls back to page 1 for an empty or bad page", () => {
        expect(validateBalanceListSearch({})).toEqual({ page: 1 });
        expect(validateBalanceListSearch({ page: "0" })).toEqual({ page: 1 });
        expect(validateBalanceListSearch({ page: "abc" })).toEqual({ page: 1 });
        expect(validateBalanceListSearch({ page: 3 })).toEqual({ page: 3 });
    });

    it("keeps a trimmed search and a guid filter, and drops a bad guid", () => {
        expect(validateBalanceListSearch({ search: "  Budi  ", company_id: GUID, division_id: "no" })).toEqual({
            page: 1,
            search: "Budi",
            company_id: GUID,
        });
    });

    it("keeps only a known employee status", () => {
        expect(validateBalanceListSearch({ status: "ACTIVE" }).status).toBe("ACTIVE");
        expect(validateBalanceListSearch({ status: "WHATEVER" }).status).toBeUndefined();
    });

    it("drops a blank search and cuts a long one to 100 characters", () => {
        expect(validateBalanceListSearch({ search: "   " }).search).toBeUndefined();
        expect(validateBalanceListSearch({ search: "x".repeat(150) }).search).toHaveLength(100);
    });
});

describe("validatePagedSearch", () => {
    it("reads the page only", () => {
        expect(validatePagedSearch({ page: "2", take: "100", extra: "x" })).toEqual({ page: 2 });
        expect(validatePagedSearch({ page: -1 })).toEqual({ page: 1 });
    });

    it("reads an object, an array, or a boolean page as the first page without throwing (tofe-r1-s8-F3)", () => {
        expect(validatePagedSearch({ page: { toString: null } })).toEqual({ page: 1 });
        expect(validatePagedSearch({ page: [2] })).toEqual({ page: 1 });
        expect(validatePagedSearch({ page: true })).toEqual({ page: 1 });
    });
});

describe("query builders", () => {
    it("sends take 25 and only the filters that are set", () => {
        expect(LEAVE_ADMIN_TAKE).toBe(25);
        expect(toBalanceListQuery({ page: 2, search: "Budi", status: "ACTIVE" })).toEqual({
            page: 2,
            take: 25,
            search: "Budi",
            status: "ACTIVE",
        });
        expect(toBalanceListQuery({ page: 1 })).toEqual({ page: 1, take: 25 });
    });

    it("leaves out a search of one character: the contract needs two", () => {
        expect(toBalanceListQuery({ page: 1, search: "B" })).toEqual({ page: 1, take: 25 });
    });

    it("builds the ledger and the run list query", () => {
        expect(toLedgerQuery({ page: 3 })).toEqual({ page: 3, take: 25 });
        expect(toRunListQuery({ page: 1 })).toEqual({ page: 1, take: 25 });
    });
});

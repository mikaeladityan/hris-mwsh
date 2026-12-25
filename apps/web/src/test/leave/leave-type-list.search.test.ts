// URL state of `/master-data/jenis-cuti` (leave ui.md → URL state): `page`, `take` (25), `active`. A bad value is dropped (FD04).
import { describe, expect, it } from "vitest";
import { toTypeListQuery, validateTypeListSearch } from "@/features/leave/leave-list.search";

describe("validateTypeListSearch", () => {
    it("defaults to page 1 and no filter", () => {
        expect(validateTypeListSearch({})).toEqual({ page: 1 });
    });

    it("reads `active` as a boolean from the string or the boolean", () => {
        expect(validateTypeListSearch({ active: "true" })).toEqual({ page: 1, active: true });
        expect(validateTypeListSearch({ active: false, page: "3" })).toEqual({ page: 3, active: false });
    });

    it("drops a value that does not fit", () => {
        expect(validateTypeListSearch({ active: "maybe", page: "0" })).toEqual({ page: 1 });
        expect(validateTypeListSearch({ page: "abc" })).toEqual({ page: 1 });
    });
});

describe("toTypeListQuery", () => {
    it("sends take 25 and the filter only when it is set", () => {
        expect(toTypeListQuery({ page: 2 })).toEqual({ page: 2, take: 25 });
        expect(toTypeListQuery({ page: 1, active: false })).toEqual({ page: 1, take: 25, active: false });
    });
});

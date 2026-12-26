import { describe, expect, it } from "vitest";
import { validateCreateSearch, validateMeListSearch } from "@/features/permohonan/permohonan-me.search";

describe("validateMeListSearch (ui.md → List state in the URL)", () => {
    it("keeps one of the three status filters of the chips", () => {
        expect(validateMeListSearch({ status: "PENDING" })).toEqual({ status: "PENDING" });
        expect(validateMeListSearch({ status: "APPROVED" })).toEqual({ status: "APPROVED" });
        expect(validateMeListSearch({ status: "REJECTED" })).toEqual({ status: "REJECTED" });
    });

    it("drops any other value and never throws on a bad URL (FD04)", () => {
        expect(validateMeListSearch({ status: "CANCELLED" })).toEqual({});
        expect(validateMeListSearch({ status: ["PENDING"] })).toEqual({});
        expect(validateMeListSearch({})).toEqual({});
    });
});

describe("validateCreateSearch (`?ulang=<id>`, BR9)", () => {
    it("keeps a GUID and drops text that is not one", () => {
        const id = "11111111-1111-4111-8111-111111111111";
        expect(validateCreateSearch({ ulang: id })).toEqual({ ulang: id });
        expect(validateCreateSearch({ ulang: "../etc" })).toEqual({});
        expect(validateCreateSearch({ ulang: 5 })).toEqual({});
    });
});

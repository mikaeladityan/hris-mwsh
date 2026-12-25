// URL state of `/lembur/verifikasi` and `/lembur/hari-libur` (overtime ui.md → URL state). A bad value is dropped (FD04).
import { describe, expect, it } from "vitest";
import { TAB_LIST_TAKE, toTabListQuery, validateTabListSearch } from "@/features/overtime/overtime-tab.search";

describe("validateTabListSearch", () => {
    it("falls back to page 1 and the default tab", () => {
        expect(validateTabListSearch({})).toEqual({ page: 1 });
        expect(validateTabListSearch({ page: "0" })).toEqual({ page: 1 });
        expect(validateTabListSearch({ page: "x" })).toEqual({ page: 1 });
        expect(validateTabListSearch({ page: 3 })).toEqual({ page: 3 });
    });

    it("never throws for a page that is an object or an array (tofe-r1-s18-F1)", () => {
        expect(validateTabListSearch({ page: { toString: 0 } })).toEqual({ page: 1 });
        expect(validateTabListSearch({ page: [2] })).toEqual({ page: 1 });
    });

    it("keeps the done tab, and drops the default and an unknown tab", () => {
        expect(validateTabListSearch({ tab: "done" })).toEqual({ page: 1, tab: "done" });
        expect(validateTabListSearch({ tab: "pending" })).toEqual({ page: 1 });
        expect(validateTabListSearch({ tab: "all" })).toEqual({ page: 1 });
    });
});

describe("toTabListQuery", () => {
    it("sends page, take 25, and the tab; no tab means pending", () => {
        expect(toTabListQuery({ page: 2 })).toEqual({ page: 2, take: TAB_LIST_TAKE, tab: "pending" });
        expect(toTabListQuery({ page: 1, tab: "done" })).toEqual({ page: 1, take: 25, tab: "done" });
    });
});

// tofe-r1-s5-F3, s6-F2, s8-F2, s13-F3: an empty page behind the last page must not hide the pager.
import { describe, expect, it } from "vitest";
import { lastPageWhenOutOfRange } from "@/lib/list-page";

describe("lastPageWhenOutOfRange", () => {
    it("returns the last page when the rows exist but the page is behind them", () => {
        expect(lastPageWhenOutOfRange({ page: 2, total: 1, take: 25 })).toBe(1);
        expect(lastPageWhenOutOfRange({ page: 9, total: 51, take: 25 })).toBe(3);
    });

    it("returns null for a page in range and for an empty list", () => {
        expect(lastPageWhenOutOfRange({ page: 1, total: 1, take: 25 })).toBeNull();
        expect(lastPageWhenOutOfRange({ page: 3, total: 51, take: 25 })).toBeNull();
        expect(lastPageWhenOutOfRange({ page: 2, total: 0, take: 25 })).toBeNull();
    });
});

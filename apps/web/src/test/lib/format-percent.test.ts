import { describe, expect, it } from "vitest";
import { formatPercent } from "@/lib/utils";

describe("formatPercent", () => {
    it("formats with two id-ID decimals and a % suffix by default", () => {
        expect(formatPercent(18.5)).toBe("18,50%");
        expect(formatPercent(16)).toBe("16,00%");
        expect(formatPercent(1234.567)).toBe("1.234,57%");
    });

    it("uses exactly the requested number of decimals", () => {
        expect(formatPercent(12.3456, 1)).toBe("12,3%");
        expect(formatPercent(12, 0)).toBe("12%");
    });

    it("returns a dash for null, undefined, and NaN", () => {
        expect(formatPercent(null)).toBe("–");
        expect(formatPercent(undefined)).toBe("–");
        expect(formatPercent(Number.NaN)).toBe("–");
    });
});

import { describe, expect, it } from "vitest";
import { DEFAULT_BRAND_NAME, resolveBrand } from "@/lib/brand";

describe("resolveBrand", () => {
    it("uses the name from the env", () => {
        expect(resolveBrand({ VITE_BRAND_NAME: "Contoh Corp" })).toEqual({ name: "Contoh Corp" });
    });

    it("trims the env value", () => {
        expect(resolveBrand({ VITE_BRAND_NAME: "  Contoh Group " })).toEqual({ name: "Contoh Group" });
    });

    it("falls back to a neutral brand when the env is empty or blank", () => {
        expect(DEFAULT_BRAND_NAME).toBe("HRIS");
        expect(resolveBrand({})).toEqual({ name: "HRIS" });
        expect(resolveBrand({ VITE_BRAND_NAME: "   " })).toEqual({ name: "HRIS" });
    });

    it("returns a frozen object", () => {
        expect(Object.isFrozen(resolveBrand({ VITE_BRAND_NAME: "Contoh Corp" }))).toBe(true);
    });
});

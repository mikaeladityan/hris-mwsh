import { describe, expect, it } from "vitest";
import { masterUserLabel } from "@/features/master/user/user.schema";

describe("masterUserLabel", () => {
    it("joins first and last name when last_name is present", () => {
        expect(masterUserLabel({ first_name: "Ana", last_name: "Lestari" })).toBe("Ana Lestari");
    });

    it("falls back to first_name when last_name is null", () => {
        expect(masterUserLabel({ first_name: "Ana", last_name: null })).toBe("Ana");
    });
});

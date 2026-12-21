import { describe, expect, it } from "vitest";
import { isPathActive } from "@/components/layout/sidebar.config";

describe("isPathActive", () => {
    it("matches an exact path", () => {
        expect(isPathActive("/user", "/user")).toBe(true);
    });

    it("marks the parent active on a nested path (e.g. a detail route)", () => {
        expect(isPathActive("/me/address", "/me")).toBe(true);
    });

    it("does not mark a sibling route that only shares a prefix", () => {
        expect(isPathActive("/system-settings", "/system")).toBe(false);
    });

    it("root path only matches exactly", () => {
        expect(isPathActive("/", "/")).toBe(true);
        expect(isPathActive("/user", "/")).toBe(false);
    });
});

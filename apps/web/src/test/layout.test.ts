/** @vitest-environment jsdom */
import { describe, expect, it } from "vitest";
import { isPathActive } from "@/components/layout/sidebar.config";

describe("Sidebar Navigation", () => {
    it("isPathActive behaves correctly for /activity-log", () => {
        expect(isPathActive("/activity-log", "/activity-log")).toBe(true);
        expect(isPathActive("/activity-log?page=1", "/activity-log")).toBe(true);
        expect(isPathActive("/activity-log/detail", "/activity-log")).toBe(true);
    });

    it("isPathActive does not match a path that only shares a prefix", () => {
        expect(isPathActive("/user-archive", "/user")).toBe(false);
    });
});

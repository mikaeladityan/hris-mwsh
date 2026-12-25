// AC160 (BR27, BR64): one current item for each page of the employee shell.
import { describe, expect, it } from "vitest";
import { EMPLOYEE_NAV_ITEMS } from "@/components/employee-shell/bottom-nav";
import { currentNavPath } from "@/components/employee-shell/bottom-nav.logic";

const PATHS = EMPLOYEE_NAV_ITEMS.map((item) => String(item.to));

describe("currentNavPath: the longest matching item wins", () => {
    it.each([
        ["/me/home", "/me/home"],
        ["/me/schedule", "/me/schedule"],
        ["/me/attendance/history", "/me/attendance"],
        // User decision 2026-12-25: Pengumuman leaves the bottom nav; its pages belong to Beranda.
        ["/me/announcements", "/me/home"],
        ["/me/announcements/a-1", "/me/home"],
        ["/me", "/me"],
        ["/me/", "/me"],
        ["/me/address", "/me"],
        ["/me/privacy-notice", "/me"],
    ])("%s marks %s", (pathname, expected) => {
        expect(currentNavPath(pathname, PATHS)).toBe(expected);
    });

    it("matches whole segments only, and marks nothing outside the shell", () => {
        expect(currentNavPath("/me/homework", PATHS)).toBe("/me");
        expect(currentNavPath("/menu", PATHS)).toBeNull();
    });
});

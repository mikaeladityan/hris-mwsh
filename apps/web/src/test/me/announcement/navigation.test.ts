// T38, AC38: the bottom navigation has no item "Pengumuman" (user decision 2026-12-25) and the safe link of an announcement notification.
import { describe, expect, it } from "vitest";
import { EMPLOYEE_NAV_ITEMS } from "@/components/employee-shell/bottom-nav";
import { isSafePushLink } from "@/features/me/notification/push-link";
import { ownAnnouncementPath } from "@/features/me/announcement/announcement.format";

describe("bottom navigation", () => {
    it("has no item Pengumuman: the employee reaches announcements from the Beranda card (user decision 2026-12-25)", () => {
        expect(EMPLOYEE_NAV_ITEMS.find((entry) => entry.label === "Pengumuman")).toBeUndefined();
        expect(EMPLOYEE_NAV_ITEMS.map((entry) => String(entry.to))).not.toContain("/me/announcements");
    });

    it("keeps the order Beranda, Jadwal, Absensi, Permohonan, Akun", () => {
        expect(EMPLOYEE_NAV_ITEMS.map((entry) => entry.label)).toEqual(["Beranda", "Jadwal", "Absensi", "Permohonan", "Akun"]);
    });
});

describe("AC38 (consumer side): the notification link", () => {
    it("accepts the in-app path of an announcement", () => {
        expect(isSafePushLink("/me/announcements/0192f0aa-1111-7000-8000-000000000001")).toBe(true);
        expect(isSafePushLink(ownAnnouncementPath("a-1"))).toBe(true);
    });

    it("refuses a link to another host (negative control)", () => {
        expect(isSafePushLink("//evil.example/me/announcements/1")).toBe(false);
        expect(isSafePushLink("https://evil.example/me/announcements/1")).toBe(false);
    });

    it("encodes the id segment, so an id never adds a path part", () => {
        expect(ownAnnouncementPath("a/../b")).toBe("/me/announcements/a%2F..%2Fb");
    });
});

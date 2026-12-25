// T38, AC38: the bottom navigation item "Pengumuman" and the safe link of an announcement notification.
import { describe, expect, it } from "vitest";
import { EMPLOYEE_NAV_ITEMS } from "@/components/employee-shell/bottom-nav";
import { isSafePushLink } from "@/features/me/notification/push-link";
import { ownAnnouncementPath } from "@/features/me/announcement/announcement.format";

describe("bottom navigation", () => {
    it("has the item Pengumuman with the route /me/announcements", () => {
        const item = EMPLOYEE_NAV_ITEMS.find((entry) => entry.label === "Pengumuman");
        expect(item).toBeDefined();
        expect(String(item?.to)).toBe("/me/announcements");
    });

    it("keeps the order Beranda, Jadwal, Absensi, Permohonan, Pengumuman, Akun", () => {
        expect(EMPLOYEE_NAV_ITEMS.map((entry) => entry.label)).toEqual(["Beranda", "Jadwal", "Absensi", "Permohonan", "Pengumuman", "Akun"]);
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

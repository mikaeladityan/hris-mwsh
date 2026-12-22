import { describe, expect, it } from "vitest";
import { breakLabel, calendarBadges, dayHeading, timeLabel, workTimeLabel, zoneLabel } from "@/features/schedule/my-schedule.format";
import { dayOf } from "./my-schedule.fixtures";

describe("my-schedule.format (AC39, ui.md → Jadwal Saya)", () => {
    it("names the three Indonesian zones and keeps an unknown IANA name", () => {
        expect(zoneLabel("Asia/Jakarta")).toBe("WIB");
        expect(zoneLabel("Asia/Makassar")).toBe("WITA");
        expect(zoneLabel("Asia/Jayapura")).toBe("WIT");
        expect(zoneLabel("Asia/Singapore")).toBe("Asia/Singapore");
    });

    it("writes a time as hours and minutes with a dot", () => {
        expect(timeLabel("10:00:00")).toBe("10.00");
        expect(timeLabel("07:30")).toBe("07.30");
    });

    it("writes the day heading from a calendar date; the first card shows Hari ini", () => {
        expect(dayHeading("2026-03-09", false)).toBe("Selasa 9 Mar");
        expect(dayHeading("2026-03-08", true)).toBe("Hari ini, Minggu 8 Mar");
    });

    it("writes the work time with the zone label, or null without a start and end", () => {
        expect(workTimeLabel(dayOf({ local_start: "10:00:00", local_end: "19:00:00", time_zone: "Asia/Makassar" }))).toBe("10.00 - 19.00 WITA");
        expect(workTimeLabel(dayOf({ local_start: "10:00:00", local_end: "19:00:00", time_zone: null }))).toBe("10.00 - 19.00");
        expect(workTimeLabel(dayOf({ local_start: null, local_end: null }))).toBeNull();
    });

    it("writes the break minutes, or null without a break", () => {
        expect(breakLabel(dayOf({ break_minutes: 60 }))).toBe("Istirahat 60 menit");
        expect(breakLabel(dayOf({ break_minutes: 0 }))).toBeNull();
        expect(breakLabel(dayOf({ break_minutes: null }))).toBeNull();
    });

    it("writes one badge per calendar day with its effect", () => {
        const day = dayOf({}, [{ work_date: "2026-03-09", calendar_entry_id: "c1", day_type_name: "Libur Nasional", effect: "OFF", work_from: null, work_until: null }]);
        expect(calendarBadges(day)).toEqual(["Libur Nasional · Libur"]);
        expect(calendarBadges(dayOf({}))).toEqual([]);
    });
});

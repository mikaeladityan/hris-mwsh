import { describe, expect, it } from "vitest";
import { breakLabel, calendarBadges, dayHeading, daySummary, timeLabel, zoneLabel } from "@/features/schedule/my-schedule.format";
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
        expect(dayHeading("2026-03-09", false)).toBe("Senin 9 Mar");
        expect(dayHeading("2026-03-08", true)).toBe("Hari ini, Minggu 8 Mar");
    });

    it("writes the hours with the zone label, or null without a start and end", () => {
        const hours = (planned: Parameters<typeof dayOf>[0]) => { const { range, zone } = daySummary(dayOf(planned)); return [range, zone]; };
        expect(hours({ local_start: "10:00:00", local_end: "19:00:00", time_zone: "Asia/Makassar" })).toEqual(["10:00 - 19:00", "WITA"]);
        expect(hours({ local_start: "10:00:00", local_end: "19:00:00", time_zone: null })).toEqual(["10:00 - 19:00", null]);
        expect(hours({ local_start: null, local_end: null })).toEqual([null, "WIB"]);
    });

    it("counts only the planned periods, and falls back to the first answer without occurrences", () => {
        const first = dayOf({ local_start: "07:00:00", local_end: "11:00:00" }).planned;
        const off = dayOf({ status: "DAY_OFF", local_start: null, local_end: null }).planned;
        const last = dayOf({ local_start: "22:00:00", local_end: "02:00:00" }).planned;
        const split = daySummary({ ...dayOf(), planned: first, occurrences: [first, off, last] });
        expect([split.range, split.periods.length]).toEqual(["07:00 - 02:00", 2]);
        expect(daySummary({ ...dayOf(), planned: first }).periods).toEqual([first]);
        expect(daySummary({ ...dayOf(), planned: off, occurrences: [off] }).periods).toEqual([]);
    });

    it("writes the break minutes, or null without a break", () => {
        expect(breakLabel(dayOf({ break_minutes: 60 }).planned)).toBe("Istirahat 60 menit");
        expect(breakLabel(dayOf({ break_minutes: 0 }).planned)).toBeNull();
        expect(breakLabel(dayOf({ break_minutes: null }).planned)).toBeNull();
    });

    it("writes one badge per calendar day with its effect", () => {
        const day = dayOf({}, [{ work_date: "2026-03-09", calendar_entry_id: "c1", day_type_name: "Libur Nasional", effect: "OFF", work_from: null, work_until: null }]);
        expect(calendarBadges(day)).toEqual(["Libur Nasional · Libur"]);
        expect(calendarBadges(dayOf({}))).toEqual([]);
    });
});

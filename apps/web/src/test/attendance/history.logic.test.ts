import { describe, expect, it } from "vitest";
import type { AttendanceMyHistoryDayDTO, AttendanceMyHistoryPeriodDTO } from "@/lib/contract-types";
import {
  currentMonth,
  dayHeading,
  dayLines,
  employeeAnomalyNames,
  isSafeImageUrl,
  dayBadge,
  mapLink,
  monthCounts,
  monthLabel,
  monthSummary,
  shiftMonth,
  statusText,
} from "@/features/attendance/history.logic";
import { parseHistorySearch } from "@/features/attendance/history.search";
import { formatClock, formatClockWithZone, zoneLabel } from "@/features/attendance/today.logic";

const period = (overrides: Partial<AttendanceMyHistoryPeriodDTO> = {}): AttendanceMyHistoryPeriodDTO => ({
  record_id: "11111111-1111-4111-8111-111111111111",
  occurrence_no: 1,
  planned_start_at: "2027-01-05T01:00:00Z",
  planned_end_at: "2027-01-05T10:30:00Z",
  daily_status: "COMPLETE",
  effective_in_at: "2027-01-05T02:12:00Z",
  effective_out_at: "2027-01-05T10:35:00Z",
  late_minutes: 0,
  early_leave_minutes: 0,
  break_minutes: 0,
  anomalies: [],
  ...overrides,
});
const day = (periods: AttendanceMyHistoryPeriodDTO[], work_date = "2027-01-05", time_zone?: string): AttendanceMyHistoryDayDTO => ({
  work_date,
  periods,
  ...(time_zone === undefined ? {} : { time_zone }),
});

describe("months (ui.md → Month history)", () => {
  it("labels a month in Indonesian and moves by one month across a year", () => {
    expect(monthLabel("2027-01")).toBe("Januari 2027");
    expect(shiftMonth("2027-01", -1)).toBe("2026-12");
    expect(shiftMonth("2026-12", 1)).toBe("2027-01");
  });

  it("takes the current month in WIB from an instant", () => {
    expect(currentMonth(Date.parse("2027-01-31T17:30:00Z"))).toBe("2027-02");
    expect(currentMonth(Date.parse("2027-01-15T00:00:00Z"))).toBe("2027-01");
  });

  it("keeps a valid month in the URL and drops an invalid one without a throw (FD04, L324)", () => {
    expect(parseHistorySearch({ month: "2027-01" })).toEqual({ month: "2027-01" });
    for (const bad of ["2027-13", "2027-1", "abc", "", 5, null, undefined, "2027-01-05"]) {
      expect(parseHistorySearch({ month: bad })).toEqual({ month: undefined });
    }
    expect(parseHistorySearch(undefined)).toEqual({ month: undefined });
    expect(parseHistorySearch({ month: "2027-01", q: "budi" })).toEqual({ month: "2027-01" });
  });
});

describe("one row per date (AC22, AC84)", () => {
  it("headlines a date without a comma", () => {
    expect(dayHeading("2027-01-05")).toBe("Selasa 5 Jan");
  });

  it("writes the times of one period as 'in - out' in the zone of the data, with its label", () => {
    expect(dayLines(day([period()], "2027-01-05", "Asia/Jakarta"))).toEqual([
      { prefix: null, status: "Lengkap", times: "09:12 - 17:35", zone: "WIB", tone: "neutral" },
    ]);
  });

  it("shows the time in the zone that the API names for the day, and the label of that zone, never the zone of the browser", () => {
    const makassar = dayLines(day([period()], "2027-01-05", "Asia/Makassar"))[0];
    expect(makassar).toMatchObject({ times: "10:12 - 18:35", zone: "WITA" });
    const jayapura = dayLines(day([period()], "2027-01-05", "Asia/Jayapura"))[0];
    expect(jayapura).toMatchObject({ times: "11:12 - 19:35", zone: "WIT" });
    // Two days of one month may have two zones (a move between locations): each day keeps its own.
    expect(dayLines(day([period()], "2027-01-06", "Asia/Jakarta"))[0]?.zone).toBe("WIB");
  });

  it("falls back to WIB with its label only when the answer holds no zone (the field is optional on the wire)", () => {
    expect(dayLines(day([period()]))[0]).toMatchObject({ times: "09:12 - 17:35", zone: "WIB" });
  });

  it("shows no time for a period without a record", () => {
    expect(dayLines(day([period({ daily_status: "NOT_CLOCKED_IN", effective_in_at: null, effective_out_at: null })]))[0]).toMatchObject({
      status: "Belum Absen",
      times: null,
    });
  });

  it("shows late and early minutes as the status line (the example 'Terlambat 12 menit')", () => {
    expect(dayLines(day([period({ late_minutes: 12 })]))[0]?.status).toBe("Terlambat 12 menit");
    expect(dayLines(day([period({ early_leave_minutes: 30 })]))[0]?.status).toBe("Pulang cepat 30 menit");
    expect(dayLines(day([period({ late_minutes: 12, early_leave_minutes: 30 })]))[0]?.status).toBe("Terlambat 12 menit, pulang cepat 30 menit");
  });

  it("names the only time that exists", () => {
    expect(dayLines(day([period({ effective_out_at: null, daily_status: "MISSING_CLOCK_OUT" })]))[0]?.times).toBe("Masuk 09:12");
    expect(dayLines(day([period({ effective_in_at: null })]))[0]?.times).toBe("Pulang 17:35");
  });

  it("gives each line the tone of its status (DESIGN.md → Color)", () => {
    const tone = (overrides: Partial<AttendanceMyHistoryPeriodDTO>) => dayLines(day([period(overrides)]))[0]?.tone;
    expect(tone({ late_minutes: 12 })).toBe("warning");
    expect(tone({ early_leave_minutes: 30 })).toBe("warning");
    expect(tone({ daily_status: "ABSENT" })).toBe("negative");
    // A missing Clock Out weighs more than a late start: the employee must act on it.
    expect(tone({ daily_status: "MISSING_CLOCK_OUT", late_minutes: 12 })).toBe("negative");
    expect(tone({ daily_status: "PLANNED" })).toBe("neutral");
  });

  it("splits the date for the row badge", () => {
    expect(dayBadge("2027-01-05")).toEqual({ day: "5", weekday: "Sel" });
  });

  it("gives one line for each period of a split day with its number (AC84)", () => {
    const lines = dayLines(
      day([
        period({ effective_in_at: "2027-01-05T01:00:00Z", effective_out_at: "2027-01-05T03:00:00Z" }),
        period({ occurrence_no: 2, effective_in_at: "2027-01-05T07:00:00Z", effective_out_at: null, daily_status: "IN_PROGRESS" }),
      ]),
    );
    expect(lines).toEqual([
      { prefix: "P1", status: "Lengkap", times: "08:00 - 10:00", zone: "WIB", tone: "neutral" },
      { prefix: "P2", status: "Sedang Bekerja", times: "Masuk 14:00", zone: "WIB", tone: "active" },
    ]);
  });

  it.each([
    ["PLANNED", "Terjadwal"],
    ["IN_PROGRESS", "Sedang Bekerja"],
    ["COMPLETE", "Lengkap"],
    ["MISSING_CLOCK_OUT", "Lupa Absen Pulang"],
    ["NOT_CLOCKED_IN", "Belum Absen"],
    ["ABSENT", "Tidak Hadir"],
  ] as const)("names the status %s as '%s' (AC22)", (status, text) => {
    expect(statusText(period({ daily_status: status }))).toBe(text);
  });
});

describe("what the employee sees of the anomalies (ui.md → Day row)", () => {
  it("shows BREAK_OVER and MISSING_CLOCK_OUT by name and hides every other kind", () => {
    expect(employeeAnomalyNames(period({ anomalies: ["BREAK_OVER", "MISSING_CLOCK_OUT", "LATE", "OUT_OF_ZONE", "ABSENT"] }))).toEqual([
      "Istirahat Lebih",
      "Lupa Absen Pulang",
    ]);
    expect(employeeAnomalyNames(period({ anomalies: ["OUT_OF_ZONE"] }))).toEqual([]);
  });
});

describe("the label of a zone (WIB, WITA, WIT)", () => {
  it("names the three zones of Indonesia", () => {
    expect(zoneLabel("Asia/Jakarta")).toBe("WIB");
    expect(zoneLabel("Asia/Pontianak")).toBe("WIB");
    expect(zoneLabel("Asia/Makassar")).toBe("WITA");
    expect(zoneLabel("Asia/Jayapura")).toBe("WIT");
  });

  it("gives an offset label for another zone and for a missing zone the label of WIB, never the zone of the browser", () => {
    expect(zoneLabel("America/New_York")).toMatch(/GMT-5|EST/);
    expect(zoneLabel(null)).toBe("WIB");
    expect(zoneLabel(undefined)).toBe("WIB");
  });

  it("derives the label from the same instant as the clock, so a zone with a clock change gets the label of that day (r2-10-F1)", () => {
    expect(zoneLabel("America/New_York", "2027-01-15T12:00:00Z")).toBe("GMT-5");
    expect(zoneLabel("America/New_York", "2027-07-15T12:00:00Z")).toBe("GMT-4");
    // Both sides of the change of 2027-03-14 (spring forward, 07:00 UTC).
    expect(zoneLabel("America/New_York", "2027-03-14T06:59:00Z")).toBe("GMT-5");
    expect(zoneLabel("America/New_York", "2027-03-14T07:00:00Z")).toBe("GMT-4");
    // And of 2027-11-07 (fall back, 06:00 UTC).
    expect(zoneLabel("America/New_York", "2027-11-07T05:59:00Z")).toBe("GMT-4");
    expect(zoneLabel("America/New_York", "2027-11-07T06:00:00Z")).toBe("GMT-5");
    expect(formatClockWithZone("2027-07-15T16:00:00Z", "America/New_York")).toBe("12:00 GMT-4");
    expect(formatClockWithZone("2027-01-15T17:00:00Z", "America/New_York")).toBe("12:00 GMT-5");
  });

  it("r3: an instant that does not parse is a dash, with no label and no throw", () => {
    expect(formatClock("garbage", "Asia/Jakarta")).toBe("-");
    expect(formatClockWithZone("garbage", "Asia/Jakarta")).toBe("-");
    expect(zoneLabel("America/New_York", "garbage")).toMatch(/^GMT-[45]$/);
  });

  it("keeps the fixed labels of Indonesia whatever the instant", () => {
    expect(zoneLabel("Asia/Makassar", "1999-07-01T00:00:00Z")).toBe("WITA");
    expect(zoneLabel("Asia/Jayapura", "2040-01-01T00:00:00Z")).toBe("WIT");
  });

  it("writes a clock time with its label", () => {
    expect(formatClockWithZone("2027-01-05T02:12:00Z", "Asia/Makassar")).toBe("10:12 WITA");
    expect(formatClockWithZone(null, "Asia/Makassar")).toBe("-");
  });
});

describe("the month summary", () => {
  it("counts the days with work, the late minutes, and the break minutes", () => {
    const days = [
      day([period({ late_minutes: 12, break_minutes: 30 })], "2027-01-05"),
      day([period({ daily_status: "ABSENT", effective_in_at: null, effective_out_at: null })], "2027-01-06"),
      day([period({ break_minutes: 60 }), period({ occurrence_no: 2, break_minutes: 0 })], "2027-01-07"),
    ];
    expect(monthSummary(days)).toBe("3 hari tercatat | Terlambat 12 menit | Istirahat 90 menit");
  });

  it("counts days, not periods: complete, late, and without a Clock Out", () => {
    const days = [
      day([period()], "2027-01-04"),
      day([period({ late_minutes: 5 }), period({ occurrence_no: 2, late_minutes: 7 })], "2027-01-05"),
      day([period(), period({ occurrence_no: 2, daily_status: "MISSING_CLOCK_OUT" })], "2027-01-06"),
      day([period({ daily_status: "ABSENT" })], "2027-01-07"),
    ];
    expect(monthCounts(days)).toEqual({ complete: 2, late: 1, missingClockOut: 1 });
  });

  it("has no summary for an empty month", () => {
    expect(monthSummary([])).toBeNull();
  });
});

describe("evidence links (FS03, BR47)", () => {
  it("accepts an https image URL, and http only when the page is http", () => {
    expect(isSafeImageUrl("https://s3.example.test/a.jpg?sig=1", "https:")).toBe(true);
    expect(isSafeImageUrl("http://localhost:9000/a.jpg", "http:")).toBe(true);
    expect(isSafeImageUrl("http://localhost:9000/a.jpg", "https:")).toBe(false);
  });

  it("refuses javascript:, data:, and a malformed URL", () => {
    for (const url of ["javascript:alert(1)", "data:image/png;base64,AAAA", "not a url", ""]) {
      expect(isSafeImageUrl(url, "https:")).toBe(false);
    }
  });

  it("builds an external map link from the point and nothing else", () => {
    expect(mapLink(-6.2, 106.8)).toBe("https://www.openstreetmap.org/?mlat=-6.2&mlon=106.8#map=18/-6.2/106.8");
  });
});

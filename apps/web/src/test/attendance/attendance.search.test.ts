import { describe, expect, it } from "vitest";
import {
  defaultAnomalyRange,
  parseAnomaliesSearch,
  parseCorrectionsReportSearch,
  parseExceptionsSearch,
  parseGeofencesSearch,
  parseRecordsSearch,
} from "@/features/attendance/attendance.search";
import { ANOMALY_KIND_LABELS, DAILY_STATUS_LABELS, EXCEPTION_STATUS_LABELS, FLAG_LABELS, WORK_MODE_LABELS } from "@/features/attendance/attendance.labels";

const ID = "11111111-1111-4111-8111-111111111111";

describe("URL state of the HR lists never throws and returns every known key (FD04, L324)", () => {
  it("records keeps valid values", () => {
    expect(
      parseRecordsSearch({ month: "2027-01", employee_id: ID, division_id: ID, work_mode: "WFO", location_id: ID, page: "2", sortBy: "work_date", sortOrder: "asc" }),
    ).toEqual({ month: "2027-01", employee_id: ID, division_id: ID, work_mode: "WFO", location_id: ID, page: 2, sortBy: "work_date", sortOrder: "asc" });
  });

  it("records turns an invalid value into undefined and drops an unknown key", () => {
    const parsed = parseRecordsSearch({ month: "2027-13", employee_id: "budi", work_mode: "WFH", page: "0", sortBy: "name", q: "Budi Santoso", employee_name: "Budi" });
    expect(parsed).toEqual({
      month: undefined,
      employee_id: undefined,
      division_id: undefined,
      work_mode: undefined,
      location_id: undefined,
      page: undefined,
      sortBy: undefined,
      sortOrder: undefined,
    });
    expect(parsed).not.toHaveProperty("q");
    expect(parsed).not.toHaveProperty("employee_name");
  });

  it("a number from the URL (parsed JSON) reads as a page", () => {
    expect(parseRecordsSearch({ page: 3 }).page).toBe(3);
    expect(parseRecordsSearch({ page: 1.5 }).page).toBeUndefined();
  });

  it("carries no personal data: only ids, enum values, a month, and a page (FS11)", () => {
    expect(Object.keys(parseRecordsSearch({})).sort()).toEqual(
      ["division_id", "employee_id", "location_id", "month", "page", "sortBy", "sortOrder", "work_mode"].sort(),
    );
  });

  it("anomalies keeps a kind, a division, a date range, and a page", () => {
    expect(parseAnomaliesSearch({ kind: "LATE", division_id: ID, from: "2027-01-01", until: "2027-01-07", page: "2" })).toEqual({
      kind: "LATE",
      division_id: ID,
      from: "2027-01-01",
      until: "2027-01-07",
      page: 2,
    });
    expect(parseAnomaliesSearch({ kind: "FRAUD", from: "2027-02-30", until: "tomorrow" })).toEqual({
      kind: undefined,
      division_id: undefined,
      from: undefined,
      until: undefined,
      page: undefined,
    });
  });

  it("geofences, exceptions, and the corrections report keep their own keys", () => {
    expect(parseGeofencesSearch({ company_id: ID, page: "2" })).toEqual({ company_id: ID, page: 2 });
    expect(parseExceptionsSearch({ employee_id: ID, status: "ACTIVE", page: "4" })).toEqual({ employee_id: ID, status: "ACTIVE", page: 4 });
    expect(parseExceptionsSearch({ status: "DONE" }).status).toBeUndefined();
    expect(parseCorrectionsReportSearch({ month: "2027-01", page: "2" })).toEqual({ month: "2027-01", page: 2 });
    expect(parseCorrectionsReportSearch(null)).toEqual({ month: undefined, page: undefined });
  });

  it("the default anomaly range is the last 7 days in WIB, both ends counted", () => {
    expect(defaultAnomalyRange(Date.parse("2027-01-10T03:00:00Z"))).toEqual({ from: "2027-01-04", until: "2027-01-10" });
    // 18:00 UTC is already the next day in WIB.
    expect(defaultAnomalyRange(Date.parse("2027-01-10T18:00:00Z"))).toEqual({ from: "2027-01-05", until: "2027-01-11" });
  });
});

describe("labels use the names of ui.md → Names and never a forbidden word (AC24, DS-W)", () => {
  it("names the anomaly kinds", () => {
    expect(ANOMALY_KIND_LABELS).toEqual({
      NOT_CLOCKED_IN: "Belum Absen Masuk",
      MISSING_CLOCK_OUT: "Lupa Absen Pulang",
      OPEN_PAST_END: "Belum Absen Pulang",
      LATE: "Terlambat",
      EARLY_LEAVE: "Pulang Cepat",
      OUT_OF_ZONE: "Di Luar Titik Absen",
      BREAK_OVER: "Istirahat Lebih",
      BREAK_OPEN: "Istirahat Belum Selesai",
      ABSENT: "Tidak Hadir",
      PUNCH_ON_EXCUSED_DAY: "Absen di Hari Cuti",
    });
  });

  it("names the daily status, the flags of HR, the work mode, and the exception status", () => {
    expect(DAILY_STATUS_LABELS.IN_PROGRESS).toBe("Sedang Bekerja");
    expect(DAILY_STATUS_LABELS.ABSENT).toBe("Tidak Hadir");
    expect(FLAG_LABELS).toEqual({
      OUT_OF_ZONE: "Di Luar Titik Absen",
      STALE_LOCATION: "Lokasi Lama",
      IMPLAUSIBLE_TRAVEL: "Perjalanan Tidak Wajar",
      DUPLICATE_PHOTO: "Foto Sama",
      NEW_DEVICE: "Perangkat Baru",
      SHARED_DEVICE: "Perangkat Bersama",
      NON_MOBILE_AGENT: "Bukan Perangkat Seluler",
    });
    expect(WORK_MODE_LABELS).toEqual({ WFO: "WFO", WFA: "WFA" });
    expect(Object.keys(EXCEPTION_STATUS_LABELS).sort()).toEqual(["ACTIVE", "CANCELLED", "ENDED", "UPCOMING"]);
  });

  it("no label holds potongan, denda, sanksi, pelanggaran, fraud, curang, or palsu", () => {
    const all = [ANOMALY_KIND_LABELS, DAILY_STATUS_LABELS, FLAG_LABELS, EXCEPTION_STATUS_LABELS].flatMap((labels) => Object.values(labels));
    for (const label of all) expect(label).not.toMatch(/potongan|denda|sanksi|pelanggaran|fraud|curang|palsu/i);
  });
});

import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/attendance/attendance.service", () => ({
  today: vi.fn(),
  myHistory: vi.fn(),
  myPunchEvidence: vi.fn(),
  listRecords: vi.fn(),
  recordDetail: vi.fn(),
  recordEvidence: vi.fn(),
  listAnomalies: vi.fn(),
  lookupEmployees: vi.fn(),
  listGeofences: vi.fn(),
  geofenceLocation: vi.fn(),
  listGeofenceExceptions: vi.fn(),
  exportPrint: vi.fn(),
  correctionReport: vi.fn(),
}));

import * as attendanceService from "@/features/attendance/attendance.service";
import {
  ATTENDANCE_KEY,
  ATTENDANCE_PAGE_SIZE,
  ATTENDANCE_STALE_TIME,
  attendanceQueries,
} from "@/features/attendance/attendance.queries";

afterEach(() => vi.clearAllMocks());

const ID = "11111111-1111-4111-8111-111111111111";

describe("attendanceQueries keys and list modes (FD05, FA06, ui.md → List loading mode)", () => {
  it("keeps the root constant, the page size 25, and the stale times of ui.md", () => {
    expect(ATTENDANCE_KEY).toEqual(["attendance"]);
    expect(ATTENDANCE_PAGE_SIZE).toBe(25);
    expect(ATTENDANCE_STALE_TIME).toEqual({
      records: 30_000,
      anomalies: 30_000,
      geofences: 60_000,
      exceptions: 60_000,
      corrections: 60_000,
      history: 30_000,
    });
  });

  it("every read nests under the root and carries the account scope (FS02)", () => {
    for (const options of [
      attendanceQueries.today("a1"),
      attendanceQueries.myHistory("a1", { month: "2027-01" }),
      attendanceQueries.myEvidence("a1", ID),
      attendanceQueries.records("a1"),
      attendanceQueries.record("a1", ID),
      attendanceQueries.recordEvidence("a1", ID),
      attendanceQueries.anomalies("a1"),
      attendanceQueries.employeeLookup("a1", { search: "bud" }),
      attendanceQueries.geofences("a1"),
      attendanceQueries.geofenceLocation("a1", ID),
      attendanceQueries.exceptions("a1"),
      attendanceQueries.exportPrint("a1", { from: "2027-01-01", until: "2027-01-31" }),
      attendanceQueries.correctionReport("a1"),
    ]) {
      expect(options.queryKey.slice(0, 2)).toEqual([...ATTENDANCE_KEY, "a1"]);
    }
  });

  it("another account gets another key (no cache crosses accounts)", () => {
    expect(attendanceQueries.today("a1").queryKey).not.toEqual(attendanceQueries.today("a2").queryKey);
    expect(attendanceQueries.records("a1").queryKey).not.toEqual(attendanceQueries.records("a2").queryKey);
  });

  it("the page, the filters, and the month split the keys", () => {
    expect(attendanceQueries.records("a1", { page: 1 }).queryKey).not.toEqual(attendanceQueries.records("a1", { page: 2 }).queryKey);
    expect(attendanceQueries.anomalies("a1", { kind: "LATE" }).queryKey).not.toEqual(attendanceQueries.anomalies("a1", {}).queryKey);
    expect(attendanceQueries.myHistory("a1", { month: "2027-01" }).queryKey).not.toEqual(
      attendanceQueries.myHistory("a1", { month: "2027-02" }).queryKey,
    );
  });

  it("stale times follow ui.md: records 30 s, anomalies 30 s, geofences 60 s, exceptions 60 s, report 60 s, history 30 s", () => {
    expect(attendanceQueries.records("a1").staleTime).toBe(30_000);
    expect(attendanceQueries.anomalies("a1").staleTime).toBe(30_000);
    expect(attendanceQueries.geofences("a1").staleTime).toBe(60_000);
    expect(attendanceQueries.exceptions("a1").staleTime).toBe(60_000);
    expect(attendanceQueries.correctionReport("a1").staleTime).toBe(60_000);
    expect(attendanceQueries.myHistory("a1", {}).staleTime).toBe(30_000);
  });

  it("today and the evidence reads never reuse an old answer (the state and the presigned URL change)", () => {
    expect(attendanceQueries.today("a1").staleTime).toBe(0);
    expect(attendanceQueries.myEvidence("a1", ID).staleTime).toBe(0);
    expect(attendanceQueries.recordEvidence("a1", ID).staleTime).toBe(0);
  });

  it("a paged list asks for 25 rows by default and keeps an explicit take", async () => {
    vi.mocked(attendanceService.listRecords).mockResolvedValue({ items: [] } as never);
    await attendanceQueries.records("a1", {}).queryFn?.({} as never);
    await attendanceQueries.records("a1", { take: 50 }).queryFn?.({} as never);
    expect(vi.mocked(attendanceService.listRecords).mock.calls).toEqual([[{ take: 25 }], [{ take: 50 }]]);
  });

  it("the sidebar count reads one row (ui.md: GET /anomalies?take=1)", async () => {
    vi.mocked(attendanceService.listAnomalies).mockResolvedValue({ total: 3 } as never);
    await attendanceQueries.anomalyCount("a1").queryFn?.({} as never);
    expect(vi.mocked(attendanceService.listAnomalies).mock.calls).toEqual([[{ take: 1 }]]);
  });
});

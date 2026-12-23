import { afterEach, describe, expect, it, vi } from "vitest";

// FQ03: the layer under test is the query factory, so the boundary below it is the server functions. The real service runs, and
// each case checks the exact call of the server function (FQ07).
vi.mock("@/features/attendance/attendance.functions", () => ({
  attendanceTodayFn: vi.fn(),
  attendanceChallengeFn: vi.fn(),
  attendanceBreakStartFn: vi.fn(),
  attendanceBreakEndFn: vi.fn(),
  attendanceMyHistoryFn: vi.fn(),
  attendanceMyEvidenceFn: vi.fn(),
  attendanceRecordListFn: vi.fn(),
  attendanceRecordDetailFn: vi.fn(),
  attendanceRecordEvidenceFn: vi.fn(),
  attendanceCorrectFn: vi.fn(),
  attendanceAbsenceFn: vi.fn(),
  attendanceAnomalyListFn: vi.fn(),
  attendanceEmployeeLookupFn: vi.fn(),
  attendanceGeofenceListFn: vi.fn(),
  attendanceGeofenceDetailFn: vi.fn(),
  attendanceGeofenceVersionCreateFn: vi.fn(),
  attendanceGeofenceVersionCancelFn: vi.fn(),
  attendanceExceptionListFn: vi.fn(),
  attendanceExceptionCreateFn: vi.fn(),
  attendanceExceptionCancelFn: vi.fn(),
  attendanceExportPrintFn: vi.fn(),
  attendanceCorrectionReportFn: vi.fn(),
}));
vi.mock("@/features/attendance/file-upload", () => ({ postPunch: vi.fn() }));

import * as fns from "@/features/attendance/attendance.functions";
import {
  ATTENDANCE_KEY,
  ATTENDANCE_PAGE_SIZE,
  ATTENDANCE_STALE_TIME,
  attendanceQueries,
} from "@/features/attendance/attendance.queries";

const ok = (data: unknown) => ({ ok: true, data }) as never;
const ID = "11111111-1111-4111-8111-111111111111";

afterEach(() => vi.clearAllMocks());

/** Runs the `queryFn` of a factory result the way the cache does. */
const run = (options: { queryFn?: unknown }) => (options.queryFn as (context: unknown) => Promise<unknown>)({});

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
});

describe("each factory calls its server function with the exact input, and never sends the account scope (FS09)", () => {
  it("employee reads: today takes no input, history takes the month, evidence takes the punch id as a path param", async () => {
    vi.mocked(fns.attendanceTodayFn).mockResolvedValue(ok({}));
    vi.mocked(fns.attendanceMyHistoryFn).mockResolvedValue(ok({}));
    vi.mocked(fns.attendanceMyEvidenceFn).mockResolvedValue(ok({}));
    await run(attendanceQueries.today("a1"));
    await run(attendanceQueries.myHistory("a1", { month: "2027-01" }));
    await run(attendanceQueries.myEvidence("a1", ID));
    expect(vi.mocked(fns.attendanceTodayFn).mock.calls).toEqual([[{ data: {} }]]);
    expect(vi.mocked(fns.attendanceMyHistoryFn).mock.calls).toEqual([[{ data: { query: { month: "2027-01" } } }]]);
    expect(vi.mocked(fns.attendanceMyEvidenceFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
  });

  it("a paged list asks for 25 rows by default and keeps an explicit take", async () => {
    vi.mocked(fns.attendanceRecordListFn).mockResolvedValue(ok({ items: [] }));
    await run(attendanceQueries.records("a1", {}));
    await run(attendanceQueries.records("a1", { take: 50 }));
    expect(vi.mocked(fns.attendanceRecordListFn).mock.calls).toEqual([[{ data: { query: { take: 25 } } }], [{ data: { query: { take: 50 } } }]]);
  });

  it("the sidebar count reads one row (ui.md: GET /anomalies?take=1)", async () => {
    vi.mocked(fns.attendanceAnomalyListFn).mockResolvedValue(ok({ total: 3 }));
    await run(attendanceQueries.anomalyCount("a1"));
    expect(vi.mocked(fns.attendanceAnomalyListFn).mock.calls).toEqual([[{ data: { query: { take: 1 } } }]]);
  });

  it("record reads take the id as a path param", async () => {
    vi.mocked(fns.attendanceRecordDetailFn).mockResolvedValue(ok({}));
    vi.mocked(fns.attendanceRecordEvidenceFn).mockResolvedValue(ok({}));
    await run(attendanceQueries.record("a1", ID));
    await run(attendanceQueries.recordEvidence("a1", ID));
    expect(vi.mocked(fns.attendanceRecordDetailFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    expect(vi.mocked(fns.attendanceRecordEvidenceFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
  });

  it("the HR lists send their filters and the default take, and nothing about the account", async () => {
    for (const fn of [fns.attendanceAnomalyListFn, fns.attendanceGeofenceListFn, fns.attendanceExceptionListFn, fns.attendanceCorrectionReportFn]) {
      vi.mocked(fn).mockResolvedValue(ok({ items: [] }));
    }
    vi.mocked(fns.attendanceEmployeeLookupFn).mockResolvedValue(ok({ items: [] }));
    await run(attendanceQueries.anomalies("a1", { kind: "LATE", page: 2 }));
    await run(attendanceQueries.geofences("a1", { company_id: ID }));
    await run(attendanceQueries.exceptions("a1", { status: "ACTIVE" }));
    await run(attendanceQueries.correctionReport("a1", { month: "2027-01" }));
    await run(attendanceQueries.employeeLookup("a1", { search: "bud", take: 20 }));
    expect(vi.mocked(fns.attendanceAnomalyListFn).mock.calls).toEqual([[{ data: { query: { kind: "LATE", page: 2, take: 25 } } }]]);
    expect(vi.mocked(fns.attendanceGeofenceListFn).mock.calls).toEqual([[{ data: { query: { company_id: ID, take: 25 } } }]]);
    expect(vi.mocked(fns.attendanceExceptionListFn).mock.calls).toEqual([[{ data: { query: { status: "ACTIVE", take: 25 } } }]]);
    expect(vi.mocked(fns.attendanceCorrectionReportFn).mock.calls).toEqual([[{ data: { query: { month: "2027-01", take: 25 } } }]]);
    expect(vi.mocked(fns.attendanceEmployeeLookupFn).mock.calls).toEqual([[{ data: { query: { search: "bud", take: 20 } } }]]);
    // The scope "a1" is a cache key only: no call carries it (S01, FS09).
    for (const fn of Object.values(fns)) expect(JSON.stringify(vi.mocked(fn).mock.calls)).not.toContain("a1");
  });

  it("the location page and the print data call their server functions", async () => {
    vi.mocked(fns.attendanceGeofenceDetailFn).mockResolvedValue(ok({}));
    vi.mocked(fns.attendanceExportPrintFn).mockResolvedValue(ok({}));
    await run(attendanceQueries.geofenceLocation("a1", ID));
    await run(attendanceQueries.exportPrint("a1", { from: "2027-01-01", until: "2027-01-31", division_id: ID }));
    expect(vi.mocked(fns.attendanceGeofenceDetailFn).mock.calls).toEqual([[{ data: { params: { locationId: ID } } }]]);
    expect(vi.mocked(fns.attendanceExportPrintFn).mock.calls).toEqual([
      [{ data: { query: { from: "2027-01-01", until: "2027-01-31", division_id: ID } } }],
    ]);
  });
});

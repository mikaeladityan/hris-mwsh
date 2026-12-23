import { afterEach, describe, expect, it, vi } from "vitest";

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
vi.mock("@/features/attendance/punch-upload", () => ({ postPunch: vi.fn() }));

import { ApiClientError } from "@/lib/api-error";
import * as fns from "@/features/attendance/attendance.functions";
import * as upload from "@/features/attendance/punch-upload";
import * as attendanceService from "@/features/attendance/attendance.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
const fail = (status: number, message: string, body?: unknown) => ({ ok: false, status, message, body }) as never;

afterEach(() => vi.clearAllMocks());

const ID = "11111111-1111-4111-8111-111111111111";
const LOCATION = "22222222-2222-4222-8222-222222222222";
const KEY = "33333333-3333-4333-8333-333333333333";

describe("attendanceService employee reads and writes (own rows, no key)", () => {
  it("today and challenge send no input: the employee comes from the token (BR35)", async () => {
    vi.mocked(fns.attendanceTodayFn).mockResolvedValueOnce(ok({ periods: [] }));
    vi.mocked(fns.attendanceChallengeFn).mockResolvedValueOnce(ok({ challenge: "c" }));
    await attendanceService.today();
    await attendanceService.createChallenge();
    expect(vi.mocked(fns.attendanceTodayFn).mock.calls).toEqual([[{ data: {} }]]);
    expect(vi.mocked(fns.attendanceChallengeFn).mock.calls).toEqual([[{ data: {} }]]);
  });

  it("breaks send the idempotency key only, never a time or an employee id (A12, BR2)", async () => {
    vi.mocked(fns.attendanceBreakStartFn).mockResolvedValueOnce(ok({}));
    vi.mocked(fns.attendanceBreakEndFn).mockResolvedValueOnce(ok({}));
    await attendanceService.startBreak(KEY);
    await attendanceService.endBreak(KEY);
    expect(vi.mocked(fns.attendanceBreakStartFn).mock.calls).toEqual([[{ data: { body: { idempotency_key: KEY } } }]]);
    expect(vi.mocked(fns.attendanceBreakEndFn).mock.calls).toEqual([[{ data: { body: { idempotency_key: KEY } } }]]);
  });

  it("history sends the month; evidence sends the punch id as a path param", async () => {
    vi.mocked(fns.attendanceMyHistoryFn).mockResolvedValueOnce(ok({ days: [] }));
    vi.mocked(fns.attendanceMyEvidenceFn).mockResolvedValueOnce(ok({ items: [] }));
    await attendanceService.myHistory({ month: "2027-01" });
    await attendanceService.myPunchEvidence(ID);
    expect(vi.mocked(fns.attendanceMyHistoryFn).mock.calls).toEqual([[{ data: { query: { month: "2027-01" } } }]]);
    expect(vi.mocked(fns.attendanceMyEvidenceFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
  });

  it("a 404 of another owner's evidence reaches the caller as ApiClientError (AC38)", async () => {
    vi.mocked(fns.attendanceMyEvidenceFn).mockResolvedValueOnce(fail(404, "Not found", { code: "NOT_FOUND" }));
    const error = await attendanceService.myPunchEvidence(ID).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).status).toBe(404);
  });

  it("clockIn and clockOut go through the BFF punch route, never a server function with the photo", async () => {
    const input = {
      photo: new File(["x"], "selfie.jpg", { type: "image/jpeg" }),
      challenge: "c".repeat(32),
      latitude: -6.2,
      longitude: 106.8,
      accuracy_m: 12,
      position_at: "2027-01-05T02:00:00Z",
      device_id: "d".repeat(32),
      idempotency_key: KEY,
    };
    vi.mocked(upload.postPunch).mockResolvedValue({ punch_id: ID } as never);
    await attendanceService.clockIn(input);
    await attendanceService.clockOut({ ...input, note: "Macet di jalan tol" });
    expect(vi.mocked(upload.postPunch).mock.calls.map(([kind]) => kind)).toEqual(["clock-in", "clock-out"]);
    expect(vi.mocked(upload.postPunch).mock.calls[1]?.[1]).toMatchObject({ note: "Macet di jalan tol" });
  });

  it("a punch error is not swallowed: the hook decides if the answer is lost (FD03)", async () => {
    vi.mocked(upload.postPunch).mockRejectedValueOnce(new TypeError("Failed to fetch"));
    await expect(
      attendanceService.clockIn({
        photo: new File(["x"], "s.jpg", { type: "image/jpeg" }),
        challenge: "c".repeat(32),
        latitude: 0,
        longitude: 0,
        accuracy_m: 1,
        position_at: "2027-01-05T02:00:00Z",
        device_id: "d".repeat(32),
        idempotency_key: KEY,
      }),
    ).rejects.toBeInstanceOf(TypeError);
  });
});

describe("attendanceService HR reads", () => {
  it("record list, detail, and evidence pass the URL filters and the id", async () => {
    vi.mocked(fns.attendanceRecordListFn).mockResolvedValueOnce(ok({ items: [] }));
    vi.mocked(fns.attendanceRecordDetailFn).mockResolvedValueOnce(ok({}));
    vi.mocked(fns.attendanceRecordEvidenceFn).mockResolvedValueOnce(ok({}));
    await attendanceService.listRecords({ month: "2027-01", page: 2, take: 25 });
    await attendanceService.recordDetail(ID);
    await attendanceService.recordEvidence(ID);
    expect(vi.mocked(fns.attendanceRecordListFn).mock.calls).toEqual([[{ data: { query: { month: "2027-01", page: 2, take: 25 } } }]]);
    expect(vi.mocked(fns.attendanceRecordDetailFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    expect(vi.mocked(fns.attendanceRecordEvidenceFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
  });

  it("a 422 FILTER_TOO_BROAD is an ApiClientError with its code (AC39)", async () => {
    vi.mocked(fns.attendanceRecordListFn).mockResolvedValueOnce(fail(422, "Too broad", { code: "FILTER_TOO_BROAD" }));
    const error = await attendanceService.listRecords({}).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).body).toMatchObject({ code: "FILTER_TOO_BROAD" });
  });

  it("anomalies, lookups, geofences, exceptions, print, and the corrections report forward their query", async () => {
    for (const fn of [
      fns.attendanceAnomalyListFn,
      fns.attendanceEmployeeLookupFn,
      fns.attendanceGeofenceListFn,
      fns.attendanceExceptionListFn,
      fns.attendanceExportPrintFn,
      fns.attendanceCorrectionReportFn,
    ]) {
      vi.mocked(fn).mockResolvedValueOnce(ok({ items: [] }));
    }
    await attendanceService.listAnomalies({ kind: "LATE", page: 1 });
    await attendanceService.lookupEmployees({ search: "bud", take: 20 });
    await attendanceService.listGeofences({ page: 1 });
    await attendanceService.listGeofenceExceptions({ status: "ACTIVE" });
    await attendanceService.exportPrint({ from: "2027-01-01", until: "2027-01-31" });
    await attendanceService.correctionReport({ month: "2027-01" });
    expect(vi.mocked(fns.attendanceAnomalyListFn).mock.calls[0]?.[0]).toEqual({ data: { query: { kind: "LATE", page: 1 } } });
    expect(vi.mocked(fns.attendanceEmployeeLookupFn).mock.calls[0]?.[0]).toEqual({ data: { query: { search: "bud", take: 20 } } });
    expect(vi.mocked(fns.attendanceGeofenceListFn).mock.calls[0]?.[0]).toEqual({ data: { query: { page: 1 } } });
    expect(vi.mocked(fns.attendanceExceptionListFn).mock.calls[0]?.[0]).toEqual({ data: { query: { status: "ACTIVE" } } });
    expect(vi.mocked(fns.attendanceExportPrintFn).mock.calls[0]?.[0]).toEqual({
      data: { query: { from: "2027-01-01", until: "2027-01-31" } },
    });
    expect(vi.mocked(fns.attendanceCorrectionReportFn).mock.calls[0]?.[0]).toEqual({ data: { query: { month: "2027-01" } } });
  });

  it("geofence detail passes the location id", async () => {
    vi.mocked(fns.attendanceGeofenceDetailFn).mockResolvedValueOnce(ok({}));
    await attendanceService.geofenceLocation(LOCATION);
    expect(vi.mocked(fns.attendanceGeofenceDetailFn).mock.calls).toEqual([[{ data: { params: { locationId: LOCATION } } }]]);
  });
});

describe("attendanceService HR writes", () => {
  it("correct sends the body with the row version and the id as a path param (AC54)", async () => {
    vi.mocked(fns.attendanceCorrectFn).mockResolvedValueOnce(ok({}));
    const body = { target: "CLOCK_IN", new_time: "2027-01-05T02:00:00Z", reason: "Lupa absen masuk", row_version: 3, idempotency_key: KEY };
    await attendanceService.correct(ID, body as never);
    expect(vi.mocked(fns.attendanceCorrectFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body } }]]);
  });

  it("a 409 STALE_VERSION reaches the caller (AC54)", async () => {
    vi.mocked(fns.attendanceCorrectFn).mockResolvedValueOnce(fail(409, "Stale", { code: "STALE_VERSION" }));
    const error = await attendanceService.correct(ID, {} as never).catch((e: unknown) => e);
    expect((error as ApiClientError).status).toBe(409);
  });

  it("absence, version create and cancel, exception create and cancel send body and params", async () => {
    for (const fn of [
      fns.attendanceAbsenceFn,
      fns.attendanceGeofenceVersionCreateFn,
      fns.attendanceGeofenceVersionCancelFn,
      fns.attendanceExceptionCreateFn,
      fns.attendanceExceptionCancelFn,
    ]) {
      vi.mocked(fn).mockResolvedValueOnce(ok({}));
    }
    const body = { idempotency_key: KEY } as never;
    await attendanceService.setAbsence(body);
    await attendanceService.createGeofenceVersion(LOCATION, body);
    await attendanceService.cancelGeofenceVersion(LOCATION, ID, body);
    await attendanceService.createGeofenceException(body);
    await attendanceService.cancelGeofenceException(ID, body);
    expect(vi.mocked(fns.attendanceAbsenceFn).mock.calls[0]?.[0]).toEqual({ data: { body } });
    expect(vi.mocked(fns.attendanceGeofenceVersionCreateFn).mock.calls[0]?.[0]).toEqual({ data: { params: { locationId: LOCATION }, body } });
    expect(vi.mocked(fns.attendanceGeofenceVersionCancelFn).mock.calls[0]?.[0]).toEqual({
      data: { params: { locationId: LOCATION, versionId: ID }, body },
    });
    expect(vi.mocked(fns.attendanceExceptionCreateFn).mock.calls[0]?.[0]).toEqual({ data: { body } });
    expect(vi.mocked(fns.attendanceExceptionCancelFn).mock.calls[0]?.[0]).toEqual({ data: { params: { id: ID }, body } });
  });
});

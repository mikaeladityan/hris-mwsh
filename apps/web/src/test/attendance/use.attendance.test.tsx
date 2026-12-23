/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";

vi.mock("@/features/attendance/attendance.service", () => ({
  today: vi.fn(),
  createChallenge: vi.fn(),
  clockIn: vi.fn(),
  clockOut: vi.fn(),
  startBreak: vi.fn(),
  endBreak: vi.fn(),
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
  correct: vi.fn(),
  setAbsence: vi.fn(),
  createGeofenceVersion: vi.fn(),
  cancelGeofenceVersion: vi.fn(),
  createGeofenceException: vi.fn(),
  cancelGeofenceException: vi.fn(),
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import { ATTENDANCE_KEY } from "@/features/attendance/attendance.queries";
import * as attendanceService from "@/features/attendance/attendance.service";
import {
  useAttendanceRecords,
  useAttendanceToday,
  useMyAttendanceHistory,
} from "@/features/attendance/use.attendance";
import {
  useActionAttendanceBreak,
  useActionAttendanceChallenge,
  useActionAttendancePunch,
  useFormAttendanceCorrection,
} from "@/features/attendance/use.attendance-actions";
import { PERMISSIONS } from "@/shared/permissions";

const ID = "11111111-1111-4111-8111-111111111111";
const KEY = "33333333-3333-4333-8333-333333333333";

function makeWrapper(permissions: string[], signedIn = true) {
  const store = createStore();
  if (signedIn) {
    store.set(currentUserAtom, {
      id: "actor",
      email: "x@example.test",
      status: "ACTIVE",
      role: "staff",
      is_system: false,
      permissions,
      profile: { first_name: "Mika", last_name: null, photo: null },
    });
  }
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <Provider store={store}>
      <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    </Provider>
  );
  return { wrapper, qc, store };
}

afterEach(() => vi.clearAllMocks());

describe("attendance reads (each waits for the account and its key, L073)", () => {
  it("today and the month history need only the account: own rows, no key", async () => {
    vi.mocked(attendanceService.today).mockResolvedValue({} as never);
    vi.mocked(attendanceService.myHistory).mockResolvedValue({} as never);
    const { wrapper } = makeWrapper([]);
    renderHook(() => useAttendanceToday(), { wrapper });
    renderHook(() => useMyAttendanceHistory({ month: "2027-01" }), { wrapper });
    await waitFor(() => expect(attendanceService.today).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(attendanceService.myHistory).toHaveBeenCalledWith({ month: "2027-01" }));
  });

  it("today does not run before the account is known", () => {
    const { wrapper } = makeWrapper([], false);
    renderHook(() => useAttendanceToday(), { wrapper });
    expect(attendanceService.today).not.toHaveBeenCalled();
  });

  it("the record list does not run without attendance:read and runs with it", async () => {
    vi.mocked(attendanceService.listRecords).mockResolvedValue({ items: [] } as never);
    renderHook(() => useAttendanceRecords({}), { wrapper: makeWrapper([PERMISSIONS.attendance.geofenceManage]).wrapper });
    expect(attendanceService.listRecords).not.toHaveBeenCalled();
    renderHook(() => useAttendanceRecords({}), { wrapper: makeWrapper([PERMISSIONS.attendance.read]).wrapper });
    await waitFor(() => expect(attendanceService.listRecords).toHaveBeenCalledTimes(1));
  });
});

describe("punch, challenge, and break actions (own rows, FD10)", () => {
  it("a punch calls the service for its kind and refreshes today and the history on success", async () => {
    vi.mocked(attendanceService.clockIn).mockResolvedValue({ punch_id: "p1" } as never);
    const { wrapper, qc, store } = makeWrapper([]);
    const spy = vi.spyOn(qc, "invalidateQueries");
    const { result } = renderHook(() => useActionAttendancePunch(), { wrapper });
    const input = { photo: new File(["x"], "s.jpg"), idempotency_key: KEY } as never;
    await act(async () => {
      await result.current.mutateAsync({ kind: "clock-in", input });
    });
    expect(attendanceService.clockIn).toHaveBeenCalledWith(input);
    expect(attendanceService.clockOut).not.toHaveBeenCalled();
    expect(spy).toHaveBeenCalledWith({ queryKey: ATTENDANCE_KEY, type: "all" });
    expect(store.get(notificationAtom)).toMatchObject({ message: "Absen masuk tercatat" });
  });

  it("a clock-out toasts 'Absen pulang tercatat'", async () => {
    vi.mocked(attendanceService.clockOut).mockResolvedValue({} as never);
    const { wrapper, store } = makeWrapper([]);
    const { result } = renderHook(() => useActionAttendancePunch(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ kind: "clock-out", input: {} as never });
    });
    expect(store.get(notificationAtom)).toMatchObject({ message: "Absen pulang tercatat" });
  });

  it("a punch error is left to the screen: no global toast, and no refresh (NOTE_REQUIRED opens a step)", async () => {
    vi.mocked(attendanceService.clockIn).mockRejectedValue(new ApiClientError(422, "Catatan wajib", { code: "NOTE_REQUIRED" }));
    const { wrapper, qc, store } = makeWrapper([]);
    const spy = vi.spyOn(qc, "invalidateQueries");
    const { result } = renderHook(() => useActionAttendancePunch(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ kind: "clock-in", input: {} as never }).catch(() => undefined);
    });
    await waitFor(() => expect(result.current.isError).toBe(true));
    expect((result.current.error as ApiClientError).body).toMatchObject({ code: "NOTE_REQUIRED" });
    expect(store.get(errorAtom).message).toBe("");
    expect(spy).not.toHaveBeenCalled();
  });

  it("a challenge refreshes nothing", async () => {
    vi.mocked(attendanceService.createChallenge).mockResolvedValue({ challenge: "c" } as never);
    const { wrapper, qc } = makeWrapper([]);
    const spy = vi.spyOn(qc, "invalidateQueries");
    const { result } = renderHook(() => useActionAttendanceChallenge(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync();
    });
    expect(spy).not.toHaveBeenCalled();
  });

  it("a break start and end send the key only and refresh today", async () => {
    vi.mocked(attendanceService.startBreak).mockResolvedValue({} as never);
    vi.mocked(attendanceService.endBreak).mockResolvedValue({} as never);
    const { wrapper, qc } = makeWrapper([]);
    const spy = vi.spyOn(qc, "invalidateQueries");
    const { result } = renderHook(() => useActionAttendanceBreak(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ kind: "start", idempotencyKey: KEY });
      await result.current.mutateAsync({ kind: "end", idempotencyKey: KEY });
    });
    expect(attendanceService.startBreak).toHaveBeenCalledWith(KEY);
    expect(attendanceService.endBreak).toHaveBeenCalledWith(KEY);
    expect(spy).toHaveBeenCalledWith({ queryKey: ATTENDANCE_KEY, type: "all" });
  });
});

describe("correction (HR write)", () => {
  it("refreshes the attendance reads and toasts 'Waktu diubah' on success", async () => {
    vi.mocked(attendanceService.correct).mockResolvedValue({} as never);
    const { wrapper, qc, store } = makeWrapper([PERMISSIONS.attendance.correct]);
    const spy = vi.spyOn(qc, "invalidateQueries");
    const { result } = renderHook(() => useFormAttendanceCorrection(), { wrapper });
    const body = { reason: "Lupa absen" } as never;
    await act(async () => {
      await result.current.mutateAsync({ id: ID, body });
    });
    expect(attendanceService.correct).toHaveBeenCalledWith(ID, body);
    expect(spy).toHaveBeenCalledWith({ queryKey: ATTENDANCE_KEY, type: "all" });
    expect(store.get(notificationAtom)).toMatchObject({ message: "Waktu diubah" });
  });

  it("a 409 STALE_VERSION is left to the form: the Alert 'Data sudah berubah' is the screen's, not a toast", async () => {
    vi.mocked(attendanceService.correct).mockRejectedValue(new ApiClientError(409, "Stale", { code: "STALE_VERSION" }));
    const { wrapper, store } = makeWrapper([PERMISSIONS.attendance.correct]);
    const { result } = renderHook(() => useFormAttendanceCorrection(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ id: ID, body: {} as never }).catch(() => undefined);
    });
    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(store.get(errorAtom).message).toBe("");
  });
});

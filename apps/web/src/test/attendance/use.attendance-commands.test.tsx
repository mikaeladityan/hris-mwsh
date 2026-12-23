/** @vitest-environment jsdom */
// FS10, FS12: the HR writes of attendance send one idempotency key for each attempt and resend a lost answer with the same key.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { notificationAtom } from "@/shared/store";

vi.mock("@/features/attendance/attendance.service", () => ({
  correct: vi.fn(),
  setAbsence: vi.fn(),
  createGeofenceVersion: vi.fn(),
  createGeofenceException: vi.fn(),
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import * as attendanceService from "@/features/attendance/attendance.service";
import {
  useAbsenceSlot,
  useCorrectionSlot,
  useFormAttendanceAbsence,
  useFormAttendanceCorrection,
  useFormGeofenceException,
  useFormGeofenceVersion,
  useGeofenceExceptionSlot,
  useGeofenceVersionSlot,
} from "@/features/attendance/use.attendance-commands";

const ID = "11111111-1111-4111-8111-111111111111";
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

function setup() {
  const store = createStore();
  store.set(currentUserAtom, {
    id: "actor",
    email: "hr@example.test",
    status: "ACTIVE",
    role: "hr",
    is_system: false,
    permissions: [],
    profile: { first_name: "Mika", last_name: null, photo: null },
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <Provider store={store}>
      <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    </Provider>
  );
  return { wrapper, store };
}

afterEach(() => vi.resetAllMocks());

const correction = { target: "IN", new_time: "2027-01-05T02:00:00Z", reason: "Lupa absen masuk", row_version: 3 } as const;

describe("correction command (BR22, BR42, AC54)", () => {
  it("adds one UUID key to the command, calls the service for the record, and toasts on success", async () => {
    vi.mocked(attendanceService.correct).mockResolvedValue({} as never);
    const { wrapper, store } = setup();
    const { result } = renderHook(() => useFormAttendanceCorrection(useCorrectionSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ ...correction });
    });
    expect(attendanceService.correct).toHaveBeenCalledTimes(1);
    const [id, body] = vi.mocked(attendanceService.correct).mock.calls[0] ?? [];
    expect(id).toBe(ID);
    expect(body).toMatchObject({ ...correction });
    expect(body?.idempotency_key).toMatch(UUID);
    expect(store.get(notificationAtom)).toMatchObject({ message: "Waktu diubah" });
  });

  it("a lost answer is uncertain and Kirim Ulang sends the same key and the same payload (FS12)", async () => {
    vi.mocked(attendanceService.correct).mockRejectedValueOnce(new TypeError("Failed to fetch")).mockResolvedValueOnce({} as never);
    const { wrapper } = setup();
    const { result } = renderHook(() => useFormAttendanceCorrection(useCorrectionSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ ...correction }).catch(() => undefined);
    });
    await waitFor(() => expect(result.current.uncertain).toBe(true));
    await act(async () => {
      await result.current.resend();
    });
    const [first, second] = vi.mocked(attendanceService.correct).mock.calls.map(([, body]) => body);
    expect(second?.idempotency_key).toBe(first?.idempotency_key);
    expect(second).toEqual(first);
  });

  it("a confirmed 409 STALE_VERSION is a failure, not an uncertain state: the key is released", async () => {
    vi.mocked(attendanceService.correct).mockRejectedValue(new ApiClientError(409, "Data berubah", { code: "STALE_VERSION" }));
    const { wrapper } = setup();
    const { result } = renderHook(() => useFormAttendanceCorrection(useCorrectionSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ ...correction }).catch(() => undefined);
    });
    expect(result.current.uncertain).toBe(false);
  });
});

describe("an act-as session (AB29, AC87)", () => {
  it("a 403 ACT_AS_BLOCKED is a confirmed failure, never an uncertain state: no Kirim Ulang loop", async () => {
    vi.mocked(attendanceService.correct).mockRejectedValue(new ApiClientError(403, "Aksi ini tidak tersedia saat act-as", { code: "ACT_AS_BLOCKED" }));
    const { wrapper } = setup();
    const { result } = renderHook(() => useFormAttendanceCorrection(useCorrectionSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ ...correction }).catch(() => undefined);
    });
    expect(result.current.uncertain).toBe(false);
    expect(attendanceService.correct).toHaveBeenCalledTimes(1);
  });
});

describe("the other HR commands add their own key (S11)", () => {
  it("absence", async () => {
    vi.mocked(attendanceService.setAbsence).mockResolvedValue({} as never);
    const { wrapper } = setup();
    const target = { employeeId: ID, workDate: "2027-01-05", occurrenceNo: 1 };
    const { result } = renderHook(() => useFormAttendanceAbsence(useAbsenceSlot(), target), { wrapper });
    await act(async () => {
      await result.current.submit({ employee_id: ID, work_date: "2027-01-05", occurrence_no: 1, reason: "Tidak datang tanpa kabar" });
    });
    expect(vi.mocked(attendanceService.setAbsence).mock.calls[0]?.[0].idempotency_key).toMatch(UUID);
  });

  it("geofence version", async () => {
    vi.mocked(attendanceService.createGeofenceVersion).mockResolvedValue({} as never);
    const { wrapper } = setup();
    const { result } = renderHook(() => useFormGeofenceVersion(useGeofenceVersionSlot(), ID), { wrapper });
    await act(async () => {
      await result.current.submit({ valid_from: "2027-02-01", zones: [{ name: "Gerbang", latitude: -6.2, longitude: 106.8, radius_m: 100 }] });
    });
    const [locationId, body] = vi.mocked(attendanceService.createGeofenceVersion).mock.calls[0] ?? [];
    expect(locationId).toBe(ID);
    expect(body?.idempotency_key).toMatch(UUID);
  });

  it("geofence exception", async () => {
    vi.mocked(attendanceService.createGeofenceException).mockResolvedValue({} as never);
    const { wrapper } = setup();
    const { result } = renderHook(() => useFormGeofenceException(useGeofenceExceptionSlot()), { wrapper });
    await act(async () => {
      await result.current.submit({ employee_id: ID, mode: "NO_ZONE_CHECK", valid_from: "2027-02-01", valid_until: "2027-02-05", reason: "Tugas luar kota" });
    });
    expect(vi.mocked(attendanceService.createGeofenceException).mock.calls[0]?.[0].idempotency_key).toMatch(UUID);
  });
});

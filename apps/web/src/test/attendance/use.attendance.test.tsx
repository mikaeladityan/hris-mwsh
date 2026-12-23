/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/attendance/attendance.service", () => ({
  today: vi.fn(),
  createChallenge: vi.fn(),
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

import { currentUserAtom } from "@/features/auth/auth.store";
import * as attendanceService from "@/features/attendance/attendance.service";
import type { SidebarGroupConfig } from "@/components/layout/sidebar.config";
import { ANOMALY_URL } from "@/features/attendance/anomaly-badge";
import {
  useAnomalySidebarBadge,
  useAttendanceAnomalyCount,
  useAttendanceRecords,
  useAttendanceToday,
  useMyAttendanceHistory,
} from "@/features/attendance/use.attendance";
import { useActionAttendanceChallenge } from "@/features/attendance/use.attendance-actions";
import { PERMISSIONS } from "@/shared/permissions";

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

  it("the anomaly count reads one row with attendance:read, and nothing without it (the sidebar count lives in the Query cache)", async () => {
    vi.mocked(attendanceService.listAnomalies).mockResolvedValue({ items: [], total: 12, page: 1, take: 1, query: {} } as never);
    const denied = renderHook(() => useAttendanceAnomalyCount(), { wrapper: makeWrapper([PERMISSIONS.attendance.export]).wrapper });
    expect(attendanceService.listAnomalies).not.toHaveBeenCalled();
    expect(denied.result.current.data).toBeUndefined();
    const allowed = renderHook(() => useAttendanceAnomalyCount(), { wrapper: makeWrapper([PERMISSIONS.attendance.read]).wrapper });
    await waitFor(() => expect(allowed.result.current.data?.total).toBe(12));
    expect(vi.mocked(attendanceService.listAnomalies).mock.calls).toEqual([[{ take: 1 }]]);
  });
});

describe("the sidebar count of open anomalies lives in the Query cache (FT07, FT05)", () => {
  const groups = (): SidebarGroupConfig[] => [
    { label: "Absensi", items: [{ title: "Riwayat Absensi", url: "/attendance/records" }, { title: "Antrean Anomali", url: ANOMALY_URL }] },
  ];

  it("puts the total of a one-row read on the item Antrean Anomali, with no atom and no effect that copies it", async () => {
    vi.mocked(attendanceService.listAnomalies).mockResolvedValue({ items: [], total: 7, page: 1, take: 1, query: {} } as never);
    const input = groups();
    const { result } = renderHook(() => useAnomalySidebarBadge(input), { wrapper: makeWrapper([PERMISSIONS.attendance.read]).wrapper });
    // Before the read answers, the groups are the input itself.
    expect(result.current).toBe(input);
    await waitFor(() => expect(result.current[0]?.items[1]?.badge).toBe(7));
    expect(result.current[0]?.items[0]?.badge).toBeUndefined();
    expect(input[0]?.items[1]?.badge).toBeUndefined();
    expect(vi.mocked(attendanceService.listAnomalies).mock.calls).toEqual([[{ take: 1 }]]);
  });

  it("reads nothing and leaves the groups as they are without attendance:read", () => {
    const input = groups();
    const { result } = renderHook(() => useAnomalySidebarBadge(input), { wrapper: makeWrapper([PERMISSIONS.attendance.export]).wrapper });
    expect(attendanceService.listAnomalies).not.toHaveBeenCalled();
    expect(result.current).toBe(input);
  });

  it("leaves the groups as they are when the read fails or the count is zero", async () => {
    vi.mocked(attendanceService.listAnomalies).mockResolvedValue({ items: [], total: 0, page: 1, take: 1, query: {} } as never);
    const input = groups();
    const { result } = renderHook(() => useAnomalySidebarBadge(input), { wrapper: makeWrapper([PERMISSIONS.attendance.read]).wrapper });
    await waitFor(() => expect(attendanceService.listAnomalies).toHaveBeenCalled());
    expect(result.current).toBe(input);
  });
});

describe("the challenge (own rows, FD10)", () => {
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
});

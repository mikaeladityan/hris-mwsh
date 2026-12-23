/** @vitest-environment jsdom */
// The sidebar count of the anomaly queue reads one row and uses `total` (ui.md → Antrean Anomali). UX only: the API decides the scope.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, waitFor } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/attendance/attendance.service", () => ({ listAnomalies: vi.fn() }));

import * as attendanceService from "@/features/attendance/attendance.service";
import { anomalyBadgeAtom } from "@/features/attendance/anomaly-badge";
import { AnomalyBadgeSync } from "@/features/attendance/components/anomalies/anomaly-badge-sync";
import { currentUserAtom } from "@/features/auth/auth.store";
import { PERMISSIONS } from "@/shared/permissions";

afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

function show(permissions: string[]) {
  const store = createStore();
  store.set(currentUserAtom, {
    id: "actor",
    email: "hr@example.test",
    status: "ACTIVE",
    role: "hr",
    is_system: false,
    permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <Provider store={store}>
      <QueryClientProvider client={qc}>
        <AnomalyBadgeSync />
      </QueryClientProvider>
    </Provider>,
  );
  return store;
}

describe("AnomalyBadgeSync", () => {
  it("sets the count from the total of a one-row read for an account with attendance:read", async () => {
    vi.mocked(attendanceService.listAnomalies).mockResolvedValue({ items: [], total: 12, page: 1, take: 1, query: {} } as never);
    const store = show([PERMISSIONS.attendance.read]);
    await waitFor(() => expect(store.get(anomalyBadgeAtom)).toBe(12));
    expect(vi.mocked(attendanceService.listAnomalies).mock.calls).toEqual([[{ take: 1 }]]);
  });

  it("reads nothing and keeps the count at zero without attendance:read", () => {
    const store = show([PERMISSIONS.attendance.export]);
    expect(attendanceService.listAnomalies).not.toHaveBeenCalled();
    expect(store.get(anomalyBadgeAtom)).toBe(0);
  });

  it("keeps the count at zero when the read fails", async () => {
    vi.mocked(attendanceService.listAnomalies).mockRejectedValue(new Error("down"));
    const store = show([PERMISSIONS.attendance.read]);
    await waitFor(() => expect(attendanceService.listAnomalies).toHaveBeenCalled());
    expect(store.get(anomalyBadgeAtom)).toBe(0);
  });
});

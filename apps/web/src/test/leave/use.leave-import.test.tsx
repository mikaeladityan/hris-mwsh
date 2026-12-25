/** @vitest-environment jsdom */
// The adjustment upload hooks (leave ui.md → Upload wizard): the preview mutation and the one invalidation after a final run.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/leave/leave.service", () => ({ uploadAdjustmentPreview: vi.fn(), importStatus: vi.fn() }));

import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { LEAVE_KEY } from "@/features/leave/leave.queries";
import * as leaveService from "@/features/leave/leave.service";
import { useFormLeaveAdjustmentPreview, useLeaveImportStatus } from "@/features/leave/use.leave";

const IMPORT_ID = "22222222-2222-4222-8222-222222222222";

const user: AuthUser = {
  id: "u1",
  email: "a@b.com",
  status: "ACTIVE",
  role: "STAFF",
  permissions: ["leave:balance:adjust"],
  profile: { first_name: "Mika", last_name: null, photo: null },
};

function setup() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const store = createStore();
  store.set(currentUserAtom, user);
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={qc}>
      <JotaiProvider store={store}>{children}</JotaiProvider>
    </QueryClientProvider>
  );
  return { qc, wrapper };
}

afterEach(() => vi.resetAllMocks());

describe("useFormLeaveAdjustmentPreview", () => {
  it("sends the file and the reason to the service", async () => {
    const { wrapper } = setup();
    const file = new File(["a,b"], "p.csv", { type: "text/csv" });
    vi.mocked(leaveService.uploadAdjustmentPreview).mockResolvedValue({ import_id: IMPORT_ID } as never);
    const { result } = renderHook(() => useFormLeaveAdjustmentPreview(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ file, reason: "Saldo awal tahun 2027" });
    });
    expect(vi.mocked(leaveService.uploadAdjustmentPreview).mock.calls).toEqual([[file, "Saldo awal tahun 2027"]]);
  });
});

describe("useLeaveImportStatus", () => {
  it("marks the leave root stale once after the run is completed", async () => {
    const { qc, wrapper } = setup();
    const spy = vi.spyOn(qc, "invalidateQueries");
    vi.mocked(leaveService.importStatus).mockResolvedValue({ import_id: IMPORT_ID, state: "completed" } as never);
    const { result, rerender } = renderHook(() => useLeaveImportStatus(IMPORT_ID), { wrapper });
    await waitFor(() => expect(result.current.data?.state).toBe("completed"));
    await waitFor(() => expect(spy).toHaveBeenCalledWith({ queryKey: [...LEAVE_KEY], type: "all" }));
    rerender();
    expect(spy.mock.calls.filter(([filter]) => JSON.stringify(filter?.queryKey) === JSON.stringify(LEAVE_KEY))).toHaveLength(1);
  });

  it("does not invalidate while the run is active", async () => {
    const { qc, wrapper } = setup();
    const spy = vi.spyOn(qc, "invalidateQueries");
    vi.mocked(leaveService.importStatus).mockResolvedValue({ import_id: IMPORT_ID, state: "active", progress: 10 } as never);
    const { result } = renderHook(() => useLeaveImportStatus(IMPORT_ID), { wrapper });
    await waitFor(() => expect(result.current.data?.state).toBe("active"));
    expect(spy).not.toHaveBeenCalled();
  });
});

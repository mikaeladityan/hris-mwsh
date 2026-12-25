/** @vitest-environment jsdom */
// The adjustment upload hooks (leave ui.md → Upload wizard): the preview mutation and the one invalidation after a final run.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/leave/leave.service", () => ({ uploadAdjustmentPreview: vi.fn(), importStatus: vi.fn(), executeImport: vi.fn() }));

import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { AuthUser } from "@/features/auth/auth.schema";
import { LEAVE_KEY } from "@/features/leave/leave.queries";
import * as leaveService from "@/features/leave/leave.service";
import { useActionLeaveImportExecute, useFormLeaveAdjustmentPreview, useLeaveImportStatus } from "@/features/leave/use.leave";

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

describe("useActionLeaveImportExecute (tofe-r1-s11-F2)", () => {
  const lost = () => new ApiClientError(504, "gateway");
  const conflict = () => new ApiClientError(409, "x", { code: "NOT_PREVIEWED" });
  const runOf = (state: string) => ({ import_id: IMPORT_ID, state, progress: 0, total_rows: 1, failed_code: null, result: null }) as never;

  it("treats a lost answer as accepted when the status shows the run was taken", async () => {
    const { wrapper } = setup();
    vi.mocked(leaveService.executeImport).mockRejectedValue(lost());
    vi.mocked(leaveService.importStatus).mockResolvedValue(runOf("queued"));
    const { result } = renderHook(() => useActionLeaveImportExecute(), { wrapper });
    await act(async () => {
      await expect(result.current.mutateAsync(IMPORT_ID)).resolves.toEqual({ import_id: IMPORT_ID, state: "queued" });
    });
  });

  it("treats a second execute (409) as accepted when the run is already active", async () => {
    const { wrapper } = setup();
    vi.mocked(leaveService.executeImport).mockRejectedValue(conflict());
    vi.mocked(leaveService.importStatus).mockResolvedValue(runOf("active"));
    const { result } = renderHook(() => useActionLeaveImportExecute(), { wrapper });
    await act(async () => {
      await expect(result.current.mutateAsync(IMPORT_ID)).resolves.toEqual({ import_id: IMPORT_ID, state: "active" });
    });
  });

  it("treats a lost answer as accepted when the status shows a failed run: it may keep saved adjustments (AC23, tofe-r2-r2-s3-F1)", async () => {
    const { wrapper } = setup();
    vi.mocked(leaveService.executeImport).mockRejectedValue(lost());
    vi.mocked(leaveService.importStatus).mockResolvedValue(runOf("failed"));
    const { result } = renderHook(() => useActionLeaveImportExecute(), { wrapper });
    await act(async () => {
      await expect(result.current.mutateAsync(IMPORT_ID)).resolves.toEqual({ import_id: IMPORT_ID, state: "failed" });
    });
  });

  it("passes on the first error, not the status error, when a previewed run gives 404 (tofe-r2-r2-s14-F1)", async () => {
    const { wrapper } = setup();
    const first = lost();
    vi.mocked(leaveService.executeImport).mockRejectedValue(first);
    vi.mocked(leaveService.importStatus).mockRejectedValue(new ApiClientError(404, "x", { code: "NOT_FOUND" }));
    const { result } = renderHook(() => useActionLeaveImportExecute(), { wrapper });
    await act(async () => {
      await expect(result.current.mutateAsync(IMPORT_ID)).rejects.toBe(first);
    });
  });

  it("passes on the first error when the status read fails for another reason (tofe-r2-r2-s14-F1)", async () => {
    const { wrapper } = setup();
    const first = conflict();
    vi.mocked(leaveService.executeImport).mockRejectedValue(first);
    vi.mocked(leaveService.importStatus).mockRejectedValue(new ApiClientError(504, "gateway"));
    const { result } = renderHook(() => useActionLeaveImportExecute(), { wrapper });
    await act(async () => {
      await expect(result.current.mutateAsync(IMPORT_ID)).rejects.toBe(first);
    });
  });

  it("does not read the status after a confirmed rejection that is not a conflict", async () => {
    const { wrapper } = setup();
    vi.mocked(leaveService.executeImport).mockRejectedValue(new ApiClientError(400, "x", { code: "IMPORT_PREVIEW_EXPIRED" }));
    const { result } = renderHook(() => useActionLeaveImportExecute(), { wrapper });
    await act(async () => {
      await expect(result.current.mutateAsync(IMPORT_ID)).rejects.toBeInstanceOf(ApiClientError);
    });
    expect(leaveService.importStatus).not.toHaveBeenCalled();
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

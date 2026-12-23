/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/schedule/import/import.service", () => ({
  importConfig: vi.fn(),
  uploadPreview: vi.fn(),
  execute: vi.fn(),
  status: vi.fn(),
  assignmentResultOf: vi.fn(),
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import * as importService from "@/features/schedule/import/import.service";
import { useActionAssignmentImportExecute, useAssignmentImportConfig, useAssignmentImportStatus, useFormAssignmentImportPreview } from "@/features/schedule/import/use.import";
import { SCHEDULE_KEY } from "@/features/schedule/schedule.queries";
import { ApiClientError } from "@/lib/api-error";

const ID = "11111111-1111-4111-8111-111111111111";

const manager: AuthUser = {
  id: "u1",
  email: "a@b.com",
  status: "ACTIVE",
  role: "STAFF",
  permissions: ["schedule:manage"],
  profile: { first_name: "Mika", last_name: null, photo: null },
};

function setup(user: AuthUser = manager) {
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

afterEach(() => vi.clearAllMocks());

const finished = { import_id: ID, state: "completed", progress: 100, total_rows: 10, failed_code: null, result: null } as never;

describe("assignment import hooks (AC93, AC102)", () => {
  it("the preview hook sends the file only to the service", async () => {
    const { wrapper } = setup();
    vi.mocked(importService.uploadPreview).mockResolvedValueOnce({ import_id: ID } as never);
    const { result } = renderHook(() => useFormAssignmentImportPreview(), { wrapper });
    const file = new File(["A"], "penetapan.csv", { type: "text/csv" });
    await act(async () => {
      await result.current.mutateAsync(file);
    });
    expect(vi.mocked(importService.uploadPreview).mock.calls).toEqual([[file]]);
  });

  it("the execute hook sends only the import_id and exposes a 409 to the page", async () => {
    const { wrapper } = setup();
    vi.mocked(importService.execute).mockRejectedValueOnce(new ApiClientError(409, "Sudah dijalankan"));
    const { result } = renderHook(() => useActionAssignmentImportExecute(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync(ID).catch(() => undefined);
    });
    expect(vi.mocked(importService.execute).mock.calls).toEqual([[ID]]);
    await waitFor(() => expect(result.current.error).toMatchObject({ status: 409 }));
  });

  it("the config hook calls the service with schedule:manage and not without it", async () => {
    vi.mocked(importService.importConfig).mockResolvedValue({ max_rows: 2000 } as never);
    const allowed = setup();
    const { result } = renderHook(() => useAssignmentImportConfig(), { wrapper: allowed.wrapper });
    await waitFor(() => expect(result.current.data).toMatchObject({ max_rows: 2000 }));

    vi.clearAllMocks();
    const denied = setup({ ...manager, permissions: ["schedule:read"] });
    renderHook(() => useAssignmentImportConfig(), { wrapper: denied.wrapper });
    expect(importService.importConfig).not.toHaveBeenCalled();
  });

  it("the status hook does not call the service without an import_id", () => {
    const { wrapper } = setup();
    renderHook(() => useAssignmentImportStatus(null), { wrapper });
    expect(importService.status).not.toHaveBeenCalled();
  });

  it("the status hook does not call the service without schedule:manage (schedule:roster:manage is not enough)", () => {
    const { wrapper } = setup({ ...manager, permissions: ["schedule:read", "schedule:roster:manage"] });
    renderHook(() => useAssignmentImportStatus(ID), { wrapper });
    expect(importService.status).not.toHaveBeenCalled();
  });

  it("invalidates the schedule keys once per import_id after a final state", async () => {
    const { qc, wrapper } = setup();
    vi.mocked(importService.status).mockResolvedValue(finished);
    const spy = vi.spyOn(qc, "invalidateQueries");
    const { result, rerender } = renderHook(() => useAssignmentImportStatus(ID), { wrapper });
    await waitFor(() => expect(result.current.data?.state).toBe("completed"));
    await waitFor(() => expect(spy).toHaveBeenCalledWith({ queryKey: [...SCHEDULE_KEY], type: "all" }));
    rerender();
    await act(async () => {
      await result.current.refetch();
    });
    expect(spy.mock.calls.filter(([filters]) => JSON.stringify(filters?.queryKey) === JSON.stringify([...SCHEDULE_KEY]))).toHaveLength(1);
  });

  it("does not invalidate while the run is still active", async () => {
    const { qc, wrapper } = setup();
    vi.mocked(importService.status).mockResolvedValue({ import_id: ID, state: "active", progress: 40 } as never);
    const spy = vi.spyOn(qc, "invalidateQueries");
    const { result } = renderHook(() => useAssignmentImportStatus(ID), { wrapper });
    await waitFor(() => expect(result.current.data?.state).toBe("active"));
    expect(spy).not.toHaveBeenCalled();
  });
});

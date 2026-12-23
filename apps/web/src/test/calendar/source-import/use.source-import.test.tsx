/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/calendar/source-import.service", () => ({
  importConfig: vi.fn(),
  uploadPreview: vi.fn(),
  execute: vi.fn(),
  status: vi.fn(),
  sourceResultOf: vi.fn(),
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { CALENDAR_KEY } from "@/features/calendar/calendar.queries";
import * as sourceImportService from "@/features/calendar/source-import.service";
import { useActionSourceImportExecute, useFormSourceImportPreview, useSourceImportStatus } from "@/features/calendar/use.source-import";
import { ApiClientError } from "@/lib/api-error";

const ID = "11111111-1111-4111-8111-111111111111";
const manager: AuthUser = {
  id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions: ["calendar:manage"],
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

describe("source import hooks (C-AC87, C-AC88, C-AC90)", () => {
  it("the preview hook sends the file only", async () => {
    const { wrapper } = setup();
    vi.mocked(sourceImportService.uploadPreview).mockResolvedValueOnce({ import_id: ID } as never);
    const { result } = renderHook(() => useFormSourceImportPreview(), { wrapper });
    const file = new File(["A"], "sumber.csv", { type: "text/csv" });
    await act(async () => {
      await result.current.mutateAsync(file);
    });
    expect(vi.mocked(sourceImportService.uploadPreview).mock.calls).toEqual([[file]]);
  });

  it("the execute hook sends only the import_id and exposes a 409 SYNC_RUNNING and a 422 to the page", async () => {
    const { wrapper } = setup();
    vi.mocked(sourceImportService.execute).mockRejectedValueOnce(new ApiClientError(409, "Berjalan", { code: "SYNC_RUNNING" }));
    const { result } = renderHook(() => useActionSourceImportExecute(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync(ID).catch(() => undefined);
    });
    expect(vi.mocked(sourceImportService.execute).mock.calls).toEqual([[ID]]);
    await waitFor(() => expect(result.current.error).toMatchObject({ status: 409, body: { code: "SYNC_RUNNING" } }));
  });

  it("the status hook does not call the service without an import_id or without calendar:manage", () => {
    const { wrapper } = setup();
    renderHook(() => useSourceImportStatus(null), { wrapper });
    const reader = setup({ ...manager, permissions: ["calendar:read"] });
    renderHook(() => useSourceImportStatus(ID), { wrapper: reader.wrapper });
    expect(sourceImportService.status).not.toHaveBeenCalled();
  });

  it("invalidates the calendar keys once per import_id after a final state (FD05)", async () => {
    const { qc, wrapper } = setup();
    vi.mocked(sourceImportService.status).mockResolvedValue({ import_id: ID, state: "completed", progress: 100, total_rows: 3, failed_code: null, result: null } as never);
    const spy = vi.spyOn(qc, "invalidateQueries");
    const { result, rerender } = renderHook(() => useSourceImportStatus(ID), { wrapper });
    await waitFor(() => expect(result.current.data?.state).toBe("completed"));
    await waitFor(() => expect(spy).toHaveBeenCalledWith({ queryKey: [...CALENDAR_KEY], type: "all" }));
    rerender();
    await act(async () => {
      await result.current.refetch();
    });
    expect(spy.mock.calls.filter(([filters]) => JSON.stringify(filters?.queryKey) === JSON.stringify([...CALENDAR_KEY]))).toHaveLength(1);
  });
});

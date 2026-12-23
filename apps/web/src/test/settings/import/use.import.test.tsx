/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { notificationAtom } from "@/shared/store";

vi.mock("@/features/settings/master-data/import/import.service", () => ({
  previewImport: vi.fn(),
  executeImport: vi.fn(),
  getImportStatus: vi.fn(),
  templateUrl: vi.fn(),
}));

import * as service from "@/features/settings/master-data/import/import.service";
import { useActionSettingsImport, useSettingsImportStatus } from "@/features/settings/master-data/import/use.import";

const ID = "11111111-1111-4111-8111-111111111111";
const OTHER_ID = "22222222-2222-4222-8222-222222222222";

let qc: QueryClient;
let store: ReturnType<typeof createStore>;
let invalidate: ReturnType<typeof vi.spyOn>;
const wrapper = ({ children }: { children: ReactNode }) => (
  <JotaiProvider store={store}>
    <QueryClientProvider client={qc}>{children}</QueryClientProvider>
  </JotaiProvider>
);

beforeEach(() => {
  store = createStore();
  qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  invalidate = vi.spyOn(qc, "invalidateQueries");
});
afterEach(() => vi.resetAllMocks());

const rootsInvalidated = () => invalidate.mock.calls.map((call: unknown[]) => (call[0] as { queryKey: string[] }).queryKey[0]);

describe("useActionSettingsImport", () => {
  it("preview uploads the file of the list", async () => {
    vi.mocked(service.previewImport).mockResolvedValue({ import_id: ID } as never);
    const { result } = renderHook(() => useActionSettingsImport("locations"), { wrapper });
    const file = new File(["a"], "a.csv", { type: "text/csv" });
    await act(async () => {
      await result.current.preview.mutateAsync(file);
    });
    expect(vi.mocked(service.previewImport).mock.calls).toEqual([["locations", file]]);
  });

  it("execute sends the import id and the mode", async () => {
    vi.mocked(service.executeImport).mockResolvedValue({ import_id: ID, state: "queued" } as never);
    const { result } = renderHook(() => useActionSettingsImport("locations"), { wrapper });
    await act(async () => {
      await result.current.execute.mutateAsync({ import_id: ID, mode: "skip" });
    });
    expect(vi.mocked(service.executeImport).mock.calls).toEqual([["locations", { import_id: ID, mode: "skip" }]]);
  });

  it("execute sets the toast 'Impor dimulai' when the run is queued, and no toast on an error (DS-M)", async () => {
    vi.mocked(service.executeImport).mockResolvedValueOnce({ import_id: ID, state: "queued" } as never);
    vi.mocked(service.executeImport).mockRejectedValueOnce(new ApiClientError(409, "sudah"));
    const { result } = renderHook(() => useActionSettingsImport("locations"), { wrapper });
    await act(async () => {
      await result.current.execute.mutateAsync({ import_id: ID, mode: "skip" });
    });
    expect(store.get(notificationAtom)).toEqual({ title: "Data Master", message: "Impor dimulai" });
    store.set(notificationAtom, { title: "", message: "" });
    await act(async () => {
      await expect(result.current.execute.mutateAsync({ import_id: ID, mode: "skip" })).rejects.toBeTruthy();
    });
    expect(store.get(notificationAtom).message).toBe("");
  });

  it("execute keeps the ApiClientError of a 409", async () => {
    vi.mocked(service.executeImport).mockRejectedValue(new ApiClientError(409, "Impor ini sudah dijalankan"));
    const { result } = renderHook(() => useActionSettingsImport("locations"), { wrapper });
    await act(async () => {
      await expect(result.current.execute.mutateAsync({ import_id: ID, mode: "skip" })).rejects.toMatchObject({ status: 409 });
    });
  });
});

describe("useSettingsImportStatus: refresh of the lists", () => {
  it("does not call the API without an import id", () => {
    renderHook(() => useSettingsImportStatus("locations", null), { wrapper });
    expect(service.getImportStatus).not.toHaveBeenCalled();
  });

  it("does not refresh the lists while the run is active", async () => {
    vi.mocked(service.getImportStatus).mockResolvedValue({ import_id: ID, state: "active", progress: 40 } as never);
    const { result } = renderHook(() => useSettingsImportStatus("locations", ID), { wrapper });
    await waitFor(() => expect(result.current.data?.state).toBe("active"));
    expect(rootsInvalidated()).toEqual([]);
  });

  it("refreshes the master data once when the run completes, also after a re-render (AC79)", async () => {
    vi.mocked(service.getImportStatus).mockResolvedValue({ import_id: ID, state: "completed", progress: 100 } as never);
    const { result, rerender } = renderHook(() => useSettingsImportStatus("locations", ID), { wrapper });
    await waitFor(() => expect(result.current.data?.state).toBe("completed"));
    await waitFor(() => expect(rootsInvalidated()).toContain("settings.master-data"));
    const count = invalidate.mock.calls.length;
    rerender();
    await qc.refetchQueries();
    expect(invalidate.mock.calls.length).toBe(count);
  });

  it("refreshes once when the run fails too, because earlier chunks are written", async () => {
    vi.mocked(service.getImportStatus).mockResolvedValue({ import_id: ID, state: "failed", progress: 30 } as never);
    const { result } = renderHook(() => useSettingsImportStatus("locations", ID), { wrapper });
    await waitFor(() => expect(result.current.data?.state).toBe("failed"));
    await waitFor(() => expect(rootsInvalidated()).toContain("settings.master-data"));
  });

  it("refreshes once for each import id", async () => {
    vi.mocked(service.getImportStatus).mockResolvedValue({ state: "completed", progress: 100 } as never);
    const { result, rerender } = renderHook(({ id }) => useSettingsImportStatus("locations", id), {
      wrapper,
      initialProps: { id: ID },
    });
    await waitFor(() => expect(result.current.data?.state).toBe("completed"));
    await waitFor(() => expect(invalidate).toHaveBeenCalled());
    const first = invalidate.mock.calls.length;
    rerender({ id: OTHER_ID });
    await waitFor(() => expect(invalidate.mock.calls.length).toBeGreaterThan(first));
  });
});

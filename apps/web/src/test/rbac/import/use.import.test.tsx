/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { notificationAtom } from "@/shared/store";

vi.mock("@/features/rbac/import/import.service", () => ({
  previewImport: vi.fn(),
  executeImport: vi.fn(),
  getImportStatus: vi.fn(),
  templateUrl: vi.fn(),
}));

import * as service from "@/features/rbac/import/import.service";
import { useActionRbacImport, useRbacImportStatus } from "@/features/rbac/import/use.import";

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

describe("useActionRbacImport", () => {
  it("preview uploads the file of the target", async () => {
    vi.mocked(service.previewImport).mockResolvedValue({ import_id: ID } as never);
    const { result } = renderHook(() => useActionRbacImport("positions"), { wrapper });
    const file = new File(["a"], "a.csv", { type: "text/csv" });
    await act(async () => {
      await result.current.preview.mutateAsync(file);
    });
    expect(vi.mocked(service.previewImport).mock.calls).toEqual([["positions", file]]);
  });

  it("execute sends the import id of the target and keeps a 409", async () => {
    vi.mocked(service.executeImport).mockResolvedValueOnce({ import_id: ID, state: "queued" } as never);
    vi.mocked(service.executeImport).mockRejectedValueOnce(new ApiClientError(409, "sudah"));
    const { result } = renderHook(() => useActionRbacImport("divisions"), { wrapper });
    await act(async () => {
      await result.current.execute.mutateAsync({ import_id: ID });
    });
    expect(vi.mocked(service.executeImport).mock.calls[0]).toEqual(["divisions", { import_id: ID }]);
    await act(async () => {
      await expect(result.current.execute.mutateAsync({ import_id: ID })).rejects.toMatchObject({ status: 409 });
    });
  });
});

describe("useActionRbacImport: toast (DS-M)", () => {
  it("sets 'Impor dimulai' when the run is queued and no toast on an error", async () => {
    vi.mocked(service.executeImport).mockResolvedValueOnce({ import_id: ID, state: "queued" } as never);
    vi.mocked(service.executeImport).mockRejectedValueOnce(new ApiClientError(409, "sudah"));
    const { result } = renderHook(() => useActionRbacImport("divisions"), { wrapper });
    await act(async () => {
      await result.current.execute.mutateAsync({ import_id: ID });
    });
    expect(store.get(notificationAtom)).toEqual({ title: "Struktur Organisasi", message: "Impor dimulai" });
    store.set(notificationAtom, { title: "", message: "" });
    await act(async () => {
      await expect(result.current.execute.mutateAsync({ import_id: ID })).rejects.toBeTruthy();
    });
    expect(store.get(notificationAtom).message).toBe("");
  });
});

describe("useRbacImportStatus: refresh of the division tree and the position list", () => {
  it("does not call the API without an import id", () => {
    renderHook(() => useRbacImportStatus("divisions", null), { wrapper });
    expect(service.getImportStatus).not.toHaveBeenCalled();
  });

  it("does not refresh while the run is active", async () => {
    vi.mocked(service.getImportStatus).mockResolvedValue({ state: "active", progress: 40 } as never);
    const { result } = renderHook(() => useRbacImportStatus("divisions", ID), { wrapper });
    await waitFor(() => expect(result.current.data?.state).toBe("active"));
    expect(rootsInvalidated()).toEqual([]);
  });

  it("refreshes the division tree and the position list once when the run completes", async () => {
    vi.mocked(service.getImportStatus).mockResolvedValue({ state: "completed", progress: 100 } as never);
    const { result, rerender } = renderHook(() => useRbacImportStatus("positions", ID), { wrapper });
    await waitFor(() => expect(result.current.data?.state).toBe("completed"));
    await waitFor(() => expect(rootsInvalidated().sort()).toEqual(["rbac.division", "rbac.position"]));
    const count = invalidate.mock.calls.length;
    rerender();
    await qc.refetchQueries();
    expect(invalidate.mock.calls.length).toBe(count);
  });

  it("refreshes when the run fails too, and once for each import id", async () => {
    vi.mocked(service.getImportStatus).mockResolvedValue({ state: "failed", progress: 30 } as never);
    const { result, rerender } = renderHook(({ id }) => useRbacImportStatus("divisions", id), {
      wrapper,
      initialProps: { id: ID },
    });
    await waitFor(() => expect(result.current.data?.state).toBe("failed"));
    await waitFor(() => expect(invalidate).toHaveBeenCalledTimes(2));
    rerender({ id: OTHER_ID });
    await waitFor(() => expect(invalidate).toHaveBeenCalledTimes(4));
  });
});

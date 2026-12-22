/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/calendar/entry-import.service", () => ({
  importConfig: vi.fn(),
  uploadPreview: vi.fn(),
  execute: vi.fn(),
  status: vi.fn(),
  entryResultOf: vi.fn(),
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { CALENDAR_KEY } from "@/features/calendar/calendar.queries";
import * as entryImportService from "@/features/calendar/entry-import.service";
import {
  entryImportErrorMessage,
  useActionEntryImportExecute,
  useEntryImportStatus,
  useFormEntryImportPreview,
} from "@/features/calendar/use.entry-import";
import { ApiClientError } from "@/lib/api-error";
import { IMPORT_RATE_LIMIT_MESSAGE } from "@/components/import/import-messages";

const ID = "11111111-1111-4111-8111-111111111111";

const manager: AuthUser = {
  id: "u1",
  email: "a@b.com",
  status: "ACTIVE",
  role: "STAFF",
  permissions: ["calendar:manage"],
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

describe("entry import hooks (C-AC76, C-AC80, C-AC81, C-AC86)", () => {
  it("the preview hook sends the file and the reason to the service", async () => {
    const { wrapper } = setup();
    vi.mocked(entryImportService.uploadPreview).mockResolvedValueOnce({ import_id: ID } as never);
    const { result } = renderHook(() => useFormEntryImportPreview(), { wrapper });
    const file = new File(["A"], "hari.csv", { type: "text/csv" });
    await act(async () => {
      await result.current.mutateAsync({ file, reason: "Libur 2027" });
    });
    expect(vi.mocked(entryImportService.uploadPreview).mock.calls).toEqual([[file, "Libur 2027"]]);
  });

  it("the execute hook sends only the import_id and exposes a 409 to the page", async () => {
    const { wrapper } = setup();
    vi.mocked(entryImportService.execute).mockRejectedValueOnce(new ApiClientError(409, "Sudah dijalankan"));
    const { result } = renderHook(() => useActionEntryImportExecute(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync(ID).catch(() => undefined);
    });
    expect(vi.mocked(entryImportService.execute).mock.calls).toEqual([[ID]]);
    await waitFor(() => expect(result.current.error).toMatchObject({ status: 409 }));
  });

  it("maps the 429 to the import text and keeps the message of the other errors", () => {
    expect(entryImportErrorMessage(new ApiClientError(429, "Too many requests"))).toBe(IMPORT_RATE_LIMIT_MESSAGE);
    expect(entryImportErrorMessage(new ApiClientError(413, "Berkas melebihi batas ukuran"))).toBe("Berkas melebihi batas ukuran");
    expect(entryImportErrorMessage(new Error("boom"))).toBeNull();
  });

  it("the status hook does not call the service without an import_id", () => {
    const { wrapper } = setup();
    renderHook(() => useEntryImportStatus(null), { wrapper });
    expect(entryImportService.status).not.toHaveBeenCalled();
  });

  it("the status hook does not call the service without calendar:manage", () => {
    const { wrapper } = setup({ ...manager, permissions: ["calendar:read"] });
    renderHook(() => useEntryImportStatus(ID), { wrapper });
    expect(entryImportService.status).not.toHaveBeenCalled();
  });

  it("invalidates the calendar keys once per import_id after a final state (FD05)", async () => {
    const { qc, wrapper } = setup();
    vi.mocked(entryImportService.status).mockResolvedValue(finished);
    const spy = vi.spyOn(qc, "invalidateQueries");
    const { result, rerender } = renderHook(() => useEntryImportStatus(ID), { wrapper });
    await waitFor(() => expect(result.current.data?.state).toBe("completed"));
    await waitFor(() => expect(spy).toHaveBeenCalledWith({ queryKey: [...CALENDAR_KEY], type: "all" }));
    rerender();
    await act(async () => {
      await result.current.refetch();
    });
    expect(spy.mock.calls.filter(([filters]) => JSON.stringify(filters?.queryKey) === JSON.stringify([...CALENDAR_KEY]))).toHaveLength(1);
  });
});

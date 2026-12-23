/** @vitest-environment jsdom */
import { act, renderHook } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";

vi.mock("@/features/attendance/attendance-export", () => ({ downloadAttendanceCsv: vi.fn() }));
vi.mock("@/features/attendance/attendance.service", () => ({ exportPrint: vi.fn() }));
vi.mock("@/lib/utils/print-host", () => ({ printHtmlInHost: vi.fn(), printFailureMessage: (error: unknown) => (error instanceof Error ? error.message : "Gagal") }));

import { downloadAttendanceCsv } from "@/features/attendance/attendance-export";
import * as attendanceService from "@/features/attendance/attendance.service";
import { useActionAttendanceExport } from "@/features/attendance/use.attendance-export";
import { printHtmlInHost } from "@/lib/utils/print-host";

const query = { from: "2027-01-01", until: "2027-01-31" };

function setup() {
  const store = createStore();
  const wrapper = ({ children }: { children: ReactNode }) => <Provider store={store}>{children}</Provider>;
  return { ...renderHook(() => useActionAttendanceExport(), { wrapper }), store };
}

afterEach(() => vi.resetAllMocks());

describe("Unduh CSV", () => {
  it("toasts 'CSV berhasil diunduh' and returns no failure", async () => {
    vi.mocked(downloadAttendanceCsv).mockResolvedValue();
    const { result, store } = setup();
    let failure: unknown = "unset";
    await act(async () => {
      failure = await result.current.downloadCsv(query);
    });
    expect(failure).toBeNull();
    expect(downloadAttendanceCsv).toHaveBeenCalledWith(query);
    expect(store.get(notificationAtom)).toMatchObject({ message: "CSV berhasil diunduh" });
    expect(result.current.pending).toBeNull();
  });

  it("returns RANGE_TOO_LONG as a failure of the field `until` and shows no toast (AC40)", async () => {
    vi.mocked(downloadAttendanceCsv).mockRejectedValue(new ApiClientError(422, "Rentang", { code: "RANGE_TOO_LONG" }));
    const { result, store } = setup();
    let failure: unknown;
    await act(async () => {
      failure = await result.current.downloadCsv(query);
    });
    expect(failure).toEqual({ field: "until", message: "Rentang tanggal maksimal 366 hari" });
    expect(store.get(errorAtom).message).toBe("");
  });

  it("toasts any other failure through the one error channel (a 403 without the key)", async () => {
    vi.mocked(downloadAttendanceCsv).mockRejectedValue(new ApiClientError(403, "Tidak punya akses", { code: "FORBIDDEN" }));
    const { result, store } = setup();
    let failure: unknown;
    await act(async () => {
      failure = await result.current.downloadCsv(query);
    });
    expect(failure).toEqual({ field: null, message: "Tidak punya akses" });
    expect(store.get(errorAtom).message).toBe("Tidak punya akses");
  });
});

describe("Cetak PDF", () => {
  it("loads the print data of the range in the host flow and renders it", async () => {
    vi.mocked(attendanceService.exportPrint).mockResolvedValue({
      from: query.from,
      until: query.until,
      generated_at: "2027-02-01T00:00:00Z",
      columns: [{ key: "a", label: "A" }],
      rows: [{ a: "1" }],
      total: 1,
    });
    let html = "";
    vi.mocked(printHtmlInHost).mockImplementation(async (load) => {
      html = await load();
    });
    const { result } = setup();
    await act(async () => {
      await result.current.printPdf(query);
    });
    expect(attendanceService.exportPrint).toHaveBeenCalledWith(query);
    expect(html).toContain("<th>A</th>");
  });

  it("shows the message of the print host as a toast when the tab is blocked", async () => {
    vi.mocked(printHtmlInHost).mockRejectedValue(new ApiClientError(0, "Pop-up diblokir browser."));
    const { result, store } = setup();
    let failure: unknown;
    await act(async () => {
      failure = await result.current.printPdf(query);
    });
    expect(failure).toEqual({ field: null, message: "Pop-up diblokir browser." });
    expect(store.get(errorAtom).message).toBe("Pop-up diblokir browser.");
  });
});

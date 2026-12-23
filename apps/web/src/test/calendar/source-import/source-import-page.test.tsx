/** @vitest-environment jsdom */
// T66: the source import page (calendar/ui.md → Page `/calendar/source/import`; C-AC64, C-AC67, C-AC84, C-AC87, C-AC88, C-AC90).
// The real page and the platform `ImportWizard` parts; fakes only for the import hooks, the router, and the page title.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ImportRunStatusDTO, SourceImportPreviewDTO } from "@/lib/contract-types";

const ID = "11111111-1111-4111-8111-111111111111";
const RUN = "55555555-5555-4555-8555-555555555555";

const mocks = vi.hoisted(() => ({
  navigate: vi.fn(),
  search: { import_id: undefined as string | undefined },
  config: { isPending: false, isError: false, data: undefined as unknown },
  preview: { mutate: vi.fn(), reset: vi.fn(), isPending: false, error: null as unknown, data: undefined as unknown },
  execute: { mutate: vi.fn(), reset: vi.fn(), isPending: false, isError: false, error: null as unknown },
  status: { data: undefined as unknown, error: null as unknown, isError: false, refetch: vi.fn() },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: ({ to, search, children }: { to: string; search?: Record<string, string>; children: ReactNode }) =>
    createElement("a", { href: search ? `${to}?scope=${search.scope}` : to }, children),
  useNavigate: () => mocks.navigate,
  useSearch: () => mocks.search,
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/calendar/use.source-import", () => ({
  useSourceImportConfig: () => mocks.config,
  useFormSourceImportPreview: () => mocks.preview,
  useActionSourceImportExecute: () => mocks.execute,
  useSourceImportStatus: () => mocks.status,
}));

import { SourceImportPage } from "@/features/calendar/components/source-import-page";

const CONFIG = {
  template_version: 1,
  columns: [
    { name: "DATE", required: true },
    { name: "KIND", required: true },
    { name: "NAME", required: true },
  ],
  max_file_kib: 64,
  max_days_per_year: 100,
  max_rows: 1500,
};

const PREVIEW: SourceImportPreviewDTO = {
  import_id: ID,
  total_rows: 3,
  valid_rows: 3,
  error_rows: 0,
  warning_rows: 0,
  issues: [],
  issues_total: 0,
  headers: ["DATE", "KIND", "NAME"],
  sample_rows: [{ row_number: 2, cells: { DATE: "2027-01-01", KIND: "NATIONAL_HOLIDAY", NAME: "Tahun Baru" } }],
  expires_at: "2026-12-23T10:30:00Z",
  years: [{ year: 2027, day_count: 2 }, { year: 2028, day_count: 1 }],
  day_count: 3,
};

const runStatus = (patch: Partial<ImportRunStatusDTO>): ImportRunStatusDTO => ({
  import_id: ID, state: "active", progress: 40, total_rows: 10, failed_code: null, result: null, ...patch,
});

beforeEach(() => {
  mocks.search.import_id = undefined;
  mocks.config.isPending = false;
  mocks.config.isError = false;
  mocks.config.data = CONFIG;
  mocks.preview.isPending = false;
  mocks.preview.error = null;
  mocks.preview.data = undefined;
  mocks.execute.isPending = false;
  mocks.execute.isError = false;
  mocks.execute.error = null;
  mocks.status.data = undefined;
  mocks.status.error = null;
  mocks.status.isError = false;
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const csv = () => new File(["DATE,KIND,NAME\r\n2027-01-01,NATIONAL_HOLIDAY,Tahun Baru\r\n"], "sumber.csv", { type: "text/csv" });

describe("step 1: Unggah (C-AC84)", () => {
  it("shows the columns, the 64 KiB cap, the days a year, and the template button, and has no reason field", () => {
    render(<SourceImportPage />);
    expect(screen.getByText(/Kolom wajib: DATE, KIND, NAME/)).toBeTruthy();
    expect(screen.getByText(/Maksimal 64 KB dan 1\.500 baris/)).toBeTruthy();
    expect(screen.getByText("Maksimal 100 hari per tahun.")).toBeTruthy();
    expect(screen.getByText("Unduh Templat CSV")).toBeTruthy();
    expect(document.querySelector("textarea[name=reason]")).toBeNull();
  });

  it("uploads the file alone", () => {
    render(<SourceImportPage />);
    fireEvent.change(screen.getByLabelText("Pilih berkas CSV"), { target: { files: [csv()] } });
    fireEvent.click(screen.getByRole("button", { name: "Unggah Berkas" }));
    expect(mocks.preview.mutate).toHaveBeenCalledTimes(1);
    expect((mocks.preview.mutate.mock.calls[0]?.[0] as File).name).toBe("sumber.csv");
  });

  it("shows the upload error and the busy button", () => {
    mocks.preview.error = new ApiClientError(429, "Too many requests");
    mocks.preview.isPending = true;
    render(<SourceImportPage />);
    expect(screen.getByText(/Terlalu banyak permintaan impor/)).toBeTruthy();
    expect((screen.getByRole("button", { name: "Memproses…" }) as HTMLButtonElement).disabled).toBe(true);
  });
});

describe("step 2: Pratinjau (C-AC49, C-AC87)", () => {
  beforeEach(() => {
    mocks.preview.data = PREVIEW;
  });

  it("shows the counts and the years table, and enables Jalankan Impor without error rows", () => {
    render(<SourceImportPage />);
    expect(screen.getByRole("group", { name: "Ringkasan pratinjau" })).toBeTruthy();
    const years = screen.getByRole("region", { name: "Tahun dalam berkas" });
    expect(within(years).getByText("2027")).toBeTruthy();
    expect(within(years).getByText("2028")).toBeTruthy();
    expect((screen.getByRole("button", { name: "Jalankan Impor" }) as HTMLButtonElement).disabled).toBe(false);
  });

  it("disables Jalankan Impor while error_rows is above 0 and shows the alert (BR54)", () => {
    mocks.preview.data = {
      ...PREVIEW,
      valid_rows: 2,
      error_rows: 1,
      issues: [{ row_number: 4, column: "KIND", code: "KIND_INVALID", severity: "ERROR" }],
      issues_total: 1,
    };
    render(<SourceImportPage />);
    expect((screen.getByRole("button", { name: "Jalankan Impor" }) as HTMLButtonElement).disabled).toBe(true);
    expect(screen.getByText(/Perbaiki 1 baris galat/)).toBeTruthy();
    expect(screen.getByText("Jenis hari harus NATIONAL_HOLIDAY atau COLLECTIVE_LEAVE.")).toBeTruthy();
  });

  it("the confirm dialog names the days, the years, and the error count", async () => {
    render(<SourceImportPage />);
    fireEvent.click(screen.getByRole("button", { name: "Jalankan Impor" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("3 hari dari 2 tahun akan disimpan sebagai data sumber. 0 baris galat.")).toBeTruthy();
    fireEvent.click(within(dialog).getByRole("button", { name: "Impor" }));
    await waitFor(() => expect(mocks.execute.mutate).toHaveBeenCalledTimes(1));
    expect(mocks.execute.mutate.mock.calls[0]?.[0]).toBe(ID);
  });

  it("409 SYNC_RUNNING shows its alert (C-AC88)", () => {
    mocks.execute.isError = true;
    mocks.execute.error = new ApiClientError(409, "Conflict", { code: "SYNC_RUNNING" });
    render(<SourceImportPage />);
    expect(screen.getByText("Sinkronisasi sedang berjalan. Tunggu sampai selesai.")).toBeTruthy();
  });
});

describe("steps 3 and 4 (C-AC64, C-AC67, C-AC90)", () => {
  it("a reload with import_id shows the bar, and an active run shows the processed line", () => {
    mocks.search.import_id = ID;
    mocks.status.data = runStatus({ state: "active", progress: 50, total_rows: 10 });
    render(<SourceImportPage />);
    expect(screen.getByText("Diproses 5 dari 10 baris.")).toBeTruthy();
  });

  it("an unknown import_id (404) returns to step 1", async () => {
    mocks.search.import_id = ID;
    mocks.status.error = new ApiClientError(404, "Tidak ditemukan");
    mocks.status.isError = true;
    render(<SourceImportPage />);
    await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ search: {}, replace: true }));
  });

  it("a completed run shows the run id, the requests created, and the link Lihat Perubahan", () => {
    mocks.search.import_id = ID;
    mocks.status.data = runStatus({
      state: "completed",
      progress: 100,
      result: { created: 3, updated: 0, skipped: 0, failed: 0, issues: [], issues_total: 0, run_id: RUN, requests_created: 2, skipped_overrides: 0, skipped_past: 0 } as never,
    });
    render(<SourceImportPage />);
    expect(screen.getByText(RUN)).toBeTruthy();
    expect(screen.getByText("Permintaan perubahan dibuat")).toBeTruthy();
    expect(screen.getByRole("link", { name: "Lihat Perubahan" }).getAttribute("href")).toBe("/calendar/changes?scope=waiting_me");
  });

  it("a failed run says that no snapshot was stored", () => {
    mocks.search.import_id = ID;
    mocks.status.data = runStatus({ state: "failed", failed_code: "INTERNAL" });
    render(<SourceImportPage />);
    expect(screen.getByText("Impor tidak dapat diselesaikan.")).toBeTruthy();
    expect(screen.getByText(/Tidak ada data sumber yang tersimpan/)).toBeTruthy();
  });

  it("Kembali goes to /calendar/source and Impor Berkas Baru returns to step 1", () => {
    mocks.search.import_id = ID;
    mocks.status.data = runStatus({ state: "failed", failed_code: "INTERNAL" });
    render(<SourceImportPage />);
    fireEvent.click(screen.getByRole("button", { name: "Kembali" }));
    expect(mocks.navigate).toHaveBeenCalledWith({ to: "/calendar/source" });
    fireEvent.click(screen.getByRole("button", { name: "Impor Berkas Baru" }));
    expect(mocks.navigate).toHaveBeenCalledWith({ search: {}, replace: true });
  });
});

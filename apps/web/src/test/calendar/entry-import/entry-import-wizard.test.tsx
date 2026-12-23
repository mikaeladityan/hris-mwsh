/** @vitest-environment jsdom */
// T59: the entry import wizard, steps 1 to 3 (calendar/ui.md → Page `/calendar/changes/import`; C-AC70 to C-AC77, C-AC83, C-AC86).
// The real wizard, the platform `ImportWizard` parts, the form wrappers, and the shared reason schema; fakes only for the
// import hooks, the router, and the page title.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { EntryImportPreviewDTO, ImportRunStatusDTO } from "@/lib/contract-types";

const ID = "11111111-1111-4111-8111-111111111111";
const CAL = "22222222-2222-4222-8222-222222222222";
const CO = "33333333-3333-4333-8333-333333333333";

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
  Link: ({ to, params, children, ...rest }: { to: string; params?: Record<string, string>; children: ReactNode }) =>
    createElement("a", { ...rest, href: to.replace("$id", params?.id ?? "") }, children),
  useNavigate: () => mocks.navigate,
  useSearch: () => mocks.search,
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/calendar/use.entry-import", () => ({
  useEntryImportConfig: () => mocks.config,
  useFormEntryImportPreview: () => mocks.preview,
  useActionEntryImportExecute: () => mocks.execute,
  useEntryImportStatus: () => mocks.status,
}));

import { EntryImportWizard } from "@/features/calendar/components/entry-import-wizard";

const CONFIG = {
  template_version: 1,
  columns: [
    { name: "COMPANY_CODE", required: true },
    { name: "DATE", required: true },
    { name: "CALENDAR_NAME", required: false },
  ],
  max_rows: 500,
  max_items: 100,
  max_file_kib: 256,
  list_separator: "|",
};

const flow = { workflow_version_id: "wf-1", steps: [{ step_order: 1, approver_permission: "calendar:approve", escalation_permission: null, time_limit_hours: 72 }], warnings: [] };

const PREVIEW: EntryImportPreviewDTO = {
  import_id: ID,
  total_rows: 12,
  valid_rows: 9,
  error_rows: 3,
  warning_rows: 1,
  issues: Array.from({ length: 25 }, (_unused, index) => ({ row_number: index + 2, column: "DATE", code: "DATE_INVALID", severity: "ERROR" as const })),
  issues_total: 25,
  headers: ["COMPANY_CODE", "DATE"],
  sample_rows: [{ row_number: 2, cells: { COMPANY_CODE: "MDL", DATE: "2027-01-01" } }],
  expires_at: "2026-12-23T10:30:00Z",
  groups: [{ calendar: { id: CAL, name: "Kalender Kantor MDL" }, company: { id: CO, code: "MDL" }, item_count: 9, flow }],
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

const csv = () => new File(["COMPANY_CODE,DATE\r\nMDL,2027-01-01\r\n"], "hari.csv", { type: "text/csv" });
const chooseFile = () => fireEvent.change(screen.getByLabelText("Pilih berkas CSV"), { target: { files: [csv()] } });
const typeReason = (value: string) => fireEvent.change(document.querySelector("textarea[name=reason]") as HTMLTextAreaElement, { target: { value } });

describe("step 1: Unggah (C-AC77, C-AC83, C-AC86)", () => {
  it("shows the rules from the config, the template button, and the field Alasan", () => {
    render(<EntryImportWizard />);
    expect(screen.getByText(/Kolom wajib: COMPANY_CODE, DATE/)).toBeTruthy();
    expect(screen.queryByText(/CALENDAR_NAME,/)).toBeNull();
    expect(screen.getByText(/Maksimal 256 KB dan 500 baris/)).toBeTruthy();
    expect(screen.getByText("Unduh Templat CSV")).toBeTruthy();
    expect(document.querySelector("textarea[name=reason]")).not.toBeNull();
  });

  it("shows a skeleton while the config loads and an alert when it fails", () => {
    mocks.config.isPending = true;
    const { rerender } = render(<EntryImportWizard />);
    expect(screen.getByLabelText("Memuat aturan impor")).toBeTruthy();
    mocks.config.isPending = false;
    mocks.config.isError = true;
    mocks.config.data = undefined;
    rerender(<EntryImportWizard />);
    expect(screen.getByText(/Aturan impor tidak dapat dimuat/)).toBeTruthy();
  });

  it("does not upload without a reason and shows the field error", async () => {
    render(<EntryImportWizard />);
    chooseFile();
    fireEvent.click(screen.getByRole("button", { name: "Unggah Berkas" }));
    await waitFor(() => expect(screen.getByText("Alasan wajib diisi")).toBeTruthy());
    expect(mocks.preview.mutate).not.toHaveBeenCalled();
  });

  it("uploads the file with the trimmed reason", async () => {
    render(<EntryImportWizard />);
    chooseFile();
    typeReason("  Libur 2027  ");
    fireEvent.click(screen.getByRole("button", { name: "Unggah Berkas" }));
    await waitFor(() => expect(mocks.preview.mutate).toHaveBeenCalledTimes(1));
    const [variables] = mocks.preview.mutate.mock.calls[0] as [{ file: File; reason: string }];
    expect(variables.reason).toBe("Libur 2027");
    expect(variables.file.name).toBe("hari.csv");
  });

  it("shows Memproses… and disables the buttons while the upload runs (C-AC86)", () => {
    mocks.preview.isPending = true;
    render(<EntryImportWizard />);
    const busy = screen.getByRole("button", { name: "Memproses…" });
    expect((busy as HTMLButtonElement).disabled).toBe(true);
    expect((screen.getByRole("button", { name: "Pilih Berkas" }) as HTMLButtonElement).disabled).toBe(true);
  });

  it.each([
    [new ApiClientError(400, "x", { code: "IMPORT_HEADER_INVALID" }), /Judul kolom tidak sesuai templat/],
    [new ApiClientError(413, "Berkas melebihi batas ukuran", { code: "PAYLOAD_TOO_LARGE" }), /Berkas melebihi batas ukuran/],
    [new ApiClientError(429, "Too many requests"), /Terlalu banyak permintaan impor/],
  ])("shows the message of the upload error %#", (error, text) => {
    mocks.preview.error = error;
    render(<EntryImportWizard />);
    expect(screen.getByText(text)).toBeTruthy();
  });
});

describe("step 2: Pratinjau (C-AC69, C-AC76, C-AC77, C-AC78)", () => {
  beforeEach(() => {
    mocks.preview.data = PREVIEW;
  });

  it("shows the counts, one card for each calendar with its flow, the sample, and the issue table paged by 20", () => {
    render(<EntryImportWizard />);
    expect(screen.getByRole("group", { name: "Ringkasan pratinjau" }).textContent).toContain("12");
    expect(screen.getByText("Kalender Kantor MDL")).toBeTruthy();
    expect(screen.getByText(/MDL · 9 hari/)).toBeTruthy();
    expect(screen.getByText(/Langkah 1/)).toBeTruthy();
    expect(screen.getByText("Sampel baris valid (1)")).toBeTruthy();
    // 25 issues, 20 rows on page 1.
    expect(screen.getAllByText("Tanggal tidak valid. Tulis dengan format YYYY-MM-DD.")).toHaveLength(20);
  });

  it("enables Jalankan Impor with valid rows and disables it with none", () => {
    const { rerender } = render(<EntryImportWizard />);
    expect((screen.getByRole("button", { name: "Jalankan Impor" }) as HTMLButtonElement).disabled).toBe(false);
    mocks.preview.data = { ...PREVIEW, valid_rows: 0, groups: [] };
    rerender(<EntryImportWizard />);
    expect((screen.getByRole("button", { name: "Jalankan Impor" }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("Unggah Ulang resets the upload and the URL", () => {
    render(<EntryImportWizard />);
    fireEvent.click(screen.getByRole("button", { name: "Unggah Ulang" }));
    expect(mocks.preview.reset).toHaveBeenCalled();
    expect(mocks.navigate).toHaveBeenCalledWith({ search: {}, replace: true });
  });

  it("a reload during step 2 shows step 1: the preview is not stored (C-AC86)", () => {
    mocks.preview.data = undefined;
    render(<EntryImportWizard />);
    expect(screen.getByRole("button", { name: "Unggah Berkas" })).toBeTruthy();
  });
});

describe("confirm dialog and execute errors (C-AC76, C-AC80, C-AC81)", () => {
  beforeEach(() => {
    mocks.preview.data = PREVIEW;
  });

  const openDialog = async () => {
    fireEvent.click(screen.getByRole("button", { name: "Jalankan Impor" }));
    return screen.findByRole("dialog");
  };

  it("names both counts, for example 9 valid and 3 error", async () => {
    render(<EntryImportWizard />);
    const dialog = await openDialog();
    expect(within(dialog).getByText("9 baris valid akan diajukan sebagai permintaan perubahan kalender. 3 baris galat tidak ikut.")).toBeTruthy();
  });

  it("names the error count also when it is 0", async () => {
    mocks.preview.data = { ...PREVIEW, error_rows: 0, issues: [], issues_total: 0 };
    render(<EntryImportWizard />);
    const dialog = await openDialog();
    expect(within(dialog).getByText(/0 baris galat tidak ikut\./)).toBeTruthy();
  });

  it("the confirm button sends the import_id of the preview", async () => {
    render(<EntryImportWizard />);
    const dialog = await openDialog();
    fireEvent.click(within(dialog).getByRole("button", { name: "Impor" }));
    await waitFor(() => expect(mocks.execute.mutate).toHaveBeenCalledTimes(1));
    expect(mocks.execute.mutate.mock.calls[0]?.[0]).toBe(ID);
  });

  it("a 202 puts the import_id in the URL", async () => {
    render(<EntryImportWizard />);
    const dialog = await openDialog();
    fireEvent.click(within(dialog).getByRole("button", { name: "Impor" }));
    await waitFor(() => expect(mocks.execute.mutate).toHaveBeenCalled());
    const options = mocks.execute.mutate.mock.calls[0]?.[1] as { onSuccess: (data: { import_id: string }) => void };
    options.onSuccess({ import_id: ID });
    expect(mocks.navigate).toHaveBeenCalledWith({ search: { import_id: ID }, replace: true });
  });

  it("400 IMPORT_PREVIEW_EXPIRED returns to step 1 with its message", async () => {
    const { rerender } = render(<EntryImportWizard />);
    const dialog = await openDialog();
    fireEvent.click(within(dialog).getByRole("button", { name: "Impor" }));
    await waitFor(() => expect(mocks.execute.mutate).toHaveBeenCalled());
    const options = mocks.execute.mutate.mock.calls[0]?.[1] as { onError: (error: unknown) => void };
    mocks.preview.data = undefined;
    options.onError(new ApiClientError(400, "x", { code: "IMPORT_PREVIEW_EXPIRED" }));
    expect(mocks.preview.reset).toHaveBeenCalled();
    rerender(<EntryImportWizard />);
    await waitFor(() => expect(screen.getByText("Pratinjau kedaluwarsa. Unggah berkas lagi.")).toBeTruthy());
  });

  it.each([
    [new ApiClientError(400, "x", { code: "IMPORT_NO_VALID_ROWS" }), "Tidak ada baris valid. Perbaiki berkas, lalu unggah ulang."],
    [new ApiClientError(409, "Conflict", { code: "CONFLICT" }), "Impor ini sudah dijalankan."],
  ])("shows the execute error %#", (error, text) => {
    mocks.execute.isError = true;
    mocks.execute.error = error;
    render(<EntryImportWizard />);
    expect(screen.getByText(text)).toBeTruthy();
  });
});

describe("step 4: Hasil (C-AC69, C-AC79, C-AC82)", () => {
  const entryResult = {
    created: 9,
    updated: 0,
    skipped: 1,
    failed: 0,
    issues: [{ row_number: 4, column: "DATE", code: "ENTRY_EXISTS", severity: "ERROR" }],
    issues_total: 1,
    requests: [{ change_id: "44444444-4444-4444-8444-444444444444", calendar: { id: CAL, name: "Kalender Kantor MDL" }, item_count: 9 }],
  };

  it("shows the counters, one row for each request with its link, and the skipped rows", () => {
    mocks.search.import_id = ID;
    mocks.status.data = runStatus({ state: "completed", progress: 100, result: entryResult as never });
    render(<EntryImportWizard />);
    expect(screen.getByText("Impor selesai.")).toBeTruthy();
    expect(screen.getByText("Kalender Kantor MDL")).toBeTruthy();
    const link = screen.getByRole("link", { name: "Lihat Permintaan" });
    expect(link.getAttribute("href")).toBe("/calendar/changes/44444444-4444-4444-8444-444444444444");
    expect(screen.getByText("Tanggal ini sudah punya hari aktif untuk tipe karyawan yang sama.")).toBeTruthy();
  });

  it("a failed run says that the created requests stay", () => {
    mocks.search.import_id = ID;
    mocks.status.data = runStatus({ state: "failed", failed_code: "INTERNAL" });
    render(<EntryImportWizard />);
    expect(screen.getByText("Impor tidak dapat diselesaikan.")).toBeTruthy();
    expect(screen.getByText(/Permintaan perubahan yang sudah dibuat tetap ada/)).toBeTruthy();
  });

  it("Impor Berkas Baru returns to step 1", () => {
    mocks.search.import_id = ID;
    mocks.status.data = runStatus({ state: "completed", progress: 100, result: entryResult as never });
    render(<EntryImportWizard />);
    fireEvent.click(screen.getByRole("button", { name: "Impor Berkas Baru" }));
    expect(mocks.navigate).toHaveBeenCalledWith({ search: {}, replace: true });
  });
});

describe("step 3: Jalankan (C-AC82, C-AC86)", () => {
  it("a reload with import_id shows the bar before the first status answer", () => {
    mocks.search.import_id = ID;
    render(<EntryImportWizard />);
    expect(screen.getByText("Menunggu status impor…")).toBeTruthy();
  });

  it("shows the bar with the processed line while the run is active", () => {
    mocks.search.import_id = ID;
    mocks.status.data = runStatus({ state: "active", progress: 40, total_rows: 10 });
    render(<EntryImportWizard />);
    expect(screen.getByText("Diproses 4 dari 10 baris.")).toBeTruthy();
  });

  it("an unknown import_id (404) returns to step 1", async () => {
    mocks.search.import_id = ID;
    mocks.status.error = new ApiClientError(404, "Tidak ditemukan");
    mocks.status.isError = true;
    render(<EntryImportWizard />);
    await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ search: {}, replace: true }));
    expect(screen.queryByText(/Status impor tidak dapat dimuat/)).toBeNull();
  });

  it("another status error shows the alert with Periksa Status that retries", () => {
    mocks.search.import_id = ID;
    mocks.status.error = new ApiClientError(502, "Bad gateway");
    mocks.status.isError = true;
    render(<EntryImportWizard />);
    fireEvent.click(screen.getByRole("button", { name: "Periksa Status" }));
    expect(mocks.status.refetch).toHaveBeenCalled();
  });
});

// T61: the ui.md Elements rows that had no test (L230), and the rendering of a cell value as text (FS01).
describe("rows without a test before T61 (ui.md Elements)", () => {
  it("the file control refuses a file that is not a CSV and a file over max_file_kib, and does not upload", async () => {
    render(<EntryImportWizard />);
    typeReason("Libur 2027");
    const input = screen.getByLabelText("Pilih berkas CSV");
    fireEvent.change(input, { target: { files: [new File(["x"], "hari.xlsx")] } });
    expect(await screen.findByText("Berkas harus berformat CSV.")).toBeTruthy();
    const big = new File([new Uint8Array(257 * 1024)], "besar.csv", { type: "text/csv" });
    fireEvent.change(input, { target: { files: [big] } });
    expect(await screen.findByText(/Berkas melebihi batas 256 KB/)).toBeTruthy();
    expect((screen.getByRole("button", { name: "Unggah Berkas" }) as HTMLButtonElement).disabled).toBe(true);
    expect(mocks.preview.mutate).not.toHaveBeenCalled();
  });

  it("Kembali in step 2 goes to the worklist of own requests", () => {
    mocks.preview.data = PREVIEW;
    render(<EntryImportWizard />);
    fireEvent.click(screen.getByRole("button", { name: "Kembali" }));
    expect(mocks.navigate).toHaveBeenCalledWith({ to: "/calendar/changes", search: { scope: "mine" } });
  });

  it("a warning issue shows its text and the label Peringatan, and counts as a valid row (C-AC72)", () => {
    mocks.preview.data = {
      ...PREVIEW,
      error_rows: 0,
      warning_rows: 1,
      issues: [{ row_number: 6, column: "LOCATION_CODE", code: "LOCATION_SHARED_CALENDAR", severity: "WARNING" }],
      issues_total: 1,
    };
    render(<EntryImportWizard />);
    expect(screen.getByText("Kalender ini dipakai beberapa lokasi. Hari ini berlaku untuk semuanya.")).toBeTruthy();
    expect(screen.getByText("Peringatan")).toBeTruthy();
    expect((screen.getByRole("button", { name: "Jalankan Impor" }) as HTMLButtonElement).disabled).toBe(false);
  });

  it("renders a cell value and a calendar name as text, never as markup (FS01)", () => {
    const hostile = '<img src=x onerror="alert(1)">';
    mocks.preview.data = {
      ...PREVIEW,
      sample_rows: [{ row_number: 2, cells: { COMPANY_CODE: hostile, DATE: "2027-01-01" } }],
      groups: [{ ...PREVIEW.groups[0]!, calendar: { id: CAL, name: hostile } }],
    };
    const { container } = render(<EntryImportWizard />);
    expect(container.querySelector("img")).toBeNull();
    expect(screen.getAllByText(hostile).length).toBeGreaterThanOrEqual(2);
  });

  it("a request name in the result is rendered as text, and an unknown issue code falls back to the generic text", () => {
    mocks.search.import_id = ID;
    const hostile = "<b>x</b>";
    mocks.status.data = runStatus({
      state: "completed",
      progress: 100,
      result: {
        created: 1, updated: 0, skipped: 1, failed: 0,
        issues: [{ row_number: 3, column: null, code: "SOMETHING_NEW", severity: "ERROR" }],
        issues_total: 1,
        requests: [{ change_id: ID, calendar: { id: CAL, name: hostile }, item_count: 1 }],
      } as never,
    });
    const { container } = render(<EntryImportWizard />);
    expect(container.querySelector("b")).toBeNull();
    expect(screen.getByText(hostile)).toBeTruthy();
    expect(screen.getByText("Baris tidak valid. Perbaiki baris ini, lalu unggah ulang.")).toBeTruthy();
  });
});

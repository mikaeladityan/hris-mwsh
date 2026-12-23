/** @vitest-environment jsdom */
// T51: the assignment import wizard (schedule/ui.md → Impor Penetapan; AC88, AC93, AC101, AC102). The real wizard and the platform
// `ImportWizard` parts; fakes only for the import hooks, the router, and the page title.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ImportRunStatusDTO, ScheduleAssignmentImportPreviewDTO } from "@/lib/contract-types";

const ID = "11111111-1111-4111-8111-111111111111";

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
  Link: ({ to, children, ...rest }: { to: string; children: ReactNode }) => createElement("a", { ...rest, href: to }, children),
  useNavigate: () => mocks.navigate,
  useSearch: () => mocks.search,
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/schedule/import/use.import", () => ({
  useAssignmentImportConfig: () => mocks.config,
  useFormAssignmentImportPreview: () => mocks.preview,
  useActionAssignmentImportExecute: () => mocks.execute,
  useAssignmentImportStatus: () => mocks.status,
}));

import { AssignmentImportWizard } from "@/features/schedule/import/components/assignment-import-wizard";

const CONFIG = {
  template_version: 1,
  columns: [
    { name: "COMPANY_CODE", required: true },
    { name: "PATTERN_NAME", required: true },
    { name: "TARGET_LEVEL", required: true },
    { name: "TARGET", required: false },
    { name: "VALID_FROM", required: true },
    { name: "VALID_UNTIL", required: false },
  ],
  target_levels: ["COMPANY", "LOCATION"],
  max_rows: 2000,
  max_file_bytes: 1_048_576,
};

const PREVIEW: ScheduleAssignmentImportPreviewDTO = {
  import_id: ID,
  total_rows: 12,
  valid_rows: 9,
  error_rows: 3,
  warning_rows: 0,
  issues: Array.from({ length: 25 }, (_unused, index) => ({ row_number: index + 2, column: "VALID_FROM", code: "DATE_INVALID", severity: "ERROR" as const })),
  issues_total: 25,
  headers: ["COMPANY_CODE", "PATTERN_NAME"],
  sample_rows: [{ row_number: 2, cells: { COMPANY_CODE: "MDL", PATTERN_NAME: "Shift Pagi" } }],
  expires_at: "2026-12-23T10:30:00Z",
  close_count: 2,
} as never;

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

const csv = (name = "penetapan.csv") => new File(["COMPANY_CODE,PATTERN_NAME\r\nMDL,Shift Pagi\r\n"], name, { type: "text/csv" });
const chooseFile = (file: File) => fireEvent.change(screen.getByLabelText("Pilih berkas CSV"), { target: { files: [file] } });

describe("step 1: Unggah (AC93, AC101)", () => {
  it("shows the required headers and the limits from the config, and the template button", () => {
    render(<AssignmentImportWizard />);
    expect(screen.getByText(/Kolom wajib: COMPANY_CODE, PATTERN_NAME, TARGET_LEVEL, VALID_FROM/)).toBeTruthy();
    expect(screen.getByText(/Maksimal 1 MB dan 2\.000 baris/)).toBeTruthy();
    const link = screen.getByRole("link", { name: /Unduh Templat CSV/ });
    expect(link.getAttribute("href")).toBe("/api/files/schedule-assignment-import-template");
  });

  it("shows a skeleton while the config loads and an alert when it fails", () => {
    mocks.config.isPending = true;
    const { rerender } = render(<AssignmentImportWizard />);
    expect(screen.getByLabelText("Memuat aturan impor")).toBeTruthy();
    mocks.config.isPending = false;
    mocks.config.isError = true;
    mocks.config.data = undefined;
    rerender(<AssignmentImportWizard />);
    expect(screen.getByText(/Aturan impor tidak dapat dimuat/)).toBeTruthy();
  });

  it("uploads a CSV file and sends the file only", async () => {
    render(<AssignmentImportWizard />);
    const file = csv();
    chooseFile(file);
    fireEvent.click(screen.getByRole("button", { name: "Unggah Berkas" }));
    await waitFor(() => expect(mocks.preview.mutate).toHaveBeenCalledTimes(1));
    expect(mocks.preview.mutate.mock.calls[0]?.[0]).toBe(file);
  });

  it("refuses a wrong file type on the screen and does not upload (AC93)", () => {
    render(<AssignmentImportWizard />);
    chooseFile(new File(["x"], "penetapan.xlsx"));
    expect(screen.getByText("Berkas harus berformat CSV.")).toBeTruthy();
    expect((screen.getByRole("button", { name: "Unggah Berkas" }) as HTMLButtonElement).disabled).toBe(true);
    expect(mocks.preview.mutate).not.toHaveBeenCalled();
  });

  it("refuses a file over the byte limit of the config (AC93)", () => {
    mocks.config.data = { ...CONFIG, max_file_bytes: 10 };
    render(<AssignmentImportWizard />);
    chooseFile(csv());
    expect(screen.getByText(/Berkas melebihi batas/)).toBeTruthy();
    expect(mocks.preview.mutate).not.toHaveBeenCalled();
  });

  it.each([
    [new ApiClientError(400, "x", { code: "IMPORT_HEADER_INVALID" }), /Judul kolom tidak sesuai templat/],
    [new ApiClientError(413, "x", { code: "IMPORT_ROW_LIMIT" }), /Berkas melebihi batas jumlah baris/],
    [new ApiClientError(429, "Too many requests"), /Terlalu banyak permintaan impor/],
  ])("shows the message of the upload error %#", (error, text) => {
    mocks.preview.error = error;
    render(<AssignmentImportWizard />);
    expect(screen.getByText(text)).toBeTruthy();
  });
});

describe("step 2: Pratinjau (AC88, AC101)", () => {
  beforeEach(() => {
    mocks.preview.data = PREVIEW;
  });

  it("shows the counts and the close count", () => {
    render(<AssignmentImportWizard />);
    const counts = screen.getByRole("group", { name: "Ringkasan pratinjau" }).textContent ?? "";
    expect(counts).toContain("12");
    expect(counts).toContain("9");
    expect(counts).toContain("3");
    expect(screen.getByText(/2 penetapan yang masih berlaku akan ditutup/)).toBeTruthy();
  });

  it("the row error table shows the row number and the message, 20 rows a page (AC88)", () => {
    render(<AssignmentImportWizard />);
    expect(screen.getAllByText("Tanggal tidak valid. Tulis dengan format YYYY-MM-DD.")).toHaveLength(20);
    // The row number is a cell: row 21 is the last on page 1, row 22 is on page 2.
    expect(screen.getByRole("cell", { name: "21" })).toBeTruthy();
    expect(screen.queryByRole("cell", { name: "22" })).toBeNull();
  });

  it("enables Jalankan Impor with valid rows and disables it with none (AC101)", () => {
    const { rerender } = render(<AssignmentImportWizard />);
    expect((screen.getByRole("button", { name: "Jalankan Impor" }) as HTMLButtonElement).disabled).toBe(false);
    mocks.preview.data = { ...PREVIEW, valid_rows: 0, close_count: 0 };
    rerender(<AssignmentImportWizard />);
    expect((screen.getByRole("button", { name: "Jalankan Impor" }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("the confirm dialog names both counts and the execute sends the import_id; the URL gets the id", async () => {
    mocks.execute.mutate.mockImplementation((_id: string, options: { onSuccess: (data: { import_id: string }) => void }) => options.onSuccess({ import_id: ID }));
    render(<AssignmentImportWizard />);
    fireEvent.click(screen.getByRole("button", { name: "Jalankan Impor" }));
    const dialog = await screen.findByRole("dialog");
    expect(dialog.textContent).toContain("9 baris valid");
    expect(dialog.textContent).toContain("3 baris tidak valid");
    fireEvent.click(within(dialog).getByRole("button", { name: "Impor" }));
    expect(mocks.execute.mutate.mock.calls[0]?.[0]).toBe(ID);
    expect(mocks.navigate).toHaveBeenCalledWith({ search: { import_id: ID }, replace: true });
  });

  it("an expired preview returns to step 1 with its message", async () => {
    mocks.execute.mutate.mockImplementation((_id: string, options: { onError: (error: unknown) => void }) =>
      options.onError(new ApiClientError(400, "x", { code: "IMPORT_PREVIEW_EXPIRED" })),
    );
    render(<AssignmentImportWizard />);
    fireEvent.click(screen.getByRole("button", { name: "Jalankan Impor" }));
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Impor" }));
    expect(mocks.preview.reset).toHaveBeenCalled();
  });

  it("Unggah Ulang resets the upload and the URL", () => {
    render(<AssignmentImportWizard />);
    fireEvent.click(screen.getByRole("button", { name: "Unggah Ulang" }));
    expect(mocks.preview.reset).toHaveBeenCalled();
    expect(mocks.navigate).toHaveBeenCalledWith({ search: {}, replace: true });
  });
});

describe("steps 3 and 4: Jalankan and Hasil (AC102)", () => {
  it("shows the loader with the percent while the run is active", () => {
    mocks.search.import_id = ID;
    mocks.status.data = runStatus({ state: "active", progress: 40 });
    render(<AssignmentImportWizard />);
    expect(screen.getByText("40%")).toBeTruthy();
    expect(screen.getByText("Impor sedang berjalan.")).toBeTruthy();
  });

  it("shows the result with `closed` and a link to the list after completed", () => {
    mocks.search.import_id = ID;
    mocks.status.data = runStatus({
      state: "completed",
      progress: 100,
      result: { created: 8, updated: 0, skipped: 1, failed: 0, closed: 2, issues: [], issues_total: 0 } as never,
    });
    render(<AssignmentImportWizard />);
    expect(screen.getByText("Impor selesai.")).toBeTruthy();
    expect(screen.getByText("Ditutup")).toBeTruthy();
    expect(screen.getByRole("link", { name: "Lihat Penetapan" }).getAttribute("href")).toBe("/schedule/assignments");
  });

  it("a 404 status returns the page to step 1", async () => {
    mocks.search.import_id = ID;
    mocks.status.error = new ApiClientError(404, "Tidak ditemukan");
    mocks.status.isError = true;
    render(<AssignmentImportWizard />);
    await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ search: {}, replace: true }));
  });
});

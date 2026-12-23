/** @vitest-environment jsdom */
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type {
  ResponseSettingsImportPreviewDTO,
  ResponseSettingsImportStatusDTO,
  SettingsImportListDTO,
} from "@/lib/contract-types";

const hooks = vi.hoisted(() => ({
  previewMutate: vi.fn(),
  executeMutate: vi.fn(),
  previewReset: vi.fn(),
  executeReset: vi.fn(),
  refetch: vi.fn(),
  preview: { data: undefined as unknown, error: null as unknown, isPending: false },
  execute: { error: null as unknown, isPending: false },
  status: { data: undefined as unknown, isError: false },
}));

vi.mock("@/features/settings/master-data/import/use.import", () => ({
  useActionSettingsImport: () => ({
    preview: { mutate: hooks.previewMutate, reset: hooks.previewReset, ...hooks.preview },
    execute: { mutate: hooks.executeMutate, reset: hooks.executeReset, ...hooks.execute },
  }),
  useSettingsImportStatus: () => ({ ...hooks.status, refetch: hooks.refetch }),
}));

import { MasterDataImportPage } from "@/features/settings/master-data/import/components/master-data-import-page";

const ID = "11111111-1111-4111-8111-111111111111";

const preview = (extra: Partial<ResponseSettingsImportPreviewDTO> = {}): ResponseSettingsImportPreviewDTO => ({
  import_id: ID,
  total_rows: 120,
  valid_rows: 112,
  error_rows: 8,
  warning_rows: 3,
  issues: [{ row_number: 5, column: "time_zone", code: "KEY_EXISTS", severity: "WARNING" }],
  issues_total: 1,
  headers: ["company_code", "code", "name"],
  sample_rows: [{ row_number: 2, cells: { company_code: "MDL", code: "JKT", name: "Jakarta" } }],
  expires_at: "2026-12-23T10:00:00Z",
  actions: { create: 90, update: 15, skip: 7 },
  ...extra,
});

const status = (
  state: ResponseSettingsImportStatusDTO["state"],
  result: Partial<NonNullable<ResponseSettingsImportStatusDTO["result"]>> | null = null,
): ResponseSettingsImportStatusDTO => ({
  import_id: ID,
  state,
  progress: state === "completed" ? 100 : 40,
  total_rows: 1000,
  failed_code: null,
  result: result
    ? { created: 0, updated: 0, skipped: 0, failed: 0, rejected: 0, issues: [], issues_total: 0, ...result }
    : null,
});

function setup(list: SettingsImportListDTO = "locations", importId?: string) {
  const onBack = vi.fn();
  const onImportIdChange = vi.fn();
  render(<MasterDataImportPage list={list} importId={importId} onImportIdChange={onImportIdChange} onBack={onBack} />);
  return { onBack, onImportIdChange };
}

beforeEach(() => {
  hooks.preview = { data: undefined, error: null, isPending: false };
  hooks.execute = { error: null, isPending: false };
  hooks.status = { data: undefined, isError: false };
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("Unggah step (AC63, AC64)", () => {
  it("shows the title, the hint of the list, the required columns, and the template link", () => {
    setup("locations");
    expect(screen.getByRole("heading", { name: "Impor Lokasi" })).toBeTruthy();
    expect(screen.getByText("Impor Perusahaan dan Tipe Lokasi lebih dulu.")).toBeTruthy();
    expect(screen.getByText("Kolom wajib: company_code, code, name, location_type_code, time_zone")).toBeTruthy();
    const link = screen.getByRole("link", { name: "Unduh Templat CSV" });
    expect(link.getAttribute("href")).toBe("/api/files/settings-master-data-import?list=locations");
    expect(link.getAttribute("download")).toBe("template-impor-locations.csv");
  });

  it("shows no hint for a list without one", () => {
    setup("location-types");
    expect(screen.queryByText(/lebih dulu/)).toBeNull();
    expect(screen.getByRole("heading", { name: "Impor Tipe Lokasi" })).toBeTruthy();
  });

  it("sends the chosen file to the preview", () => {
    setup();
    const file = new File(["a"], "lokasi.csv", { type: "text/csv" });
    fireEvent.change(screen.getByLabelText("Pilih berkas CSV"), { target: { files: [file] } });
    fireEvent.click(screen.getByRole("button", { name: "Unggah Berkas" }));
    expect(hooks.previewMutate).toHaveBeenCalledWith(file);
  });

  it("shows the upload error inline, with the rate limit text for a 429", () => {
    hooks.preview = { data: undefined, error: new ApiClientError(429, "Too many requests"), isPending: false };
    setup();
    expect(screen.getByText("Terlalu banyak permintaan impor. Tunggu sebentar, lalu coba lagi.")).toBeTruthy();
  });

  it("shows the busy button while the file uploads", () => {
    hooks.preview = { data: undefined, error: null, isPending: true };
    setup();
    expect(screen.getByRole("button", { name: "Memproses…" }).hasAttribute("disabled")).toBe(true);
  });
});

describe("Pratinjau step (AC73, AC83, AC85)", () => {
  it("shows the counts, the warning count, the actions, and the sample rows", () => {
    hooks.preview = { data: preview(), error: null, isPending: false };
    setup();
    const summary = screen.getByRole("group", { name: "Ringkasan pratinjau" });
    expect(within(summary).getByText("112")).toBeTruthy();
    expect(within(summary).getByText("8")).toBeTruthy();
    expect(screen.getByText("Peringatan: 3")).toBeTruthy();
    expect(screen.getByText("Baris valid: 90 dibuat, 22 dilewati")).toBeTruthy();
    expect(screen.getByText("JKT")).toBeTruthy();
    expect(screen.getByText("Kode Perusahaan")).toBeTruthy();
  });

  it("the warning row of an existing key shows 'Peringatan' in the issue table", () => {
    hooks.preview = { data: preview(), error: null, isPending: false };
    setup();
    expect(screen.getAllByText("Peringatan").length).toBeGreaterThan(0);
    expect(screen.getByText("Data dengan kunci ini sudah ada. Baris dilewati atau diperbarui menurut mode.")).toBeTruthy();
  });

  it("pages the issue table 20 rows per page: 45 issues make 3 pages", () => {
    const issues = Array.from({ length: 45 }, (_, index) => ({
      row_number: index + 2,
      column: "code",
      code: "KEY_EXISTS",
      severity: "WARNING" as const,
    }));
    hooks.preview = { data: preview({ issues, issues_total: 45 }), error: null, isPending: false };
    setup();
    expect(screen.getByText("45 masalah")).toBeTruthy();
    expect(screen.getByText("Halaman 1 dari 3")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Berikutnya" }));
    expect(screen.getByText("Halaman 2 dari 3")).toBeTruthy();
  });

  it("shows 'Menampilkan 200 dari 450 masalah' when the API truncated the issues", () => {
    const issues = Array.from({ length: 200 }, (_, index) => ({
      row_number: index + 2,
      column: "code",
      code: "KEY_EXISTS",
      severity: "ERROR" as const,
    }));
    hooks.preview = { data: preview({ issues, issues_total: 450 }), error: null, isPending: false };
    setup();
    expect(screen.getByText("Menampilkan 200 dari 450 masalah")).toBeTruthy();
    expect(screen.getByText("Halaman 1 dari 10")).toBeTruthy();
  });

  it("shows the mode radio with skip as the default", () => {
    hooks.preview = { data: preview(), error: null, isPending: false };
    setup();
    expect(screen.getByRole("radio", { name: "Lewati data yang sudah ada" }).getAttribute("aria-checked")).toBe("true");
    expect(screen.getByRole("radio", { name: "Perbarui data yang sudah ada" })).toBeTruthy();
  });

  it("the confirm names 112 valid and 8 invalid rows and nothing is sent before the confirm (AC83)", () => {
    hooks.preview = { data: preview(), error: null, isPending: false };
    setup();
    fireEvent.click(screen.getByRole("button", { name: "Jalankan Impor" }));
    expect(screen.getByText("Impor 112 baris valid? 8 baris tidak valid tidak akan diimpor.")).toBeTruthy();
    expect(hooks.executeMutate).not.toHaveBeenCalled();
  });

  it("confirm sends the import id and the chosen mode, and keeps the new id in the URL", () => {
    hooks.preview = { data: preview(), error: null, isPending: false };
    const { onImportIdChange } = setup();
    fireEvent.click(screen.getByRole("radio", { name: "Perbarui data yang sudah ada" }));
    expect(screen.getByText("Baris valid: 90 dibuat, 15 diperbarui, 7 dilewati")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Jalankan Impor" }));
    fireEvent.click(screen.getByRole("button", { name: "Impor" }));
    expect(hooks.executeMutate).toHaveBeenCalledTimes(1);
    const [body, options] = hooks.executeMutate.mock.calls[0] as [unknown, { onSuccess: (data: { import_id: string }) => void }];
    expect(body).toEqual({ import_id: ID, mode: "update" });
    options.onSuccess({ import_id: ID });
    expect(onImportIdChange).toHaveBeenCalledWith(ID);
  });

  it("disables the primary button at 0 valid rows (AC83)", () => {
    hooks.preview = { data: preview({ valid_rows: 0, error_rows: 120, actions: { create: 0, update: 0, skip: 0 } }), error: null, isPending: false };
    setup();
    expect(screen.getByRole("button", { name: "Jalankan Impor" }).hasAttribute("disabled")).toBe(true);
  });

  it.each([
    [new ApiClientError(409, "Conflict"), "Impor ini sudah dijalankan."],
    [new ApiClientError(400, "x", { code: "IMPORT_PREVIEW_EXPIRED" }), "Pratinjau kedaluwarsa. Unggah berkas lagi."],
  ])("shows the execute error inline: %s", (error, text) => {
    hooks.preview = { data: preview(), error: null, isPending: false };
    hooks.execute = { error, isPending: false };
    setup();
    expect(screen.getByText(text)).toBeTruthy();
  });

  it("'Unggah Ulang' resets the wizard and clears the run id", () => {
    hooks.preview = { data: preview(), error: null, isPending: false };
    const { onImportIdChange } = setup();
    fireEvent.click(screen.getByRole("button", { name: "Unggah Ulang" }));
    expect(hooks.previewReset).toHaveBeenCalled();
    expect(hooks.executeReset).toHaveBeenCalled();
    expect(onImportIdChange).toHaveBeenCalledWith(undefined);
  });
});

describe("Jalankan and Hasil steps (AC78, AC79, AC72)", () => {
  it("shows the progress bar at 40 and the label while the run is active (AC78)", () => {
    hooks.status = { data: status("active"), isError: false };
    setup("locations", ID);
    expect(screen.getByText("40%")).toBeTruthy();
    expect(screen.getByText("Impor sedang berjalan.")).toBeTruthy();
    expect(screen.getByRole("progressbar", { name: "Progres impor" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Jalankan Impor" })).toBeNull();
  });

  it("resumes at the Jalankan step from the URL id after a reload, with no preview", () => {
    setup("locations", ID);
    expect(screen.getByText("Menunggu status impor…")).toBeTruthy();
  });

  it("shows the counters and the rejected rows when the run completes", () => {
    hooks.status = { data: status("completed", { created: 90, updated: 15, skipped: 7, rejected: 8 }), isError: false };
    setup("locations", ID);
    expect(screen.getByText("Impor selesai.")).toBeTruthy();
    expect(screen.getByText("90")).toBeTruthy();
    expect(screen.getByText("Baris ditolak dan tidak diimpor: 8")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Impor Berkas Baru" })).toBeTruthy();
  });

  it("shows no rejected line when no row was rejected", () => {
    hooks.status = { data: status("completed", { created: 5 }), isError: false };
    setup("locations", ID);
    expect(screen.queryByText(/ditolak/)).toBeNull();
  });

  it("shows the notice of BR58 for assignment-types that created records, and for no other list", () => {
    hooks.status = { data: status("completed", { created: 2 }), isError: false };
    setup("assignment-types", ID);
    expect(screen.getByText("Tipe penempatan baru belum bisa dipakai sampai prioritasnya diisi di Pengaturan.")).toBeTruthy();
    cleanup();
    setup("work-arrangements", ID);
    expect(screen.queryByText(/prioritasnya/)).toBeNull();
  });

  it("shows no notice for assignment-types when nothing was created", () => {
    hooks.status = { data: status("completed", { skipped: 3 }), isError: false };
    setup("assignment-types", ID);
    expect(screen.queryByText(/prioritasnya/)).toBeNull();
  });

  it("shows the fixed failure text of a failed run and no counts", () => {
    hooks.status = { data: { ...status("failed"), failed_code: "INTERNAL" }, isError: false };
    setup("locations", ID);
    expect(screen.getByText("Impor tidak dapat diselesaikan.")).toBeTruthy();
    expect(screen.getByText("Sebagian baris mungkin sudah tersimpan.")).toBeTruthy();
  });

  it("shows 'Periksa Status' when the status query fails and retries on click", () => {
    hooks.status = { data: status("active"), isError: true };
    setup("locations", ID);
    fireEvent.click(screen.getByRole("button", { name: "Periksa Status" }));
    expect(hooks.refetch).toHaveBeenCalled();
  });

  it("'Kembali' goes back to the list", () => {
    const { onBack } = setup("locations");
    fireEvent.click(screen.getByRole("button", { name: "Kembali" }));
    expect(onBack).toHaveBeenCalled();
  });
});

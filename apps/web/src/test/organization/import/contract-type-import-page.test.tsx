/** @vitest-environment jsdom */
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { IMPORT_FILE_ERROR_MESSAGES } from "@/components/import/import-error-messages";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseOrganizationImportPreviewDTO, ResponseOrganizationImportStatusDTO } from "@/lib/contract-types";

const hooks = vi.hoisted(() => ({
  previewMutate: vi.fn(),
  executeMutate: vi.fn(),
  reset: vi.fn(),
  refetch: vi.fn(),
  preview: { data: undefined as unknown, error: null as unknown, isPending: false },
  execute: { error: null as unknown, isPending: false },
  status: { data: undefined as unknown, isError: false },
}));

vi.mock("@/features/organization/contract-type-import/use.import", () => ({
  useActionContractTypeImport: () => ({
    preview: { mutate: hooks.previewMutate, reset: hooks.reset, ...hooks.preview },
    execute: { mutate: hooks.executeMutate, reset: hooks.reset, ...hooks.execute },
  }),
  useContractTypeImportStatus: () => ({ ...hooks.status, refetch: hooks.refetch }),
}));

import { ContractTypeImportPage } from "@/features/organization/contract-type-import/components/contract-type-import-page";

const ID = "11111111-1111-4111-8111-111111111111";

const preview = (extra: Partial<ResponseOrganizationImportPreviewDTO> = {}): ResponseOrganizationImportPreviewDTO => ({
  import_id: ID,
  total_rows: 10,
  valid_rows: 8,
  error_rows: 2,
  warning_rows: 1,
  issues: [{ row_number: 4, column: "category", code: "CONTRACT_TYPE_IN_USE", severity: "ERROR" }],
  issues_total: 1,
  headers: ["name", "category", "default_months"],
  sample_rows: [{ row_number: 2, cells: { name: "Magang", category: "OTHER", default_months: "6" } }],
  expires_at: "2026-12-23T10:00:00Z",
  actions: { create: 5, update: 2, skip: 1 },
  ...extra,
});

const completed: ResponseOrganizationImportStatusDTO = {
  import_id: ID,
  state: "completed",
  progress: 100,
  total_rows: 10,
  failed_code: null,
  result: { created: 5, updated: 2, skipped: 1, failed: 0, rejected: 2, issues: [], issues_total: 0 },
};

function setup(importId?: string) {
  const onBack = vi.fn();
  const onImportIdChange = vi.fn();
  render(<ContractTypeImportPage importId={importId} onImportIdChange={onImportIdChange} onBack={onBack} />);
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

describe("Unggah step", () => {
  it("shows the title, the required columns, and the template link", () => {
    setup();
    expect(screen.getByRole("heading", { name: "Impor Jenis Kontrak" })).toBeTruthy();
    expect(screen.getByText("Kolom wajib: name, category")).toBeTruthy();
    const link = screen.getByRole("link", { name: "Unduh Templat CSV" });
    expect(link.getAttribute("href")).toBe("/api/files/organization-contract-type-import");
    expect(link.getAttribute("download")).toBe("template-impor-jenis-kontrak.csv");
  });

  it("sends the chosen file to the preview and shows an upload error inline", () => {
    hooks.preview = { data: undefined, error: new ApiClientError(413, "The file is over the size limit.", { code: "IMPORT_ROW_LIMIT" }), isPending: false };
    setup();
    expect(screen.getByText(IMPORT_FILE_ERROR_MESSAGES.IMPORT_ROW_LIMIT)).toBeTruthy();
    const file = new File(["a"], "jenis.csv", { type: "text/csv" });
    fireEvent.change(screen.getByLabelText("Pilih berkas CSV"), { target: { files: [file] } });
    fireEvent.click(screen.getByRole("button", { name: "Unggah Berkas" }));
    expect(hooks.previewMutate).toHaveBeenCalledWith(file);
  });
});

describe("Pratinjau step (AC45, AC46, AC47, AC83)", () => {
  it("shows the sample with the columns Nama, Kategori, Bulan Standar", () => {
    hooks.preview = { data: preview(), error: null, isPending: false };
    setup();
    // "Kategori" is also the column cell of the issue table.
    expect(screen.getAllByRole("columnheader").map((header) => header.textContent)).toEqual(
      expect.arrayContaining(["Nama", "Kategori", "Bulan Standar"]),
    );
    expect(screen.getByText("Magang")).toBeTruthy();
    expect(screen.getByText("Baris valid: 5 dibuat, 3 dilewati")).toBeTruthy();
  });

  it("shows the manual 409 text as the reason of a refused category change (AC47)", () => {
    hooks.preview = { data: preview(), error: null, isPending: false };
    setup();
    expect(screen.getByText("Kategori tidak dapat diubah karena jenis ini dipakai kontrak.")).toBeTruthy();
  });

  it("shows the mode radio and the confirm names the valid and invalid counts", () => {
    hooks.preview = { data: preview(), error: null, isPending: false };
    setup();
    expect(screen.getByRole("radio", { name: "Perbarui data yang sudah ada" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Jalankan Impor" }));
    expect(screen.getByText("Impor 8 baris valid? 2 baris tidak valid tidak akan diimpor.")).toBeTruthy();
    expect(hooks.executeMutate).not.toHaveBeenCalled();
  });

  it("confirm sends the import id and the mode, then keeps the run id in the URL", () => {
    hooks.preview = { data: preview(), error: null, isPending: false };
    const { onImportIdChange } = setup();
    fireEvent.click(screen.getByRole("radio", { name: "Perbarui data yang sudah ada" }));
    fireEvent.click(screen.getByRole("button", { name: "Jalankan Impor" }));
    fireEvent.click(screen.getByRole("button", { name: "Impor" }));
    const [body, options] = hooks.executeMutate.mock.calls[0] as [unknown, { onSuccess: (data: { import_id: string }) => void }];
    expect(body).toEqual({ import_id: ID, mode: "update" });
    options.onSuccess({ import_id: ID });
    expect(onImportIdChange).toHaveBeenCalledWith(ID);
  });

  it("disables the primary button at 0 valid rows", () => {
    hooks.preview = { data: preview({ valid_rows: 0, error_rows: 10 }), error: null, isPending: false };
    setup();
    expect(screen.getByRole("button", { name: "Jalankan Impor" }).hasAttribute("disabled")).toBe(true);
  });

  it("shows the 409 of a second execute inline", () => {
    hooks.preview = { data: preview(), error: null, isPending: false };
    hooks.execute = { error: new ApiClientError(409, "Conflict"), isPending: false };
    setup();
    expect(screen.getByText("Impor ini sudah dijalankan.")).toBeTruthy();
  });
});

describe("Jalankan and Hasil steps", () => {
  it("shows the progress bar from the run id in the URL", () => {
    hooks.status = { data: { ...completed, state: "active", progress: 40, result: null }, isError: false };
    setup(ID);
    expect(screen.getByText("40%")).toBeTruthy();
    expect(screen.getByRole("progressbar", { name: "Progres impor" })).toBeTruthy();
  });

  it("shows the counters and the rejected rows of the completed run", () => {
    hooks.status = { data: completed, isError: false };
    setup(ID);
    expect(screen.getByText("Impor selesai.")).toBeTruthy();
    expect(screen.getByText("Baris ditolak dan tidak diimpor: 2")).toBeTruthy();
  });

  it("'Impor Berkas Baru' resets the wizard", () => {
    hooks.status = { data: completed, isError: false };
    const { onImportIdChange } = setup(ID);
    fireEvent.click(screen.getByRole("button", { name: "Impor Berkas Baru" }));
    expect(hooks.reset).toHaveBeenCalled();
    expect(onImportIdChange).toHaveBeenCalledWith(undefined);
  });
});

/** @vitest-environment jsdom */
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { RbacImportTarget } from "@/features/rbac/import/import.rules";
import type { ResponseRbacImportPreviewDTO, ResponseRbacImportStatusDTO } from "@/lib/contract-types";

const hooks = vi.hoisted(() => ({
  previewMutate: vi.fn(),
  executeMutate: vi.fn(),
  reset: vi.fn(),
  refetch: vi.fn(),
  preview: { data: undefined as unknown, error: null as unknown, isPending: false },
  execute: { error: null as unknown, isPending: false },
  status: { data: undefined as unknown, isError: false },
}));

vi.mock("@/features/rbac/import/use.import", () => ({
  useActionRbacImport: () => ({
    preview: { mutate: hooks.previewMutate, reset: hooks.reset, ...hooks.preview },
    execute: { mutate: hooks.executeMutate, reset: hooks.reset, ...hooks.execute },
  }),
  useRbacImportStatus: () => ({ ...hooks.status, refetch: hooks.refetch }),
}));

import { RbacImportPage } from "@/features/rbac/import/components/rbac-import-page";

const ID = "11111111-1111-4111-8111-111111111111";

const preview = (extra: Partial<ResponseRbacImportPreviewDTO> = {}): ResponseRbacImportPreviewDTO => ({
  import_id: ID,
  total_rows: 6,
  valid_rows: 4,
  error_rows: 2,
  warning_rows: 1,
  issues: [
    { row_number: 3, column: "parent_path", code: "PARENT_CYCLE", severity: "ERROR" },
    { row_number: 5, column: "name", code: "KEY_EXISTS", severity: "WARNING" },
  ],
  issues_total: 2,
  headers: ["name", "parent_path"],
  sample_rows: [{ row_number: 2, cells: { name: "Gudang", parent_path: "Operasi" } }],
  expires_at: "2026-12-23T10:00:00Z",
  actions: { create: 3, skip: 1 },
  ...extra,
});

const completed: ResponseRbacImportStatusDTO = {
  import_id: ID,
  state: "completed",
  progress: 100,
  total_rows: 6,
  failed_code: null,
  result: { created: 3, updated: 0, skipped: 1, failed: 0, rejected: 2, issues: [], issues_total: 0 },
};

function setup(target: RbacImportTarget = "divisions", importId?: string) {
  const onBack = vi.fn();
  const onImportIdChange = vi.fn();
  render(<RbacImportPage target={target} importId={importId} onImportIdChange={onImportIdChange} onBack={onBack} />);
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
  it("divisions: the title, the parent path hint, the columns, and the template link", () => {
    setup("divisions");
    expect(screen.getByRole("heading", { name: "Impor Divisi" })).toBeTruthy();
    expect(screen.getByText("Induk ditulis dengan jalur nama, misalnya Operasi > Gudang. Induk boleh dibuat di file yang sama.")).toBeTruthy();
    expect(screen.getByText("Kolom wajib: name")).toBeTruthy();
    const link = screen.getByRole("link", { name: "Unduh Templat CSV" });
    expect(link.getAttribute("href")).toBe("/api/files/rbac-import?target=divisions");
    expect(link.getAttribute("download")).toBe("template-impor-divisi.csv");
  });

  it("positions: the title, the rank hint, and the template link", () => {
    setup("positions");
    expect(screen.getByRole("heading", { name: "Impor Posisi" })).toBeTruthy();
    expect(screen.getByText("Urutan baris menjadi urutan peringkat setelah posisi yang ada.")).toBeTruthy();
    expect(screen.getByRole("link", { name: "Unduh Templat CSV" }).getAttribute("href")).toBe("/api/files/rbac-import?target=positions");
    expect(screen.getByRole("link", { name: "Unduh Templat CSV" }).getAttribute("download")).toBe("template-impor-posisi.csv");
  });

  it("sends the chosen file to the preview", () => {
    setup();
    const file = new File(["a"], "divisi.csv", { type: "text/csv" });
    fireEvent.change(screen.getByLabelText("Pilih berkas CSV"), { target: { files: [file] } });
    fireEvent.click(screen.getByRole("button", { name: "Unggah Berkas" }));
    expect(hooks.previewMutate).toHaveBeenCalledWith(file);
  });
});

describe("Pratinjau step (AC12-AC16, AC83)", () => {
  it("shows no mode radio and the line that existing data is skipped", () => {
    hooks.preview = { data: preview(), error: null, isPending: false };
    setup();
    expect(screen.queryByRole("radio")).toBeNull();
    expect(screen.getByText("Data yang sudah ada dilewati.")).toBeTruthy();
    expect(screen.getByText("Baris valid: 3 dibuat, 1 dilewati")).toBeTruthy();
  });

  it("divisions: shows the sample columns Nama and Induk", () => {
    hooks.preview = { data: preview(), error: null, isPending: false };
    setup("divisions");
    const headers = screen.getAllByRole("columnheader").map((header) => header.textContent);
    expect(headers).toEqual(expect.arrayContaining(["Nama", "Induk"]));
    expect(screen.getByText("Gudang")).toBeTruthy();
  });

  it("positions: the sample column is 'Lintas Divisi'", () => {
    hooks.preview = {
      data: preview({ headers: ["name", "is_cross_division"], sample_rows: [{ row_number: 2, cells: { name: "Staf", is_cross_division: "ya" } }] }),
      error: null,
      isPending: false,
    };
    setup("positions");
    expect(screen.getAllByRole("columnheader").map((header) => header.textContent)).toContain("Lintas Divisi");
  });

  it("shows the cycle error and the warning of an existing name in the issue table (AC16, AC14)", () => {
    hooks.preview = { data: preview(), error: null, isPending: false };
    setup();
    expect(screen.getByText("Induk membentuk lingkaran. Periksa jalur induk.")).toBeTruthy();
    expect(screen.getByText("Peringatan")).toBeTruthy();
    expect(screen.getByText("Kesalahan")).toBeTruthy();
  });

  it("the confirm names the valid and invalid counts and execute sends the id only", () => {
    hooks.preview = { data: preview(), error: null, isPending: false };
    const { onImportIdChange } = setup();
    fireEvent.click(screen.getByRole("button", { name: "Jalankan Impor" }));
    expect(screen.getByText("Impor 4 baris valid? 2 baris tidak valid tidak akan diimpor.")).toBeTruthy();
    expect(hooks.executeMutate).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Impor" }));
    const [body, options] = hooks.executeMutate.mock.calls[0] as [unknown, { onSuccess: (data: { import_id: string }) => void }];
    expect(body).toEqual({ import_id: ID });
    options.onSuccess({ import_id: ID });
    expect(onImportIdChange).toHaveBeenCalledWith(ID);
  });

  it("disables the primary button at 0 valid rows", () => {
    hooks.preview = { data: preview({ valid_rows: 0, error_rows: 6, actions: { create: 0, skip: 0 } }), error: null, isPending: false };
    setup();
    expect(screen.getByRole("button", { name: "Jalankan Impor" }).hasAttribute("disabled")).toBe(true);
  });

  it("shows the 409 of a second execute inline", async () => {
    const { ApiClientError } = await import("@/lib/api-error");
    hooks.preview = { data: preview(), error: null, isPending: false };
    hooks.execute = { error: new ApiClientError(409, "Conflict"), isPending: false };
    setup();
    expect(screen.getByText("Impor ini sudah dijalankan.")).toBeTruthy();
  });
});

describe("Jalankan and Hasil steps", () => {
  it("shows the progress bar from the run id in the URL", () => {
    hooks.status = { data: { ...completed, state: "active", progress: 40, result: null }, isError: false };
    setup("positions", ID);
    expect(screen.getByText("40%")).toBeTruthy();
    expect(screen.getByRole("progressbar", { name: "Progres impor" })).toBeTruthy();
  });

  it("shows the counters and the rejected rows of the completed run", () => {
    hooks.status = { data: completed, isError: false };
    setup("divisions", ID);
    expect(screen.getByText("Impor selesai.")).toBeTruthy();
    expect(screen.getByText("Baris ditolak dan tidak diimpor: 2")).toBeTruthy();
  });

  it("'Impor Berkas Baru' resets the wizard", () => {
    hooks.status = { data: completed, isError: false };
    const { onImportIdChange } = setup("divisions", ID);
    fireEvent.click(screen.getByRole("button", { name: "Impor Berkas Baru" }));
    expect(hooks.reset).toHaveBeenCalled();
    expect(onImportIdChange).toHaveBeenCalledWith(undefined);
  });
});

import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/settings/master-data/import/import.functions", () => ({
  settingsImportExecuteFn: vi.fn(),
  settingsImportStatusFn: vi.fn(),
}));
vi.mock("@/lib/import-upload", () => ({ uploadCsv: vi.fn() }));

import * as fns from "@/features/settings/master-data/import/import.functions";
import * as importService from "@/features/settings/master-data/import/import.service";
import { uploadCsv } from "@/lib/import-upload";

const ok = (data: unknown) => ({ ok: true, data }) as never;
const fail = (status: number, message: string) => ({ ok: false, status, message }) as never;
afterEach(() => vi.resetAllMocks());

const IMPORT_ID = "11111111-1111-4111-8111-111111111111";

describe("settings import service", () => {
  it("previewImport uploads the file to the file route of the list", async () => {
    vi.mocked(uploadCsv).mockResolvedValueOnce({ import_id: IMPORT_ID } as never);
    const file = new File(["a"], "a.csv", { type: "text/csv" });
    await expect(importService.previewImport("locations", file)).resolves.toEqual({ import_id: IMPORT_ID });
    expect(vi.mocked(uploadCsv).mock.calls).toEqual([["/api/files/settings-master-data-import?list=locations", file]]);
  });

  it("templateUrl points at the template route of the list", () => {
    expect(importService.templateUrl("work-arrangements")).toBe("/api/files/settings-master-data-import?list=work-arrangements");
  });

  it("executeImport sends the list as a param and the import id and the mode as the body", async () => {
    vi.mocked(fns.settingsImportExecuteFn).mockResolvedValueOnce(ok({ import_id: IMPORT_ID, state: "queued" }));
    await expect(importService.executeImport("locations", { import_id: IMPORT_ID, mode: "update" })).resolves.toEqual({
      import_id: IMPORT_ID,
      state: "queued",
    });
    expect(vi.mocked(fns.settingsImportExecuteFn).mock.calls).toEqual([
      [{ data: { params: { list: "locations" }, body: { import_id: IMPORT_ID, mode: "update" } } }],
    ]);
  });

  it("executeImport throws ApiClientError 409 for a second execute", async () => {
    vi.mocked(fns.settingsImportExecuteFn).mockResolvedValueOnce(fail(409, "Impor ini sudah dijalankan"));
    await expect(importService.executeImport("locations", { import_id: IMPORT_ID, mode: "skip" })).rejects.toMatchObject({ status: 409 });
  });

  it("getImportStatus sends the list and the import id", async () => {
    vi.mocked(fns.settingsImportStatusFn).mockResolvedValueOnce(ok({ state: "active", progress: 40 }));
    await importService.getImportStatus("locations", IMPORT_ID);
    expect(vi.mocked(fns.settingsImportStatusFn).mock.calls).toEqual([
      [{ data: { params: { list: "locations", import_id: IMPORT_ID } } }],
    ]);
  });

  it("getImportStatus throws ApiClientError 404 for a foreign run", async () => {
    vi.mocked(fns.settingsImportStatusFn).mockResolvedValueOnce(fail(404, "Tidak ditemukan"));
    await expect(importService.getImportStatus("locations", IMPORT_ID)).rejects.toMatchObject({ status: 404 });
  });
});

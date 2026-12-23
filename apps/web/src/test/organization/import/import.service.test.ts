import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/organization/contract-type-import/import.functions", () => ({
  contractTypeImportExecuteFn: vi.fn(),
  contractTypeImportStatusFn: vi.fn(),
}));
vi.mock("@/lib/import-upload", () => ({ uploadCsv: vi.fn() }));

import * as fns from "@/features/organization/contract-type-import/import.functions";
import * as importService from "@/features/organization/contract-type-import/import.service";
import { uploadCsv } from "@/lib/import-upload";

const ok = (data: unknown) => ({ ok: true, data }) as never;
const fail = (status: number, message: string) => ({ ok: false, status, message }) as never;
afterEach(() => vi.resetAllMocks());

const IMPORT_ID = "11111111-1111-4111-8111-111111111111";

describe("contract type import service", () => {
  it("previewImport uploads the file to the file route", async () => {
    vi.mocked(uploadCsv).mockResolvedValueOnce({ import_id: IMPORT_ID } as never);
    const file = new File(["a"], "a.csv", { type: "text/csv" });
    await importService.previewImport(file);
    expect(vi.mocked(uploadCsv).mock.calls).toEqual([["/api/files/organization-contract-type-import", file]]);
  });

  it("templateUrl is the file route", () => {
    expect(importService.templateUrl()).toBe("/api/files/organization-contract-type-import");
  });

  it("executeImport sends the import id and the mode", async () => {
    vi.mocked(fns.contractTypeImportExecuteFn).mockResolvedValueOnce(ok({ import_id: IMPORT_ID, state: "queued" }));
    await importService.executeImport({ import_id: IMPORT_ID, mode: "update" });
    expect(vi.mocked(fns.contractTypeImportExecuteFn).mock.calls).toEqual([
      [{ data: { body: { import_id: IMPORT_ID, mode: "update" } } }],
    ]);
  });

  it("executeImport throws ApiClientError 409 for a second execute", async () => {
    vi.mocked(fns.contractTypeImportExecuteFn).mockResolvedValueOnce(fail(409, "sudah"));
    await expect(importService.executeImport({ import_id: IMPORT_ID, mode: "skip" })).rejects.toMatchObject({ status: 409 });
  });

  it("getImportStatus sends the import id", async () => {
    vi.mocked(fns.contractTypeImportStatusFn).mockResolvedValueOnce(ok({ state: "active" }));
    await importService.getImportStatus(IMPORT_ID);
    expect(vi.mocked(fns.contractTypeImportStatusFn).mock.calls).toEqual([[{ data: { params: { import_id: IMPORT_ID } } }]]);
  });

  it("getImportStatus throws ApiClientError 404 for a foreign run", async () => {
    vi.mocked(fns.contractTypeImportStatusFn).mockResolvedValueOnce(fail(404, "x"));
    await expect(importService.getImportStatus(IMPORT_ID)).rejects.toMatchObject({ status: 404 });
  });
});

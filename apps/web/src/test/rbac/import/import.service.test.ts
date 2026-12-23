import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/rbac/import/import.functions", () => ({
  divisionImportExecuteFn: vi.fn(),
  divisionImportStatusFn: vi.fn(),
  positionImportExecuteFn: vi.fn(),
  positionImportStatusFn: vi.fn(),
}));
vi.mock("@/lib/import-upload", () => ({ uploadCsv: vi.fn() }));

import * as fns from "@/features/rbac/import/import.functions";
import * as importService from "@/features/rbac/import/import.service";
import { uploadCsv } from "@/lib/import-upload";

const ok = (data: unknown) => ({ ok: true, data }) as never;
const fail = (status: number, message: string) => ({ ok: false, status, message }) as never;
afterEach(() => vi.resetAllMocks());

const IMPORT_ID = "11111111-1111-4111-8111-111111111111";

describe("rbac import service", () => {
  it("previewImport uploads the file to the file route of the target", async () => {
    vi.mocked(uploadCsv).mockResolvedValue({ import_id: IMPORT_ID } as never);
    const file = new File(["a"], "a.csv", { type: "text/csv" });
    await importService.previewImport("divisions", file);
    await importService.previewImport("positions", file);
    expect(vi.mocked(uploadCsv).mock.calls).toEqual([
      ["/api/files/rbac-import?target=divisions", file],
      ["/api/files/rbac-import?target=positions", file],
    ]);
  });

  it("templateUrl is the file route of the target", () => {
    expect(importService.templateUrl("positions")).toBe("/api/files/rbac-import?target=positions");
  });

  it("executeImport calls the server function of the target with the import id only", async () => {
    vi.mocked(fns.divisionImportExecuteFn).mockResolvedValue(ok({ import_id: IMPORT_ID, state: "queued" }));
    vi.mocked(fns.positionImportExecuteFn).mockResolvedValue(ok({ import_id: IMPORT_ID, state: "queued" }));
    await importService.executeImport("divisions", { import_id: IMPORT_ID });
    expect(fns.positionImportExecuteFn).not.toHaveBeenCalled();
    await importService.executeImport("positions", { import_id: IMPORT_ID });
    expect(vi.mocked(fns.divisionImportExecuteFn).mock.calls).toEqual([[{ data: { body: { import_id: IMPORT_ID } } }]]);
    expect(vi.mocked(fns.positionImportExecuteFn).mock.calls).toEqual([[{ data: { body: { import_id: IMPORT_ID } } }]]);
  });

  it("executeImport throws ApiClientError 409 for a second execute", async () => {
    vi.mocked(fns.divisionImportExecuteFn).mockResolvedValueOnce(fail(409, "sudah"));
    await expect(importService.executeImport("divisions", { import_id: IMPORT_ID })).rejects.toMatchObject({ status: 409 });
  });

  it("getImportStatus calls the server function of the target with the import id", async () => {
    vi.mocked(fns.divisionImportStatusFn).mockResolvedValue(ok({ state: "active" }));
    vi.mocked(fns.positionImportStatusFn).mockResolvedValue(ok({ state: "active" }));
    await importService.getImportStatus("positions", IMPORT_ID);
    expect(fns.divisionImportStatusFn).not.toHaveBeenCalled();
    await importService.getImportStatus("divisions", IMPORT_ID);
    expect(vi.mocked(fns.positionImportStatusFn).mock.calls).toEqual([[{ data: { params: { import_id: IMPORT_ID } } }]]);
    expect(vi.mocked(fns.divisionImportStatusFn).mock.calls).toEqual([[{ data: { params: { import_id: IMPORT_ID } } }]]);
  });

  it("getImportStatus throws ApiClientError 404 for a foreign run", async () => {
    vi.mocked(fns.divisionImportStatusFn).mockResolvedValueOnce(fail(404, "x"));
    await expect(importService.getImportStatus("divisions", IMPORT_ID)).rejects.toMatchObject({ status: 404 });
  });
});

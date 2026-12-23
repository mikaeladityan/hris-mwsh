import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/schedule/import/import.functions", () => ({
  assignmentImportConfigFn: vi.fn(),
  assignmentImportExecuteFn: vi.fn(),
  assignmentImportStatusFn: vi.fn(),
}));
vi.mock("@/lib/import-upload", () => ({ uploadCsv: vi.fn() }));

import * as fns from "@/features/schedule/import/import.functions";
import * as importService from "@/features/schedule/import/import.service";
import { ASSIGNMENT_IMPORT_UPLOAD_PATH } from "@/features/schedule/import/import.rules";
import { ApiClientError } from "@/lib/api-error";
import { uploadCsv } from "@/lib/import-upload";

const ID = "11111111-1111-4111-8111-111111111111";
const ok = (data: unknown) => ({ ok: true, data }) as never;
const fail = (status: number, message: string, code: string) => ({ ok: false, status, message, body: { success: false, code, message } }) as never;
afterEach(() => vi.clearAllMocks());

describe("importService (schedule assignment import)", () => {
  it("importConfig calls the config operation with no input", async () => {
    vi.mocked(fns.assignmentImportConfigFn).mockResolvedValueOnce(ok({ template_version: 1, columns: [], target_levels: [], max_rows: 2000, max_file_bytes: 1048576 }));
    const config = await importService.importConfig();
    expect(config).toMatchObject({ max_rows: 2000 });
    expect(vi.mocked(fns.assignmentImportConfigFn).mock.calls).toEqual([[{ data: {} }]]);
  });

  it("uploadPreview sends the file to the app route and no field, never to the API", async () => {
    vi.mocked(uploadCsv).mockResolvedValueOnce({ import_id: ID });
    const file = new File(["A"], "penetapan.csv", { type: "text/csv" });
    await importService.uploadPreview(file);
    expect(vi.mocked(uploadCsv).mock.calls).toEqual([[ASSIGNMENT_IMPORT_UPLOAD_PATH, file]]);
  });

  it("execute sends the import_id and no other field (no mode, BR40)", async () => {
    vi.mocked(fns.assignmentImportExecuteFn).mockResolvedValueOnce(ok({ import_id: ID, state: "queued" }));
    await importService.execute(ID);
    expect(vi.mocked(fns.assignmentImportExecuteFn).mock.calls).toEqual([[{ data: { body: { import_id: ID } } }]]);
  });

  it.each([
    [400, "IMPORT_PREVIEW_EXPIRED"],
    [400, "IMPORT_NO_VALID_ROWS"],
    [403, "FORBIDDEN"],
    [409, "CONFLICT"],
    [429, "TOO_MANY_REQUESTS"],
  ])("execute throws ApiClientError for %s %s", async (status, code) => {
    vi.mocked(fns.assignmentImportExecuteFn).mockResolvedValueOnce(fail(status, "x", code));
    const error = await importService.execute(ID).catch((caught: unknown) => caught);
    expect(error).toBeInstanceOf(ApiClientError);
    expect(error).toMatchObject({ status, body: { code } });
  });

  it("status passes the import_id as the path parameter", async () => {
    vi.mocked(fns.assignmentImportStatusFn).mockResolvedValueOnce(ok({ import_id: ID, state: "active", progress: 40 }));
    await importService.status(ID);
    expect(vi.mocked(fns.assignmentImportStatusFn).mock.calls).toEqual([[{ data: { params: { import_id: ID } } }]]);
  });

  it("status of an unknown, foreign, or previewed run throws a 404 ApiClientError", async () => {
    vi.mocked(fns.assignmentImportStatusFn).mockResolvedValueOnce(fail(404, "Tidak ditemukan", "NOT_FOUND"));
    const error = await importService.status(ID).catch((caught: unknown) => caught);
    expect(error).toMatchObject({ status: 404 });
  });

  it("assignmentResultOf reads `closed` of a finished run and returns null for a platform result", () => {
    const platform = { created: 1, updated: 0, skipped: 0, failed: 0, issues: [], issues_total: 0 };
    expect(importService.assignmentResultOf(null)).toBeNull();
    expect(importService.assignmentResultOf(platform)).toBeNull();
    expect(importService.assignmentResultOf({ ...platform, closed: 2 } as never)).toMatchObject({ closed: 2 });
  });
});

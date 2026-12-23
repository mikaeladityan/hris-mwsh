import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/calendar/entry-import.functions", () => ({
  entryImportConfigFn: vi.fn(),
  entryImportExecuteFn: vi.fn(),
  entryImportStatusFn: vi.fn(),
}));
vi.mock("@/lib/import-upload", () => ({ uploadCsv: vi.fn() }));

import * as fns from "@/features/calendar/entry-import.functions";
import * as entryImportService from "@/features/calendar/entry-import.service";
import { ENTRY_IMPORT_UPLOAD_PATH } from "@/features/calendar/entry-import.rules";
import { ApiClientError } from "@/lib/api-error";
import { uploadCsv } from "@/lib/import-upload";

const ID = "11111111-1111-4111-8111-111111111111";
const ok = (data: unknown) => ({ ok: true, data }) as never;
const fail = (status: number, message: string, code: string) => ({ ok: false, status, message, body: { success: false, code, message } }) as never;
afterEach(() => vi.clearAllMocks());

describe("entryImportService (endpoints 20, 22, 23, 24 of calendar/api.md)", () => {
  it("importConfig calls the config operation with no input", async () => {
    vi.mocked(fns.entryImportConfigFn).mockResolvedValueOnce(ok({ columns: [], max_rows: 500, max_items: 100, max_file_kib: 256 }));
    const config = await entryImportService.importConfig();
    expect(config).toMatchObject({ max_rows: 500 });
    expect(vi.mocked(fns.entryImportConfigFn).mock.calls).toEqual([[{ data: {} }]]);
  });

  it("uploadPreview sends the file and the reason to the app route, never to the API", async () => {
    vi.mocked(uploadCsv).mockResolvedValueOnce({ import_id: ID });
    const file = new File(["A"], "hari.csv", { type: "text/csv" });
    await entryImportService.uploadPreview(file, "Libur 2027");
    expect(vi.mocked(uploadCsv).mock.calls).toEqual([[ENTRY_IMPORT_UPLOAD_PATH, file, { reason: "Libur 2027" }]]);
  });

  it("execute sends the import_id and no other field (BR48)", async () => {
    vi.mocked(fns.entryImportExecuteFn).mockResolvedValueOnce(ok({ import_id: ID, state: "queued" }));
    await entryImportService.execute(ID);
    expect(vi.mocked(fns.entryImportExecuteFn).mock.calls).toEqual([[{ data: { body: { import_id: ID } } }]]);
  });

  it.each([
    [400, "IMPORT_PREVIEW_EXPIRED"],
    [400, "IMPORT_NO_VALID_ROWS"],
    [409, "CONFLICT"],
    [429, "TOO_MANY_REQUESTS"],
  ])("execute throws ApiClientError for %s %s (C-AC80, C-AC81)", async (status, code) => {
    vi.mocked(fns.entryImportExecuteFn).mockResolvedValueOnce(fail(status, "x", code));
    const error = await entryImportService.execute(ID).catch((caught: unknown) => caught);
    expect(error).toBeInstanceOf(ApiClientError);
    expect(error).toMatchObject({ status, body: { code } });
  });

  it("status passes the import_id as the path parameter", async () => {
    vi.mocked(fns.entryImportStatusFn).mockResolvedValueOnce(ok({ import_id: ID, state: "active", progress: 40 }));
    await entryImportService.status(ID);
    expect(vi.mocked(fns.entryImportStatusFn).mock.calls).toEqual([[{ data: { params: { import_id: ID } } }]]);
  });

  it("status of an unknown or previewed run throws a 404 ApiClientError", async () => {
    vi.mocked(fns.entryImportStatusFn).mockResolvedValueOnce(fail(404, "Tidak ditemukan", "NOT_FOUND"));
    const error = await entryImportService.status(ID).catch((caught: unknown) => caught);
    expect(error).toMatchObject({ status: 404 });
  });

  it("entryResultOf reads the requests of a finished run and returns null for a platform result", () => {
    const platform = { created: 1, updated: 0, skipped: 0, failed: 0, issues: [], issues_total: 0 };
    expect(entryImportService.entryResultOf(null)).toBeNull();
    expect(entryImportService.entryResultOf(platform)).toBeNull();
    // The wire type of the status is the platform result; the entry result adds `requests` on the wire.
    expect(entryImportService.entryResultOf({ ...platform, requests: [] } as never)).toMatchObject({ requests: [] });
  });
});

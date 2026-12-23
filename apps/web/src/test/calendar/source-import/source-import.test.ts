import { skipToken } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/calendar/source-import.functions", () => ({
  sourceImportConfigFn: vi.fn(),
  sourceImportExecuteFn: vi.fn(),
  sourceImportStatusFn: vi.fn(),
}));
vi.mock("@/lib/import-upload", () => ({ uploadCsv: vi.fn() }));

import { CALENDAR_KEY } from "@/features/calendar/calendar.queries";
import {
  ENTRY_IMPORT_UPLOAD_RULE,
  SOURCE_IMPORT_DOWNLOAD_RULE,
  SOURCE_IMPORT_UPLOAD_PATH,
  SOURCE_IMPORT_UPLOAD_RULE,
} from "@/features/calendar/entry-import.rules";
import * as fns from "@/features/calendar/source-import.functions";
import { sourceImportQueries } from "@/features/calendar/source-import.queries";
import * as sourceImportService from "@/features/calendar/source-import.service";
import { ApiClientError } from "@/lib/api-error";
import { uploadCsv } from "@/lib/import-upload";
import { importStatusPollInterval } from "@/lib/import-status-poll";

const ID = "11111111-1111-4111-8111-111111111111";
const ok = (data: unknown) => ({ ok: true, data }) as never;
const fail = (status: number, message: string, code: string) => ({ ok: false, status, message, body: { success: false, code, message } }) as never;
afterEach(() => vi.clearAllMocks());

describe("source import file route rule (C-AC84)", () => {
  it("sends the file only, with the 64 KiB cap of BR30", () => {
    expect(SOURCE_IMPORT_UPLOAD_RULE.apiPath).toBe("/api/app/calendar/import/source/preview");
    expect(SOURCE_IMPORT_UPLOAD_RULE.maxFileBytes).toBe(64 * 1024);
    expect(SOURCE_IMPORT_UPLOAD_RULE.bodyLimitBytes).toBeGreaterThan(SOURCE_IMPORT_UPLOAD_RULE.maxFileBytes);
    expect(SOURCE_IMPORT_UPLOAD_RULE.fields).toBeUndefined();
    expect(ENTRY_IMPORT_UPLOAD_RULE.fields).toEqual(["reason"]);
  });

  it("the template route serves endpoint 19 of the source import", () => {
    expect(SOURCE_IMPORT_DOWNLOAD_RULE.apiPath).toBe("/api/app/calendar/import/source/template");
  });
});

describe("sourceImportService (endpoints 25, 27, 28 of calendar/api.md)", () => {
  it("importConfig calls the config operation with no input", async () => {
    vi.mocked(fns.sourceImportConfigFn).mockResolvedValueOnce(ok({ columns: [], max_file_kib: 64, max_days_per_year: 100, max_rows: 1000 }));
    expect(await sourceImportService.importConfig()).toMatchObject({ max_file_kib: 64 });
    expect(vi.mocked(fns.sourceImportConfigFn).mock.calls).toEqual([[{ data: {} }]]);
  });

  it("uploadPreview sends the file and no field to the app route", async () => {
    vi.mocked(uploadCsv).mockResolvedValueOnce({ import_id: ID });
    const file = new File(["A"], "sumber.csv", { type: "text/csv" });
    await sourceImportService.uploadPreview(file);
    expect(vi.mocked(uploadCsv).mock.calls).toEqual([[SOURCE_IMPORT_UPLOAD_PATH, file]]);
  });

  it("execute sends the import_id and no other field", async () => {
    vi.mocked(fns.sourceImportExecuteFn).mockResolvedValueOnce(ok({ import_id: ID, state: "queued" }));
    await sourceImportService.execute(ID);
    expect(vi.mocked(fns.sourceImportExecuteFn).mock.calls).toEqual([[{ data: { body: { import_id: ID } } }]]);
  });

  it.each([
    [409, "SYNC_RUNNING"],
    [422, "IMPORT_HAS_ERRORS"],
    [400, "IMPORT_PREVIEW_EXPIRED"],
  ])("execute throws ApiClientError with the code for %s %s (C-AC87, C-AC88)", async (status, code) => {
    vi.mocked(fns.sourceImportExecuteFn).mockResolvedValueOnce(fail(status, "x", code));
    const error = await sourceImportService.execute(ID).catch((caught: unknown) => caught);
    expect(error).toBeInstanceOf(ApiClientError);
    expect(error).toMatchObject({ status, body: { code } });
  });

  it("status passes the import_id as the path parameter", async () => {
    vi.mocked(fns.sourceImportStatusFn).mockResolvedValueOnce(ok({ import_id: ID, state: "active" }));
    await sourceImportService.status(ID);
    expect(vi.mocked(fns.sourceImportStatusFn).mock.calls).toEqual([[{ data: { params: { import_id: ID } } }]]);
  });

  it("sourceResultOf reads a finished source run by its run_id", () => {
    const platform = { created: 3, updated: 0, skipped: 0, failed: 0, issues: [], issues_total: 0 };
    expect(sourceImportService.sourceResultOf(null)).toBeNull();
    expect(sourceImportService.sourceResultOf(platform)).toBeNull();
    // The wire type of the status is the platform result; the source result adds its fields on the wire.
    expect(sourceImportService.sourceResultOf({ ...platform, run_id: ID, requests_created: 2 } as never)).toMatchObject({ run_id: ID });
  });
});

describe("sourceImportQueries (FD10, C-AC90)", () => {
  type PollState = Parameters<typeof importStatusPollInterval>[0];
  const poll = (state: PollState) => {
    const refetchInterval = sourceImportQueries.status(ID).refetchInterval;
    if (typeof refetchInterval !== "function") throw new Error("refetchInterval must be a function");
    return refetchInterval({ state } as never);
  };

  it("keys nest under the calendar root and the config is a full read of 30 s", () => {
    expect(sourceImportQueries.config().queryKey[0]).toBe(CALENDAR_KEY[0]);
    expect(sourceImportQueries.status(ID).queryKey[0]).toBe(CALENDAR_KEY[0]);
    expect(sourceImportQueries.config().staleTime).toBe(30_000);
  });

  it("the status does not run without an import_id", () => {
    expect(sourceImportQueries.status(null).queryFn).toBe(skipToken);
    expect(sourceImportQueries.status(ID).queryFn).not.toBe(skipToken);
  });

  it("polls while the run is not final and stops at completed, failed, 401, 403, and 429", () => {
    expect(poll({ data: { state: "active" }, error: null })).toBe(1000);
    expect(poll({ data: { state: "completed" }, error: null })).toBe(false);
    expect(poll({ data: { state: "failed" }, error: null })).toBe(false);
    for (const status of [401, 403, 429]) expect(poll({ data: undefined, error: new ApiClientError(status, "x") })).toBe(false);
  });
});

import { describe, expect, test } from "bun:test";
import {
  QueryEmployeeImportBatchSchema,
  QueryEmployeeImportRowSchema,
  QueryEmployeeImportWizardSchema,
  toEmployeeImportBatchQuery,
  toEmployeeImportRowQuery,
} from "./employee-import-query.schema.ts";

const GUID = "11111111-1111-4111-8111-111111111111";

describe("QueryEmployeeImportWizardSchema (the batch param of the wizard)", () => {
  test("an empty URL passes and a guid passes", () => {
    expect(QueryEmployeeImportWizardSchema.parse({})).toEqual({});
    expect(QueryEmployeeImportWizardSchema.parse({ batch: GUID })).toEqual({ batch: GUID });
  });

  test("a batch that is not a guid fails", () => {
    expect(QueryEmployeeImportWizardSchema.safeParse({ batch: "x" }).success).toBe(false);
  });
});

describe("QueryEmployeeImportBatchSchema (URL filter of /employee/import/batches, FD04)", () => {
  test("an empty URL gives the page size 25", () => {
    expect(QueryEmployeeImportBatchSchema.parse({}).take).toBe(25);
  });

  test("URL strings become numbers and the filters pass", () => {
    const parsed = QueryEmployeeImportBatchSchema.parse({
      status: "SUBMITTED",
      uploader: "me",
      page: "2",
      take: "50",
      sortBy: "total_rows",
      sortOrder: "asc",
    });
    expect(parsed).toMatchObject({ status: "SUBMITTED", uploader: "me", page: 2, take: 50, sortBy: "total_rows", sortOrder: "asc" });
    expect(toEmployeeImportBatchQuery(parsed)).toMatchObject({ status: "SUBMITTED", uploader: "me", page: 2, take: 50 });
  });

  test("take above 100, an unknown status, a named uploader, or an unknown sort column fails", () => {
    expect(QueryEmployeeImportBatchSchema.safeParse({ take: "101" }).success).toBe(false);
    expect(QueryEmployeeImportBatchSchema.safeParse({ take: "0" }).success).toBe(false);
    expect(QueryEmployeeImportBatchSchema.safeParse({ status: "DONE" }).success).toBe(false);
    expect(QueryEmployeeImportBatchSchema.safeParse({ uploader: GUID }).success).toBe(false);
    expect(QueryEmployeeImportBatchSchema.safeParse({ sortBy: "uploader_name" }).success).toBe(false);
  });

  test("a page window above 10,000 rows fails", () => {
    expect(QueryEmployeeImportBatchSchema.safeParse({ page: "400", take: "25" }).success).toBe(true);
    expect(QueryEmployeeImportBatchSchema.safeParse({ page: "401", take: "25" }).success).toBe(false);
  });
});

describe("QueryEmployeeImportRowSchema (status tabs of the batch page)", () => {
  test("the five tabs pass and an unknown tab fails", () => {
    for (const state of ["all", "error", "warning", "duplicate", "ready"]) {
      expect(QueryEmployeeImportRowSchema.safeParse({ state }).success).toBe(true);
    }
    expect(QueryEmployeeImportRowSchema.safeParse({ state: "READY" }).success).toBe(false);
  });

  test("the default page size is 25 and the query converts", () => {
    const parsed = QueryEmployeeImportRowSchema.parse({ state: "error", page: "3" });
    expect(parsed.take).toBe(25);
    expect(toEmployeeImportRowQuery(parsed)).toMatchObject({ state: "error", page: 3, take: 25 });
  });
});

import { expect, test } from "bun:test";
import { z } from "zod";
import { createReportRequestSchema, ReportCellSchema, ReportColumnSchema, ResponseTableReportSchema, REPORT_MAX_ROWS, REPORT_MAX_BODY_BYTES } from "./report.schema.ts";

const request = createReportRequestSchema(z.string().min(1), z.object({ search: z.string().optional() }).strict(), z.enum(["code", "name"]));
test("report limits and typed generic request branches", () => {
  expect(REPORT_MAX_ROWS).toBe(50_000);
  expect(REPORT_MAX_BODY_BYTES).toBe(16 * 1024 * 1024);
  expect(request.parse({ scope: "ALL", query: {} })).toEqual({ scope: "ALL", query: {} });
  expect(request.safeParse({ scope: "SELECTED", selected_ids: ["a"], columns: ["name"] }).success).toBe(true);
  expect(request.safeParse({ scope: "SELECTED", selected_ids: Array.from({ length: 50_000 }, (_, i) => String(i)) }).success).toBe(true);
  for (const payload of [
    { scope: "ALL", selected_ids: ["a"] }, { scope: "ALL", extra: true },
    { scope: "SELECTED", selected_ids: [] }, { scope: "SELECTED", selected_ids: ["a", "a"] },
    { scope: "SELECTED", selected_ids: Array.from({ length: 50_001 }, (_, i) => String(i)) },
    { scope: "SELECTED", selected_ids: [1] }, { scope: "SELECTED", selected_ids: ["a"], extra: true }, { scope: "ALL", columns: [] },
    { scope: "ALL", columns: ["code", "code"] }, { scope: "ALL", columns: ["secret"] },
  ]) expect(request.safeParse(payload).success).toBe(false);
});

const table = { title: "Report", columns: [{ key: "code", label: "Code" }], rows: [{ code: "A" }], total: 1 };
test("flat report response enforces keys, totals, columns and strict finite cells", () => {
  expect(ResponseTableReportSchema.safeParse(table).success).toBe(true);
  expect(ResponseTableReportSchema.safeParse({ ...table, rows: [], total: 0 }).success).toBe(true);
  expect(ResponseTableReportSchema.safeParse({ ...table, rows: Array.from({ length: 50_000 }, () => ({ code: "A" })), total: 50_000 }).success).toBe(true);
  for (const value of ["text", 12.5, true, null]) expect(ReportCellSchema.safeParse(value).success).toBe(true);
  for (const value of [NaN, Infinity, -Infinity, {}, [], undefined]) expect(ReportCellSchema.safeParse(value).success).toBe(false);
  for (const payload of [
    { ...table, total: 2 }, { ...table, total: "1" }, { ...table, extra: true },
    { ...table, rows: [{ other: "A" }] }, { ...table, rows: [{ code: "A", other: "B" }] },
    { ...table, rows: [{ code: {} }] }, { ...table, rows: [{ code: Infinity }] },
    { ...table, columns: [table.columns[0], table.columns[0]] },
    { ...table, rows: Array.from({ length: 50_001 }, () => ({ code: "A" })), total: 50_001 },
  ]) expect(ResponseTableReportSchema.safeParse(payload).success).toBe(false);
  expect(ReportColumnSchema.safeParse({ key: "k".repeat(101), label: "Code" }).success).toBe(false);
  expect(ReportColumnSchema.safeParse({ key: "code", label: "L".repeat(151) }).success).toBe(false);
  expect(ReportColumnSchema.safeParse({ key: "code", label: "Code", extra: true }).success).toBe(false);
});

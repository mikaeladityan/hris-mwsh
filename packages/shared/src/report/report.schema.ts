import { z } from "zod";
import { REPORT_SCOPE } from "../enums.js";

export const REPORT_MAX_ROWS = 50_000;
export const REPORT_MAX_BODY_BYTES = 16 * 1024 * 1024;

/** Preserve each module's ID, JSON query and column types at the wire boundary. */
export function createReportRequestSchema<
  Id extends z.ZodType<string | number>,
  Query extends z.ZodType,
  Column extends z.ZodType<string>,
>(idSchema: Id, querySchema: Query, columnSchema: Column) {
  const columns = z.array(columnSchema).min(1)
    .refine((values) => new Set(values).size === values.length, "Columns must be unique")
    .optional();
  return z.discriminatedUnion("scope", [
    z.object({ scope: z.literal(REPORT_SCOPE[0]), query: querySchema.optional(), columns }).strict(),
    z.object({
      scope: z.literal(REPORT_SCOPE[1]),
      query: querySchema.optional(),
      selected_ids: z.array(idSchema).min(1).max(REPORT_MAX_ROWS)
        .refine((values) => new Set(values).size === values.length, "Selected IDs must be unique"),
      columns,
    }).strict(),
  ]);
}

export const ReportCellSchema = z.union([z.string(), z.number().finite(), z.boolean(), z.null()]);
export type ReportCellDTO = z.infer<typeof ReportCellSchema>;

export const ReportColumnSchema = z.object({
  key: z.string().min(1).max(100),
  label: z.string().min(1).max(150),
}).strict();
export type ReportColumnDTO = z.infer<typeof ReportColumnSchema>;

export const ResponseTableReportSchema = z.object({
  title: z.string().min(1),
  columns: z.array(ReportColumnSchema).min(1),
  rows: z.array(z.record(z.string(), ReportCellSchema)).max(REPORT_MAX_ROWS),
  total: z.number().int().nonnegative().max(REPORT_MAX_ROWS),
}).strict().superRefine((report, context) => {
  const keys = new Set(report.columns.map((column) => column.key));
  if (keys.size !== report.columns.length) {
    context.addIssue({ code: "custom", path: ["columns"], message: "Column keys must be unique" });
  }
  if (report.total !== report.rows.length) {
    context.addIssue({ code: "custom", path: ["total"], message: "Total must equal the row count" });
  }
  report.rows.forEach((row, index) => {
    const rowKeys = Object.keys(row);
    if (rowKeys.length !== keys.size || rowKeys.some((key) => !keys.has(key))) {
      context.addIssue({ code: "custom", path: ["rows", index], message: "Row keys must exactly match the columns" });
    }
  });
});
export type ResponseTableReportDTO = z.infer<typeof ResponseTableReportSchema>;

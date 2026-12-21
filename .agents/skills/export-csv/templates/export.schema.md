# Template — `@hris/shared` table report contract

Add to the module schema `packages/shared/src/<module>/<scope>/<scope>.schema.ts`. Test it in
`<scope>.schema.test.ts`. Source pattern: `packages/shared/src/suppliers/supplier.schema.ts`.
Replace `<X>`, the column keys, and the query fields.

```ts
import { createReportRequestSchema, ResponseTableReportSchema } from "../../report/report.schema.js";

// Same keys as the export columns, in the default display order.
export const <X>_REPORT_COLUMN_KEYS = ["slug", "code", "name", "updated_at"] as const;
const <x>ReportColumns = z.enum(<X>_REPORT_COLUMN_KEYS);

// Filter and sort only. No page, take, or visibleColumns. Strict.
const <x>ReportQuery = z.object({
  search: Query<X>Schema.shape.search,
  sortBy: Query<X>Schema.shape.sortBy,          // z.enum whitelist (D05)
  sortOrder: Query<X>Schema.shape.sortOrder,
  trash: z.boolean().and(Query<X>Schema.shape.trash).optional(),   // JSON boolean, not "true"
}).strict();

export const Request<X>ReportSchema = createReportRequestSchema(
  z.string().trim().min(1),                     // the SELECTED id: slug
  <x>ReportQuery,
  <x>ReportColumns,
);
export type Request<X>ReportDTO = z.input<typeof Request<X>ReportSchema>;

export const Response<X>ReportSchema = ResponseTableReportSchema.superRefine((report, context) => {
  report.columns.forEach((column, index) => {
    if (!<x>ReportColumns.safeParse(column.key).success) {
      context.addIssue({ code: "custom", path: ["columns", index, "key"], message: "Unknown report column" });
    }
  });
});
export type Response<X>ReportDTO = z.infer<typeof Response<X>ReportSchema>;
```

Backend re-export: `<scope>.schema.ts` in the API module already does
`export * from "@hris/shared/<module>/<scope>/<scope>.schema"`.

Header labels for CSV come from the import headers when the dataset is importable
(`<X>_IMPORT_HEADERS`), so the file re-imports without renamed columns.

A dedicated CSV key, when needed, goes in `packages/shared/src/rbac/permissions.ts`:
`<scope>Export: { key: "<module>:<scope>:export", description: "Export CSV <scope>" }`.

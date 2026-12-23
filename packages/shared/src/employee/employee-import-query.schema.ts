import { z } from "zod";
import { EmployeeImportStatuses, EmployeeImportRowFilters } from "../enums.js";
import { withListWindow, zQueryNumber } from "../lib/boundary.js";
import type { ContractQuery } from "../lib/contract.js";
import { EmployeeGuidSchema } from "./common.schema.js";

// URL state of the import screens (docs/modules/employee/ui.md → List state in the URL; FD04).
const IMPORT_TAKE_MAX = 100;
const IMPORT_TAKE_DEFAULT = 25;

const pageSchema = zQueryNumber.pipe(z.number().int().min(1)).default(1).optional();
const takeSchema = zQueryNumber
  .pipe(
    z
      .number()
      .int("Jumlah per halaman harus bilangan bulat")
      .min(1, "Jumlah per halaman minimal 1")
      .max(IMPORT_TAKE_MAX, "Jumlah per halaman maksimal 100"),
  )
  .default(IMPORT_TAKE_DEFAULT)
  .optional();

export const EmployeeImportBatchSortColumns = ["created_at", "status", "total_rows"] as const;

// Wizard: the id of the staged batch, so a reload resumes (set after the upload).
export const QueryEmployeeImportWizardSchema = z.object({
  batch: EmployeeGuidSchema.optional(),
});
export type QueryEmployeeImportWizardDTO = z.infer<typeof QueryEmployeeImportWizardSchema>;

// Batch list: paged, filters state and uploader (Q8, D-D).
export const QueryEmployeeImportBatchSchema = withListWindow(
  z.object({
    status: z.enum(EmployeeImportStatuses, { message: "Status tidak valid" }).optional(),
    uploader: z.enum(["me"], { message: "Filter pengunggah tidak valid" }).optional(),
    page: pageSchema,
    take: takeSchema,
    sortBy: z.enum(EmployeeImportBatchSortColumns, { message: "Kolom urutan tidak valid" }).optional(),
    sortOrder: z.enum(["asc", "desc"], { message: "Arah urutan tidak valid" }).optional(),
  }),
);
export type QueryEmployeeImportBatchDTO = z.infer<typeof QueryEmployeeImportBatchSchema>;

/** Filter state → the generated query. */
export const toEmployeeImportBatchQuery = (filters: QueryEmployeeImportBatchDTO) =>
  ({
    status: filters.status,
    uploader: filters.uploader,
    page: filters.page,
    take: filters.take,
    sortBy: filters.sortBy,
    sortOrder: filters.sortOrder,
  }) satisfies ContractQuery<"/api/app/employee/import/batches", "get">;

// Rows of one batch (wizard step 2 and the batch page): one status tab at a time.
export const QueryEmployeeImportRowSchema = withListWindow(
  z.object({
    state: z.enum(EmployeeImportRowFilters, { message: "Tab tidak valid" }).optional(),
    page: pageSchema,
    take: takeSchema,
  }),
);
export type QueryEmployeeImportRowDTO = z.infer<typeof QueryEmployeeImportRowSchema>;

export const toEmployeeImportRowQuery = (filters: QueryEmployeeImportRowDTO) =>
  ({
    state: filters.state,
    page: filters.page,
    take: filters.take,
  }) satisfies ContractQuery<"/api/app/employee/import/batches/{id}/rows", "get">;

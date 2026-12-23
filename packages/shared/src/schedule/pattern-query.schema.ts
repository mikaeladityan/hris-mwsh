import { z } from "zod";
import { withListWindow, zQueryBool, zQueryNumber } from "../lib/boundary.js";
import type { ContractQuery } from "../lib/contract.js";
import { ScheduleGuidSchema } from "./common.schema.js";

const PATTERN_TAKE_MAX = 100;
const PATTERN_TAKE_DEFAULT = 25;
export const SchedulePatternSortColumns = ["name", "created_at"] as const;

// URL filter state of the pattern list (form-class: the user edits it, the route parses it).
// The contract caps `take` at 100 for this list (ADR 0026 allows 500 for slim lists only).
export const QuerySchedulePatternSchema = withListWindow(
  z.object({
    search: z.string({ message: "Pencarian harus berupa teks" }).max(100, "Pencarian maksimal 100 karakter").optional(),
    pattern_type: z.enum(["FIXED", "FLEXIBLE", "SHIFT"], { message: "Tipe pola tidak valid" }).optional(),
    company_id: ScheduleGuidSchema.optional(),
    active: zQueryBool.optional(),
    page: zQueryNumber.pipe(z.number().int().min(1)).default(1).optional(),
    take: zQueryNumber
      .pipe(
        z
          .number()
          .int("Jumlah per halaman harus bilangan bulat")
          .min(1, "Jumlah per halaman minimal 1")
          .max(PATTERN_TAKE_MAX, "Jumlah per halaman maksimal 100"),
      )
      .default(PATTERN_TAKE_DEFAULT)
      .optional(),
    sortBy: z.enum(SchedulePatternSortColumns, { message: "Kolom urutan tidak valid" }).optional(),
    sortOrder: z.enum(["asc", "desc"], { message: "Arah urutan tidak valid" }).optional(),
  }),
);
export type QuerySchedulePatternDTO = z.infer<typeof QuerySchedulePatternSchema>;

/** Filter state → the generated query. */
export const toSchedulePatternQuery = (filters: QuerySchedulePatternDTO) =>
  ({
    search: filters.search,
    pattern_type: filters.pattern_type,
    company_id: filters.company_id,
    active: filters.active,
    page: filters.page,
    take: filters.take,
    sortBy: filters.sortBy,
    sortOrder: filters.sortOrder,
  }) satisfies ContractQuery<"/api/app/schedule/patterns", "get">;

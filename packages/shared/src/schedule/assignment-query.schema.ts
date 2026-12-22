import { z } from "zod";
import { withListWindow, zQueryNumber } from "../lib/boundary.js";
import type { ContractQuery } from "../lib/contract.js";
import { ScheduleGuidSchema } from "./common.schema.js";

const ASSIGNMENT_TAKE_MAX = 100;
const ASSIGNMENT_TAKE_DEFAULT = 25;

// URL filter state of the assignment list (form-class: the user edits it, the route parses it).
// The contract caps `take` at 100 for this list (ADR 0026 allows 500 for slim lists only).
export const QueryScheduleAssignmentSchema = withListWindow(
  z.object({
    search: z.string({ message: "Pencarian harus berupa teks" }).max(100, "Pencarian maksimal 100 karakter").optional(),
    pattern_id: ScheduleGuidSchema.optional(),
    target_level: z.enum(["COMPANY", "LOCATION", "DIVISION", "POSITION", "EMPLOYEE_TYPE", "EMPLOYEE"], { message: "Level target tidak valid" }).optional(),
    status: z.enum(["UPCOMING", "ACTIVE", "ENDED", "CANCELLED"], { message: "Status tidak valid" }).optional(),
    page: zQueryNumber.pipe(z.number().int().min(1)).default(1).optional(),
    take: zQueryNumber
      .pipe(
        z
          .number()
          .int("Jumlah per halaman harus bilangan bulat")
          .min(1, "Jumlah per halaman minimal 1")
          .max(ASSIGNMENT_TAKE_MAX, "Jumlah per halaman maksimal 100"),
      )
      .default(ASSIGNMENT_TAKE_DEFAULT)
      .optional(),
  }),
);
export type QueryScheduleAssignmentDTO = z.infer<typeof QueryScheduleAssignmentSchema>;

/** Filter state → the generated query. */
export const toScheduleAssignmentQuery = (filters: QueryScheduleAssignmentDTO) =>
  ({
    search: filters.search,
    pattern_id: filters.pattern_id,
    target_level: filters.target_level,
    status: filters.status,
    page: filters.page,
    take: filters.take,
  }) satisfies ContractQuery<"/api/app/schedule/assignments", "get">;

import { z } from "zod";
import { EmployeeStatuses } from "../enums.js";
import { withListWindow, zQueryNumber } from "../lib/boundary.js";
import type { ContractQuery, ContractSchema } from "../lib/contract.js";
import { EmployeeGuidSchema } from "./common.schema.js";

const EMPLOYEE_TAKE_MAX = 100;
const EMPLOYEE_TAKE_DEFAULT = 25;
/**
 * The filter "Status Akun" (AA-BR18). The `satisfies` check fails type check when a value listed here is not in the
 * contract enum (a rename or a removal). A member that the contract adds does not fail it: add the new value here by hand.
 */
export const EmployeeAccountStates = ["NOT_ACTIVATED", "LINK_LIVE", "LINK_EXPIRED", "ACTIVATED"] as const satisfies readonly ContractSchema<"EmployeeAccountState">[];
export const EmployeeSortColumns = ["employee_number", "full_name", "join_date", "status"] as const;

// URL filter state of the employee list (form-class: the user edits it, the route parses it).
// The contract caps `take` at 100 for this list (ADR 0026 allows 500 for slim lists only).
export const QueryEmployeeSchema = withListWindow(
  z.object({
    search: z.string({ message: "Pencarian harus berupa teks" }).max(100, "Pencarian maksimal 100 karakter").optional(),
    company_id: EmployeeGuidSchema.optional(),
    status: z.enum(EmployeeStatuses, { message: "Status tidak valid" }).optional(),
    division_id: EmployeeGuidSchema.optional(),
    location_id: EmployeeGuidSchema.optional(),
    account_state: z.enum(EmployeeAccountStates, { message: "Status akun tidak valid" }).optional(),
    page: zQueryNumber.pipe(z.number().int().min(1)).default(1).optional(),
    take: zQueryNumber
      .pipe(
        z
          .number()
          .int("Jumlah per halaman harus bilangan bulat")
          .min(1, "Jumlah per halaman minimal 1")
          .max(EMPLOYEE_TAKE_MAX, "Jumlah per halaman maksimal 100"),
      )
      .default(EMPLOYEE_TAKE_DEFAULT)
      .optional(),
    sortBy: z.enum(EmployeeSortColumns, { message: "Kolom urutan tidak valid" }).optional(),
    sortOrder: z.enum(["asc", "desc"], { message: "Arah urutan tidak valid" }).optional(),
  }),
);
export type QueryEmployeeDTO = z.infer<typeof QueryEmployeeSchema>;

/** Filter state → the generated query. */
export const toEmployeeQuery = (filters: QueryEmployeeDTO) =>
  ({
    search: filters.search,
    company_id: filters.company_id,
    status: filters.status,
    division_id: filters.division_id,
    location_id: filters.location_id,
    account_state: filters.account_state,
    page: filters.page,
    take: filters.take,
    sortBy: filters.sortBy,
    sortOrder: filters.sortOrder,
  }) satisfies ContractQuery<"/api/app/employee/employees", "get">;

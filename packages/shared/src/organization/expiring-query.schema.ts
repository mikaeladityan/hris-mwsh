import { z } from "zod";
import { EmployeeGuidSchema } from "../employee/common.schema.js";
import { LIST_WINDOW_MESSAGE, MAX_LIST_WINDOW, zQueryNumber } from "../lib/boundary.js";
import type { ContractQuery } from "../lib/contract.js";

/** The worklist has a fixed page size (`organization/ui.md`); the URL holds no `take`. */
export const EXPIRING_PAGE_SIZE = 25;

// URL filter state of `/contracts/expiring`. `within_days` stays unset until HR picks it: the API then uses
// the Settings window. The list window check of ADR 0013 uses the fixed page size, because the wire name is `page_size`.
export const QueryExpiringContractSchema = z.object({
  within_days: zQueryNumber
    .pipe(
      z
        .number()
        .int("Jumlah hari harus bilangan bulat")
        .min(1, "Jumlah hari minimal 1")
        .max(365, "Jumlah hari maksimal 365"),
    )
    .optional(),
  company_id: EmployeeGuidSchema.optional(),
  page: zQueryNumber
    .pipe(
      z
        .number()
        .int()
        .min(1)
        .max(MAX_LIST_WINDOW / EXPIRING_PAGE_SIZE, LIST_WINDOW_MESSAGE),
    )
    .default(1)
    .optional(),
});
export type QueryExpiringContractDTO = z.infer<typeof QueryExpiringContractSchema>;

/** Filter state → the generated query. */
export const toExpiringContractQuery = (filters: QueryExpiringContractDTO) =>
  ({
    within_days: filters.within_days,
    company_id: filters.company_id,
    page: filters.page,
    page_size: EXPIRING_PAGE_SIZE,
  }) satisfies ContractQuery<"/api/app/organization/contracts/expiring", "get">;

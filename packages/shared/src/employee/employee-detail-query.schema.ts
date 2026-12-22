import { z } from "zod";
import type { ContractQuery } from "../lib/contract.js";
import { EmployeeDateSchema } from "./common.schema.js";

/** The tabs of the employee object page, in display order (`employee/ui.md`). The URL holds the active one. */
export const EmployeeDetailTabs = ["ringkasan", "penempatan", "kontrak", "riwayat"] as const;

// URL state of `/employees/$id`: the active tab and the `Per tanggal` filter of the Penempatan tab (O-AC44).
// Both stay unset by default: the page opens on Ringkasan and the assignment table shows the full history.
export const QueryEmployeeDetailSchema = z.object({
  tab: z.enum(EmployeeDetailTabs, { message: "Tab tidak valid" }).optional(),
  as_of: EmployeeDateSchema.optional(),
});
export type QueryEmployeeDetailDTO = z.infer<typeof QueryEmployeeDetailSchema>;

/** URL state → the query of the assignment list (`as_of` is its only parameter; `tab` stays in the URL). */
export const toAssignmentsAsOfQuery = (state: QueryEmployeeDetailDTO) =>
  ({ as_of: state.as_of }) satisfies ContractQuery<"/api/app/organization/employees/{id}/assignments", "get">;

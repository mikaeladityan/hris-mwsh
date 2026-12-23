import { z } from "zod";
import { EmployeeGuidSchema } from "../employee/common.schema.js";
import { LIST_TAKE_DEFAULT, LIST_TAKE_MAX, withListWindow, zQueryNumber } from "../lib/boundary.js";
import type { ContractQuery } from "../lib/contract.js";

/** The statuses of the list filter: the status of the shown version. SUPERSEDED is never the shown one. */
export const AnnouncementListStatuses = ["DRAFT", "SCHEDULED", "PUBLISHED", "EXPIRED", "ARCHIVED"] as const;
export const AnnouncementSortColumns = ["updated_at", "title", "published_at"] as const;
export const AnnouncementRecipientStatuses = ["pending", "acknowledged"] as const;

const PageSchema = zQueryNumber.pipe(z.number().int().min(1, "Halaman minimal 1")).default(1).optional();
const TakeSchema = zQueryNumber
  .pipe(
    z
      .number()
      .int("Jumlah per halaman harus bilangan bulat")
      .min(1, "Jumlah per halaman minimal 1")
      .max(LIST_TAKE_MAX, "Jumlah per halaman maksimal 500"),
  )
  .default(LIST_TAKE_DEFAULT)
  .optional();

// URL filter state of the HR list `/announcement` (FD04, FS11). No personal data in the URL.
export const QueryAnnouncementSchema = withListWindow(
  z.object({
    status: z.enum(AnnouncementListStatuses, { message: "Status tidak valid" }).optional(),
    company_id: EmployeeGuidSchema.optional(),
    page: PageSchema,
    take: TakeSchema,
    sortBy: z.enum(AnnouncementSortColumns, { message: "Kolom urutan tidak valid" }).optional(),
    sortOrder: z.enum(["asc", "desc"], { message: "Arah urutan tidak valid" }).optional(),
  }),
);
export type QueryAnnouncementDTO = z.infer<typeof QueryAnnouncementSchema>;

/** Filter state → the generated query. */
export const toAnnouncementQuery = (filters: QueryAnnouncementDTO) =>
  ({
    status: filters.status,
    company_id: filters.company_id,
    page: filters.page,
    take: filters.take,
    sortBy: filters.sortBy,
    sortOrder: filters.sortOrder,
  }) satisfies ContractQuery<"/api/app/announcement/announcements", "get">;

// URL state of `/announcement/$id`: the shown version and the filter and page of the recipient table.
// The recipient table has its own page fields, so the route holds `ack_page` and `ack_take`.
export const QueryAnnouncementDetailSchema = z.object({
  version: zQueryNumber.pipe(z.number().int().min(1, "Versi minimal 1")).optional(),
  ack_status: z.enum(AnnouncementRecipientStatuses, { message: "Status konfirmasi tidak valid" }).optional(),
  ack_page: PageSchema,
  ack_take: TakeSchema,
});
export type QueryAnnouncementDetailDTO = z.infer<typeof QueryAnnouncementDetailSchema>;

/** URL state of the detail → the query of the recipient list (`version` stays in the URL and the path). */
export const toRecipientsQuery = (state: QueryAnnouncementDetailDTO) =>
  ({
    status: state.ack_status,
    page: state.ack_page,
    take: state.ack_take,
  }) satisfies ContractQuery<"/api/app/announcement/announcements/{id}/versions/{number}/recipients", "get">;

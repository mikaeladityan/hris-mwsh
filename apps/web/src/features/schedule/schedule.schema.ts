import { z } from "zod";
import { withListWindow, zQueryNumber } from "@hris/shared/lib/boundary";
import { ScheduleGuidSchema } from "@hris/shared/schedule/common.schema";
import type { QueryScheduleAssignmentListDTO } from "@/lib/contract-types";

// URL-filter state of the schedule lists that `@hris/shared/schedule` has no schema for yet (FD04). The FE track cannot
// write `packages/shared`, so the schema lives in the feature until ARC adds it there. Each screen task adds its own here.

const ASSIGNMENT_TAKE_MAX = 100;
const ASSIGNMENT_TAKE_DEFAULT = 25;

/** URL filter state of "Penetapan Pola". A bad value falls back to the default (`parseListSearch`). */
export const QueryScheduleAssignmentSchema = withListWindow(
    z.object({
        search: z.string({ message: "Pencarian harus berupa teks" }).max(100, "Pencarian maksimal 100 karakter").optional(),
        pattern_id: ScheduleGuidSchema.optional(),
        target_level: z.enum(["COMPANY", "LOCATION", "DIVISION", "POSITION", "EMPLOYEE_TYPE", "EMPLOYEE"], { message: "Level tidak valid" }).optional(),
        status: z.enum(["UPCOMING", "ACTIVE", "ENDED", "CANCELLED"], { message: "Status tidak valid" }).optional(),
        page: zQueryNumber.pipe(z.number().int().min(1)).default(1).optional(),
        take: zQueryNumber
            .pipe(z.number().int("Jumlah per halaman harus bilangan bulat").min(1).max(ASSIGNMENT_TAKE_MAX, "Jumlah per halaman maksimal 100"))
            .default(ASSIGNMENT_TAKE_DEFAULT)
            .optional(),
    }),
);
export type QueryScheduleAssignment = z.infer<typeof QueryScheduleAssignmentSchema>;

/** Filter state → the generated query. */
export const toScheduleAssignmentQuery = (filters: QueryScheduleAssignment): QueryScheduleAssignmentListDTO => ({
    search: filters.search,
    pattern_id: filters.pattern_id,
    target_level: filters.target_level,
    status: filters.status,
    page: filters.page,
    take: filters.take,
});

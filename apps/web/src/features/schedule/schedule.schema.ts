import { z } from "zod";
import { withListWindow, zQueryBool, zQueryNumber } from "@hris/shared/lib/boundary";
import { ScheduleGuidSchema } from "@hris/shared/schedule/common.schema";
import type { QuerySchedulePatternListDTO } from "@/lib/contract-types";

// URL-filter state of the schedule lists (FD04). The FE track cannot write `packages/shared` (FD04 asks for it there),
// so the schema lives in the feature, as `notification.search.ts` does. Move it to `@hris/shared/schedule` at the next
// shared change. Each screen task adds its own filter schema here.

const PATTERN_TAKE_MAX = 100;
const PATTERN_TAKE_DEFAULT = 25;

/** URL filter state of "Pola Kerja". A bad value falls back to the default (`parseListSearch`). */
export const QuerySchedulePatternSchema = withListWindow(
    z.object({
        search: z.string({ message: "Pencarian harus berupa teks" }).max(100, "Pencarian maksimal 100 karakter").optional(),
        pattern_type: z.enum(["FIXED", "FLEXIBLE", "SHIFT"], { message: "Jenis pola tidak valid" }).optional(),
        company_id: ScheduleGuidSchema.optional(),
        active: zQueryBool.optional(),
        page: zQueryNumber.pipe(z.number().int().min(1)).default(1).optional(),
        take: zQueryNumber
            .pipe(z.number().int("Jumlah per halaman harus bilangan bulat").min(1).max(PATTERN_TAKE_MAX, "Jumlah per halaman maksimal 100"))
            .default(PATTERN_TAKE_DEFAULT)
            .optional(),
        sortBy: z.enum(["name", "created_at"], { message: "Kolom urutan tidak valid" }).optional(),
        sortOrder: z.enum(["asc", "desc"], { message: "Arah urutan tidak valid" }).optional(),
    }),
);
export type QuerySchedulePattern = z.infer<typeof QuerySchedulePatternSchema>;

/** Filter state → the generated query. */
export const toSchedulePatternQuery = (filters: QuerySchedulePattern): QuerySchedulePatternListDTO => ({
    search: filters.search,
    pattern_type: filters.pattern_type,
    company_id: filters.company_id,
    active: filters.active,
    page: filters.page,
    take: filters.take,
    sortBy: filters.sortBy,
    sortOrder: filters.sortOrder,
});

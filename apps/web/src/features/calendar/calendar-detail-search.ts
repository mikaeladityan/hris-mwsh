import { z } from "zod";
import { zQueryBool, zQueryNumber } from "@hris/shared/lib/boundary";

/** The tabs of `/calendar/$id` (calendar/ui.md → Detail). */
export const CALENDAR_DETAIL_TABS = ["hari", "lokasi"] as const;
export type CalendarDetailTab = (typeof CALENDAR_DETAIL_TABS)[number];

/**
 * URL state of `/calendar/$id` (FD04): the active tab, the year of the day table, and the cancelled-days switch.
 * `year` stays optional: the screen reads the current year when the URL has none.
 */
export const QueryCalendarDetailSchema = z.object({
    tab: z.enum(CALENDAR_DETAIL_TABS).optional(),
    year: zQueryNumber.pipe(z.number().int().min(2000).max(2100)).optional(),
    include_cancelled: zQueryBool.optional(),
});
export type QueryCalendarDetailDTO = z.infer<typeof QueryCalendarDetailSchema>;

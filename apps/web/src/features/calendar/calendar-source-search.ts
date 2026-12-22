import { z } from "zod";
import { zQueryNumber } from "@hris/shared/lib/boundary";

/** The tabs of `/calendar/source` (calendar/ui.md → Source page). */
export const CALENDAR_SOURCE_TABS = ["status", "data"] as const;
export type CalendarSourceTab = (typeof CALENDAR_SOURCE_TABS)[number];

/**
 * URL state of `/calendar/source` (FD04): the active tab and the year of the tab "Data Sumber". `year` stays optional: the
 * screen reads the current year when the URL has none (the contract limit is 2000 to 2100, api.md endpoint 17).
 */
export const QueryCalendarSourceSchema = z.object({
    tab: z.enum(CALENDAR_SOURCE_TABS).optional(),
    year: zQueryNumber.pipe(z.number().int().min(2000).max(2100)).optional(),
});
export type QueryCalendarSourceDTO = z.infer<typeof QueryCalendarSourceSchema>;

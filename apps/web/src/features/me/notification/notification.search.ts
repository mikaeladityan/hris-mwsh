import { z } from "zod";
import { zQueryNumber } from "@hris/shared/lib/boundary";

/** URL state of `/me/notifications`: the page number only (FD04). A bad value falls back to page 1. No personal data in the URL (FS11). */
export const QueryNotificationPageSchema = z.object({
    page: zQueryNumber.pipe(z.number().int().min(1)).default(1),
});

export type QueryNotificationPage = z.output<typeof QueryNotificationPageSchema>;

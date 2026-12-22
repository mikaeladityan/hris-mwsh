import { z } from "zod";
import {
  QueryAnnouncementDetailSchema,
  QueryAnnouncementSchema,
} from "@hris/shared/announcement/announcement-query.schema";

// URL state of the HR screens. The schemas live in `@hris/shared` (they `satisfy` the contract query); the routes
// call `parseListSearch` with them. No personal data goes into a URL (FS11): only ids, a status, a version, and a page.

/** `/announcement`: filters, sort, and the page of the list. */
export const announcementListSearch = QueryAnnouncementSchema;

/** `/announcement/$id`: the shown version, the recipient filter, and the recipient page. */
export const announcementDetailSearch = QueryAnnouncementDetailSchema;

/** `/announcement/$id/edit`: the version to edit. A correction is a DRAFT with a number above 1. */
export const announcementEditSearch = z.object({ version: QueryAnnouncementDetailSchema.shape.version });

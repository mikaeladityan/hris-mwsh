import { formatCalendarDate, ParseDate } from "@/lib/utils";

/** A due date is a calendar day (`YYYY-MM-DD`): the helper shows it without a time zone shift. */
export const dueDateLabel = (dueDate: string): string => formatCalendarDate(new Date(dueDate));

export const publishedLabel = (publishedAt: string): string => ParseDate(publishedAt);

/** The path of one own announcement. The id comes from the API; the segment is still encoded. */
export const ownAnnouncementPath = (id: string): string => `/me/announcements/${encodeURIComponent(id)}`;

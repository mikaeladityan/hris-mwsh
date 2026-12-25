import { z } from "zod";

// An OpenAPI `date-time` needs the seconds: `2027-01-05T10:00Z` is not valid, `2027-01-05T10:00:00Z` is. Zod accepts
// the first form, so the schema adds the check. A zone or an offset stays required.

const HAS_SECONDS = /T\d{2}:\d{2}:\d{2}/;

/** An RFC 3339 instant with seconds and with a zone or an offset. */
export const zInstant = (message: string) =>
  z.iso.datetime({ offset: true, message }).refine((value) => HAS_SECONDS.test(value), message);

/** The same instant in UTC, as `YYYY-MM-DDTHH:MM:SSZ` (the form of a payload that must be UTC). */
export const toUtcInstant = (value: string): string => new Date(value).toISOString().replace(".000Z", "Z");

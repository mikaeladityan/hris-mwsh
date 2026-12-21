import { z } from "zod";

/**
 * Explicit boundary transforms — replacements for the banned `z.coerce.*`.
 *
 * These are NOT silent coercion: every transform rejects invalid input with a
 * clear error instead of letting `z.coerce` swallow it. They are the single
 * source of truth for "string boundary → strict type" conversions in
 * `@hris/shared` schemas.
 *
 * - `zDate`: wire responses/queries carry dates as ISO strings OR native `Date`
 *   (backend mappers/tests); output is always a `Date`.
 * - `zQueryNumber`: URL query/param and CSV cell values arrive as strings, but
 *   application state and validated DTOs already hold numbers — accept both,
 *   output number, reject non-numeric. JSON request bodies use strict z.number().
 * - `zQueryBool`: URL booleans arrive as `"true"`/`"false"` strings.
 */

const DATE_ONLY = /^(\d{4})-(\d{2})-(\d{2})$/;
const ISO_TIMESTAMP = /^(\d{4})-(\d{2})-(\d{2})T(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d{1,3})?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)$/;

const isValidCalendarDate = (year: number, month: number, day: number): boolean => {
  const parsed = new Date(Date.UTC(year, month - 1, day));
  return (
    parsed.getUTCFullYear() === year &&
    parsed.getUTCMonth() === month - 1 &&
    parsed.getUTCDate() === day
  );
};

const wireDate = z.string().trim().superRefine((value, ctx) => {
  const dateOnly = DATE_ONLY.exec(value);
  if (dateOnly) {
    const year = Number(dateOnly[1]);
    const month = Number(dateOnly[2]);
    const day = Number(dateOnly[3]);
    if (isValidCalendarDate(year, month, day)) return;
  } else {
    const timestamp = ISO_TIMESTAMP.exec(value);
    if (
      timestamp &&
      isValidCalendarDate(Number(timestamp[1]), Number(timestamp[2]), Number(timestamp[3])) &&
      Number.isFinite(new Date(value).getTime())
    ) return;
  }
  ctx.addIssue({ code: "custom", message: "Tanggal tidak valid" });
}).transform((value) => new Date(value));

export const zDate = z
  .union([z.date(), wireDate])
  .refine((d) => Number.isFinite(d.getTime()), { message: "Tanggal tidak valid" });

export const zQueryNumber = z
  .union([
    z.number(),
    z.string()
      .trim()
      .regex(/^[+-]?(?:\d+(?:\.\d+)?|\.\d+)$/, "Harus berupa angka")
      .transform(Number),
  ])
  .pipe(z.number().finite("Harus berupa angka"));

export const zQueryBool = z.preprocess(
  (v) => (v === "true" ? true : v === "false" ? false : v),
  z.boolean(),
);

/**
 * Page size of a paged list (ADR 0026): an integer from 1 to `LIST_TAKE_MAX`, default
 * `LIST_TAKE_DEFAULT`. Every paged list query uses this field with `withListWindow`.
 * A value above the maximum stays a validation error.
 */
export const LIST_TAKE_MAX = 500;
export const LIST_TAKE_DEFAULT = 25;
export const zListTake = zQueryNumber
  .pipe(
    z.number()
      .int("Jumlah per halaman harus bilangan bulat")
      .min(1, "Jumlah per halaman minimal 1")
      .max(LIST_TAKE_MAX, "Jumlah per halaman maksimal 500"),
  )
  .default(LIST_TAKE_DEFAULT);

/**
 * List window (ADR 0013): the end row `page × take` of one list page. It is the offset
 * `(page - 1) × take` plus the `take` rows the page reads, so Postgres computes at most
 * `MAX_LIST_WINDOW` rows for one request. Every exported `Query*` schema with `page` uses
 * `withListWindow`; `list-window.gate.test.ts` checks it.
 */
export const MAX_LIST_WINDOW = 10_000;
export const LIST_WINDOW_MESSAGE = "Halaman melebihi batas data";

type ListWindowQuery = { page?: number; take?: number };
type ListWindowCheck = ReturnType<typeof z.superRefine<ListWindowQuery>>;

const listWindowChecks = new Map<number, ListWindowCheck>();

function listWindowCheck(defaultTake: number): ListWindowCheck {
  const existing = listWindowChecks.get(defaultTake);
  if (existing) return existing;

  const check = z.superRefine<ListWindowQuery>((query, ctx) => {
    if ((query.page ?? 1) * (query.take ?? defaultTake) > MAX_LIST_WINDOW) {
      ctx.addIssue({ code: "custom", path: ["page"], message: LIST_WINDOW_MESSAGE });
    }
  });
  listWindowChecks.set(defaultTake, check);
  return check;
}

/**
 * Adds the list window check to a list query object. A schema whose `take` is optional
 * without a default passes the take that its service applies (`{ defaultTake: 25 }`).
 * The result keeps the object type, `.shape`, and `.extend()`; `.pick`, `.omit`, and
 * `.partial` throw on it, so a caller derives from the unrefined `Query<Name>FieldsSchema`.
 */
export function withListWindow<T extends z.ZodObject<{ page: z.ZodType<number | undefined> }>>(
  schema: T,
  options: { defaultTake?: number } = {},
): T {
  return schema.check(listWindowCheck(options.defaultTake ?? 1)) as T;
}

/** True when the schema carries a list window check (gate test). */
export function hasListWindow(schema: z.ZodType): boolean {
  const checks = schema._zod.def.checks ?? [];
  return checks.some((check) => [...listWindowChecks.values()].some((known) => known === check));
}

/** The last page that stays inside the window for this page size. */
export function maxListPage(take: number): number {
  return Math.max(1, Math.floor(MAX_LIST_WINDOW / take));
}

/** The page count a list shows: all pages, capped at the window. */
export function listPageCount(total: number, take: number): number {
  return Math.min(Math.max(1, Math.ceil(total / take)), maxListPage(take));
}

/** True when the list has pages above the window (the UI shows the info text). */
export function isListWindowCapped(total: number, take: number): boolean {
  return Math.ceil(total / take) > maxListPage(take);
}

/** The next page of an infinite list, or `undefined` at the end of the data or the window. */
export function nextListPage(last: { page: number; take: number; total: number }): number | undefined {
  const hasMore = last.page * last.take < last.total;
  const nextFits = (last.page + 1) * last.take <= MAX_LIST_WINDOW;
  return hasMore && nextFits ? last.page + 1 : undefined;
}

import { expect, test } from "bun:test";
import {
  QueryCalendarEntrySchema,
  QueryCalendarSchema,
  RequestCalendarCreateSchema,
  RequestCalendarUpdateSchema,
  toCalendarEntryQuery,
  toCalendarQuery,
  toRequestCalendarCreate,
  toRequestCalendarUpdate,
} from "./calendar.schema.js";

const id = "aaaaaaaa-0000-0000-0000-000000000002";

test("calendar create: the name is trimmed and the flags are required", () => {
  const body = { company_id: id, name: "  Kalender Mall  ", is_default: false, follows_source: true };
  expect(toRequestCalendarCreate(RequestCalendarCreateSchema.parse(body))).toEqual({ ...body, name: "Kalender Mall" });
  expect(RequestCalendarCreateSchema.safeParse({ ...body, name: "   " }).success).toBe(false);
  expect(RequestCalendarCreateSchema.safeParse({ ...body, name: "a".repeat(101) }).success).toBe(false);
  expect(RequestCalendarCreateSchema.safeParse({ ...body, company_id: "x" }).success).toBe(false);
  expect(RequestCalendarCreateSchema.safeParse({ ...body, is_default: undefined }).success).toBe(false);
});

test("calendar update: at least one field, and company_id is not a field", () => {
  expect(RequestCalendarUpdateSchema.safeParse({}).success).toBe(false);
  expect(RequestCalendarUpdateSchema.safeParse({ company_id: id, name: "A" }).success).toBe(false);
  expect(toRequestCalendarUpdate(RequestCalendarUpdateSchema.parse({ active: false }))).toEqual({ active: false });
});

test("calendar list query: page and take default, take over 500 fails, the window holds", () => {
  expect(QueryCalendarSchema.parse({ search: " mall ", active: "true", take: "50" })).toEqual({
    search: "mall",
    active: true,
    page: 1,
    take: 50,
  });
  expect(QueryCalendarSchema.safeParse({ take: "501" }).success).toBe(false);
  expect(QueryCalendarSchema.safeParse({ page: "300", take: "50" }).success).toBe(false);
  expect(toCalendarQuery(QueryCalendarSchema.parse({ search: "" })).search).toBeUndefined();
});

test("entry range: from and to are required, to is not before from, at most 366 days", () => {
  expect(QueryCalendarEntrySchema.parse({ from: "2027-01-01", to: "2027-12-31" })).toEqual({
    from: "2027-01-01",
    to: "2027-12-31",
    include_cancelled: false,
  });
  expect(QueryCalendarEntrySchema.safeParse({ from: "2027-01-01" }).success).toBe(false);
  expect(QueryCalendarEntrySchema.safeParse({ from: "2027-02-01", to: "2027-01-01" }).success).toBe(false);
  expect(QueryCalendarEntrySchema.safeParse({ from: "2028-01-01", to: "2028-12-31" }).success).toBe(true); // 366 days
  expect(QueryCalendarEntrySchema.safeParse({ from: "2027-01-01", to: "2028-01-02" }).success).toBe(false); // 367 days
  expect(toCalendarEntryQuery(QueryCalendarEntrySchema.parse({ from: "2027-01-01", to: "2027-01-31", include_cancelled: "true" })).include_cancelled).toBe(true);
});

import { expect, test } from "bun:test";
import {
  QueryCalendarChangeSchema,
  RequestCalendarChangeCreateSchema,
  RequestCalendarChangeItemSchema,
  toCalendarChangeQuery,
  toRequestCalendarChangeCreate,
  toRequestCalendarChangeItem,
} from "./change.schema.js";

const id = "aaaaaaaa-0000-0000-0000-000000000002";
const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";

const add = { action: "ADD", entry_date: "2027-03-11", effect: "OFF", day_type_id: id, name: "Nyepi" } as const;

test("item ADD: the required fields pass and an empty time is left out", () => {
  expect(toRequestCalendarChangeItem(RequestCalendarChangeItemSchema.parse({ ...add, work_from: "", work_until: "" }))).toEqual(add);
  expect(RequestCalendarChangeItemSchema.safeParse({ ...add, entry_id: id }).success).toBe(false); // entry_id forbidden
  expect(RequestCalendarChangeItemSchema.safeParse({ action: "ADD", effect: "OFF", day_type_id: id, name: "x" }).success).toBe(false); // no date
  expect(RequestCalendarChangeItemSchema.safeParse({ ...add, name: undefined }).success).toBe(false);
});

test("item ADD: HALF needs a time, OFF and WORK take none, from is before until (BR28)", () => {
  expect(RequestCalendarChangeItemSchema.safeParse({ ...add, effect: "HALF" }).success).toBe(false);
  expect(RequestCalendarChangeItemSchema.safeParse({ ...add, effect: "HALF", work_until: "12:00" }).success).toBe(true);
  expect(RequestCalendarChangeItemSchema.safeParse({ ...add, effect: "HALF", work_from: "13:00", work_until: "12:00" }).success).toBe(false);
  expect(RequestCalendarChangeItemSchema.safeParse({ ...add, effect: "WORK", work_from: "09:00" }).success).toBe(false);
  expect(RequestCalendarChangeItemSchema.safeParse({ ...add, effect: "HALF", work_from: "9:00" }).success).toBe(false);
});

test("item MOVE: entry_id and the new date only", () => {
  expect(RequestCalendarChangeItemSchema.safeParse({ action: "MOVE", entry_id: id, entry_date: "2027-03-12" }).success).toBe(true);
  expect(RequestCalendarChangeItemSchema.safeParse({ action: "MOVE", entry_id: id }).success).toBe(false);
  expect(RequestCalendarChangeItemSchema.safeParse({ action: "MOVE", entry_id: id, entry_date: "2027-03-12", name: "x" }).success).toBe(false);
  expect(RequestCalendarChangeItemSchema.safeParse({ action: "MOVE", entry_id: id, entry_date: "2027-03-12", employee_type_ids: [] }).success).toBe(false);
});

test("item REMOVE: entry_id only", () => {
  expect(RequestCalendarChangeItemSchema.safeParse({ action: "REMOVE", entry_id: id }).success).toBe(true);
  expect(RequestCalendarChangeItemSchema.safeParse({ action: "REMOVE" }).success).toBe(false);
  expect(RequestCalendarChangeItemSchema.safeParse({ action: "REMOVE", entry_id: id, effect: "OFF" }).success).toBe(false);
  expect(RequestCalendarChangeItemSchema.safeParse({ action: "REMOVE", entry_id: id, entry_date: "2027-03-12" }).success).toBe(false);
});

test("item CHANGE: entry_id and at least one change; a given empty set replaces the set", () => {
  expect(RequestCalendarChangeItemSchema.safeParse({ action: "CHANGE", entry_id: id }).success).toBe(false);
  expect(RequestCalendarChangeItemSchema.safeParse({ action: "CHANGE", entry_id: id, name: "Baru" }).success).toBe(true);
  expect(RequestCalendarChangeItemSchema.safeParse({ action: "CHANGE", entry_id: id, employee_type_ids: [] }).success).toBe(true);
  expect(RequestCalendarChangeItemSchema.safeParse({ action: "CHANGE", entry_id: id, entry_date: "2027-03-12", name: "x" }).success).toBe(false);
  expect(RequestCalendarChangeItemSchema.safeParse({ action: "CHANGE", entry_id: id, work_from: "08:00" }).success).toBe(false); // time without effect
  expect(RequestCalendarChangeItemSchema.safeParse({ action: "CHANGE", entry_id: id, effect: "HALF" }).success).toBe(false);
});

test("change create: 1 to 100 items, a reason of 1 to 500 characters, a key", () => {
  const body = { calendar_id: id, reason: "Libur resmi", idempotency_key: key, items: [add] };
  expect(toRequestCalendarChangeCreate(RequestCalendarChangeCreateSchema.parse(body))).toEqual(body);
  expect(RequestCalendarChangeCreateSchema.safeParse({ ...body, items: [] }).success).toBe(false);
  expect(RequestCalendarChangeCreateSchema.safeParse({ ...body, items: Array.from({ length: 101 }, () => add) }).success).toBe(false);
  expect(RequestCalendarChangeCreateSchema.safeParse({ ...body, items: Array.from({ length: 100 }, () => add) }).success).toBe(true);
  expect(RequestCalendarChangeCreateSchema.safeParse({ ...body, reason: "" }).success).toBe(false);
  expect(RequestCalendarChangeCreateSchema.safeParse({ ...body, idempotency_key: "x" }).success).toBe(false);
});

test("change list query: scope is one of three tabs, with the list window", () => {
  expect(QueryCalendarChangeSchema.parse({})).toEqual({ page: 1, take: 25 });
  expect(toCalendarChangeQuery(QueryCalendarChangeSchema.parse({ scope: "mine" })).scope).toBe("mine");
  expect(QueryCalendarChangeSchema.safeParse({ scope: "all" }).success).toBe(false);
  expect(QueryCalendarChangeSchema.safeParse({ take: "0" }).success).toBe(false);
});

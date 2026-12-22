import { expect, test } from "bun:test";
import { RequestLocationAssignmentCreateSchema, toRequestLocationAssignmentCreate } from "./location-assignment.schema.js";

const id = "aaaaaaaa-0000-0000-0000-000000000002";
const body = { calendar_id: id, location_id: id, start_date: "2027-01-01" };

test("location assignment: the three fields are required and the date is a real date", () => {
  expect(toRequestLocationAssignmentCreate(RequestLocationAssignmentCreateSchema.parse(body))).toEqual(body);
  expect(RequestLocationAssignmentCreateSchema.safeParse({ ...body, start_date: "2027-13-01" }).success).toBe(false);
  expect(RequestLocationAssignmentCreateSchema.safeParse({ ...body, location_id: "x" }).success).toBe(false);
  expect(RequestLocationAssignmentCreateSchema.safeParse({ calendar_id: id, location_id: id }).success).toBe(false);
});

test("location assignment: an end date or an unknown key fails", () => {
  expect(RequestLocationAssignmentCreateSchema.safeParse({ ...body, end_date: "2027-02-01" }).success).toBe(false);
});

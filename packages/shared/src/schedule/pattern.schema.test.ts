import { expect, test } from "bun:test";
import {
  RequestSchedulePatternCreateBaseSchema,
  RequestSchedulePatternCreateSchema,
  RequestSchedulePatternUpdateSchema,
  RequestScheduleVersionCancelSchema,
  RequestScheduleVersionUpdateSchema,
  SchedulePatternFormBaseSchema,
  SchedulePatternFormSchema,
  ScheduleShiftSchema,
  ScheduleVersionFormBaseSchema,
  ScheduleVersionFormSchema,
  toRequestSchedulePatternCreate,
  toRequestScheduleVersionUpdate,
} from "./pattern.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";
const company = "aaaaaaaa-0000-0000-0000-000000000002";

const off = (weekday: number) => ({
  weekday,
  is_day_off: true,
  start_time: "",
  end_time: "",
  earliest_start: "",
  latest_start: "",
  core_start: "",
  core_end: "",
  min_work_minutes: "" as const,
  break_minutes: 0,
  break_paid: false,
});
const fixed = (weekday: number, start: string, end: string) => ({ ...off(weekday), is_day_off: false, start_time: start, end_time: end, break_minutes: 45, break_paid: true });
const flexible = (weekday: number, earliest: string, latest: string) => ({
  ...off(weekday),
  is_day_off: false,
  earliest_start: earliest,
  latest_start: latest,
  core_start: "10:00",
  core_end: "15:00",
  min_work_minutes: 480 as const,
  break_minutes: 45,
  break_paid: true,
});
const week = (monday: ReturnType<typeof fixed>) => [monday, ...[2, 3, 4, 5, 6, 7].map(off)];

const base = { name: "Kantor", company_id: company, valid_from: "2027-03-15", idempotency_key: key };

test("AC1: a FIXED pattern with Monday 09:00 to 17:30 and a 45 minute paid break is sent as entered", () => {
  const parsed = RequestSchedulePatternCreateSchema.parse({ ...base, pattern_type: "FIXED", days: week(fixed(1, "09:00", "17:30")) });
  const body = toRequestSchedulePatternCreate(parsed);
  expect(body.days?.[0]).toMatchObject({ weekday: 1, is_day_off: false, start_time: "09:00", end_time: "17:30", break_minutes: 45, break_paid: true });
  expect(body.days?.[1]).toMatchObject({ weekday: 2, is_day_off: true, start_time: null, end_time: null, break_minutes: 0 });
  expect(body.shifts).toBeUndefined();
});

test("a FIXED day that ends before it starts fails at the end time", () => {
  const result = RequestSchedulePatternCreateSchema.safeParse({ ...base, pattern_type: "FIXED", days: week(fixed(1, "17:30", "09:00")) });
  expect(result.success).toBe(false);
  if (!result.success) expect(result.error.issues[0]?.path).toEqual(["days", 0, "end_time"]);
});

test("a pattern needs all seven days", () => {
  const result = RequestSchedulePatternCreateSchema.safeParse({ ...base, pattern_type: "FIXED", days: [fixed(1, "09:00", "17:30")] });
  expect(result.success).toBe(false);
});

test("AC2: a FLEXIBLE day whose latest start is before the earliest start fails at the latest start", () => {
  const ok = RequestSchedulePatternCreateSchema.safeParse({ ...base, pattern_type: "FLEXIBLE", days: week(flexible(1, "07:00", "09:00") as never) });
  expect(ok.success).toBe(true);
  const bad = RequestSchedulePatternCreateSchema.safeParse({ ...base, pattern_type: "FLEXIBLE", days: week(flexible(1, "09:00", "07:00") as never) });
  expect(bad.success).toBe(false);
  if (!bad.success) expect(bad.error.issues[0]?.path).toEqual(["days", 0, "latest_start"]);
});

test("AC3: shift III 13:00 to 22:00 and shift N 22:00 to 06:00 that ends the next day pass; a bad end fails", () => {
  const shifts = [
    { code: "III", name: "Shift III", start_time: "13:00", end_time: "22:00", ends_next_day: false, break_minutes: 60, break_paid: false },
    { code: "N", name: "Malam", start_time: "22:00", end_time: "06:00", ends_next_day: true, break_minutes: 60, break_paid: false },
  ];
  const body = toRequestSchedulePatternCreate(RequestSchedulePatternCreateSchema.parse({ ...base, pattern_type: "SHIFT", shifts }));
  expect(body.shifts).toHaveLength(2);
  expect(body.days).toBeUndefined();
  const bad = ScheduleShiftSchema.safeParse({ ...shifts[1], ends_next_day: false });
  expect(bad.success).toBe(false);
  if (!bad.success) expect(bad.error.issues[0]?.path).toEqual(["end_time"]);
  const sameDay = ScheduleShiftSchema.safeParse({ ...shifts[0], ends_next_day: true });
  expect(sameDay.success).toBe(false);
});

test("AC3: the pattern, version create, and version edit forms refuse a bad shift time at shifts.N.end_time", () => {
  const good = { code: "III", name: "Shift III", start_time: "13:00", end_time: "22:00", ends_next_day: false, break_minutes: 60, break_paid: false };
  const badNoFlag = { ...good, code: "N", start_time: "22:00", end_time: "06:00" };
  const badFlag = { ...good, code: "X", ends_next_day: true };
  const shifts = [good, badNoFlag];
  const checks = [
    RequestSchedulePatternCreateSchema.safeParse({ ...base, pattern_type: "SHIFT", shifts }),
    SchedulePatternFormSchema.safeParse({ name: "S", company_id: company, pattern_type: "SHIFT", valid_from: "2027-03-15", shifts }),
    ScheduleVersionFormSchema.safeParse({ pattern_type: "SHIFT", valid_from: "2027-03-15", shifts }),
    RequestScheduleVersionUpdateSchema.safeParse({ pattern_type: "SHIFT", row_version: 1, valid_from: "2027-03-15", shifts }),
  ];
  for (const result of checks) {
    expect(result.success).toBe(false);
    if (!result.success) expect(result.error.issues.map((issue) => issue.path)).toEqual([["shifts", 1, "end_time"]]);
  }
  const flagged = ScheduleVersionFormSchema.safeParse({ pattern_type: "SHIFT", valid_from: "2027-03-15", shifts: [badFlag] });
  expect(flagged.success).toBe(false);
  if (!flagged.success) expect(flagged.error.issues[0]?.path).toEqual(["shifts", 0, "end_time"]);
  const nextDay = { ...badNoFlag, ends_next_day: true };
  expect(ScheduleVersionFormSchema.safeParse({ pattern_type: "SHIFT", valid_from: "2027-03-15", shifts: [good, nextDay] }).success).toBe(true);
});

test("a SHIFT pattern needs at least one shift and takes no substitute hours", () => {
  expect(RequestSchedulePatternCreateSchema.safeParse({ ...base, pattern_type: "SHIFT", shifts: [] }).success).toBe(false);
  const shift = { code: "I", name: "Shift I", start_time: "10:00", end_time: "19:00", ends_next_day: false, break_minutes: 60, break_paid: false };
  expect(RequestSchedulePatternCreateSchema.safeParse({ ...base, pattern_type: "SHIFT", shifts: [shift], substitute_start: "09:00", substitute_end: "15:00" }).success).toBe(false);
});

test("BR9: the substitute hours are both set or both empty", () => {
  const days = week(fixed(1, "09:00", "17:30"));
  expect(RequestSchedulePatternCreateSchema.safeParse({ ...base, pattern_type: "FIXED", days, substitute_start: "09:00" }).success).toBe(false);
  const both = toRequestSchedulePatternCreate(RequestSchedulePatternCreateSchema.parse({ ...base, pattern_type: "FIXED", days, substitute_start: "09:00", substitute_end: "15:00" }));
  expect(both).toMatchObject({ substitute_start: "09:00", substitute_end: "15:00" });
});

test("the unrefined base stays exported and extendable (FF02)", () => {
  expect(Object.keys(RequestSchedulePatternCreateBaseSchema.extend({ extra: RequestSchedulePatternCreateBaseSchema.shape.name }).shape)).toContain("extra");
});

test("the pattern form schema has no idempotency key and keeps the version content checks", () => {
  const form = { name: "Kantor", company_id: company, pattern_type: "FIXED" as const, valid_from: "2027-03-15", days: week(fixed(1, "09:00", "17:30")) };
  expect(SchedulePatternFormSchema.safeParse(form).success).toBe(true);
  expect("idempotency_key" in SchedulePatternFormBaseSchema.shape).toBe(false);
  expect(SchedulePatternFormSchema.safeParse({ ...form, days: week(fixed(1, "17:30", "09:00")) }).success).toBe(false);
  expect(RequestSchedulePatternCreateSchema.safeParse(form).success).toBe(false);
});

test("the version form schema has no idempotency key and keeps the version content checks", () => {
  const form = { pattern_type: "SHIFT" as const, valid_from: "2027-03-15", shifts: [] };
  expect("idempotency_key" in ScheduleVersionFormBaseSchema.shape).toBe(false);
  expect(ScheduleVersionFormSchema.safeParse(form).success).toBe(false);
  const shift = { code: "I", name: "Shift I", start_time: "10:00", end_time: "19:00", ends_next_day: false, break_minutes: 60, break_paid: false };
  expect(ScheduleVersionFormSchema.safeParse({ ...form, shifts: [shift] }).success).toBe(true);
});

test("pattern update needs one field; version cancel needs a reason", () => {
  expect(RequestSchedulePatternUpdateSchema.safeParse({}).success).toBe(false);
  expect(RequestSchedulePatternUpdateSchema.safeParse({ active: false }).success).toBe(true);
  expect(RequestScheduleVersionCancelSchema.safeParse({ reason: "" }).success).toBe(false);
});

test("version update sends the row version and no pattern type", () => {
  const parsed = RequestScheduleVersionUpdateSchema.parse({ pattern_type: "FIXED", row_version: 2, valid_from: "2027-03-20", days: week(fixed(1, "09:00", "17:30")) });
  const body = toRequestScheduleVersionUpdate(parsed);
  expect(body.row_version).toBe(2);
  expect("pattern_type" in body).toBe(false);
});

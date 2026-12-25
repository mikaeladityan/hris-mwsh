import { expect, test } from "bun:test";
import {
  RequestScheduleCycleCreateSchema,
  RequestScheduleCycleReplaceSchema,
  RequestScheduleCycleUpdateSchema,
  ScheduleCycleCellSchema,
  toRequestScheduleCycleCreate,
} from "./cycle.schema.js";
import {
  RequestScheduleBulkFillSchema,
  RequestScheduleEntriesSaveSchema,
  RequestScheduleRosterCopyPreviousSchema,
  RequestScheduleRosterCreateSchema,
  ScheduleCellValueSchema,
  ScheduleEntryInputSchema,
  ScheduleRuleCodes,
  ScheduleWarnRuleCodes,
  toRequestScheduleBulkFill,
  toRequestScheduleEntriesSave,
  toRequestScheduleRosterCopyPrevious,
  toRequestScheduleRosterCreate,
  toScheduleCellValue,
} from "./roster.schema.js";
import { ScheduleWorkHoursFormSchema, toWorkHoursPatternRequest } from "./work-hours.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";
const employee = "aaaaaaaa-0000-0000-0000-000000000002";
const other = "aaaaaaaa-0000-0000-0000-000000000003";
const location = "aaaaaaaa-0000-0000-0000-000000000004";
const area = "aaaaaaaa-0000-0000-0000-000000000005";
const cycle = "aaaaaaaa-0000-0000-0000-000000000006";
const hash = "a".repeat(64);

test("the rule codes hold the four mode codes; three of them are WARN with a reason (BR51)", () => {
  expect(ScheduleRuleCodes).toHaveLength(13);
  // Amendment A4: the time off WARN of decision 6 can hold a reason.
  expect(ScheduleWarnRuleCodes).toContain("EMPLOYEE_ON_TIME_OFF");
  expect(ScheduleWarnRuleCodes).toContain("MODE_ON_DAY_OFF");
  expect(ScheduleWarnRuleCodes).toContain("MODE_ARRANGEMENT_MISMATCH");
  expect(ScheduleWarnRuleCodes).toContain("EMPTY_WORK_MODE");
  expect(ScheduleWarnRuleCodes).not.toContain("MODE_WITHOUT_HOURS");
});

test("an entry with a work mode and a null shift code is a Tempat Kerja entry (BR46)", () => {
  const parsed = ScheduleEntryInputSchema.parse({ employee_id: employee, work_date: "2027-03-09", shift_code: null, work_mode: "WFA", wfa_area_id: area });
  expect(parsed.work_mode).toBe("WFA");
});

test("AB18: a shift code together with a work mode is refused", () => {
  const result = ScheduleEntryInputSchema.safeParse({ employee_id: employee, work_date: "2027-03-09", shift_code: "I", work_mode: "WFO" });
  expect(result.success).toBe(false);
});

test("an area needs WFA (BR49)", () => {
  expect(ScheduleEntryInputSchema.safeParse({ employee_id: employee, work_date: "2027-03-09", shift_code: null, work_mode: "WFO", wfa_area_id: area }).success).toBe(false);
  expect(ScheduleEntryInputSchema.safeParse({ employee_id: employee, work_date: "2027-03-09", shift_code: null, wfa_area_id: area }).success).toBe(false);
});

test("an entry save without a mode keeps the old body", () => {
  const body = toRequestScheduleEntriesSave(
    RequestScheduleEntriesSaveSchema.parse({ idempotency_key: key, row_version: 1, entries: [{ employee_id: employee, work_date: "2027-03-09", shift_code: "I" }] }),
  );
  expect(body.entries).toEqual([{ employee_id: employee, work_date: "2027-03-09", shift_code: "I" }]);
  expect("scope_employee_ids" in body).toBe(false);
});

test("AC134: a scoped save needs one version per scoped employee and no entry outside the scope (BR60)", () => {
  const base = { idempotency_key: key, row_version: 1, scope_employee_ids: [employee] };
  const good = RequestScheduleEntriesSaveSchema.safeParse({
    ...base,
    scope_versions: [{ employee_id: employee, version: hash }],
    entries: [{ employee_id: employee, work_date: "2027-03-09", shift_code: null, work_mode: "WFO" }],
  });
  expect(good.success).toBe(true);
  const missingVersion = RequestScheduleEntriesSaveSchema.safeParse({ ...base, scope_versions: [], entries: [] });
  expect(missingVersion.success).toBe(false);
  const outside = RequestScheduleEntriesSaveSchema.safeParse({
    ...base,
    scope_versions: [{ employee_id: employee, version: hash }],
    entries: [{ employee_id: other, work_date: "2027-03-09", shift_code: "I" }],
  });
  expect(outside.success).toBe(false);
  const badHash = RequestScheduleEntriesSaveSchema.safeParse({ ...base, scope_versions: [{ employee_id: employee, version: "XYZ" }], entries: [] });
  expect(badHash.success).toBe(false);
});

test("a cell value WORK_MODE needs a mode and takes no shift; the area needs WFA", () => {
  expect(ScheduleCellValueSchema.safeParse({ kind: "WORK_MODE" }).success).toBe(false);
  expect(ScheduleCellValueSchema.safeParse({ kind: "WORK_MODE", work_mode: "WFO", shift_code: "I" }).success).toBe(false);
  expect(ScheduleCellValueSchema.safeParse({ kind: "WORK_MODE", work_mode: "WFO", wfa_area_id: area }).success).toBe(false);
  const wfa = toScheduleCellValue(ScheduleCellValueSchema.parse({ kind: "WORK_MODE", work_mode: "WFA", wfa_area_id: area }));
  expect(wfa).toEqual({ kind: "WORK_MODE", shift_code: null, work_mode: "WFA", wfa_area_id: area });
  expect(ScheduleCellValueSchema.safeParse({ kind: "SHIFT", shift_code: "I", work_mode: "WFO" }).success).toBe(false);
});

test("roster create sends source_period_start only with copy_previous (BR56)", () => {
  const withCopy = toRequestScheduleRosterCreate(
    RequestScheduleRosterCreateSchema.parse({ location_id: location, period_start: "2027-03-15", copy_previous: true, source_period_start: "2027-03-01", idempotency_key: key }),
  );
  expect(withCopy.source_period_start).toBe("2027-03-01");
  const without = toRequestScheduleRosterCreate(
    RequestScheduleRosterCreateSchema.parse({ location_id: location, period_start: "2027-03-15", source_period_start: "2027-03-01", idempotency_key: key }),
  );
  expect("source_period_start" in without).toBe(false);
});

test("copy from another week and the scoped copy (BR56, BR60)", () => {
  const body = toRequestScheduleRosterCopyPrevious(
    RequestScheduleRosterCopyPreviousSchema.parse({
      row_version: 2,
      source_period_start: "2027-03-01",
      scope_employee_ids: [employee],
      scope_versions: [{ employee_id: employee, version: hash }],
    }),
  );
  expect(body.source_period_start).toBe("2027-03-01");
  expect(body.scope_versions).toHaveLength(1);
  expect(toRequestScheduleRosterCopyPrevious(RequestScheduleRosterCopyPreviousSchema.parse({ row_version: 2 }))).toEqual({ row_version: 2 });
  expect(RequestScheduleRosterCopyPreviousSchema.safeParse({ row_version: 2, scope_employee_ids: [employee], scope_versions: [] }).success).toBe(false);
});

test("a bulk fill has one source: the value source or the Siklus source (BR53)", () => {
  const common = { idempotency_key: key, location_id: location, from_period_start: "2027-03-01", until_date: "2027-04-30", dry_run: true };
  const cycleFill = RequestScheduleBulkFillSchema.parse({ ...common, cycle_id: cycle });
  expect(toRequestScheduleBulkFill(cycleFill).cycle_id).toBe(cycle);
  const valueFill = RequestScheduleBulkFillSchema.parse({ ...common, employee_ids: [employee], weekdays: [1, 2], value: { kind: "DAY_OFF" } });
  expect(toRequestScheduleBulkFill(valueFill).employee_ids).toEqual([employee]);
  expect(RequestScheduleBulkFillSchema.safeParse({ ...common }).success).toBe(false);
  expect(RequestScheduleBulkFillSchema.safeParse({ ...common, cycle_id: cycle, employee_ids: [employee] }).success).toBe(false);
  expect(RequestScheduleBulkFillSchema.safeParse({ ...common, employee_ids: [employee], weekdays: [1], value: { kind: "DAY_OFF" }, scope_employee_ids: [employee] }).success).toBe(false);
});

test("a real bulk fill sends the version pairs; a dry run sends none (BR60)", () => {
  const pairs = [{ period_start: "2027-03-01", employee_id: employee, version: hash }];
  const real = toRequestScheduleBulkFill(
    RequestScheduleBulkFillSchema.parse({
      idempotency_key: key,
      location_id: location,
      from_period_start: "2027-03-01",
      until_date: "2027-03-07",
      cycle_id: cycle,
      scope_employee_ids: [employee],
      scope_versions: pairs,
      dry_run: false,
    }),
  );
  expect(real.scope_versions).toEqual(pairs);
  expect(real.scope_employee_ids).toEqual([employee]);
  const dry = toRequestScheduleBulkFill(
    RequestScheduleBulkFillSchema.parse({ idempotency_key: key, location_id: location, from_period_start: "2027-03-01", until_date: "2027-03-07", cycle_id: cycle, dry_run: true }),
  );
  expect(dry.scope_versions).toBeUndefined();
  expect(JSON.parse(JSON.stringify(dry))).not.toHaveProperty("scope_versions");
});

const cycleBody = {
  idempotency_key: key,
  location_id: location,
  name: "Tim Pagi",
  weeks: 2,
  anchor_date: "2027-03-01",
  members: [employee],
  cells: [
    { employee_id: employee, day_no: 1, shift_code: null, is_day_off: false, work_mode: "WFO" },
    { employee_id: employee, day_no: 14, shift_code: null, is_day_off: true },
  ],
};

test("AC112: a Siklus form builds the request with its cells", () => {
  const body = toRequestScheduleCycleCreate(RequestScheduleCycleCreateSchema.parse(cycleBody));
  expect(body.cells).toHaveLength(2);
  expect(body.cells[0]).toEqual({ employee_id: employee, day_no: 1, shift_code: null, is_day_off: false, work_mode: "WFO", wfa_area_id: null });
});

test("AC112, AC129: a Siklus refuses a day above 7 x weeks, a non-member cell, a dup cell, and a cell with two kinds", () => {
  const tooLate = { ...cycleBody, cells: [{ employee_id: employee, day_no: 15, shift_code: null, is_day_off: true }] };
  expect(RequestScheduleCycleCreateSchema.safeParse(tooLate).success).toBe(false);
  const stranger = { ...cycleBody, cells: [{ employee_id: other, day_no: 1, shift_code: null, is_day_off: true }] };
  expect(RequestScheduleCycleCreateSchema.safeParse(stranger).success).toBe(false);
  const twice = { ...cycleBody, cells: [cycleBody.cells[1], cycleBody.cells[1]] };
  expect(RequestScheduleCycleCreateSchema.safeParse(twice).success).toBe(false);
  expect(ScheduleCycleCellSchema.safeParse({ employee_id: employee, day_no: 1, shift_code: "I", is_day_off: true }).success).toBe(false);
  expect(ScheduleCycleCellSchema.safeParse({ employee_id: employee, day_no: 1, shift_code: null, is_day_off: false }).success).toBe(false);
  expect(ScheduleCycleCellSchema.safeParse({ employee_id: employee, day_no: 1, shift_code: null, is_day_off: false, work_mode: "WFO", wfa_area_id: area }).success).toBe(false);
});

test("a Siklus holds at most 52 weeks and at least one member", () => {
  expect(RequestScheduleCycleCreateSchema.safeParse({ ...cycleBody, weeks: 53 }).success).toBe(false);
  expect(RequestScheduleCycleCreateSchema.safeParse({ ...cycleBody, members: [], cells: [] }).success).toBe(false);
});

test("the replace holds a row version and no location; the update holds only active", () => {
  const { idempotency_key: _key, location_id: _location, ...content } = cycleBody;
  expect(RequestScheduleCycleReplaceSchema.safeParse({ ...content, row_version: 3 }).success).toBe(true);
  expect(RequestScheduleCycleReplaceSchema.safeParse({ ...content, row_version: 3, location_id: location }).success).toBe(false);
  expect(RequestScheduleCycleUpdateSchema.safeParse({ active: false }).success).toBe(true);
  expect(RequestScheduleCycleUpdateSchema.safeParse({ active: false, name: "x" }).success).toBe(false);
});

const group = {
  name: "Kantor",
  pattern_type: "FIXED",
  valid_from: "2027-03-01",
  days: [1, 2, 3, 4, 5, 6, 7].map((weekday) => ({
    weekday,
    is_day_off: weekday > 5,
    start_time: weekday > 5 ? "" : "09:00",
    end_time: weekday > 5 ? "" : "17:30",
    earliest_start: "",
    latest_start: "",
    core_start: "",
    core_end: "",
    min_work_minutes: "",
    break_minutes: weekday > 5 ? 0 : 60,
    break_paid: false,
  })),
  target_level: "DIVISION",
  target_ids: [other],
};

test("AC123: the quick form accepts a group with hours, a break, a target, and a start date", () => {
  const result = ScheduleWorkHoursFormSchema.safeParse({ idempotency_key: key, company_id: location, groups: [group] });
  expect(result.success).toBe(true);
});

test("AC123: the quick form refuses a group with no target, a company target id, or an end before the start", () => {
  const noTarget = { ...group, target_ids: [] };
  expect(ScheduleWorkHoursFormSchema.safeParse({ idempotency_key: key, company_id: location, groups: [noTarget] }).success).toBe(false);
  const companyWithId = { ...group, target_level: "COMPANY" };
  expect(ScheduleWorkHoursFormSchema.safeParse({ idempotency_key: key, company_id: location, groups: [companyWithId] }).success).toBe(false);
  const backwards = { ...group, days: group.days.map((day) => (day.weekday === 1 ? { ...day, end_time: "08:00" } : day)) };
  expect(ScheduleWorkHoursFormSchema.safeParse({ idempotency_key: key, company_id: location, groups: [backwards] }).success).toBe(false);
});

// BR61: week 1 ends Saturday 13:00, week 2 ends Saturday 15:30; the anchor is a Monday.
const weekRows = (weekNo: number, saturdayEnd: string) =>
  [1, 2, 3, 4, 5, 6, 7].map((weekday) => ({
    weekday,
    week_no: weekNo,
    is_day_off: weekday === 7,
    start_time: weekday === 7 ? "" : "08:00",
    end_time: weekday === 7 ? "" : weekday === 6 ? saturdayEnd : "16:00",
    earliest_start: "",
    latest_start: "",
    core_start: "",
    core_end: "",
    min_work_minutes: "",
    break_minutes: weekday === 7 ? 0 : 30,
    break_paid: false,
  }));
const alternating = {
  ...group,
  cycle_weeks: 2,
  cycle_anchor: "2027-03-01",
  days: [...weekRows(1, "13:00"), ...weekRows(2, "15:30")],
};

test("AC138: the quick form accepts a pattern of two alternating weeks and sends week_no and the anchor", () => {
  const parsed = ScheduleWorkHoursFormSchema.parse({ idempotency_key: key, company_id: location, groups: [alternating] });
  const body = toWorkHoursPatternRequest(parsed.groups[0]!, location, key);
  expect(body.cycle_weeks).toBe(2);
  expect(body.cycle_anchor).toBe("2027-03-01");
  const saturdays = (body.days ?? []).filter((day) => day.weekday === 6).map((day) => [day.week_no, day.end_time]);
  expect(saturdays).toEqual([
    [1, "13:00"],
    [2, "15:30"],
  ]);
});

test("AC138: a single-week pattern sends cycle_weeks 1, week_no 1, and no anchor", () => {
  const parsed = ScheduleWorkHoursFormSchema.parse({ idempotency_key: key, company_id: location, groups: [group] });
  const body = toWorkHoursPatternRequest(parsed.groups[0]!, location, key);
  expect(body.cycle_weeks).toBe(1);
  expect(body.cycle_anchor).toBeNull();
  expect((body.days ?? []).every((day) => day.week_no === 1)).toBe(true);
});

test("AC139: a cycle refuses a missing anchor, an anchor that is not a Monday, a missing week, and a week above the cycle", () => {
  const parse = (override: object) => ScheduleWorkHoursFormSchema.safeParse({ idempotency_key: key, company_id: location, groups: [{ ...alternating, ...override }] }).success;
  expect(parse({})).toBe(true);
  expect(parse({ cycle_anchor: "" })).toBe(false);
  expect(parse({ cycle_anchor: "2027-03-02" })).toBe(false);
  expect(parse({ days: weekRows(1, "13:00") })).toBe(false);
  expect(parse({ cycle_weeks: 5 })).toBe(false);
  expect(parse({ days: [...weekRows(1, "13:00"), ...weekRows(3, "15:30")] })).toBe(false);
  // One week with an anchor is refused: the anchor belongs to a cycle above one week.
  expect(parse({ cycle_weeks: 1, days: weekRows(1, "13:00") })).toBe(false);
});

test("AC139: a SHIFT group cannot repeat over several weeks", () => {
  const shiftGroup = {
    ...group,
    pattern_type: "SHIFT",
    days: undefined,
    cycle_weeks: 2,
    cycle_anchor: "2027-03-01",
    shifts: [{ code: "I", name: "Pagi", start_time: "08:00", end_time: "16:00", ends_next_day: false, break_minutes: 30, break_paid: false }],
  };
  expect(ScheduleWorkHoursFormSchema.safeParse({ idempotency_key: key, company_id: location, groups: [shiftGroup] }).success).toBe(false);
});

// BR62: split shifts. Monday has two periods 07:00-11:00 and 17:00-21:00.
const periodRow = (weekday: number, period: number, start: string, end: string) => ({
  weekday,
  period_no: period,
  is_day_off: false,
  start_time: start,
  end_time: end,
  earliest_start: "",
  latest_start: "",
  core_start: "",
  core_end: "",
  min_work_minutes: "",
  break_minutes: 0,
  break_paid: false,
});
const splitDays = (...mondayPeriods: [string, string][]) => [
  ...mondayPeriods.map(([start, end], position) => periodRow(1, position + 1, start, end)),
  ...group.days.filter((day) => day.weekday !== 1),
];
const parseSplit = (days: object[]) => ScheduleWorkHoursFormSchema.safeParse({ idempotency_key: key, company_id: location, groups: [{ ...group, days }] });

test("AC147: a FIXED day with two periods is accepted and both periods go on the wire", () => {
  const parsed = ScheduleWorkHoursFormSchema.parse({
    idempotency_key: key,
    company_id: location,
    groups: [{ ...group, days: splitDays(["07:00", "11:00"], ["17:00", "21:00"]) }],
  });
  const monday = (toWorkHoursPatternRequest(parsed.groups[0]!, location, key).days ?? []).filter((day) => day.weekday === 1);
  expect(monday.map((day) => [day.period_no, day.start_time, day.end_time])).toEqual([
    [1, "07:00", "11:00"],
    [2, "17:00", "21:00"],
  ]);
});

test("AC148: overlapping periods, a gap in the numbers, a fourth period, and a day off with a period are refused", () => {
  expect(parseSplit(splitDays(["07:00", "11:00"], ["10:30", "14:00"])).success).toBe(false);
  expect(parseSplit(splitDays(["07:00", "11:00"], ["11:00", "14:00"])).success).toBe(true);
  expect(parseSplit(splitDays(["07:00", "09:00"], ["10:00", "12:00"], ["13:00", "15:00"])).success).toBe(true);
  expect(parseSplit(splitDays(["07:00", "08:00"], ["09:00", "10:00"], ["11:00", "12:00"], ["13:00", "14:00"])).success).toBe(false);
  const gap = [periodRow(1, 1, "07:00", "11:00"), periodRow(1, 3, "17:00", "21:00"), ...group.days.filter((day) => day.weekday !== 1)];
  expect(parseSplit(gap).success).toBe(false);
  const offWithPeriod = group.days.map((day) => day);
  expect(parseSplit([...offWithPeriod, periodRow(7, 2, "08:00", "09:00")]).success).toBe(false);
});

test("AC147: an entry save holds two periods of one date, in order and without a gap (BR62)", () => {
  const base = { idempotency_key: key, row_version: 1 };
  const entries = [
    { employee_id: employee, work_date: "2027-03-09", period_no: 1, shift_code: "P" },
    { employee_id: employee, work_date: "2027-03-09", period_no: 2, shift_code: "S" },
  ];
  const parsed = RequestScheduleEntriesSaveSchema.parse({ ...base, entries });
  expect(toRequestScheduleEntriesSave(parsed).entries).toEqual([
    { employee_id: employee, work_date: "2027-03-09", shift_code: "P" },
    { employee_id: employee, work_date: "2027-03-09", period_no: 2, shift_code: "S" },
  ]);
  const gap = [entries[0]!, { ...entries[1]!, period_no: 3 }];
  expect(RequestScheduleEntriesSaveSchema.safeParse({ ...base, entries: gap }).success).toBe(false);
  expect(RequestScheduleEntriesSaveSchema.safeParse({ ...base, entries: [entries[0]!, entries[0]!] }).success).toBe(false);
  const dayOffAndShift = [{ employee_id: employee, work_date: "2027-03-09", shift_code: null }, { ...entries[1]!, period_no: 2 }];
  expect(RequestScheduleEntriesSaveSchema.safeParse({ ...base, entries: dayOffAndShift }).success).toBe(false);
  expect(ScheduleEntryInputSchema.safeParse({ employee_id: employee, work_date: "2027-03-09", period_no: 2, shift_code: null }).success).toBe(false);
});

test("AC147: a Tempat Kerja period and a cell value of period 2 (BR62)", () => {
  const entry = ScheduleEntryInputSchema.parse({ employee_id: employee, work_date: "2027-03-09", period_no: 2, shift_code: null, work_mode: "WFO" });
  expect(entry.period_no).toBe(2);
  const value = toScheduleCellValue(ScheduleCellValueSchema.parse({ kind: "SHIFT", shift_code: "S", period_no: 2 }));
  expect(value).toEqual({ kind: "SHIFT", shift_code: "S", period_no: 2 });
  expect(ScheduleCellValueSchema.safeParse({ kind: "DAY_OFF", period_no: 2 }).success).toBe(false);
  expect(ScheduleCellValueSchema.safeParse({ kind: "SHIFT", shift_code: "S", period_no: 4 }).success).toBe(false);
});

test("AC147: a Siklus day holds two periods, and a day off is alone (BR62)", () => {
  const cells = [
    { employee_id: employee, day_no: 1, shift_code: "P", is_day_off: false },
    { employee_id: employee, day_no: 1, period_no: 2, shift_code: "S", is_day_off: false },
  ];
  const body = toRequestScheduleCycleCreate(RequestScheduleCycleCreateSchema.parse({ ...cycleBody, cells }));
  expect(body.cells.map((cell) => cell.period_no)).toEqual([undefined, 2]);
  const withOff = [{ employee_id: employee, day_no: 1, shift_code: null, is_day_off: true }, cells[1]!];
  expect(RequestScheduleCycleCreateSchema.safeParse({ ...cycleBody, cells: withOff }).success).toBe(false);
  expect(RequestScheduleCycleCreateSchema.safeParse({ ...cycleBody, cells: [cells[1]!] }).success).toBe(false);
});

test("the quick form refuses two groups with the same name in any letter case", () => {
  const second = { ...group, name: "kantor" };
  expect(ScheduleWorkHoursFormSchema.safeParse({ idempotency_key: key, company_id: location, groups: [group, second] }).success).toBe(false);
});

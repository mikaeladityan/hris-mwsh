import { expect, test } from "bun:test";
import { scheduleCycleWeekOf, scheduleMondayOnOrBefore } from "./cycle-week.js";

const anchor = "2027-03-01";

test("AC138: the Saturdays of March 2027 alternate week 1 and week 2", () => {
  expect(["2027-03-06", "2027-03-13", "2027-03-20", "2027-03-27"].map((date) => scheduleCycleWeekOf(date, anchor, 2))).toEqual([1, 2, 1, 2]);
});

test("AC138: a date before the anchor has a week by floor division", () => {
  expect(scheduleCycleWeekOf("2027-02-27", anchor, 2)).toBe(2);
});

test("AC141: the rotation continues across a month with five Saturdays and never resets", () => {
  const saturdays = ["2027-05-01", "2027-05-08", "2027-05-15", "2027-05-22", "2027-05-29", "2027-06-05"];
  expect(saturdays.map((date) => scheduleCycleWeekOf(date, anchor, 2))).toEqual([1, 2, 1, 2, 1, 2]);
});

test("AC142: a new version keeps the previous anchor, and a new anchor changes the phase", () => {
  expect([scheduleCycleWeekOf("2027-06-12", anchor, 2), scheduleCycleWeekOf("2027-06-19", anchor, 2)]).toEqual([1, 2]);
  expect([scheduleCycleWeekOf("2027-06-12", "2027-06-07", 2), scheduleCycleWeekOf("2027-06-19", "2027-06-07", 2)]).toEqual([1, 2]);
  expect(scheduleCycleWeekOf("2027-06-05", anchor, 2)).toBe(2);
});

test("AC143: N = 1 has no alternation; a cycle of three weeks counts mod 3; the form shows the week of 2027-05-03", () => {
  expect(scheduleCycleWeekOf("2027-06-12", null, 1)).toBe(1);
  expect(scheduleCycleWeekOf("2027-03-22", anchor, 3)).toBe(1);
  expect(scheduleCycleWeekOf("2027-03-29", anchor, 3)).toBe(2);
  expect(scheduleCycleWeekOf("2027-05-03", anchor, 2)).toBe(2);
});

test("the default anchor is the Monday of the week that holds the date", () => {
  expect(scheduleMondayOnOrBefore("2027-03-01")).toBe("2027-03-01");
  expect(scheduleMondayOnOrBefore("2027-03-07")).toBe("2027-03-01");
  expect(scheduleMondayOnOrBefore("2027-03-10")).toBe("2027-03-08");
});

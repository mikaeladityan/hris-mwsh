import { expect, test } from "bun:test";
import {
  QUIET_HOURS_KEY,
  QUIET_HOURS_TIME_ZONE_PATTERN,
  RequestQuietHoursVersionSchema,
  toRequestQuietHoursVersion,
} from "./quiet-hours.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";

const base = {
  enabled: true,
  start: "22:00",
  end: "06:00",
  time_zone: "Asia/Jakarta",
  effective_from: "2026-12-30",
  reason: "Jam tenang malam hari",
  idempotency_key: key,
};

const issuePaths = (input: unknown) => {
  const parsed = RequestQuietHoursVersionSchema.safeParse(input);
  // One field can carry two issues (for example an empty zone is too short and breaks the pattern): list each field once.
  return parsed.success ? [] : [...new Set(parsed.error.issues.map((issue) => issue.path.join(".")))];
};

test("quiet hours: a window across midnight in Asia/Jakarta passes", () => {
  expect(RequestQuietHoursVersionSchema.safeParse(base).success).toBe(true);
});

test("quiet hours: the key of the parameter is the catalog key", () => {
  expect(QUIET_HOURS_KEY).toBe("notification.quiet_hours");
});

test("quiet hours: equal start and end are refused under end (AC88, BR50)", () => {
  expect(issuePaths({ ...base, start: "22:00", end: "22:00" })).toEqual(["end"]);
});

test("quiet hours: a bad time format is refused under its field (AC88)", () => {
  expect(issuePaths({ ...base, start: "24:00" })).toEqual(["start"]);
  expect(issuePaths({ ...base, end: "6:5" })).toEqual(["end"]);
  expect(issuePaths({ ...base, start: "12:60" })).toEqual(["start"]);
  expect(issuePaths({ ...base, start: "" })).toEqual(["start"]);
});

test("quiet hours: the boundary times 00:00 and 23:59 pass", () => {
  expect(RequestQuietHoursVersionSchema.safeParse({ ...base, start: "00:00", end: "23:59" }).success).toBe(true);
});

test("quiet hours: Local is refused before the call, in any letter case (AC88, AC95)", () => {
  expect(issuePaths({ ...base, time_zone: "Local" })).toEqual(["time_zone"]);
  expect(issuePaths({ ...base, time_zone: "local" })).toEqual(["time_zone"]);
});

test("quiet hours: a name that breaks the pattern is refused under time_zone (AC88)", () => {
  expect(issuePaths({ ...base, time_zone: "Asia Jakarta" })).toEqual(["time_zone"]);
  expect(issuePaths({ ...base, time_zone: "/Jakarta" })).toEqual(["time_zone"]);
  expect(issuePaths({ ...base, time_zone: "Asia/" })).toEqual(["time_zone"]);
  expect(issuePaths({ ...base, time_zone: "" })).toEqual(["time_zone"]);
  expect(issuePaths({ ...base, time_zone: "A".repeat(65) })).toEqual(["time_zone"]);
});

test("quiet hours: UTC, EST5EDT, and GMT pass the form schema (AC95)", () => {
  for (const zone of ["UTC", "EST5EDT", "GMT", "Etc/GMT+5", "America/Argentina/Buenos_Aires"]) {
    expect(RequestQuietHoursVersionSchema.safeParse({ ...base, time_zone: zone }).success).toBe(true);
  }
});

test("quiet hours: Mars/Base matches the pattern, so the form lets the server decide (AC88, BR60)", () => {
  expect(RequestQuietHoursVersionSchema.safeParse({ ...base, time_zone: "Mars/Base" }).success).toBe(true);
});

test("quiet hours: the zone pattern equals the catalog pattern of data.md", () => {
  expect(QUIET_HOURS_TIME_ZONE_PATTERN.source).toBe("^[A-Za-z][A-Za-z0-9_+-]*(\\/[A-Za-z0-9_+-]+)*$");
});

test("quiet hours: an empty reason is refused under reason", () => {
  expect(issuePaths({ ...base, reason: "" })).toEqual(["reason"]);
});

test("quiet hours: an unknown field is refused (strict)", () => {
  expect(RequestQuietHoursVersionSchema.safeParse({ ...base, extra: 1 }).success).toBe(false);
});

test("quiet hours: the request is a global version with the value object", () => {
  const parsed = RequestQuietHoursVersionSchema.parse(base);
  expect(toRequestQuietHoursVersion(parsed)).toEqual({
    scope_level: "global",
    scope_id: null,
    value: { enabled: true, start: "22:00", end: "06:00", time_zone: "Asia/Jakarta" },
    effective_from: "2026-12-30",
    reason: "Jam tenang malam hari",
    idempotency_key: key,
  });
});

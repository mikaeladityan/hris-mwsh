import { expect, test } from "bun:test";
import { RequestAttendanceAbsenceSchema, toRequestAttendanceAbsence } from "./absence.schema.js";
import {
  RequestAttendanceCorrectionFieldsSchema,
  RequestAttendanceCorrectionSchema,
  toRequestAttendanceCorrection,
} from "./correction.schema.js";
import { AttendanceDataPullSchema, toQueryAttendanceExport } from "./data-pull.schema.js";
import {
  RequestAttendanceGeofenceExceptionCancelSchema,
  RequestAttendanceGeofenceExceptionCreateSchema,
  toRequestAttendanceGeofenceExceptionCreate,
} from "./geofence-exception.schema.js";
import {
  RequestAttendanceGeofenceVersionCancelSchema,
  RequestAttendanceGeofenceVersionCreateFieldsSchema,
  RequestAttendanceGeofenceVersionCreateSchema,
  toRequestAttendanceGeofenceVersionCreate,
} from "./geofence-version.schema.js";
import { AttendancePunchNoteSchema, toAttendancePunchNote } from "./note.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";
const id = "6f2504e0-4f89-41d3-9a0c-0305e82c3302";
const reason10 = "a".repeat(10);

// ----- note (BR48, AC68, AC69) -----
test("punch note: 10 to 500 characters (BR48)", () => {
  expect(toAttendancePunchNote(AttendancePunchNoteSchema.parse({ note: "a".repeat(10) }))).toEqual({ note: "a".repeat(10) });
  expect(AttendancePunchNoteSchema.safeParse({ note: "a".repeat(500) }).success).toBe(true);
  expect(AttendancePunchNoteSchema.safeParse({ note: "a".repeat(9) }).success).toBe(false);
  expect(AttendancePunchNoteSchema.safeParse({ note: "a".repeat(501) }).success).toBe(false);
  expect(AttendancePunchNoteSchema.safeParse({}).success).toBe(false);
  expect(AttendancePunchNoteSchema.safeParse({ note: "a".repeat(10), extra: 1 }).success).toBe(false);
});

test("punch note: the text is kept as typed (a script tag is plain text, AC69)", () => {
  const note = "<script>alert(1)</script>";
  expect(AttendancePunchNoteSchema.parse({ note }).note).toBe(note);
});

// ----- correction (BR22, BR42, AC26) -----
const correction = { target: "OUT", new_time: "2027-01-05T10:35:00.000Z", reason: reason10, row_version: 1, idempotency_key: key };

test("correction: the reason is 10 to 1,000 characters (AC26)", () => {
  expect(RequestAttendanceCorrectionSchema.safeParse({ ...correction, reason: "a".repeat(9) }).success).toBe(false);
  expect(RequestAttendanceCorrectionSchema.safeParse({ ...correction, reason: "a".repeat(10) }).success).toBe(true);
  expect(RequestAttendanceCorrectionSchema.safeParse({ ...correction, reason: "a".repeat(1000) }).success).toBe(true);
  expect(RequestAttendanceCorrectionSchema.safeParse({ ...correction, reason: "a".repeat(1001) }).success).toBe(false);
});

test("correction: the row version and the key are required, an unknown field is refused", () => {
  expect(RequestAttendanceCorrectionSchema.safeParse({ ...correction, row_version: 0 }).success).toBe(false);
  expect(RequestAttendanceCorrectionSchema.safeParse({ ...correction, row_version: undefined }).success).toBe(false);
  expect(RequestAttendanceCorrectionSchema.safeParse({ ...correction, idempotency_key: "x" }).success).toBe(false);
  expect(RequestAttendanceCorrectionSchema.safeParse({ ...correction, employee_id: id }).success).toBe(false);
});

test("correction: ABSENCE is not a correctable target, new_time is an instant with an offset", () => {
  expect(RequestAttendanceCorrectionSchema.safeParse({ ...correction, target: "ABSENCE" }).success).toBe(false);
  expect(RequestAttendanceCorrectionSchema.safeParse({ ...correction, new_time: "2027-01-05" }).success).toBe(false);
  expect(RequestAttendanceCorrectionSchema.safeParse({ ...correction, new_time: "2027-01-05T10:35:00" }).success).toBe(false);
});

test("correction: break_id is required for a break target and refused for IN and OUT", () => {
  expect(RequestAttendanceCorrectionSchema.safeParse({ ...correction, target: "BREAK_END" }).success).toBe(false);
  expect(RequestAttendanceCorrectionSchema.safeParse({ ...correction, target: "BREAK_END", break_id: id }).success).toBe(true);
  expect(RequestAttendanceCorrectionSchema.safeParse({ ...correction, target: "IN", break_id: id }).success).toBe(false);
});

test("correction: the unrefined base keeps pick and omit (L397)", () => {
  expect(RequestAttendanceCorrectionFieldsSchema.pick({ reason: true }).safeParse({ reason: reason10 }).success).toBe(true);
  const parsed = RequestAttendanceCorrectionSchema.parse({ ...correction, target: "BREAK_START", break_id: id });
  expect(toRequestAttendanceCorrection(parsed)).toEqual({
    target: "BREAK_START",
    break_id: id,
    new_time: correction.new_time,
    reason: reason10,
    row_version: 1,
    idempotency_key: key,
  });
});

// ----- absence (BR20, BR22) -----
const absence = { employee_id: id, work_date: "2027-01-05", occurrence_no: 1, reason: reason10, idempotency_key: key };

test("absence: the occurrence is 1 to 3 and the reason is 10 to 1,000 characters", () => {
  expect(toRequestAttendanceAbsence(RequestAttendanceAbsenceSchema.parse(absence))).toEqual(absence);
  expect(RequestAttendanceAbsenceSchema.safeParse({ ...absence, occurrence_no: 0 }).success).toBe(false);
  expect(RequestAttendanceAbsenceSchema.safeParse({ ...absence, occurrence_no: 4 }).success).toBe(false);
  expect(RequestAttendanceAbsenceSchema.safeParse({ ...absence, occurrence_no: 1.5 }).success).toBe(false);
  expect(RequestAttendanceAbsenceSchema.safeParse({ ...absence, reason: "a".repeat(9) }).success).toBe(false);
  expect(RequestAttendanceAbsenceSchema.safeParse({ ...absence, work_date: "2027-02-30" }).success).toBe(false);
  expect(RequestAttendanceAbsenceSchema.pick({ reason: true }).safeParse({ reason: reason10 }).success).toBe(true);
});

// ----- geofence version (BR11, AC12) -----
const zone = { name: "Pintu depan", latitude: -7.25, longitude: 112.75, radius_m: 100 };
const version = { valid_from: "2027-01-05", zones: [zone], idempotency_key: key };

test("geofence version: 1 to 100 zones", () => {
  expect(toRequestAttendanceGeofenceVersionCreate(RequestAttendanceGeofenceVersionCreateSchema.parse(version))).toEqual(version);
  expect(RequestAttendanceGeofenceVersionCreateSchema.safeParse({ ...version, zones: [] }).success).toBe(false);
  const many = (count: number) => Array.from({ length: count }, (_, index) => ({ ...zone, name: `Titik ${index}` }));
  expect(RequestAttendanceGeofenceVersionCreateSchema.safeParse({ ...version, zones: many(100) }).success).toBe(true);
  expect(RequestAttendanceGeofenceVersionCreateSchema.safeParse({ ...version, zones: many(101) }).success).toBe(false);
});

test("geofence version: the radius is 1 to 10,000 whole meters", () => {
  const withRadius = (radius_m: number) => ({ ...version, zones: [{ ...zone, radius_m }] });
  expect(RequestAttendanceGeofenceVersionCreateSchema.safeParse(withRadius(1)).success).toBe(true);
  expect(RequestAttendanceGeofenceVersionCreateSchema.safeParse(withRadius(10000)).success).toBe(true);
  expect(RequestAttendanceGeofenceVersionCreateSchema.safeParse(withRadius(0)).success).toBe(false);
  expect(RequestAttendanceGeofenceVersionCreateSchema.safeParse(withRadius(10001)).success).toBe(false);
  expect(RequestAttendanceGeofenceVersionCreateSchema.safeParse(withRadius(1.5)).success).toBe(false);
});

test("geofence version: latitude is -90 to 90 and longitude is -180 to 180", () => {
  const withPoint = (latitude: number, longitude: number) => ({ ...version, zones: [{ ...zone, latitude, longitude }] });
  expect(RequestAttendanceGeofenceVersionCreateSchema.safeParse(withPoint(90, 180)).success).toBe(true);
  expect(RequestAttendanceGeofenceVersionCreateSchema.safeParse(withPoint(-90, -180)).success).toBe(true);
  expect(RequestAttendanceGeofenceVersionCreateSchema.safeParse(withPoint(90.000001, 0)).success).toBe(false);
  expect(RequestAttendanceGeofenceVersionCreateSchema.safeParse(withPoint(0, -180.000001)).success).toBe(false);
});

test("geofence version: a zone name is required and unique inside the version", () => {
  expect(RequestAttendanceGeofenceVersionCreateSchema.safeParse({ ...version, zones: [{ ...zone, name: "" }] }).success).toBe(false);
  expect(RequestAttendanceGeofenceVersionCreateSchema.safeParse({ ...version, zones: [{ ...zone, name: "a".repeat(101) }] }).success).toBe(false);
  const duplicate = RequestAttendanceGeofenceVersionCreateSchema.safeParse({ ...version, zones: [zone, zone] });
  expect(duplicate.success).toBe(false);
  expect(duplicate.error?.issues[0]?.path).toEqual(["zones", 1, "name"]);
});

test("geofence version: the unrefined base keeps pick (L397) and the cancel body needs the row version", () => {
  expect(RequestAttendanceGeofenceVersionCreateFieldsSchema.pick({ valid_from: true }).safeParse({ valid_from: "2027-01-05" }).success).toBe(true);
  expect(RequestAttendanceGeofenceVersionCancelSchema.safeParse({ row_version: 1, idempotency_key: key }).success).toBe(true);
  expect(RequestAttendanceGeofenceVersionCancelSchema.safeParse({ idempotency_key: key }).success).toBe(false);
});

// ----- geofence exception (BR11, AC12, AC13) -----
const exception = { employee_id: id, valid_from: "2027-01-04", valid_until: "2027-01-08", reason: reason10, idempotency_key: key };

test("geofence exception: the end date is after the start date (AC12, AC13)", () => {
  expect(toRequestAttendanceGeofenceExceptionCreate(RequestAttendanceGeofenceExceptionCreateSchema.parse(exception))).toEqual({
    ...exception,
    mode: "NO_ZONE_CHECK",
  });
  expect(RequestAttendanceGeofenceExceptionCreateSchema.safeParse({ ...exception, valid_until: "2027-01-04" }).success).toBe(false);
  expect(RequestAttendanceGeofenceExceptionCreateSchema.safeParse({ ...exception, valid_until: "2027-01-03" }).success).toBe(false);
  expect(RequestAttendanceGeofenceExceptionCreateSchema.safeParse({ ...exception, valid_until: "2027-01-05" }).success).toBe(true);
});

test("geofence exception: the reason is 10 to 1,000 characters, mode is NO_ZONE_CHECK only", () => {
  expect(RequestAttendanceGeofenceExceptionCreateSchema.safeParse({ ...exception, reason: "a".repeat(9) }).success).toBe(false);
  expect(RequestAttendanceGeofenceExceptionCreateSchema.safeParse({ ...exception, reason: "a".repeat(1001) }).success).toBe(false);
  expect(RequestAttendanceGeofenceExceptionCreateSchema.safeParse({ ...exception, mode: "OTHER" }).success).toBe(false);
  expect(RequestAttendanceGeofenceExceptionCancelSchema.safeParse({ reason: reason10, idempotency_key: key }).success).toBe(true);
  expect(RequestAttendanceGeofenceExceptionCancelSchema.safeParse({ reason: "short", idempotency_key: key }).success).toBe(false);
});

// ----- data pull (BR29, AC40) -----
test("data pull: 366 days pass and 367 days fail (AC40)", () => {
  expect(AttendanceDataPullSchema.safeParse({ from: "2027-01-01", until: "2027-12-31" }).success).toBe(true); // 365 days
  expect(AttendanceDataPullSchema.safeParse({ from: "2027-01-01", until: "2028-01-01" }).success).toBe(true); // 366 days
  expect(AttendanceDataPullSchema.safeParse({ from: "2027-01-01", until: "2028-01-02" }).success).toBe(false); // 367 days
  expect(AttendanceDataPullSchema.safeParse({ from: "2028-01-01", until: "2028-12-31" }).success).toBe(true);
  expect(AttendanceDataPullSchema.safeParse({ from: "2028-01-01", until: "2029-01-01" }).success).toBe(false);
});

test("data pull: until is not before from, the division is optional", () => {
  expect(AttendanceDataPullSchema.safeParse({ from: "2027-01-05", until: "2027-01-05" }).success).toBe(true);
  expect(AttendanceDataPullSchema.safeParse({ from: "2027-01-05", until: "2027-01-04" }).success).toBe(false);
  expect(AttendanceDataPullSchema.safeParse({ from: "2027-01-05", until: "2027-01-06", division_id: "x" }).success).toBe(false);
  expect(
    toQueryAttendanceExport(AttendanceDataPullSchema.parse({ from: "2027-01-05", until: "2027-01-06", division_id: id })),
  ).toEqual({ from: "2027-01-05", until: "2027-01-06", division_id: id });
  expect(toQueryAttendanceExport(AttendanceDataPullSchema.parse({ from: "2027-01-05", until: "2027-01-06" }))).toEqual({
    from: "2027-01-05",
    until: "2027-01-06",
  });
});

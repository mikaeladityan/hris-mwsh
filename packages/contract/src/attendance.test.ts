import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { listOperations, readSpec } from "../scripts/lib.ts";

const ROOT = join(import.meta.dir, "..");
const WRITE_METHODS = ["POST", "PUT", "PATCH", "DELETE"];

// Plan attendance, review of the be track (2026-12-23).
describe("attendance contract rules", async () => {
  // The schemas come from the bundle. The operations come from the SOURCE path file, so an edit of `paths/attendance.yaml`
  // fails these tests at once, without a new bundle (the bundle can be stale).
  const spec = await readSpec(join(ROOT, "openapi.bundled.yaml"));
  const source = await readSpec(join(ROOT, "openapi/paths/attendance.yaml"));
  const operations = listOperations({ openapi: "3.1.0", paths: source as unknown as typeof spec.paths }).filter((op) =>
    op.path.startsWith("/api/app/attendance/"),
  );

  test("the module has operations", () => {
    expect(operations.length).toBeGreaterThan(20);
  });

  // The path parameter is a Guid: a malformed value fails the request validator with 422.
  test("every operation with a path parameter lists the 422 response", () => {
    const withPathParam = operations.filter((o) => o.path.includes("{"));
    // The eight operations of the module with a Guid path parameter, by id. A new one must join this list or the count fails.
    expect(withPathParam.map((op) => op.operationId).sort()).toEqual([
      "attendanceCancelGeofenceException",
      "attendanceCancelGeofenceVersion",
      "attendanceCorrectRecord",
      "attendanceCreateGeofenceVersion",
      "attendanceGetGeofenceLocation",
      "attendanceGetRecord",
      "attendanceGetRecordEvidence",
      "attendanceMePunchEvidence",
    ]);
    for (const op of withPathParam) {
      expect(Object.keys(op.responses), `${op.method} ${op.path} (${op.operationId})`).toContain("422");
    }
  });

  // AB: an HR account that acts as an employee must not create attendance data for that employee.
  // Employee data is written by the /me/ routes, the HR corrections, and the absences. Geofence admin is not employee data.
  test("every writing /me/ operation, the corrections, and the absences carry the guard forbid-act-as", () => {
    const writes = operations.filter(
      (op) =>
        WRITE_METHODS.includes(op.method) &&
        (op.path.includes("/me/") || op.path.endsWith("/corrections") || op.path.endsWith("/absences")),
    );
    expect(writes.map((op) => op.operationId).sort()).toEqual([
      "attendanceCorrectRecord",
      "attendanceMeClockIn",
      "attendanceMeClockOut",
      "attendanceMeCreateChallenge",
      "attendanceMeEndBreak",
      "attendanceMeStartBreak",
      "attendanceSetAbsence",
    ]);
    for (const op of writes) {
      expect(op.guards, `${op.method} ${op.path}`).toContain("forbid-act-as");
    }
  });

  test("a /me/ read operation needs no act-as guard", () => {
    for (const op of operations.filter((o) => o.path.includes("/me/") && o.method === "GET")) {
      expect(op.guards, `${op.method} ${op.path}`).not.toContain("act-as-capability");
    }
  });

  // Go float32 would lose digits of a coordinate (about 1 m at 6 decimals is the whole use of the zone check).
  test("a coordinate or an accuracy is a number with format double", () => {
    const schemas = spec.components?.schemas as Record<string, { properties?: Record<string, { type?: unknown; format?: unknown; $ref?: string }> }>;
    for (const name of ["AttendanceLatitude", "AttendanceLongitude"]) {
      const schema = schemas[name] as unknown as { type: string; format?: string };
      expect(schema.type, name).toBe("number");
      expect(schema.format, name).toBe("double");
    }
    const punch = schemas.RequestAttendancePunch!.properties!;
    expect(punch.accuracy_m!.type).toBe("number");
    expect(punch.accuracy_m!.format).toBe("double");
    const view = schemas.AttendancePunchView!.properties!;
    expect(view.accuracy_m!.format).toBe("double");
  });
});

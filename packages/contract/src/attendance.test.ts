import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { listOperations, readSpec } from "../scripts/lib.ts";

const ROOT = join(import.meta.dir, "..");
const WRITE_METHODS = ["POST", "PUT", "PATCH", "DELETE"];

// Plan attendance, review of the be track (2026-12-23).
describe("attendance contract rules", async () => {
  const spec = await readSpec(join(ROOT, "openapi.bundled.yaml"));
  const operations = listOperations(spec).filter((op) => op.path.startsWith("/api/app/attendance/"));

  test("the module has operations", () => {
    expect(operations.length).toBeGreaterThan(20);
  });

  // The path parameter is a Guid: a malformed value fails the request validator with 422.
  test("every operation with a path parameter lists the 422 response", () => {
    for (const op of operations.filter((o) => o.path.includes("{"))) {
      expect(Object.keys(op.responses), `${op.method} ${op.path}`).toContain("422");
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

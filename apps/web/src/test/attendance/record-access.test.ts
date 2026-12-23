import { describe, expect, it } from "vitest";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";
import { canChangeRecord } from "@/features/attendance/record-access";
import { clampMonth } from "@/features/attendance/history.logic";

const holds = (...keys: PermissionKey[]) => (key: PermissionKey) => keys.includes(key);
const { correct, auditRead, read } = PERMISSIONS.attendance;

describe("who may correct or set an absence on a record (BR22: HR cannot correct own attendance; Admin does)", () => {
  it("needs attendance:correct for any record", () => {
    expect(canChangeRecord(false, holds(read))).toBe(false);
    expect(canChangeRecord(false, holds(read, auditRead))).toBe(false);
    expect(canChangeRecord(true, holds(read))).toBe(false);
  });

  it("lets HR (correct, no audit key) change the record of another employee but not the own record", () => {
    expect(canChangeRecord(false, holds(read, correct))).toBe(true);
    expect(canChangeRecord(true, holds(read, correct))).toBe(false);
  });

  it("lets Admin (correct plus attendance:audit:read, A14) change the own record too", () => {
    expect(canChangeRecord(false, holds(read, correct, auditRead))).toBe(true);
    expect(canChangeRecord(true, holds(read, correct, auditRead))).toBe(true);
  });
});

describe("the latest month that a history may show", () => {
  it("keeps a month up to the current month and clamps a later one to it", () => {
    expect(clampMonth("2027-01", "2027-02")).toBe("2027-01");
    expect(clampMonth("2027-02", "2027-02")).toBe("2027-02");
    expect(clampMonth("2027-03", "2027-02")).toBe("2027-02");
    expect(clampMonth("2099-12", "2027-02")).toBe("2027-02");
  });

  it("compares by year first, not by text of the month", () => {
    expect(clampMonth("2026-12", "2027-01")).toBe("2026-12");
    expect(clampMonth("2028-01", "2027-12")).toBe("2027-12");
  });
});

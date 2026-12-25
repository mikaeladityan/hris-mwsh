// The shift bar only draws the instants that the API sends (attendance DESIGN.md → Shift bar). It never reads a clock.
import { describe, expect, it } from "vitest";
import { shiftBar, type ShiftBarPeriod } from "@/features/attendance/shift-bar.logic";

const period = (overrides: Partial<ShiftBarPeriod> = {}): ShiftBarPeriod => ({
  planned_start_at: "2027-01-05T02:00:00Z", // 09:00 WIB
  planned_end_at: "2027-01-05T10:00:00Z", // 17:00 WIB: a track of 10 hours, so one hour is 10 %
  ...overrides,
});

describe("shiftBar", () => {
  it("places the plan one hour inside each end of the track", () => {
    expect(shiftBar(period())).toEqual({ planned: { left: 10, width: 80 }, recorded: null, clockIn: null });
  });

  it("draws the recorded hours from Clock In to Clock Out", () => {
    const bar = shiftBar(period({ effective_in_at: "2027-01-05T03:00:00Z", effective_out_at: "2027-01-05T10:30:00Z" }));
    expect(bar).toEqual({ planned: { left: 10, width: 80 }, recorded: { left: 20, width: 75 }, clockIn: null });
  });

  it("marks only the start while the Clock Out is missing, because the screen knows no present time", () => {
    expect(shiftBar(period({ effective_in_at: "2027-01-05T01:30:00Z" }))).toEqual({
      planned: { left: 10, width: 80 },
      recorded: null,
      clockIn: 5,
    });
  });

  it("widens the track for a record outside it", () => {
    // 07:00 to 17:00 WIB: the track starts at the Clock In and still ends one hour after the plan (11 hours).
    const bar = shiftBar(period({ effective_in_at: "2027-01-05T00:00:00Z", effective_out_at: "2027-01-05T10:00:00Z" }));
    expect(bar?.recorded?.left).toBe(0);
    expect(bar?.recorded?.width).toBeCloseTo((10 / 11) * 100);
    expect(bar?.planned.left).toBeCloseTo((2 / 11) * 100);
  });

  it("handles a shift over midnight", () => {
    const bar = shiftBar({ planned_start_at: "2027-01-05T15:00:00Z", planned_end_at: "2027-01-05T23:00:00Z" });
    expect(bar?.planned).toEqual({ left: 10, width: 80 });
  });

  it("draws nothing for a plan that does not parse or has no length, and ignores a record that does not parse", () => {
    expect(shiftBar(period({ planned_start_at: "x" }))).toBeNull();
    expect(shiftBar(period({ planned_end_at: "2027-01-05T02:00:00Z" }))).toBeNull();
    expect(shiftBar(period({ effective_in_at: "x" }))).toEqual({ planned: { left: 10, width: 80 }, recorded: null, clockIn: null });
  });
});

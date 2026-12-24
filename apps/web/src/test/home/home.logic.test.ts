// BR64, AC157, AC158: the pure helpers of Beranda.
import { describe, expect, it } from "vitest";
import { displayName, homePeriod, punchLinkLabel } from "@/features/home/home.logic";
import { periodOf, splitPeriods, todayOf } from "./home.fixtures";

describe("homePeriod: the period of the shift bar (BR64)", () => {
  it("is the period that the server names", () => {
    const today = todayOf({ periods: splitPeriods("DONE", "NEXT"), next_action: { kind: "CLOCK_IN", occurrence_no: 2, reason: null } });
    expect(homePeriod(today)?.occurrence_no).toBe(2);
    // Period 1 is named, but it is not the first open period and not the last one.
    const first = todayOf({ periods: splitPeriods("NOT_OPEN", "NEXT"), next_action: { kind: "CLOCK_IN", occurrence_no: 1, reason: "WINDOW_NOT_OPEN" } });
    expect(homePeriod(first)?.occurrence_no).toBe(1);
  });

  it("is the first NEXT or IN_PROGRESS period when the server names none", () => {
    const none = { kind: "NONE", reason: "PRIVACY_NOT_ACKNOWLEDGED" } as const;
    expect(homePeriod(todayOf({ periods: splitPeriods("IN_PROGRESS", "NOT_OPEN"), next_action: none }))?.occurrence_no).toBe(1);
    expect(homePeriod(todayOf({ periods: splitPeriods("NEXT", "NOT_OPEN"), next_action: none }))?.occurrence_no).toBe(1);
    // The open period is not first: the fallback must skip the finished period 1 and not take periods[0].
    expect(homePeriod(todayOf({ periods: splitPeriods("DONE", "NEXT"), next_action: none }))?.occurrence_no).toBe(2);
  });

  it("is the last period on a complete day, and none without a period", () => {
    const done = { kind: "NONE", reason: "DAY_COMPLETE" } as const;
    expect(homePeriod(todayOf({ periods: splitPeriods("DONE", "DONE"), next_action: done }))?.occurrence_no).toBe(2);
    expect(homePeriod(todayOf({ periods: [], next_action: done }))).toBeNull();
  });

  it("falls back when the named period is not in the list", () => {
    expect(homePeriod(todayOf({ periods: [periodOf()], next_action: { kind: "CLOCK_IN", occurrence_no: 3, reason: null } }))?.occurrence_no).toBe(1);
  });
});

describe("punchLinkLabel (AC157, AC158)", () => {
  it("names the action of the server", () => {
    expect(punchLinkLabel(todayOf())).toBe("Absen Masuk");
    expect(punchLinkLabel(todayOf({ next_action: { kind: "CLOCK_OUT", occurrence_no: 1, reason: null } }))).toBe("Absen Pulang");
  });

  it("is null with a reason, without a kind, and before the notice is acknowledged", () => {
    expect(punchLinkLabel(todayOf({ next_action: { kind: "CLOCK_IN", reason: "WINDOW_NOT_OPEN", opens_at: "2027-01-05T01:00:00Z" } }))).toBeNull();
    expect(punchLinkLabel(todayOf({ next_action: { kind: "NONE", reason: null } }))).toBeNull();
    expect(punchLinkLabel(todayOf({ privacy_acknowledged: false }))).toBeNull();
  });
});

describe("displayName", () => {
  it("joins the names and drops a missing last name", () => {
    expect(displayName({ first_name: "Ratna", last_name: "Wulandari" })).toBe("Ratna Wulandari");
    expect(displayName({ first_name: "Ratna", last_name: null })).toBe("Ratna");
    expect(displayName({ first_name: "Ratna", last_name: " " })).toBe("Ratna");
  });
});

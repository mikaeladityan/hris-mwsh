// The geometry of the shift bar (attendance DESIGN.md → Shift bar). It places the instants that the API sends on one line.
// It computes no status and reads no clock: an open period has a start mark and no fill.
import type { AttendancePeriodDTO } from "@/lib/contract-types";

const HOUR_MS = 3_600_000;

export type ShiftBarPeriod = Pick<AttendancePeriodDTO, "planned_start_at" | "planned_end_at" | "effective_in_at" | "effective_out_at">;
/** Percent of the track. */
export type ShiftBarSpan = { left: number; width: number };
export type ShiftBar = {
  planned: ShiftBarSpan;
  /** The recorded hours; `null` until both times exist. */
  recorded: ShiftBarSpan | null;
  /** The start mark of a period without a Clock Out. */
  clockIn: number | null;
};

const instant = (value: string | null | undefined): number | null => {
  const at = value ? Date.parse(value) : Number.NaN;
  return Number.isNaN(at) ? null : at;
};

/** The track runs from one hour before the plan to one hour after it, and wider when a record is outside. */
export function shiftBar(period: ShiftBarPeriod): ShiftBar | null {
  const start = instant(period.planned_start_at);
  const end = instant(period.planned_end_at);
  if (start === null || end === null || end <= start) return null;
  const clockIn = instant(period.effective_in_at);
  const clockOut = instant(period.effective_out_at);

  const from = Math.min(start - HOUR_MS, clockIn ?? start);
  const until = Math.max(end + HOUR_MS, clockIn ?? end, clockOut ?? end);
  const percent = (at: number) => ((at - from) / (until - from)) * 100;
  const span = (a: number, b: number): ShiftBarSpan => ({ left: percent(a), width: percent(b) - percent(a) });

  const complete = clockIn !== null && clockOut !== null && clockOut >= clockIn;
  return {
    planned: span(start, end),
    recorded: complete ? span(clockIn, clockOut) : null,
    clockIn: clockIn !== null && !complete ? percent(clockIn) : null,
  };
}

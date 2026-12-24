// Pure helpers of Beranda (schedule BR64). The server names the action, its reason, and the period; this file only picks what to show.
import { actionBarState } from "@/features/attendance/today.logic";
import type { AuthProfile } from "@/features/auth/auth.schema";
import type { AttendancePeriodDTO, ResponseAttendanceTodayDTO } from "@/lib/contract-types";

/** The period of the shift bar: the one that the server names, else the first open one, else the last one. */
export function homePeriod(today: ResponseAttendanceTodayDTO): AttendancePeriodDTO | null {
  const { periods, next_action: next } = today;
  return (
    periods.find((period) => period.occurrence_no === next.occurrence_no) ??
    periods.find((period) => period.state === "NEXT" || period.state === "IN_PROGRESS") ??
    periods[periods.length - 1] ??
    null
  );
}

/** The text of the punch link, or `null` when the employee cannot punch now. Beranda never shows a disabled button. */
export function punchLinkLabel(today: ResponseAttendanceTodayDTO): string | null {
  const { label, disabled } = actionBarState(today, today.time_zone);
  return disabled ? null : label;
}

export function displayName({ first_name, last_name }: Pick<AuthProfile, "first_name" | "last_name">): string {
  return [first_name, last_name].map((part) => part?.trim()).filter(Boolean).join(" ");
}

import type { ScheduleCalendarEffectDTO, SchedulePlanStatusDTO } from "@/lib/contract-types";

/** The status label of one day of "Jadwal Saya". Every NO_SCHEDULE_MATCH reason shows "Belum ada jadwal" (ui.md → Jadwal Saya, BR6). */
export const PLAN_STATUS_LABELS: Record<SchedulePlanStatusDTO, string> = {
    PLANNED: "Terjadwal",
    DAY_OFF: "Libur",
    NO_SCHEDULE_MATCH: "Belum ada jadwal",
    SCHEDULE_AMBIGUOUS: "Belum ada jadwal",
    SUBSTITUTE_UNDEFINED: "Belum ada jadwal",
};

/** The effect of a calendar day on the work day (BR8). */
export const CALENDAR_EFFECT_LABELS: Record<ScheduleCalendarEffectDTO, string> = {
    OFF: "Libur",
    WORK: "Kerja",
    HALF: "Setengah hari",
};

import type {
    ScheduleCalendarEffectDTO,
    SchedulePatternTypeDTO,
    SchedulePlanStatusDTO,
    ScheduleRosterStatusDTO,
    ScheduleTargetLevelDTO,
    ScheduleValidityStatusDTO,
} from "@/lib/contract-types";

/** The level of an assignment target (BR3). */
export const TARGET_LEVEL_LABELS: Record<ScheduleTargetLevelDTO, string> = {
    COMPANY: "Perusahaan",
    LOCATION: "Lokasi",
    DIVISION: "Divisi",
    POSITION: "Posisi",
    EMPLOYEE_TYPE: "Tipe Karyawan",
    EMPLOYEE: "Karyawan",
};

/** The type of a work pattern (BR1). */
export const PATTERN_TYPE_LABELS: Record<SchedulePatternTypeDTO, string> = {
    FIXED: "Tetap",
    FLEXIBLE: "Fleksibel",
    SHIFT: "Shift",
};

/** The state of a version or an assignment on today's date (the server computes it). */
export const VERSION_STATUS_LABELS: Record<ScheduleValidityStatusDTO, string> = {
    UPCOMING: "Akan Berlaku",
    ACTIVE: "Berlaku",
    ENDED: "Berakhir",
    CANCELLED: "Dibatalkan",
};

export const VERSION_STATUS_STYLES: Record<ScheduleValidityStatusDTO, string> = {
    UPCOMING: "border-info/25 bg-info/10 text-info",
    ACTIVE: "border-success/25 bg-success/10 text-success",
    ENDED: "border-border bg-muted text-muted-foreground",
    CANCELLED: "border-destructive/25 bg-destructive/10 text-destructive",
};

/** The status of a work pattern: the `active` flag. */
export const PATTERN_ACTIVE_LABELS = { true: "Aktif", false: "Nonaktif" } as const;

/** The status label of one day of "Jadwal Saya". Every NO_SCHEDULE_MATCH reason shows "Belum ada jadwal" (ui.md → Jadwal Saya, BR6). */
export const PLAN_STATUS_LABELS: Record<SchedulePlanStatusDTO, string> = {
    PLANNED: "Terjadwal",
    DAY_OFF: "Libur",
    NO_SCHEDULE_MATCH: "Belum ada jadwal",
    SCHEDULE_AMBIGUOUS: "Belum ada jadwal",
    SUBSTITUTE_UNDEFINED: "Belum ada jadwal",
};

/** The state of a roster (UX-Q10: "Konsep", never "Draft"). A board with no roster yet reads as Konsep (BR54). */
export const ROSTER_STATUS_LABELS: Record<ScheduleRosterStatusDTO, string> = {
    DRAFT: "Konsep",
    SUBMITTED: "Diajukan",
    APPROVED: "Disetujui",
    LOCKED: "Terkunci",
};

/** The effect of a calendar day on the work day (BR8). */
export const CALENDAR_EFFECT_LABELS: Record<ScheduleCalendarEffectDTO, string> = {
    OFF: "Libur",
    WORK: "Kerja",
    HALF: "Setengah hari",
};

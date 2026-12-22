import type { ResponseMeScheduleDayDTO, ScheduleCalendarDayDTO, SchedulePlannedWorkDTO } from "@/lib/contract-types";

/** One day of the `GET /api/app/me/schedule` answer. A field that does not apply is null, as the API sends it. */
export const dayOf = (planned: Partial<SchedulePlannedWorkDTO> = {}, calendar_days: ScheduleCalendarDayDTO[] = []): ResponseMeScheduleDayDTO => ({
    planned: {
        work_date: "2026-03-09",
        status: "PLANNED",
        reason: null,
        time_zone: "Asia/Jakarta",
        local_start: "10:00:00",
        local_end: "19:00:00",
        starts_at: "2026-03-09T03:00:00Z",
        ends_at: "2026-03-09T12:00:00Z",
        planned_minutes: 480,
        break_minutes: 60,
        break_paid: false,
        holiday_work: false,
        window_before_minutes: null,
        window_after_minutes: null,
        assignment_id: null,
        pattern_version_id: null,
        roster_entry_id: null,
        roster_id: null,
        revision_no: null,
        calendar_entry_ids: [],
        settings_version_ids: [],
        ...planned,
    },
    roster_status: null,
    calendar_days,
});

/** A day with no plan: every time field is null. */
export const emptyDayOf = (work_date: string, status: SchedulePlannedWorkDTO["status"], reason: SchedulePlannedWorkDTO["reason"] = null) =>
    dayOf({
        work_date,
        status,
        reason,
        time_zone: null,
        local_start: null,
        local_end: null,
        starts_at: null,
        ends_at: null,
        planned_minutes: null,
        break_minutes: null,
        break_paid: null,
    });

import type { ResponseSchedulePatternDTO, ScheduleDayDTO, ScheduleShiftDTO, ScheduleVersionDTO } from "@/lib/contract-types";

export const PATTERN_ID = "11111111-1111-4111-8111-111111111111";
export const COMPANY_ID = "22222222-2222-4222-8222-222222222222";

/** A weekday row of a fixed version: Monday to Friday 09:00 to 17:00, Saturday and Sunday off. Monday is 09:00 to 17:30 with a paid break of 45 minutes. */
export const fixedDays = (): ScheduleDayDTO[] =>
    [1, 2, 3, 4, 5, 6, 7].map((weekday) =>
        weekday >= 6
            ? { weekday, is_day_off: true, start_time: null, end_time: null, earliest_start: null, latest_start: null, core_start: null, core_end: null, min_work_minutes: null, break_minutes: 0, break_paid: false }
            : {
                  weekday,
                  is_day_off: false,
                  start_time: "09:00",
                  end_time: weekday === 1 ? "17:30" : "17:00",
                  earliest_start: null,
                  latest_start: null,
                  core_start: null,
                  core_end: null,
                  min_work_minutes: null,
                  break_minutes: weekday === 1 ? 45 : 60,
                  break_paid: weekday === 1,
              },
    );

export const shiftOf = (over: Partial<ScheduleShiftDTO> = {}): ScheduleShiftDTO => ({
    id: "33333333-3333-4333-8333-333333333333",
    code: "III",
    name: "Shift III",
    start_time: "13:00",
    end_time: "22:00",
    ends_next_day: false,
    break_minutes: 60,
    break_paid: false,
    used: false,
    ...over,
});

export const versionOf = (over: Partial<ScheduleVersionDTO> = {}): ScheduleVersionDTO => ({
    id: "44444444-4444-4444-8444-444444444444",
    version_no: 1,
    valid_from: "2027-01-04",
    valid_until: null,
    status: "ACTIVE",
    substitute_start: null,
    substitute_end: null,
    cancelled_at: null,
    cancel_reason: null,
    row_version: 3,
    days: fixedDays(),
    shifts: [],
    ...over,
});

export const patternOf = (over: Partial<ResponseSchedulePatternDTO> = {}): ResponseSchedulePatternDTO => ({
    id: PATTERN_ID,
    name: "Pola Kerja",
    pattern_type: "FIXED",
    company: { id: COMPANY_ID, name: "PT Maju" },
    active: true,
    versions: [versionOf()],
    created_at: "2026-12-23T03:00:00Z",
    updated_at: "2026-12-23T03:00:00Z",
    ...over,
});

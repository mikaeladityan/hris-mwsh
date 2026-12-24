import type { AttendancePeriodDTO, ResponseAttendanceTodayDTO, ResponseMePrivacyNoticeDTO, ResponseOwnAnnouncementItemDTO } from "@/lib/contract-types";

/** One period of `GET /api/app/attendance/me/today`: 09:00 to 17:30 WIB. */
export const periodOf = (over: Partial<AttendancePeriodDTO> = {}): AttendancePeriodDTO => ({
  occurrence_no: 1,
  planned_start_at: "2027-01-05T02:00:00Z",
  planned_end_at: "2027-01-05T10:30:00Z",
  state: "NEXT",
  break_minutes: 0,
  late_minutes: 0,
  early_leave_minutes: 0,
  ...over,
});

export const todayOf = (over: Partial<ResponseAttendanceTodayDTO> = {}): ResponseAttendanceTodayDTO => ({
  work_date: "2027-01-05",
  time_zone: "Asia/Jakarta",
  work_mode: "WFO",
  location_name: "Office 1",
  zone_state: "READY",
  periods: [periodOf()],
  next_action: { kind: "CLOCK_IN", occurrence_no: 1, reason: null },
  break: { open: false, total_minutes: 0, allowance_minutes: 60, over_minutes: 0 },
  max_accuracy_m: 50,
  privacy_acknowledged: true,
  ...over,
});

/** 07:00 to 11:00 and 17:00 to 21:00 WIB. */
export const splitPeriods = (first: AttendancePeriodDTO["state"], second: AttendancePeriodDTO["state"]): AttendancePeriodDTO[] => [
  periodOf({ planned_start_at: "2027-01-05T00:00:00Z", planned_end_at: "2027-01-05T04:00:00Z", state: first }),
  periodOf({ occurrence_no: 2, planned_start_at: "2027-01-05T10:00:00Z", planned_end_at: "2027-01-05T14:00:00Z", state: second }),
];

export const noticeOf = (over: Partial<ResponseMePrivacyNoticeDTO> = {}): ResponseMePrivacyNoticeDTO => ({
  applicable: true,
  required: true,
  compliant: true,
  grace_ends_on: null,
  required_version_id: null,
  version: null,
  acknowledged_at: null,
  ...over,
});

export const announcementOf = (over: Partial<ResponseOwnAnnouncementItemDTO> = {}): ResponseOwnAnnouncementItemDTO => ({
  id: "a-1",
  version_id: "v-1",
  version_number: 1,
  title: "Aturan jam masuk gudang",
  due_date: "2027-01-10",
  overdue: false,
  status: "PUBLISHED",
  published_at: "2027-01-04T01:00:00Z",
  ack_required: true,
  pending: true,
  acknowledged_at: null,
  ...over,
});

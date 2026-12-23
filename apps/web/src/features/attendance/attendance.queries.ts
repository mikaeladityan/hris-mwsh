import { queryOptions } from "@tanstack/react-query";
import type {
  QueryAttendanceAnomalyListDTO,
  QueryAttendanceCorrectionReportDTO,
  QueryAttendanceEmployeeLookupDTO,
  QueryAttendanceExportDTO,
  QueryAttendanceGeofenceExceptionListDTO,
  QueryAttendanceGeofenceListDTO,
  QueryAttendanceMyHistoryDTO,
  QueryAttendanceRecordListDTO,
} from "@/lib/contract-types";
import * as attendanceService from "./attendance.service";

export const ATTENDANCE_KEY = ["attendance"] as const;

/** The page size of every HR list: paged, 25 per page (`attendance/ui.md` → List loading mode, user answer Q12). */
export const ATTENDANCE_PAGE_SIZE = 25;

/** Stale times of `attendance/ui.md` → List loading mode. */
export const ATTENDANCE_STALE_TIME = {
  records: 30_000,
  anomalies: 30_000,
  geofences: 60_000,
  exceptions: 60_000,
  corrections: 60_000,
  history: 30_000,
} as const;

// Every read is scoped to the account: the key carries the signed-in account id, so a cache never crosses accounts (FS02).
export const attendanceQueries = {
  /** The state of the day and the button change at each punch, so the read never reuses an old answer. */
  today: (accountScope: string) =>
    queryOptions({
      queryKey: [...ATTENDANCE_KEY, accountScope, "today"] as const,
      queryFn: attendanceService.today,
      staleTime: 0,
    }),
  /** One month list, no paging (decision D2). */
  myHistory: (accountScope: string, query: QueryAttendanceMyHistoryDTO = {}) =>
    queryOptions({
      queryKey: [...ATTENDANCE_KEY, accountScope, "my-history", query] as const,
      queryFn: () => attendanceService.myHistory(query),
      staleTime: ATTENDANCE_STALE_TIME.history,
    }),
  /** A presigned URL lives 60 s (BR47): it is never reused. */
  myEvidence: (accountScope: string, punchId: string) =>
    queryOptions({
      queryKey: [...ATTENDANCE_KEY, accountScope, "my-evidence", punchId] as const,
      queryFn: () => attendanceService.myPunchEvidence(punchId),
      staleTime: 0,
    }),
  records: (accountScope: string, query: QueryAttendanceRecordListDTO = {}) =>
    queryOptions({
      queryKey: [...ATTENDANCE_KEY, accountScope, "records", query] as const,
      queryFn: () => attendanceService.listRecords({ ...query, take: query.take ?? ATTENDANCE_PAGE_SIZE }),
      staleTime: ATTENDANCE_STALE_TIME.records,
    }),
  record: (accountScope: string, id: string) =>
    queryOptions({
      queryKey: [...ATTENDANCE_KEY, accountScope, "record", id] as const,
      queryFn: () => attendanceService.recordDetail(id),
      staleTime: ATTENDANCE_STALE_TIME.records,
    }),
  /** Opening the evidence writes an activity line (BR27): the read never reuses an old answer. */
  recordEvidence: (accountScope: string, id: string) =>
    queryOptions({
      queryKey: [...ATTENDANCE_KEY, accountScope, "record-evidence", id] as const,
      queryFn: () => attendanceService.recordEvidence(id),
      staleTime: 0,
    }),
  anomalies: (accountScope: string, query: QueryAttendanceAnomalyListDTO = {}) =>
    queryOptions({
      queryKey: [...ATTENDANCE_KEY, accountScope, "anomalies", query] as const,
      queryFn: () => attendanceService.listAnomalies({ ...query, take: query.take ?? ATTENDANCE_PAGE_SIZE }),
      staleTime: ATTENDANCE_STALE_TIME.anomalies,
    }),
  /** The sidebar count: one row, the total is the number (ui.md → Antrean Anomali). */
  anomalyCount: (accountScope: string) =>
    queryOptions({
      queryKey: [...ATTENDANCE_KEY, accountScope, "anomaly-count"] as const,
      queryFn: () => attendanceService.listAnomalies({ take: 1 }),
      staleTime: ATTENDANCE_STALE_TIME.anomalies,
    }),
  employeeLookup: (accountScope: string, query: QueryAttendanceEmployeeLookupDTO) =>
    queryOptions({
      queryKey: [...ATTENDANCE_KEY, accountScope, "employee-lookup", query] as const,
      queryFn: () => attendanceService.lookupEmployees(query),
      staleTime: ATTENDANCE_STALE_TIME.records,
    }),
  geofences: (accountScope: string, query: QueryAttendanceGeofenceListDTO = {}) =>
    queryOptions({
      queryKey: [...ATTENDANCE_KEY, accountScope, "geofences", query] as const,
      queryFn: () => attendanceService.listGeofences({ ...query, take: query.take ?? ATTENDANCE_PAGE_SIZE }),
      staleTime: ATTENDANCE_STALE_TIME.geofences,
    }),
  geofenceLocation: (accountScope: string, locationId: string) =>
    queryOptions({
      queryKey: [...ATTENDANCE_KEY, accountScope, "geofence-location", locationId] as const,
      queryFn: () => attendanceService.geofenceLocation(locationId),
      staleTime: ATTENDANCE_STALE_TIME.geofences,
    }),
  exceptions: (accountScope: string, query: QueryAttendanceGeofenceExceptionListDTO = {}) =>
    queryOptions({
      queryKey: [...ATTENDANCE_KEY, accountScope, "exceptions", query] as const,
      queryFn: () => attendanceService.listGeofenceExceptions({ ...query, take: query.take ?? ATTENDANCE_PAGE_SIZE }),
      staleTime: ATTENDANCE_STALE_TIME.exceptions,
    }),
  /** The print data is a data pull (S18): it always reads fresh. */
  exportPrint: (accountScope: string, query: QueryAttendanceExportDTO) =>
    queryOptions({
      queryKey: [...ATTENDANCE_KEY, accountScope, "export-print", query] as const,
      queryFn: () => attendanceService.exportPrint(query),
      staleTime: 0,
    }),
  correctionReport: (accountScope: string, query: QueryAttendanceCorrectionReportDTO = {}) =>
    queryOptions({
      queryKey: [...ATTENDANCE_KEY, accountScope, "correction-report", query] as const,
      queryFn: () => attendanceService.correctionReport({ ...query, take: query.take ?? ATTENDANCE_PAGE_SIZE }),
      staleTime: ATTENDANCE_STALE_TIME.corrections,
    }),
};

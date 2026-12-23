import { skipToken, useQuery } from "@tanstack/react-query";
import { useAtomValue } from "jotai";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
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
import { PERMISSIONS } from "@/shared/permissions";
import type { SidebarGroupConfig } from "@/components/layout/sidebar.config";
import { withAnomalyBadge } from "./anomaly-badge";
import { attendanceQueries } from "./attendance.queries";

// Each read waits for the signed-in account and, for an HR read, for its key (L073). The API `RequirePerm` stays the
// authority; the gate only keeps a read from firing when it can only answer 403. An employee read needs no key: the API
// reads the employee from the token (S01 exception).

// ── READ — employee, own rows ─────────────────────────────────────────────────
export function useAttendanceToday() {
  const user = useAtomValue(currentUserAtom);
  const options = attendanceQueries.today(user?.id ?? "");
  return useQuery({ ...options, queryFn: user ? options.queryFn : skipToken });
}

export function useMyAttendanceHistory(query: QueryAttendanceMyHistoryDTO = {}) {
  const user = useAtomValue(currentUserAtom);
  const options = attendanceQueries.myHistory(user?.id ?? "", query);
  return useQuery({ ...options, queryFn: user ? options.queryFn : skipToken });
}

/** The own selfie and point of one punch. It runs only for the punch that the screen opened (the URL lives 60 s). */
export function useMyPunchEvidence(punchId: string | undefined) {
  const user = useAtomValue(currentUserAtom);
  const options = attendanceQueries.myEvidence(user?.id ?? "", punchId ?? "");
  return useQuery({ ...options, queryFn: user && punchId ? options.queryFn : skipToken });
}

// ── READ — HR and managers ────────────────────────────────────────────────────
export function useAttendanceRecords(query: QueryAttendanceRecordListDTO) {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = attendanceQueries.records(user?.id ?? "", query);
  return useQuery({ ...options, queryFn: user && has(PERMISSIONS.attendance.read) ? options.queryFn : skipToken });
}

export function useAttendanceRecord(id: string | undefined) {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = attendanceQueries.record(user?.id ?? "", id ?? "");
  return useQuery({ ...options, queryFn: id && user && has(PERMISSIONS.attendance.read) ? options.queryFn : skipToken });
}

/** The evidence of a record. `open` is true only after `Lihat Bukti`: opening it writes an activity line (BR27). */
export function useAttendanceRecordEvidence(id: string | undefined, open: boolean) {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = attendanceQueries.recordEvidence(user?.id ?? "", id ?? "");
  return useQuery({
    ...options,
    queryFn: id && open && user && has(PERMISSIONS.attendance.evidenceRead) ? options.queryFn : skipToken,
  });
}

export function useAttendanceAnomalies(query: QueryAttendanceAnomalyListDTO) {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = attendanceQueries.anomalies(user?.id ?? "", query);
  return useQuery({ ...options, queryFn: user && has(PERMISSIONS.attendance.read) ? options.queryFn : skipToken });
}

/** The count of the sidebar item. */
export function useAttendanceAnomalyCount() {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = attendanceQueries.anomalyCount(user?.id ?? "");
  return useQuery({ ...options, queryFn: user && has(PERMISSIONS.attendance.read) ? options.queryFn : skipToken });
}

/**
 * The sidebar with the count on the item "Antrean Anomali": the `total` of the one-row read, taken from the Query cache at
 * the place where the sidebar renders. Nothing is copied into an atom or an effect (FT05, FT07). UX only: the API scopes
 * the rows, and a failed read or a count of zero leaves the groups as they were.
 */
export function useAnomalySidebarBadge(groups: SidebarGroupConfig[]): SidebarGroupConfig[] {
  const count = useAttendanceAnomalyCount().data?.total ?? 0;
  return withAnomalyBadge(groups, count);
}

export function useAttendanceEmployeeLookup(query: QueryAttendanceEmployeeLookupDTO) {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = attendanceQueries.employeeLookup(user?.id ?? "", query);
  return useQuery({ ...options, queryFn: user && has(PERMISSIONS.attendance.read) ? options.queryFn : skipToken });
}

export function useAttendanceGeofences(query: QueryAttendanceGeofenceListDTO) {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = attendanceQueries.geofences(user?.id ?? "", query);
  return useQuery({ ...options, queryFn: user && has(PERMISSIONS.attendance.geofenceManage) ? options.queryFn : skipToken });
}

export function useAttendanceGeofenceLocation(locationId: string | undefined) {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = attendanceQueries.geofenceLocation(user?.id ?? "", locationId ?? "");
  return useQuery({
    ...options,
    queryFn: locationId && user && has(PERMISSIONS.attendance.geofenceManage) ? options.queryFn : skipToken,
  });
}

export function useAttendanceGeofenceExceptions(query: QueryAttendanceGeofenceExceptionListDTO) {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = attendanceQueries.exceptions(user?.id ?? "", query);
  return useQuery({ ...options, queryFn: user && has(PERMISSIONS.attendance.geofenceManage) ? options.queryFn : skipToken });
}

/** The print data runs only when the page asks for it (`enabled` of the print button). */
export function useAttendanceExportPrint(query: QueryAttendanceExportDTO | undefined) {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = attendanceQueries.exportPrint(user?.id ?? "", query ?? { from: "", until: "" });
  return useQuery({ ...options, queryFn: query && user && has(PERMISSIONS.attendance.export) ? options.queryFn : skipToken });
}

export function useAttendanceCorrectionReport(query: QueryAttendanceCorrectionReportDTO) {
  const user = useAtomValue(currentUserAtom);
  const { has } = usePermissions();
  const options = attendanceQueries.correctionReport(user?.id ?? "", query);
  return useQuery({ ...options, queryFn: user && has(PERMISSIONS.attendance.auditRead) ? options.queryFn : skipToken });
}

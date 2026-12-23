import { useMemo } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import {
  defaultAnomalyRange,
  type AnomaliesSearch,
  type CorrectionsReportSearch,
  type ExceptionsSearch,
  type GeofencesSearch,
  type RecordsSearch,
} from "./attendance.search";
import { ATTENDANCE_PAGE_SIZE } from "./attendance.queries";
import { currentMonth } from "./history.logic";

// URL state of the HR lists (FD04). `useSearch` resolves `from` against the route ID (group included); `useNavigate`
// against the full path (group stripped). A filter change resets `page` to 1. The default of a list is a query default,
// never written into the URL until the user changes it.

// ── /attendance/anomalies ─────────────────────────────────────────────────────
export function useAnomaliesListState() {
  const navigate = useNavigate({ from: "/attendance/anomalies/" });
  const search = useSearch({ from: "/(application)/attendance/anomalies/" });
  const patch = (next: Partial<AnomaliesSearch>) =>
    void navigate({ search: (prev: AnomaliesSearch) => ({ ...prev, ...next }) });
  const queryParams = useMemo(() => {
    // The default range is the last 7 days (ui.md → List state in the URL). It never goes into the URL until the user picks one.
    const range = defaultAnomalyRange(Date.now());
    return {
      kind: search.kind,
      division_id: search.division_id,
      from: search.from ?? range.from,
      until: search.until ?? range.until,
      page: search.page ?? 1,
      take: ATTENDANCE_PAGE_SIZE,
    };
  }, [search]);
  return {
    queryParams,
    page: queryParams.page,
    take: queryParams.take,
    setPage: (page: number) => patch({ page }),
    setKind: (kind?: AnomaliesSearch["kind"]) => patch({ kind, page: 1 }),
    setDivision: (division_id?: string) => patch({ division_id, page: 1 }),
    setRange: (from?: string, until?: string) => patch({ from, until, page: 1 }),
    reset: () => patch({ kind: undefined, division_id: undefined, from: undefined, until: undefined, page: 1 }),
  };
}

// ── /attendance/geofences ─────────────────────────────────────────────────────
export function useGeofencesListState() {
  const navigate = useNavigate({ from: "/attendance/geofences/" });
  const search = useSearch({ from: "/(application)/attendance/geofences/" });
  const patch = (next: Partial<GeofencesSearch>) =>
    void navigate({ search: (prev: GeofencesSearch) => ({ ...prev, ...next }) });
  const queryParams = useMemo(
    () => ({ company_id: search.company_id, page: search.page ?? 1, take: ATTENDANCE_PAGE_SIZE }),
    [search],
  );
  return {
    queryParams,
    page: queryParams.page,
    take: queryParams.take,
    setPage: (page: number) => patch({ page }),
    setCompany: (company_id?: string) => patch({ company_id, page: 1 }),
  };
}

// ── /attendance/geofence-exceptions ───────────────────────────────────────────
export function useExceptionsListState() {
  const navigate = useNavigate({ from: "/attendance/geofence-exceptions/" });
  const search = useSearch({ from: "/(application)/attendance/geofence-exceptions/" });
  const patch = (next: Partial<ExceptionsSearch>) =>
    void navigate({ search: (prev: ExceptionsSearch) => ({ ...prev, ...next }) });
  // The default list shows the active exceptions (ui.md → List state in the URL).
  const queryParams = useMemo(
    () => ({ employee_id: search.employee_id, status: search.status ?? ("ACTIVE" as const), page: search.page ?? 1, take: ATTENDANCE_PAGE_SIZE }),
    [search],
  );
  return {
    queryParams,
    page: queryParams.page,
    take: queryParams.take,
    setPage: (page: number) => patch({ page }),
    setEmployee: (employee_id?: string) => patch({ employee_id, page: 1 }),
    setStatus: (status?: ExceptionsSearch["status"]) => patch({ status, page: 1 }),
  };
}

// ── /attendance/reports/corrections ───────────────────────────────────────────
export function useCorrectionsReportListState() {
  const navigate = useNavigate({ from: "/attendance/reports/corrections" });
  const search = useSearch({ from: "/(application)/attendance/reports/corrections" });
  const patch = (next: Partial<CorrectionsReportSearch>) =>
    void navigate({ search: (prev: CorrectionsReportSearch) => ({ ...prev, ...next }) });
  const queryParams = useMemo(
    () => ({ month: search.month ?? currentMonth(Date.now()), page: search.page ?? 1, take: ATTENDANCE_PAGE_SIZE }),
    [search],
  );
  return {
    queryParams,
    page: queryParams.page,
    take: queryParams.take,
    setPage: (page: number) => patch({ page }),
    setMonth: (month: string) => patch({ month, page: 1 }),
  };
}

// ── /attendance/records ───────────────────────────────────────────────────────
export function useRecordsListState() {
  const navigate = useNavigate({ from: "/attendance/records/" });
  const search = useSearch({ from: "/(application)/attendance/records/" });
  const patch = (next: Partial<RecordsSearch>) =>
    void navigate({ search: (prev: RecordsSearch) => ({ ...prev, ...next }) });
  const queryParams = useMemo(
    () => ({
      month: search.month ?? currentMonth(Date.now()),
      employee_id: search.employee_id,
      division_id: search.division_id,
      work_mode: search.work_mode,
      location_id: search.location_id,
      sortBy: search.sortBy,
      sortOrder: search.sortOrder,
      page: search.page ?? 1,
      take: ATTENDANCE_PAGE_SIZE,
    }),
    [search],
  );
  return {
    queryParams,
    page: queryParams.page,
    take: queryParams.take,
    setPage: (page: number) => patch({ page }),
    setMonth: (month: string) => patch({ month, page: 1 }),
    setEmployee: (employee_id?: string) => patch({ employee_id, page: 1 }),
    setDivision: (division_id?: string) => patch({ division_id, page: 1 }),
    setWorkMode: (work_mode?: RecordsSearch["work_mode"]) => patch({ work_mode, page: 1 }),
    setLocation: (location_id?: string) => patch({ location_id, page: 1 }),
    setSort: (sortBy: RecordsSearch["sortBy"], sortOrder: RecordsSearch["sortOrder"]) => patch({ sortBy, sortOrder, page: 1 }),
    reset: () => patch({ employee_id: undefined, division_id: undefined, work_mode: undefined, location_id: undefined, page: 1 }),
  };
}

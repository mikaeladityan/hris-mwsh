import { useMemo } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import type { RecordsSearch } from "./attendance.search";
import { ATTENDANCE_PAGE_SIZE } from "./attendance.queries";
import { currentMonth } from "./history.logic";

// URL state of the HR lists (FD04). `useSearch` resolves `from` against the route ID (group included); `useNavigate`
// against the full path (group stripped). A filter change resets `page` to 1. The default of a list is a query default,
// never written into the URL until the user changes it.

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

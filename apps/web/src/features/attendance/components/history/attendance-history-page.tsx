import { useNavigate, useSearch } from "@tanstack/react-router";
import { usePageTitle } from "@/components/providers/page-title";
import { clampMonth, currentMonth } from "@/features/attendance/history.logic";
import { useMyAttendanceHistory } from "@/features/attendance/use.attendance";
import { HistoryView } from "./history-view";

// `useSearch` resolves `from` against the route ID (group included); `useNavigate` against the full path (group stripped).
const ROUTE_ID = "/(employee)/me/attendance/history";
const ROUTE_PATH = "/me/attendance/history";

/** The route component: it reads the month from the URL and hands everything else to the view (FD04). */
export function AttendanceHistoryPage() {
  usePageTitle("Riwayat Absensi");
  const search = useSearch({ from: ROUTE_ID });
  const navigate = useNavigate({ from: ROUTE_PATH });
  const maxMonth = currentMonth(Date.now());
  // A month that has not begun is clamped here, before the read and before the view (`YYYY-MM` sorts as text).
  const month = clampMonth(search.month ?? maxMonth, maxMonth);
  // The default month is the current month: the server answers the same month when the URL has none.
  const { data, isLoading, isError, refetch } = useMyAttendanceHistory({ month });
  return (
    <HistoryView
      month={month}
      maxMonth={maxMonth}
      data={data}
      isLoading={isLoading}
      isError={isError}
      onRetry={() => void refetch()}
      onMonthChange={(next) => void navigate({ search: { month: next }, replace: true })}
    />
  );
}

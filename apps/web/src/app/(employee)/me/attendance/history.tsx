import { createFileRoute } from "@tanstack/react-router";
import { currentUserAtom } from "@/features/auth/auth.store";
import { attendanceQueries } from "@/features/attendance/attendance.queries";
import { AttendanceHistoryPage } from "@/features/attendance/components/history/attendance-history-page";
import { clampMonth, currentMonth } from "@/features/attendance/history.logic";
import { parseHistorySearch } from "@/features/attendance/history.search";
import { startQuery } from "@/lib/loader-prefetch";

// Authenticated-only (S01 self-service): own month only. No permission guard; the API reads the employee from the token.
export const Route = createFileRoute("/(employee)/me/attendance/history")({
  validateSearch: parseHistorySearch,
  loaderDeps: ({ search }) => ({ month: search.month }),
  loader: ({ context, deps }) => {
    // The list never waits: the page shows the loading and error state. Skipped while `/me` has not loaded.
    const user = context.store.get(currentUserAtom);
    if (user) startQuery(context.queryClient, attendanceQueries.myHistory(user.id, { month: clampMonth(deps.month ?? currentMonth(Date.now()), currentMonth(Date.now())) }));
  },
  component: AttendanceHistoryPage,
});

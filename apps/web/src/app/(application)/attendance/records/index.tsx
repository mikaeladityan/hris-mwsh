import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { ATTENDANCE_PAGE_SIZE, attendanceQueries } from "@/features/attendance/attendance.queries";
import { parseRecordsSearch } from "@/features/attendance/attendance.search";
import { RecordsList } from "@/features/attendance/components/records/records-list";
import { currentMonth } from "@/features/attendance/history.logic";
import { currentUserAtom } from "@/features/auth/auth.store";
import { requirePermission } from "@/features/auth/require-permission";
import { startQuery } from "@/lib/loader-prefetch";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/attendance/records/")({
  validateSearch: parseRecordsSearch,
  loaderDeps: ({ search }) => ({ search }),
  // The list never waits: the table shows the loading and error state. Skipped while `/me` has not loaded.
  loader: ({ context, deps }) => {
    const user = context.store.get(currentUserAtom);
    if (!user) return;
    const { search } = deps;
    startQuery(
      context.queryClient,
      attendanceQueries.records(user.id, { ...search, month: search.month ?? currentMonth(Date.now()), page: search.page ?? 1, take: ATTENDANCE_PAGE_SIZE }),
    );
  },
  // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
  beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.attendance.read),
  component: RecordsList,
});

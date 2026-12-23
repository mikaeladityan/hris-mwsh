import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { ATTENDANCE_PAGE_SIZE, attendanceQueries } from "@/features/attendance/attendance.queries";
import { parseExceptionsSearch } from "@/features/attendance/attendance.search";
import { ExceptionsList } from "@/features/attendance/components/geofence/exceptions-list";
import { currentUserAtom } from "@/features/auth/auth.store";
import { requirePermission } from "@/features/auth/require-permission";
import { startQuery } from "@/lib/loader-prefetch";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/attendance/geofence-exceptions/")({
  validateSearch: parseExceptionsSearch,
  loaderDeps: ({ search }) => ({ search }),
  // The list never waits: the table shows the loading and error state. Skipped while `/me` has not loaded.
  loader: ({ context, deps }) => {
    const user = context.store.get(currentUserAtom);
    if (user) {
      const { search } = deps;
      startQuery(context.queryClient, attendanceQueries.exceptions(user.id, { ...search, status: search.status ?? "ACTIVE", page: search.page ?? 1, take: ATTENDANCE_PAGE_SIZE }));
    }
  },
  beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.attendance.geofenceManage),
  component: ExceptionsList,
});

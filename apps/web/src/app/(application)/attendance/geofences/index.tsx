import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { ATTENDANCE_PAGE_SIZE, attendanceQueries } from "@/features/attendance/attendance.queries";
import { parseGeofencesSearch } from "@/features/attendance/attendance.search";
import { GeofenceList } from "@/features/attendance/components/geofence/geofence-list";
import { currentUserAtom } from "@/features/auth/auth.store";
import { requirePermission } from "@/features/auth/require-permission";
import { startQuery } from "@/lib/loader-prefetch";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/attendance/geofences/")({
  validateSearch: parseGeofencesSearch,
  loaderDeps: ({ search }) => ({ search }),
  // The list never waits: the table shows the loading and error state. Skipped while `/me` has not loaded.
  loader: ({ context, deps }) => {
    const user = context.store.get(currentUserAtom);
    if (user) {
      startQuery(context.queryClient, attendanceQueries.geofences(user.id, { ...deps.search, page: deps.search.page ?? 1, take: ATTENDANCE_PAGE_SIZE }));
    }
  },
  beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.attendance.geofenceManage),
  component: GeofenceList,
});

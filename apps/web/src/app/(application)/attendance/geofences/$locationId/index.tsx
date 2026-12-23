import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { attendanceQueries } from "@/features/attendance/attendance.queries";
import { GeofenceDetailRoute } from "@/features/attendance/components/geofence/geofence-routes";
import { currentUserAtom } from "@/features/auth/auth.store";
import { requirePermission } from "@/features/auth/require-permission";
import { startQuery } from "@/lib/loader-prefetch";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/attendance/geofences/$locationId/")({
  loader: ({ context, params }) => {
    const user = context.store.get(currentUserAtom);
    if (user) startQuery(context.queryClient, attendanceQueries.geofenceLocation(user.id, params.locationId));
  },
  beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.attendance.geofenceManage),
  component: GeofenceDetailRoute,
});

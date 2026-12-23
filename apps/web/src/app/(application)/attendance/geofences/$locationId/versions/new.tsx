import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { GeofenceVersionRoute } from "@/features/attendance/components/geofence/geofence-routes";
import { requirePermission } from "@/features/auth/require-permission";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/attendance/geofences/$locationId/versions/new")({
  beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.attendance.geofenceManage),
  component: GeofenceVersionRoute,
});

import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { attendanceQueries } from "@/features/attendance/attendance.queries";
import { RecordDetailRoute } from "@/features/attendance/components/records/record-detail-route";
import { currentUserAtom } from "@/features/auth/auth.store";
import { requirePermission } from "@/features/auth/require-permission";
import { startQuery } from "@/lib/loader-prefetch";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/attendance/records/$id")({
  loader: ({ context, params }) => {
    const user = context.store.get(currentUserAtom);
    if (user) startQuery(context.queryClient, attendanceQueries.record(user.id, params.id));
  },
  beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.attendance.read),
  component: RecordDetailRoute,
});

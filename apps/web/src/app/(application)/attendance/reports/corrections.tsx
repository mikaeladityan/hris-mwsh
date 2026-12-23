import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { PERMISSIONS } from "@/shared/permissions";

// Route shell (T22): the guard only. The report arrives with T30.
export const Route = createFileRoute("/(application)/attendance/reports/corrections")({
  beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.attendance.auditRead),
});

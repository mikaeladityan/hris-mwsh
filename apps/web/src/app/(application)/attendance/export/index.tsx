import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { ExportPage } from "@/features/attendance/components/export/export-page";
import { requirePermission } from "@/features/auth/require-permission";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/attendance/export/")({
  beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.attendance.export),
  component: ExportPage,
});

import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { PERMISSIONS } from "@/shared/permissions";

// Route shell (T22): the guard only. The object page arrives with T27.
export const Route = createFileRoute("/(application)/attendance/records/$id")({
  beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.attendance.read),
});

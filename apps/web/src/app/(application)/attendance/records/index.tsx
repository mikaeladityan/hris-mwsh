import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { PERMISSIONS } from "@/shared/permissions";

// Route shell (T22): the guard only. The list screen, its search schema, and its loader arrive with T27.
export const Route = createFileRoute("/(application)/attendance/records/")({
  // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
  beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.attendance.read),
});

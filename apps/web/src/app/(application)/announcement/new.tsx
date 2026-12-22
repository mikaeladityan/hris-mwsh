import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { AnnouncementCreate } from "@/features/announcement/components/announcement-create";
import { requirePermission } from "@/features/auth/require-permission";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/announcement/new")({
  // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
  beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.announcement.manage),
  component: AnnouncementCreateRoute,
});

function AnnouncementCreateRoute() {
  return <AnnouncementCreate />;
}

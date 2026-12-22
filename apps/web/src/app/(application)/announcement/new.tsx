import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { usePageTitle } from "@/components/providers/page-title";
import { requirePermission } from "@/features/auth/require-permission";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/announcement/new")({
  // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
  beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.announcement.manage),
  component: AnnouncementCreateRoute,
});

// Shell only: the form component of T29 replaces this body.
function AnnouncementCreateRoute() {
  usePageTitle("Buat Pengumuman");
  return null;
}

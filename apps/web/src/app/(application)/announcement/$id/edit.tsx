import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { usePageTitle } from "@/components/providers/page-title";
import { announcementEditSearch } from "@/features/announcement/announcement.search";
import { requirePermission } from "@/features/auth/require-permission";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/announcement/$id/edit")({
  validateSearch: (search) => parseListSearch(announcementEditSearch, search),
  // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
  beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.announcement.manage),
  component: AnnouncementEditRoute,
});

// Shell only: the form component of T29 replaces this body.
function AnnouncementEditRoute() {
  usePageTitle("Ubah Pengumuman");
  return null;
}

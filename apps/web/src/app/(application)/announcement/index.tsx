import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { usePageTitle } from "@/components/providers/page-title";
import { announcementListSearch } from "@/features/announcement/announcement.search";
import { requirePermission } from "@/features/auth/require-permission";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/announcement/")({
  validateSearch: (search) => parseListSearch(announcementListSearch, search),
  // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
  beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.announcement.read),
  component: AnnouncementListRoute,
});

// Shell only: the list component of T28 replaces this body.
function AnnouncementListRoute() {
  usePageTitle("Pengumuman");
  return null;
}

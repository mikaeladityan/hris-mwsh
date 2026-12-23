import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { AnnouncementEdit } from "@/features/announcement/components/announcement-edit";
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

function AnnouncementEditRoute() {
  const { id } = Route.useParams();
  const { version } = Route.useSearch();
  return <AnnouncementEdit id={id} version={version} />;
}

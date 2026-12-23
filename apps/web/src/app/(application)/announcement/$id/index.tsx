import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { AnnouncementDetail } from "@/features/announcement/components/announcement-detail";
import { announcementDetailSearch } from "@/features/announcement/announcement.search";
import { requirePermission } from "@/features/auth/require-permission";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";

// The shown version and the filter and page of the recipient table live in the URL (FD04).
export const Route = createFileRoute("/(application)/announcement/$id/")({
  validateSearch: (search) => parseListSearch(announcementDetailSearch, search),
  // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
  beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.announcement.read),
  component: AnnouncementDetailRoute,
});

function AnnouncementDetailRoute() {
  const { id } = Route.useParams();
  return <AnnouncementDetail id={id} />;
}

import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { announcementQueries } from "@/features/announcement/announcement.queries";
import { announcementListSearch } from "@/features/announcement/announcement.search";
import { AnnouncementList } from "@/features/announcement/components/announcement-list";
import { currentUserAtom } from "@/features/auth/auth.store";
import { requirePermission } from "@/features/auth/require-permission";
import { startQuery } from "@/lib/loader-prefetch";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/announcement/")({
  validateSearch: (search) => parseListSearch(announcementListSearch, search),
  loaderDeps: ({ search }) => ({ search }),
  // The list never waits: the table shows the loading and error state. Skipped while `/me` has not loaded.
  loader: ({ context, deps }) => {
    const user = context.store.get(currentUserAtom);
    if (user) startQuery(context.queryClient, announcementQueries.list(user.id, deps.search));
  },
  // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
  beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.announcement.read),
  component: AnnouncementList,
});

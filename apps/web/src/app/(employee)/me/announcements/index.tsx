import { createFileRoute } from "@tanstack/react-router";
import { ownAnnouncementQueries } from "@/features/me/announcement/announcement.queries";
import { OwnAnnouncementList } from "@/features/me/announcement/components/own-announcement-list";
import { startInfiniteQuery } from "@/lib/loader-prefetch";

// Authenticated-only (S01 self-service): every account reads its own announcements. No `requirePermission`; the API
// scopes the call to the token. The list has no URL state: the cursor never goes into the URL (FS11).
export const Route = createFileRoute("/(employee)/me/announcements/")({
    loader: ({ context }) => startInfiniteQuery(context.queryClient, ownAnnouncementQueries.feed()),
    component: OwnAnnouncementList,
});

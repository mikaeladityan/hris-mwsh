import { createFileRoute } from "@tanstack/react-router";
import { ownAnnouncementQueries } from "@/features/me/announcement/announcement.queries";
import { OwnAnnouncementList } from "@/features/me/announcement/components/own-announcement-list";
import { startInfiniteQuery } from "@/lib/loader-prefetch";

// Authenticated-only (S01 self-service): every account reads its own announcements. No `requirePermission`; the API
// scopes the call to the token. The list has no URL state (ui.md → List state in the URL): the cursor is opaque and
// only the API builds it, so the page keeps it in the query state and never in the URL.
export const Route = createFileRoute("/(employee)/me/announcements/")({
    loader: ({ context }) => startInfiniteQuery(context.queryClient, ownAnnouncementQueries.feed()),
    component: OwnAnnouncementList,
});

import { createFileRoute } from "@tanstack/react-router";
import { ownAnnouncementQueries } from "@/features/me/announcement/announcement.queries";
import { OwnAnnouncementDetail } from "@/features/me/announcement/components/own-announcement-detail";
import { startQuery } from "@/lib/loader-prefetch";

// Authenticated-only (S01 self-service): the API scopes the read to the own recipient row. A foreign or unknown id is a 404
// that the page shows as its not-found state (AC32).
export const Route = createFileRoute("/(employee)/me/announcements/$id")({
    loader: ({ context, params }) => startQuery(context.queryClient, ownAnnouncementQueries.detail(params.id)),
    component: OwnAnnouncementRoute,
});

function OwnAnnouncementRoute() {
    const { id } = Route.useParams();
    return <OwnAnnouncementDetail id={id} />;
}

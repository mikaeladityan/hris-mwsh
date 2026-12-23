import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { notificationQueries } from "@/features/me/notification/notification.queries";
import { QueryNotificationPageSchema } from "@/features/me/notification/notification.search";
import { NotificationPage } from "@/features/me/notification/components/notification-page";
import { parseListSearch } from "@/lib/list-search";
import { startQuery } from "@/lib/loader-prefetch";

// Authenticated-only (S01 self-service): every account reads its own notifications. Paged 25, page in the URL (FD04).
export const Route = createFileRoute("/(employee)/me/notifications")({
    validateSearch: (search) => parseListSearch(QueryNotificationPageSchema, search),
    loaderDeps: ({ search }) => ({ page: search.page }),
    loader: ({ context, deps }) => startQuery(context.queryClient, notificationQueries.page(deps.page)),
    component: NotificationsRoute,
});

function NotificationsRoute() {
    const { page } = Route.useSearch();
    const navigate = useNavigate({ from: Route.fullPath });
    return <NotificationPage page={page} onPageChange={(next) => void navigate({ search: { page: next } })} />;
}

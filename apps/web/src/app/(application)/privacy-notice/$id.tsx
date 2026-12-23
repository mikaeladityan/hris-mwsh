import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { NoticeDetail } from "@/features/privacy-notice/components/notice-detail";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/privacy-notice/$id")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.privacyNotice.read),
    component: NoticeDetailRoute,
});

function NoticeDetailRoute() {
    const { id } = Route.useParams();
    return <NoticeDetail id={id} />;
}

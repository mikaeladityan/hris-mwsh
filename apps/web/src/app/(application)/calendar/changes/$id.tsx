import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { ChangeDetail } from "@/features/calendar/components/change-detail";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/calendar/changes/$id")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.calendar.read),
    component: ChangeDetailRoute,
});

function ChangeDetailRoute() {
    const { id } = Route.useParams();
    return <ChangeDetail id={id} />;
}

import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { RosterById } from "@/features/schedule/components/roster-by-id";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/schedule/rosters/$id")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.schedule.read),
    component: RosterPage,
});

function RosterPage() {
    const { id } = Route.useParams();
    return <RosterById id={id} />;
}

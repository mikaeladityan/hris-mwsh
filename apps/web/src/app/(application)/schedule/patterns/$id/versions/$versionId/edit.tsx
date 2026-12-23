import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { VersionForm } from "@/features/schedule/components/version-form";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/schedule/patterns/$id/versions/$versionId/edit")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.schedule.manage),
    component: EditVersionRoute,
});

function EditVersionRoute() {
    const { id, versionId } = Route.useParams();
    return <VersionForm patternId={id} versionId={versionId} />;
}

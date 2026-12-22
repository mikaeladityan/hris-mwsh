import { createFileRoute } from "@tanstack/react-router";
import { requirePermission } from "@/features/auth/require-permission";
import { ParameterVersionForm } from "@/features/settings/parameter/components/parameter-version-form";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/system-settings/parameters/$key/versions/$versionId/edit")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.settings.manage),
    component: VersionEditPage,
});

function VersionEditPage() {
    const { key, versionId } = Route.useParams();
    return <ParameterVersionForm paramKey={key} versionId={versionId} />;
}

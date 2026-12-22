import { createFileRoute } from "@tanstack/react-router";
import { requirePermission } from "@/features/auth/require-permission";
import { ParameterVersionForm } from "@/features/settings/parameter/components/parameter-version-form";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/system-settings/parameters/$key/versions/new")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.settings.manage),
    component: VersionNewPage,
});

function VersionNewPage() {
    const { key } = Route.useParams();
    return <ParameterVersionForm paramKey={key} />;
}

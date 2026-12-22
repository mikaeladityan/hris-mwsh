import { createFileRoute } from "@tanstack/react-router";
import { requirePermission } from "@/features/auth/require-permission";
import { WorkflowVersionForm } from "@/features/settings/workflow/components/workflow-version-form";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/system-settings/workflows/$key/versions/new")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.settings.manage),
    component: WorkflowVersionNewPage,
});

function WorkflowVersionNewPage() {
    const { key } = Route.useParams();
    return <WorkflowVersionForm workflowKey={key} />;
}

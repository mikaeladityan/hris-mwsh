import { createFileRoute } from "@tanstack/react-router";
import { requirePermission } from "@/features/auth/require-permission";
import { WorkflowDetail } from "@/features/settings/workflow/components/workflow-detail";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/system-settings/workflows/$key/")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.settings.read),
    component: WorkflowDetailPage,
});

function WorkflowDetailPage() {
    const { key } = Route.useParams();
    return <WorkflowDetail workflowKey={key} />;
}

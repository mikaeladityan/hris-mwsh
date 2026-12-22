import { createFileRoute } from "@tanstack/react-router";
import { requirePermission } from "@/features/auth/require-permission";
import { ApprovalDetail } from "@/features/settings/approval/components/approval-detail";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/system-settings/approvals/$changeId")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.settings.read),
    component: ApprovalDetailPage,
});

function ApprovalDetailPage() {
    const { changeId } = Route.useParams();
    return <ApprovalDetail changeId={changeId} />;
}

import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { OvertimeApprovalDetail } from "@/features/overtime/components/overtime-approval-detail";
import { PERMISSIONS } from "@/shared/permissions";

// The detail route needs one of the two overtime keys; `permohonan:approve` alone shows no overtime item (overtime ui.md → Screens).
export const Route = createFileRoute("/(application)/permohonan/persetujuan/lembur/$id")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, [PERMISSIONS.overtime.orderApprove, PERMISSIONS.overtime.hrStepApprove]),
    component: OvertimeDecisionPage,
});

function OvertimeDecisionPage() {
    const { id } = Route.useParams();
    return <OvertimeApprovalDetail id={id} />;
}

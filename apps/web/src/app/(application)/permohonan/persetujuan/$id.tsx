import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { PermohonanApprovalDetail } from "@/features/permohonan/components/permohonan-approval-detail";
import { PERMISSIONS } from "@/shared/permissions";

// An HR step holder reads only a request whose HR step waits for them; the API answers 404 otherwise (permohonan ui.md → Routes).
export const Route = createFileRoute("/(application)/permohonan/persetujuan/$id")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) =>
        requirePermission(context.store, [PERMISSIONS.permohonan.read, PERMISSIONS.permohonan.approve, PERMISSIONS.permohonan.hrStepApprove]),
    component: DecisionPage,
});

function DecisionPage() {
    const { id } = Route.useParams();
    return <PermohonanApprovalDetail id={id} />;
}

import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { LeaveImportStatus } from "@/features/leave/components/leave-import-status";
import { PERMISSIONS } from "@/shared/permissions";

// Only the account that made the run reads it (BR18); the API answers 404 for another account.
export const Route = createFileRoute("/(application)/cuti/penyesuaian/$importId")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.leave.balanceAdjust),
    component: StatusPage,
});

function StatusPage() {
    const { importId } = Route.useParams();
    return <LeaveImportStatus importId={importId} />;
}

import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { LeaveTypeEdit } from "@/features/leave/components/leave-type-form";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/master-data/jenis-cuti/$id")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.masterData.manage),
    component: LeaveTypeEditRoute,
});

function LeaveTypeEditRoute() {
    const { id } = Route.useParams();
    return <LeaveTypeEdit id={id} />;
}

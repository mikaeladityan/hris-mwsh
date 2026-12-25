import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { LeaveTypeCreate } from "@/features/leave/components/leave-type-form";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/data-master/jenis-cuti/baru")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.masterData.manage),
    component: LeaveTypeCreate,
});

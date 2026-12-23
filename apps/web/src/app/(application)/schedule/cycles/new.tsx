import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { CycleForm } from "@/features/schedule/components/cycle-form";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/schedule/cycles/new")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.schedule.rosterManage),
    component: () => <CycleForm canWrite />,
});

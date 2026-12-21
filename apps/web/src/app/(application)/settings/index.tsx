import { createFileRoute } from "@tanstack/react-router";
import { RbacSettingsPage } from "@/features/rbac/components";
import { requirePermission } from "@/features/auth/require-permission";
import { SYSTEM_ADMIN_PERMS } from "@/components/layout/sidebar.config";

export const Route = createFileRoute("/(application)/settings/")({
    beforeLoad: ({ context }) => requirePermission(context.store, SYSTEM_ADMIN_PERMS),
    component: RbacSettingsPage,
});

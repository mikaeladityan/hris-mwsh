import { createFileRoute } from "@tanstack/react-router";
import { ComingSoon } from "@/components/ui/coming-soon";
import { requirePermission } from "@/features/auth/require-permission";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/system-settings/workflows/$key/versions/new")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.settings.manage),
    component: () => <ComingSoon title="Versi Workflow Baru" />,
});

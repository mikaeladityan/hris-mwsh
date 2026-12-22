import { createFileRoute } from "@tanstack/react-router";
import { ComingSoon } from "@/components/ui/coming-soon";
import { requirePermission } from "@/features/auth/require-permission";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/system-settings/templates/$key/")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.settings.read),
    component: () => <ComingSoon title="Detail Template" />,
});

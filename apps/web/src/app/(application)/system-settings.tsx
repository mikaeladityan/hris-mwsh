import { createFileRoute } from "@tanstack/react-router";
import { requirePermission } from "@/features/auth/require-permission";
import { ComingSoon } from "@/components/ui/coming-soon";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/system-settings")({
    beforeLoad: ({ context }) => requirePermission(context.store, [PERMISSIONS.system.settingsManage]),
    component: SystemSettingsPage,
});

// HRIS system-wide settings land here (the ERP PO approval and transfer policies were removed).
function SystemSettingsPage() {
    return <ComingSoon title="Pengaturan System" />;
}

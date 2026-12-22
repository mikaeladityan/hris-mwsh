import { createFileRoute } from "@tanstack/react-router";
import { requirePermission } from "@/features/auth/require-permission";
import { SettingsShell } from "@/features/settings/components/settings-shell";
import { SETTINGS_ENTRY_PERMS } from "@/features/settings/settings-access";

export const Route = createFileRoute("/(application)/system-settings")({
    beforeLoad: ({ context }) => requirePermission(context.store, SETTINGS_ENTRY_PERMS),
    component: SettingsShell,
});

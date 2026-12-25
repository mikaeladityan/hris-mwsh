import { createFileRoute } from "@tanstack/react-router";
import { requirePermission } from "@/features/auth/require-permission";
import { NameTidyPage } from "@/features/settings/name-tidy/components/name-tidy-page";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/system-settings/name-tidy/")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.settings.read),
    component: NameTidyPage,
});

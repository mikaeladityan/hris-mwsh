import { createFileRoute } from "@tanstack/react-router";
import { redirectToFirstSettingsTab } from "@/features/settings/settings-access";

// Opens the first tab that the account may see (`ui.md` → Screen flow).
export const Route = createFileRoute("/(application)/system-settings/")({
    beforeLoad: ({ context }) => redirectToFirstSettingsTab(context.store),
});

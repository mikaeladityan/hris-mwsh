import { createFileRoute } from "@tanstack/react-router";
import { ComingSoon } from "@/components/ui/coming-soon";
import { requirePermission } from "@/features/auth/require-permission";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QuerySettingsApprovalSearchSchema } from "@hris/shared/settings/search.schema";

export const Route = createFileRoute("/(application)/system-settings/approvals/")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.settings.read),
    validateSearch: (search) => parseListSearch(QuerySettingsApprovalSearchSchema, search),
    component: () => <ComingSoon title="Persetujuan" />,
});

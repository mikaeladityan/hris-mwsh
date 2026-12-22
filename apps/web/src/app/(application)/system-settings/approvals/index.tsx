import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { ApprovalWorklist } from "@/features/settings/approval/components/approval-worklist";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QuerySettingsApprovalSearchSchema } from "@hris/shared/settings/search.schema";

export const Route = createFileRoute("/(application)/system-settings/approvals/")({
    // The typed parameter keeps the router from inferring `context` and the search type of this route in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.settings.read),
    validateSearch: (search) => parseListSearch(QuerySettingsApprovalSearchSchema, search),
    component: ApprovalsPage,
});

function ApprovalsPage() {
    const { tab } = Route.useSearch();
    const navigate = Route.useNavigate();
    return <ApprovalWorklist tab={tab} onTabChange={(next) => void navigate({ search: { tab: next }, replace: true })} />;
}

import { createFileRoute } from "@tanstack/react-router";
import { requirePermission } from "@/features/auth/require-permission";
import { WorkflowList } from "@/features/settings/workflow/components/workflow-list";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QuerySettingsWorkflowSearchSchema } from "@hris/shared/settings/search.schema";

export const Route = createFileRoute("/(application)/system-settings/workflows/")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.settings.read),
    validateSearch: (search) => parseListSearch(QuerySettingsWorkflowSearchSchema, search),
    component: WorkflowsPage,
});

function WorkflowsPage() {
    const search = Route.useSearch();
    const navigate = Route.useNavigate();
    return <WorkflowList search={search} onSearchChange={(patch) => void navigate({ search: { ...search, ...patch }, replace: true })} />;
}

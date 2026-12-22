import { createFileRoute } from "@tanstack/react-router";
import { requirePermission } from "@/features/auth/require-permission";
import { TemplateList } from "@/features/settings/template/components/template-list";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QuerySettingsTemplateSearchSchema } from "@hris/shared/settings/search.schema";

export const Route = createFileRoute("/(application)/system-settings/templates/")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.settings.read),
    validateSearch: (search) => parseListSearch(QuerySettingsTemplateSearchSchema, search),
    component: TemplatesPage,
});

function TemplatesPage() {
    const search = Route.useSearch();
    const navigate = Route.useNavigate();
    return <TemplateList search={search} onSearchChange={(patch) => void navigate({ search: { ...search, ...patch }, replace: true })} />;
}

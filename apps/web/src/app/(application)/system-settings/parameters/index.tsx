import { createFileRoute } from "@tanstack/react-router";
import { requirePermission } from "@/features/auth/require-permission";
import { ParameterList } from "@/features/settings/parameter/components/parameter-list";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QuerySettingsParameterSearchSchema } from "@hris/shared/settings/search.schema";

export const Route = createFileRoute("/(application)/system-settings/parameters/")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.settings.read),
    validateSearch: (search) => parseListSearch(QuerySettingsParameterSearchSchema, search),
    component: ParametersPage,
});

function ParametersPage() {
    const search = Route.useSearch();
    const navigate = Route.useNavigate();
    return (
        <ParameterList
            search={search}
            onSearchChange={(patch) => void navigate({ search: { ...search, ...patch }, replace: true })}
        />
    );
}

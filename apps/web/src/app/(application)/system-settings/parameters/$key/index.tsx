import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { ParameterDetail } from "@/features/settings/parameter/components/parameter-detail";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QuerySettingsParameterDetailSearchSchema } from "@hris/shared/settings/search.schema";

export const Route = createFileRoute("/(application)/system-settings/parameters/$key/")({
    // The typed parameter keeps the router from inferring `context` and the search type of this route in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.settings.read),
    validateSearch: (search) => parseListSearch(QuerySettingsParameterDetailSearchSchema, search),
    component: ParameterDetailPage,
});

function ParameterDetailPage() {
    const { key } = Route.useParams();
    const search = Route.useSearch();
    const navigate = Route.useNavigate();
    return (
        <ParameterDetail
            paramKey={key}
            search={search}
            onSearchChange={(patch) => void navigate({ search: { ...search, ...patch }, replace: true })}
        />
    );
}

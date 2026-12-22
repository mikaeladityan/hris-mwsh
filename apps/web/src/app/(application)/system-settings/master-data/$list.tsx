import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { MasterDataList } from "@/features/settings/master-data/components/master-data-list";
import { requireMasterDataList } from "@/features/settings/settings-access";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QuerySettingsMasterDataSearchSchema } from "@hris/shared/settings/search.schema";

export const Route = createFileRoute("/(application)/system-settings/master-data/$list")({
    // The typed parameter keeps the router from inferring `context` and the search type of this route in a circle.
    beforeLoad: ({ context, params }: { context: RouterContext; params: { list: string } }) => {
        requirePermission(context.store, PERMISSIONS.masterData.manage);
        requireMasterDataList(params.list);
    },
    validateSearch: (search) => parseListSearch(QuerySettingsMasterDataSearchSchema, search),
    component: MasterDataPage,
});

function MasterDataPage() {
    const { list } = Route.useParams();
    const search = Route.useSearch();
    const navigate = Route.useNavigate();
    return (
        <MasterDataList
            // `beforeLoad` has already refused a `$list` that is not one of the four lists.
            list={requireMasterDataList(list)}
            search={search}
            onSearchChange={(patch) => void navigate({ search: { ...search, ...patch }, replace: true })}
            // The filters of one list (for example the company of a location) mean nothing in another list.
            onListChange={(next) => void navigate({ params: { list: next }, search: { active: true } })}
        />
    );
}

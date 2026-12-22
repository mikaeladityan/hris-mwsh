import { createFileRoute } from "@tanstack/react-router";
import { ComingSoon } from "@/components/ui/coming-soon";
import { requirePermission } from "@/features/auth/require-permission";
import { requireMasterDataList } from "@/features/settings/settings-access";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QuerySettingsMasterDataSearchSchema } from "@hris/shared/settings/search.schema";

export const Route = createFileRoute("/(application)/system-settings/master-data/$list")({
    beforeLoad: ({ context, params }) => {
        requirePermission(context.store, PERMISSIONS.masterData.manage);
        requireMasterDataList(params.list);
    },
    validateSearch: (search) => parseListSearch(QuerySettingsMasterDataSearchSchema, search),
    component: () => <ComingSoon title="Data Master" />,
});

import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { MasterDataImportPage } from "@/features/settings/master-data/import/components/master-data-import-page";
import { requireSettingsImportAccess } from "@/features/settings/master-data/import/import-access";
import { isImportList } from "@/features/settings/master-data/import/import.rules";
import { parseImportSearch } from "@/lib/import-search";

// The Data Master import page. The guard and the list check live in `requireSettingsImportAccess` (UX only; the API decides).
export const Route = createFileRoute("/(application)/master-data/import/$list")({
    // The typed parameter keeps the router from inferring `context` and the search type of this route in a circle.
    beforeLoad: ({ context, params }: { context: RouterContext; params: { list: string } }) => {
        requireSettingsImportAccess(context.store, params.list);
    },
    validateSearch: parseImportSearch,
    component: MasterDataImportRoutePage,
});

function MasterDataImportRoutePage() {
    const { list } = Route.useParams();
    const { import: importId } = Route.useSearch();
    const navigate = Route.useNavigate();
    // `beforeLoad` has already refused a `$list` that is not importable.
    if (!isImportList(list)) return null;
    return (
        <MasterDataImportPage
            list={list}
            importId={importId}
            onImportIdChange={(id) => void navigate({ search: { import: id }, replace: true })}
            onBack={() => void navigate({ to: "/master-data/$list", params: { list }, search: { active: true } })}
        />
    );
}

import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { ContractTypeImportPage } from "@/features/organization/contract-type-import/components/contract-type-import-page";
import { requireContractTypeImportAccess } from "@/features/organization/contract-type-import/import-access";
import { parseImportSearch } from "@/lib/import-search";

// A static sibling of `$list.tsx`: the router matches it first, so `requireSettingsImportAccess` never sees `contract-types`.
export const Route = createFileRoute("/(application)/master-data/import/contract-types")({
    // The typed parameter keeps the router from inferring `context` and the search type of this route in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requireContractTypeImportAccess(context.store),
    validateSearch: parseImportSearch,
    component: ContractTypeImportRoutePage,
});

function ContractTypeImportRoutePage() {
    const { import: importId } = Route.useSearch();
    const navigate = Route.useNavigate();
    return (
        <ContractTypeImportPage
            importId={importId}
            onImportIdChange={(id) => void navigate({ search: { import: id }, replace: true })}
            onBack={() => void navigate({ to: "/master-data/contract-types" })}
        />
    );
}

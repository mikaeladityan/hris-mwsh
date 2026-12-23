import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { RbacImportPage } from "@/features/rbac/import/components/rbac-import-page";
import { requireRbacImportAccess } from "@/features/rbac/import/import-access";
import { isRbacImportTarget } from "@/features/rbac/import/import.rules";
import { parseImportSearch } from "@/lib/import-search";

// The division and position import page. The guard and the target check live in `requireRbacImportAccess` (UX only; the API decides).
export const Route = createFileRoute("/(application)/settings/import/$target")({
    // The typed parameter keeps the router from inferring `context` and the search type of this route in a circle.
    beforeLoad: ({ context, params }: { context: RouterContext; params: { target: string } }) => {
        requireRbacImportAccess(context.store, params.target);
    },
    validateSearch: parseImportSearch,
    component: RbacImportRoutePage,
});

function RbacImportRoutePage() {
    const { target } = Route.useParams();
    const { import: importId } = Route.useSearch();
    const navigate = Route.useNavigate();
    // `beforeLoad` has already refused a `$target` that is not `divisions` or `positions`.
    if (!isRbacImportTarget(target)) return null;
    return (
        <RbacImportPage
            target={target}
            importId={importId}
            onImportIdChange={(id) => void navigate({ search: { import: id }, replace: true })}
            onBack={() => void navigate({ to: "/settings" })}
        />
    );
}

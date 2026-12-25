import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { PermohonanHrList } from "@/features/permohonan/components/permohonan-hr-list";
import { validateHrListSearch } from "@/features/permohonan/permohonan-hr.search";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/permohonan/")({
    validateSearch: validateHrListSearch,
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.permohonan.read),
    component: ListPage,
});

function ListPage() {
    const search = Route.useSearch();
    const navigate = useNavigate({ from: "/permohonan/" });
    return <PermohonanHrList search={search} onSearch={(next) => void navigate({ search: next, replace: true })} />;
}

import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { LeaveImportHistory } from "@/features/leave/components/leave-import-history";
import { validatePagedSearch } from "@/features/leave/leave-list.search";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/cuti/penyesuaian/")({
    validateSearch: validatePagedSearch,
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.leave.balanceAdjust),
    component: HistoryPage,
});

function HistoryPage() {
    const search = Route.useSearch();
    const navigate = useNavigate({ from: "/cuti/penyesuaian/" });
    return <LeaveImportHistory search={search} onSearch={(next) => void navigate({ search: next, replace: true })} />;
}

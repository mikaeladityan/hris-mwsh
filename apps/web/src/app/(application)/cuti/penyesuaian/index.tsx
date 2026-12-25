import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { currentUserAtom } from "@/features/auth/auth.store";
import { requirePermission } from "@/features/auth/require-permission";
import { LeaveImportHistory } from "@/features/leave/components/leave-import-history";
import { leaveQueries } from "@/features/leave/leave.queries";
import { toRunListQuery, validatePagedSearch } from "@/features/leave/leave-list.search";
import { startQuery } from "@/lib/loader-prefetch";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/cuti/penyesuaian/")({
    validateSearch: validatePagedSearch,
    loaderDeps: ({ search }) => ({ search }),
    // The list never waits: the table shows its own loading and error state (FD05). Skipped while `/me` has not loaded.
    loader: ({ context, deps }) => {
        const user = context.store.get(currentUserAtom);
        if (user) startQuery(context.queryClient, leaveQueries.imports(user.id, toRunListQuery(deps.search)));
    },
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.leave.balanceAdjust),
    component: HistoryPage,
});

function HistoryPage() {
    const search = Route.useSearch();
    const navigate = useNavigate({ from: "/cuti/penyesuaian/" });
    return <LeaveImportHistory search={search} onSearch={(next) => void navigate({ search: next, replace: true })} />;
}

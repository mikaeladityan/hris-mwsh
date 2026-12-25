import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { currentUserAtom } from "@/features/auth/auth.store";
import { requirePermission } from "@/features/auth/require-permission";
import { LeaveBalanceDetail } from "@/features/leave/components/leave-balance-detail";
import { leaveQueries } from "@/features/leave/leave.queries";
import { toLedgerQuery, validatePagedSearch } from "@/features/leave/leave-list.search";
import { startQuery } from "@/lib/loader-prefetch";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/cuti/saldo/$employeeId")({
    validateSearch: validatePagedSearch,
    loaderDeps: ({ search }) => ({ search }),
    // The ledger never waits: its table shows its own loading and error state (FD05). Skipped while `/me` has not loaded.
    loader: ({ context, deps, params }) => {
        const user = context.store.get(currentUserAtom);
        if (!user) return;
        startQuery(context.queryClient, leaveQueries.balance(user.id, params.employeeId));
        startQuery(context.queryClient, leaveQueries.balanceLedger(user.id, params.employeeId, toLedgerQuery(deps.search)));
    },
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.leave.balanceRead),
    component: DetailPage,
});

function DetailPage() {
    const { employeeId } = Route.useParams();
    const search = Route.useSearch();
    const navigate = useNavigate({ from: "/cuti/saldo/$employeeId" });
    return <LeaveBalanceDetail employeeId={employeeId} search={search} onSearch={(next) => void navigate({ search: next, replace: true })} />;
}

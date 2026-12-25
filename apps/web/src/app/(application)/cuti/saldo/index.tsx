import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { LeaveBalanceList } from "@/features/leave/components/leave-balance-list";
import { validateBalanceListSearch } from "@/features/leave/leave-list.search";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/cuti/saldo/")({
    validateSearch: validateBalanceListSearch,
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.leave.balanceRead),
    component: ListPage,
});

function ListPage() {
    const search = Route.useSearch();
    const navigate = useNavigate({ from: "/cuti/saldo/" });
    return <LeaveBalanceList search={search} onSearch={(next) => void navigate({ search: next, replace: true })} />;
}

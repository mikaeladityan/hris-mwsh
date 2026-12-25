import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { LeaveBalanceDetail } from "@/features/leave/components/leave-balance-detail";
import { validatePagedSearch } from "@/features/leave/leave-list.search";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/cuti/saldo/$employeeId")({
    validateSearch: validatePagedSearch,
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

import { createFileRoute, useLocation } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { EmployeeDetail } from "@/features/employee/components/employee-detail";
import { isAccountCreatedState } from "@/features/employee/employee.nav-state";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QueryEmployeeDetailSchema } from "@hris/shared/employee/employee-detail-query.schema";

// The active tab and the `Per tanggal` filter of the Penempatan tab live in the URL (FD04).
export const Route = createFileRoute("/(application)/employee/$id/")({
    validateSearch: (search) => parseListSearch(QueryEmployeeDetailSchema, search),
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.employee.read),
    component: EmployeeDetailRoute,
});

function EmployeeDetailRoute() {
    const { id } = Route.useParams();
    const { tab, as_of } = Route.useSearch();
    const navigate = Route.useNavigate();
    // History state of this entry: set only by the navigation that follows a create (EA-AC1).
    const accountCreated = useLocation({ select: (location) => isAccountCreatedState(location.state) });
    return (
        <EmployeeDetail
            id={id}
            accountCreated={accountCreated}
            tab={tab}
            asOf={as_of}
            onTabChange={(next) => void navigate({ search: (prev) => ({ ...prev, tab: next }) })}
            onAsOfChange={(next) => void navigate({ search: (prev) => ({ ...prev, as_of: next }) })}
        />
    );
}

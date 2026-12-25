import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { LeaveTypeList } from "@/features/leave/components/leave-type-list";
import { validateTypeListSearch } from "@/features/leave/leave-list.search";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/data-master/jenis-cuti/")({
    validateSearch: validateTypeListSearch,
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.masterData.manage),
    component: LeaveTypesPage,
});

function LeaveTypesPage() {
    const search = Route.useSearch();
    const navigate = useNavigate({ from: "/data-master/jenis-cuti/" });
    return <LeaveTypeList search={search} onSearch={(next) => void navigate({ search: next, replace: true })} />;
}

import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { currentUserAtom } from "@/features/auth/auth.store";
import { requirePermission } from "@/features/auth/require-permission";
import { LeaveTypeList } from "@/features/leave/components/leave-type-list";
import { leaveQueries } from "@/features/leave/leave.queries";
import { toTypeListQuery, validateTypeListSearch } from "@/features/leave/leave-list.search";
import { startQuery } from "@/lib/loader-prefetch";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/data-master/jenis-cuti/")({
    validateSearch: validateTypeListSearch,
    loaderDeps: ({ search }) => ({ search }),
    // The list never waits: the table shows its own loading and error state (FD05). Skipped while `/me` has not loaded.
    loader: ({ context, deps }) => {
        const user = context.store.get(currentUserAtom);
        if (user) startQuery(context.queryClient, leaveQueries.types(user.id, toTypeListQuery(deps.search)));
    },
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.masterData.manage),
    component: LeaveTypesPage,
});

function LeaveTypesPage() {
    const search = Route.useSearch();
    const navigate = useNavigate({ from: "/data-master/jenis-cuti/" });
    return <LeaveTypeList search={search} onSearch={(next) => void navigate({ search: next, replace: true })} />;
}

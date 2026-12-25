import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { currentUserAtom } from "@/features/auth/auth.store";
import { requirePermission } from "@/features/auth/require-permission";
import { OvertimeOrderList } from "@/features/overtime/components/overtime-order-list";
import { overtimeQueries } from "@/features/overtime/overtime.queries";
import { toOrderListQuery, validateOrderListSearch } from "@/features/overtime/overtime-orders.search";
import { startQuery } from "@/lib/loader-prefetch";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/lembur/perintah/")({
    validateSearch: validateOrderListSearch,
    loaderDeps: ({ search }) => ({ search }),
    // The list never waits: the table shows its own loading and error state (FD05). Skipped while `/me` has not loaded.
    loader: ({ context, deps }) => {
        const user = context.store.get(currentUserAtom);
        if (user) startQuery(context.queryClient, overtimeQueries.orders(user.id, toOrderListQuery(deps.search)));
    },
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle. The API takes any of
    // the three keys (`RequireAnyPerm`); the list scope follows the keys (BR15).
    beforeLoad: ({ context }: { context: RouterContext }) =>
        requirePermission(context.store, [PERMISSIONS.overtime.orderCreate, PERMISSIONS.overtime.orderApprove, PERMISSIONS.overtime.read]),
    component: ListPage,
});

function ListPage() {
    const search = Route.useSearch();
    const navigate = useNavigate({ from: "/lembur/perintah/" });
    return <OvertimeOrderList search={search} onSearch={(next) => void navigate({ search: next, replace: true })} />;
}

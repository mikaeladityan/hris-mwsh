import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { OvertimeOrderList } from "@/features/overtime/components/overtime-order-list";
import { validateOrderListSearch } from "@/features/overtime/overtime-orders.search";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/lembur/perintah/")({
    validateSearch: validateOrderListSearch,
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

import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { OvertimeOrderDetail } from "@/features/overtime/components/overtime-order-detail";
import { PERMISSIONS } from "@/shared/permissions";

// The same keys as the list. An order outside the scope is a 404 that the page shows as "Perintah tidak ditemukan".
export const Route = createFileRoute("/(application)/lembur/perintah/$id")({
    beforeLoad: ({ context }: { context: RouterContext }) =>
        requirePermission(context.store, [PERMISSIONS.overtime.orderCreate, PERMISSIONS.overtime.orderApprove, PERMISSIONS.overtime.read]),
    component: DetailPage,
});

function DetailPage() {
    const { id } = Route.useParams();
    return <OvertimeOrderDetail id={id} />;
}

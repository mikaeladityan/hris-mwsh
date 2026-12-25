import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { OvertimeRealizationDetail } from "@/features/overtime/components/overtime-realization-detail";
import { PERMISSIONS } from "@/shared/permissions";

// The same keys as the list. The decision form shows for `overtime:verify` only; the API is the authority.
export const Route = createFileRoute("/(application)/lembur/verifikasi/$id")({
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, [PERMISSIONS.overtime.verify, PERMISSIONS.overtime.read]),
    component: DetailPage,
});

function DetailPage() {
    const { id } = Route.useParams();
    return <OvertimeRealizationDetail id={id} />;
}

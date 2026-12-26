import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { PermohonanHrDetail } from "@/features/permohonan/components/permohonan-hr-detail";
import { PERMISSIONS } from "@/shared/permissions";

// HR detail, read only (permohonan ui.md → Routes): `permohonan:read`. An approver decides in `/permohonan/persetujuan/$id`.
export const Route = createFileRoute("/(application)/permohonan/$id")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.permohonan.read),
    component: DetailPage,
});

function DetailPage() {
    const { id } = Route.useParams();
    return <PermohonanHrDetail id={id} />;
}

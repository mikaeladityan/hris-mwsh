import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { PermohonanQueue } from "@/features/permohonan/components/permohonan-queue";
import { validateQueueSearch } from "@/features/permohonan/permohonan-queue.search";
import { PERMISSIONS } from "@/shared/permissions";

// The queue opens for any of four keys (permohonan ui.md → Routes). The Go API checks each source by its own key.
export const Route = createFileRoute("/(application)/permohonan/persetujuan/")({
    validateSearch: validateQueueSearch,
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) =>
        requirePermission(context.store, [
            PERMISSIONS.permohonan.approve,
            PERMISSIONS.permohonan.hrStepApprove,
            PERMISSIONS.overtime.orderApprove,
            PERMISSIONS.overtime.hrStepApprove,
        ]),
    component: QueuePage,
});

function QueuePage() {
    const search = Route.useSearch();
    const navigate = useNavigate({ from: "/permohonan/persetujuan/" });
    return <PermohonanQueue search={search} onSearch={(next) => void navigate({ search: next, replace: true })} />;
}

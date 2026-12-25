import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { currentUserAtom, isSuperAdminAtom } from "@/features/auth/auth.store";
import { requirePermission } from "@/features/auth/require-permission";
import { PermohonanQueue } from "@/features/permohonan/components/permohonan-queue";
import { permohonanQueries } from "@/features/permohonan/permohonan.queries";
import { toInboxQuery, validateQueueSearch } from "@/features/permohonan/permohonan-queue.search";
import { startQuery } from "@/lib/loader-prefetch";
import { PERMISSIONS } from "@/shared/permissions";

// The queue opens for any of four keys (permohonan ui.md → Routes). The Go API checks each source by its own key.
export const Route = createFileRoute("/(application)/permohonan/persetujuan/")({
    validateSearch: validateQueueSearch,
    loaderDeps: ({ search }) => ({ search }),
    // The queue never waits: the table shows its own loading and error state (FD05). A team URL without the key reads the
    // waiting tab, like the component does (BR20). Skipped while `/me` has not loaded.
    loader: ({ context, deps }) => {
        const user = context.store.get(currentUserAtom);
        if (!user) return;
        const canTeam = context.store.get(isSuperAdminAtom) || (user.permissions ?? []).includes(PERMISSIONS.permohonan.approve);
        // Same rule as the component: the waiting tab keeps its page and cursor for every caller.
        const prefetch = canTeam || deps.search.tab === "waiting" ? deps.search : { tab: "waiting" as const, page: 1 };
        startQuery(context.queryClient, permohonanQueries.inbox(user.id, toInboxQuery(prefetch)));
    },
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

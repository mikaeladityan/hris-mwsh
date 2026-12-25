import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { currentUserAtom } from "@/features/auth/auth.store";
import { requirePermission } from "@/features/auth/require-permission";
import { PermohonanHrList } from "@/features/permohonan/components/permohonan-hr-list";
import { permohonanQueries } from "@/features/permohonan/permohonan.queries";
import { toHrListQuery, validateHrListSearch } from "@/features/permohonan/permohonan-hr.search";
import { startQuery } from "@/lib/loader-prefetch";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/permohonan/")({
    validateSearch: validateHrListSearch,
    loaderDeps: ({ search }) => ({ search }),
    // The list never waits: the table shows its own loading and error state (FD05). Skipped while `/me` has not loaded.
    loader: ({ context, deps }) => {
        const user = context.store.get(currentUserAtom);
        if (user) startQuery(context.queryClient, permohonanQueries.requests(user.id, toHrListQuery(deps.search)));
    },
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.permohonan.read),
    component: ListPage,
});

function ListPage() {
    const search = Route.useSearch();
    const navigate = useNavigate({ from: "/permohonan/" });
    return <PermohonanHrList search={search} onSearch={(next) => void navigate({ search: next, replace: true })} />;
}

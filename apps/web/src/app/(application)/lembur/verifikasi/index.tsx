import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { currentUserAtom } from "@/features/auth/auth.store";
import { requirePermission } from "@/features/auth/require-permission";
import { OvertimeRealizationList } from "@/features/overtime/components/overtime-realization-list";
import { overtimeQueries } from "@/features/overtime/overtime.queries";
import { toTabListQuery, validateTabListSearch } from "@/features/overtime/overtime-tab.search";
import { startQuery } from "@/lib/loader-prefetch";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/lembur/verifikasi/")({
    validateSearch: validateTabListSearch,
    loaderDeps: ({ search }) => ({ search }),
    // The list never waits: the table shows its own loading and error state (FD05). Skipped while `/me` has not loaded.
    loader: ({ context, deps }) => {
        const user = context.store.get(currentUserAtom);
        if (user) startQuery(context.queryClient, overtimeQueries.realizations(user.id, toTabListQuery(deps.search)));
    },
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle. The API takes either key.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, [PERMISSIONS.overtime.verify, PERMISSIONS.overtime.read]),
    component: ListPage,
});

function ListPage() {
    const search = Route.useSearch();
    const navigate = useNavigate({ from: "/lembur/verifikasi/" });
    return <OvertimeRealizationList search={search} onSearch={(next) => void navigate({ search: next, replace: true })} />;
}

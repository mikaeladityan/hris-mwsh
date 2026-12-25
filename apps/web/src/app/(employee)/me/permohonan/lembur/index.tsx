import { createFileRoute } from "@tanstack/react-router";
import { currentUserAtom } from "@/features/auth/auth.store";
import { OvertimeMeList } from "@/features/overtime/components/overtime-me-list";
import { validateMeOrderSearch } from "@/features/overtime/overtime-me.search";
import { overtimeQueries } from "@/features/overtime/overtime.queries";
import { startInfiniteQuery } from "@/lib/loader-prefetch";

// Authenticated-only (S01 self-service): every account reads its own orders. No `requirePermission`; the API scopes the call
// to the token. The chip is the one URL param (overtime ui.md → URL state).
export const Route = createFileRoute("/(employee)/me/permohonan/lembur/")({
    validateSearch: validateMeOrderSearch,
    loaderDeps: ({ search }) => ({ chip: search.chip }),
    loader: ({ context, deps }) => {
        // The keys carry the account id (FS02): the loader starts the read only after the shell loaded the account.
        const user = context.store.get(currentUserAtom);
        if (!user) return;
        startInfiniteQuery(context.queryClient, overtimeQueries.myOrders(user.id, deps.chip ? { chip: deps.chip } : {}));
    },
    component: OvertimeListRoute,
});

function OvertimeListRoute() {
    const { chip } = Route.useSearch();
    return <OvertimeMeList chip={chip} />;
}

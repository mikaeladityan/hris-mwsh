import { createFileRoute } from "@tanstack/react-router";
import { currentUserAtom } from "@/features/auth/auth.store";
import { PermohonanMeList } from "@/features/permohonan/components/permohonan-me-list";
import { validateMeListSearch } from "@/features/permohonan/permohonan-me.search";
import { permohonanQueries } from "@/features/permohonan/permohonan.queries";
import { startInfiniteQuery } from "@/lib/loader-prefetch";

// Authenticated-only (S01 self-service): every account reads its own requests. No `requirePermission`; the API scopes the
// call to the token. The status chip is the one URL param (permohonan ui.md → List state in the URL).
export const Route = createFileRoute("/(employee)/me/permohonan/")({
    validateSearch: validateMeListSearch,
    loaderDeps: ({ search }) => ({ status: search.status }),
    loader: ({ context, deps }) => {
        // The keys carry the account id (FS02): the loader starts the read only after the shell loaded the account.
        const user = context.store.get(currentUserAtom);
        if (!user) return;
        startInfiniteQuery(context.queryClient, permohonanQueries.meRequests(user.id, deps.status ? { status: deps.status } : {}));
    },
    component: PermohonanListRoute,
});

function PermohonanListRoute() {
    const { status } = Route.useSearch();
    return <PermohonanMeList status={status} />;
}

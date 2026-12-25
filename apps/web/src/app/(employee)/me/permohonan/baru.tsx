import { createFileRoute } from "@tanstack/react-router";
import { currentUserAtom } from "@/features/auth/auth.store";
import { PermohonanCreatePage } from "@/features/permohonan/components/permohonan-create-page";
import { validateCreateSearch } from "@/features/permohonan/permohonan-me.search";
import { permohonanQueries } from "@/features/permohonan/permohonan.queries";
import { startQuery } from "@/lib/loader-prefetch";

// Authenticated-only (S01 self-service). `?ulang=<id>` starts a resubmit of an own rejected request (BR9).
export const Route = createFileRoute("/(employee)/me/permohonan/baru")({
    validateSearch: validateCreateSearch,
    loader: ({ context }) => {
        const user = context.store.get(currentUserAtom);
        if (!user) return;
        startQuery(context.queryClient, permohonanQueries.meFormOptions(user.id, {}));
    },
    component: PermohonanCreateRoute,
});

function PermohonanCreateRoute() {
    const { ulang } = Route.useSearch();
    return <PermohonanCreatePage ulang={ulang} />;
}

import { createFileRoute } from "@tanstack/react-router";
import { currentUserAtom } from "@/features/auth/auth.store";
import { PermohonanDetail } from "@/features/permohonan/components/permohonan-detail";
import { permohonanQueries } from "@/features/permohonan/permohonan.queries";
import { startQuery } from "@/lib/loader-prefetch";

// Authenticated-only (S01 self-service): the API scopes the read to the own rows. A foreign or unknown id is a 404 that the
// page shows as "Halaman tidak ditemukan".
export const Route = createFileRoute("/(employee)/me/permohonan/$id")({
    loader: ({ context, params }) => {
        const user = context.store.get(currentUserAtom);
        if (!user) return;
        startQuery(context.queryClient, permohonanQueries.meRequest(user.id, params.id));
    },
    component: PermohonanDetailRoute,
});

function PermohonanDetailRoute() {
    const { id } = Route.useParams();
    return <PermohonanDetail id={id} />;
}

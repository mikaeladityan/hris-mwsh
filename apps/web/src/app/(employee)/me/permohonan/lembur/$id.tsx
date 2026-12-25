import { createFileRoute } from "@tanstack/react-router";
import { currentUserAtom } from "@/features/auth/auth.store";
import { OvertimeMeDetail } from "@/features/overtime/components/overtime-me-detail";
import { overtimeQueries } from "@/features/overtime/overtime.queries";
import { startQuery } from "@/lib/loader-prefetch";

// Authenticated-only (S01 self-service): the API scopes the read to the own rows. A foreign or unknown id is a 404 that the
// page shows as "Perintah tidak ditemukan".
export const Route = createFileRoute("/(employee)/me/permohonan/lembur/$id")({
    loader: ({ context, params }) => {
        const user = context.store.get(currentUserAtom);
        if (!user) return;
        startQuery(context.queryClient, overtimeQueries.myOrder(user.id, params.id));
    },
    component: OvertimeDetailRoute,
});

function OvertimeDetailRoute() {
    const { id } = Route.useParams();
    return <OvertimeMeDetail id={id} />;
}

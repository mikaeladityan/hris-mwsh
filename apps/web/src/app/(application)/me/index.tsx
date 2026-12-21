import { createFileRoute } from "@tanstack/react-router";
import { meQueries } from "@/features/me/me.queries";
import { MeProfilePage } from "@/features/me/components";

export const Route = createFileRoute("/(application)/me/")({
    loader: ({ context }) =>
        context.queryClient.ensureQueryData(meQueries.profile()),
    component: MeProfilePage,
    pendingComponent: () => <div className="p-8 text-center text-muted-foreground">Loading profile...</div>,
});

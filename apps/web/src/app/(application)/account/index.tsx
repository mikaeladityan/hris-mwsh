import { createFileRoute } from "@tanstack/react-router";
import { meQueries } from "@/features/me/me.queries";
import { MeProfilePage } from "@/features/me/components";
import { redirectAccountWithEmployee } from "@/features/me/profile-route";

// Profil Saya of an account without an `employee_id` (BR30). An account with one goes to the employee shell `/me`.
export const Route = createFileRoute("/(application)/account/")({
    beforeLoad: ({ context }) => redirectAccountWithEmployee(context.store, "/me"),
    loader: ({ context }) =>
        context.queryClient.query({ ...meQueries.profile(), staleTime: "static" }),
    component: MeProfilePage,
    pendingComponent: () => <div className="p-8 text-center text-muted-foreground">Memuat profil...</div>,
});

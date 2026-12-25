import { createFileRoute } from "@tanstack/react-router";
import { EmployeeProfilePage } from "@/features/me/components/account-pages";
import { meQueries } from "@/features/me/me.queries";
import { redirectAccountWithoutEmployee } from "@/features/me/profile-route";

// Authenticated-only (S01 self-service). An account without an `employee_id` has every card on `/account` (BR65, AC163).
export const Route = createFileRoute("/(employee)/me/profile")({
    beforeLoad: ({ context }) => redirectAccountWithoutEmployee(context.store, "/account"),
    // The form takes its first values from this read, so the page waits for it.
    loader: ({ context }) => context.queryClient.query({ ...meQueries.profile(), staleTime: "static" }),
    component: EmployeeProfilePage,
    pendingComponent: () => <div className="p-8 text-center text-muted-foreground">Memuat profil...</div>,
});

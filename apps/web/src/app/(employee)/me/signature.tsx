import { createFileRoute } from "@tanstack/react-router";
import { EmployeeSignaturePage } from "@/features/me/components/account-pages";
import { redirectAccountWithoutEmployee } from "@/features/me/profile-route";

// Authenticated-only (S01 self-service). An account without an `employee_id` has every card on `/account` (BR65, AC163).
export const Route = createFileRoute("/(employee)/me/signature")({
    beforeLoad: ({ context }) => redirectAccountWithoutEmployee(context.store, "/account"),
    component: EmployeeSignaturePage,
});

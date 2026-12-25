import { createFileRoute } from "@tanstack/react-router";
import { ChangePasswordPage } from "@/features/me/change-password/components/change-password-page";
import { redirectAccountWithoutEmployee } from "@/features/me/profile-route";

// Authenticated-only (BR23): a flagged session may stay here; every other route sends it back (`resolveShell`).
// An account without an `employee_id` changes its password at `/account/change-password` (BR26, BR30).
export const Route = createFileRoute("/(employee)/me/change-password")({
    beforeLoad: ({ context }) => redirectAccountWithoutEmployee(context.store, "/account/change-password"),
    component: () => <ChangePasswordPage compact />,
});

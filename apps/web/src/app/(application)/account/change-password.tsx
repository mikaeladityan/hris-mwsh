import { createFileRoute } from "@tanstack/react-router";
import { ChangePasswordPage } from "@/features/me/change-password/components/change-password-page";
import { redirectAccountWithEmployee } from "@/features/me/profile-route";

// Authenticated-only (BR23): a flagged session may stay here; every other route sends it back (`resolveShell`).
// An account with an `employee_id` changes its password at `/me/change-password` (BR26, BR30).
export const Route = createFileRoute("/(application)/account/change-password")({
    beforeLoad: ({ context }) => redirectAccountWithEmployee(context.store, "/me/change-password"),
    component: ChangePasswordPage,
});

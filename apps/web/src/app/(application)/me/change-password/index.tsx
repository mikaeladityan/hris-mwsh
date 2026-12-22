import { createFileRoute } from "@tanstack/react-router";
import { ChangePasswordPage } from "@/features/me/change-password/components/change-password-page";

// Authenticated-only: the shell guard of `(application)/route.tsx` is the only guard (BR23). A flagged session may
// stay here; every other route sends it back (`resolveShell`).
export const Route = createFileRoute("/(application)/me/change-password/")({
    component: ChangePasswordPage,
});

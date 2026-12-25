import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { AccountLinkResult } from "@/features/employee/components/account-link-result";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/employee/account-links/result")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.employee.manage),
    component: AccountLinkResult,
});

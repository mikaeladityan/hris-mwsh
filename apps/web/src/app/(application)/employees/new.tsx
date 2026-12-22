import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { EmployeeCreate } from "@/features/employee/components/employee-create";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/employees/new")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.employee.manage),
    component: EmployeeCreate,
});

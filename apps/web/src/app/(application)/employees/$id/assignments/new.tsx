import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { AssignmentForm } from "@/features/organization/components/assignment-form";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/employees/$id/assignments/new")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.employee.manage),
    component: AssignmentCreateRoute,
});

function AssignmentCreateRoute() {
    const { id } = Route.useParams();
    return <AssignmentForm employeeId={id} />;
}

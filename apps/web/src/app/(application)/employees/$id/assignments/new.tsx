import { Link, createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { PERMISSIONS } from "@/shared/permissions";

// Route shell (T33). T42 replaces the component with the assignment form of `organization/ui.md`.
export const Route = createFileRoute("/(application)/employees/$id/assignments/new")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.employee.manage),
    component: AssignmentCreateShell,
});

function AssignmentCreateShell() {
    const { id } = Route.useParams();
    return (
        <section>
            <h1>Tambah Penempatan</h1>
            <Link to="/employees/$id" params={{ id }}>
                Detail Karyawan
            </Link>
        </section>
    );
}
